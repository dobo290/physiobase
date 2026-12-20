package web

import (
	"context"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"forge.gpl-nas.de/physiobase/internal/befund"
	"forge.gpl-nas.de/physiobase/internal/store"
)

// openAssessment ist eine Messung, deren Nachkontrolle fällig ist.
type openAssessment struct {
	PatientID int64
	Patient   string
	Test      string
	Date      string
	Days      int
}

// dashboardKPI bündelt die wichtigsten Praxis-Kennzahlen auf der Startseite.
type dashboardKPI struct {
	AppointmentsToday int
	OpenPrescriptions int
	OpenBillingCents  int64
	DueRecalls        int
}

// dashboard ist die Startseite: Tagesplan, zuletzt gesehene Patienten, fällige
// Nachkontrollen, zuletzt geänderte Wissenseinträge, Suche und Schnellzugriffe.
func (s *Server) dashboard(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	// Alte Links auf die Wissensliste weiterleiten (die Startseite war früher die Liste).
	if q.Get("q") != "" || q.Get("art") != "" || q.Get("region") != "" {
		redirect(w, r, "/wissen?%s", q.Encode())
		return
	}
	ctx := r.Context()
	now := time.Now()
	cal, err := s.buildCalendar(ctx, r, calParams{View: "tag", Day: startOfDay(now)})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	recent, err := s.st.RecentSessions(ctx, startOfDay(now).AddDate(0, 0, -7), 8)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	open, err := s.openAssessments(ctx, now)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	entries, err := s.st.RecentlyUpdatedEntries(ctx, 6)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	allowed, scoped, err := s.accessiblePatientSet(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if scoped {
		var fRecent []store.RecentSession
		for _, rs := range recent {
			if allowed[rs.PatientID] {
				fRecent = append(fRecent, rs)
			}
		}
		recent = fRecent
		var fOpen []openAssessment
		for _, oa := range open {
			if allowed[oa.PatientID] {
				fOpen = append(fOpen, oa)
			}
		}
		open = fOpen
	}
	kpi := dashboardKPI{DueRecalls: len(open)}
	for _, a := range cal.Appts {
		if a.Kind == "termin" && !a.Cancelled {
			if !scoped || a.PatientID == 0 || allowed[a.PatientID] {
				kpi.AppointmentsToday++
			}
		}
	}
	if openBilling, err := s.st.BillingOverview(ctx, "open"); err == nil {
		for _, b := range openBilling {
			if scoped && !allowed[b.Prescription.PatientID] {
				continue
			}
			kpi.OpenPrescriptions++
			kpi.OpenBillingCents += b.ActualGrossCents
		}
	}
	s.render(w, r, "dashboard", http.StatusOK, map[string]any{
		"Cal": cal, "Recent": recent, "Open": open, "Entries": entries, "Today": now, "KPI": kpi,
	})
}

// openAssessments findet Messungen, deren letzte Durchführung mindestens 14 Tage
// zurückliegt und für die kein künftiger Termin eingetragen ist. Reine Auswertung
// über die jüngsten Daten, damit die Startseite nicht die ganze Datenbank liest.
func (s *Server) openAssessments(ctx context.Context, now time.Time) ([]openAssessment, error) {
	return s.openAssessmentsWithDays(ctx, now, 14, 8)
}

func (s *Server) openAssessmentsWithDays(ctx context.Context, now time.Time, followUpDays, limit int) ([]openAssessment, error) {
	if followUpDays < 1 {
		followUpDays = 14
	}
	sinceDays := max(followUpDays+120, 120)
	since := now.AddDate(0, 0, -sinceDays)
	runs, err := s.st.RecentTestRuns(ctx, since, 500)
	if err != nil {
		return nil, err
	}
	bs, err := s.st.BefundeSince(ctx, since, 500)
	if err != nil {
		return nil, err
	}
	qes, err := s.questionnaireEntries(ctx)
	if err != nil {
		return nil, err
	}
	titles := make(map[int64]string, len(qes))
	for _, q := range qes {
		titles[q.ID] = q.Title
	}
	type key struct {
		pid  int64
		test string
	}
	latest := map[key]openAssessment{}
	consider := func(pid int64, patient, test, date string) {
		if date == "" || test == "" {
			return
		}
		k := key{pid, test}
		if cur, ok := latest[k]; !ok || date > cur.Date {
			latest[k] = openAssessment{PatientID: pid, Patient: patient, Test: test, Date: date}
		}
	}
	for _, r := range runs {
		consider(r.PatientID, r.Patient, r.Title, r.Date)
	}
	for _, b := range bs {
		d, err := befund.Parse(b.Data)
		if err != nil || len(d.Q) == 0 {
			continue
		}
		for _, idStr := range d.QList() {
			id, err := strconv.ParseInt(idStr, 10, 64)
			if err != nil || id <= 0 {
				continue
			}
			consider(b.PatientID, b.Patient, titles[id], b.Date)
		}
	}
	upcoming, err := s.st.UpcomingPatientIDs(ctx, now, now.AddDate(0, 0, 30))
	if err != nil {
		return nil, err
	}
	cutoff := now.AddDate(0, 0, -followUpDays).Format("2006-01-02")
	var out []openAssessment
	for _, a := range latest {
		if a.Date > cutoff || upcoming[a.PatientID] {
			continue
		}
		if t, err := time.ParseInLocation("2006-01-02", a.Date, time.Local); err == nil {
			a.Days = int(now.Sub(t).Hours() / 24)
		}
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Date != out[j].Date {
			return out[i].Date < out[j].Date
		}
		return out[i].Patient < out[j].Patient
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// toggleSidebar klappt die Navigation ein oder aus (Cookie, pro Gerät gemerkt).
// Ohne JavaScript funktioniert es über dieses Formular.
func (s *Server) toggleSidebar(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	state := "1"
	if c, err := r.Cookie(sidebarCookie); err == nil && c.Value == "1" {
		state = "0"
	}
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: reines UI-Cookie, kein Geheimnis
		Name: sidebarCookie, Value: state, Path: "/", MaxAge: 365 * 24 * 60 * 60,
		SameSite: http.SameSiteLaxMode, HttpOnly: true, Secure: s.cfg.IsHTTPS(),
	})
	back := safeRedirectURL(r.FormValue("zurueck"))
	http.Redirect(w, r, back, http.StatusSeeOther) //nolint:gosec // G710: Ziel ist auf internen Pfad beschränkt, s. safeRedirectURL
}

const sidebarCookie = "physiobase_sidebar"

// sidebarCollapsed liest den Zustand der Navigation aus dem Cookie.
func sidebarCollapsed(r *http.Request) bool {
	c, err := r.Cookie(sidebarCookie)
	return err == nil && c.Value == "1"
}

// areaFor ordnet eine Anfrage einem Navigationsbereich zu (für die Hervorhebung).
func areaFor(r *http.Request) string {
	path := r.URL.Path
	switch {
	case path == "/":
		return "dashboard"
	case path == "/wissen" && r.URL.Query().Get("art") == "test":
		return "tests"
	case path == "/wissen" || strings.HasPrefix(path, "/eintrag"):
		return "wissen"
	case path == "/patienten" || strings.HasPrefix(path, "/patient/"):
		return "patienten"
	case path == "/befunde":
		return "befunde"
	case path == "/kalender" || path == "/termine" || strings.HasPrefix(path, "/termin/"):
		return "termine"
	case path == "/handouts" || strings.HasPrefix(path, "/handout/"):
		return "handouts"
	case path == "/abrechnung" || strings.HasPrefix(path, "/rezept/") || strings.HasPrefix(path, "/rechnung/"):
		return "abrechnung"
	case path == "/recall":
		return "recall"
	case path == "/hinweise" || strings.HasPrefix(path, "/hinweis"):
		return "neuigkeiten"
	case path == "/konto":
		return "konto"
	case path == "/admin" || strings.HasPrefix(path, "/admin/"):
		return "admin"
	}
	return ""
}
