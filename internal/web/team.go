package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"forge.gpl-nas.de/physiobase/internal/ical"
	"forge.gpl-nas.de/physiobase/internal/store"
)

const maxCertUpload = 50 << 20 // 50 MB für Zertifikats-Scans/PDFs

func (s *Server) certsDir() string {
	if s.cfg.DataDir != "" {
		return filepath.Join(s.cfg.DataDir, "zertifikate")
	}
	if s.cfg.DBPath != "" {
		return filepath.Join(filepath.Dir(s.cfg.DBPath), "zertifikate")
	}
	return "zertifikate"
}

func absenceKindLabel(k string) string {
	switch k {
	case "vacation":
		return "Urlaub"
	case "training":
		return "Fortbildung"
	case "sick":
		return "Krankheit"
	case "overtime_comp":
		return "Überstundenausgleich"
	case "other":
		return "Sonstiges"
	}
	return k
}

func parseGermanFloat(raw string) (float64, error) {
	s := strings.TrimSpace(strings.ReplaceAll(raw, ",", "."))
	if s == "" {
		return 0, nil
	}
	return strconv.ParseFloat(s, 64)
}

type teamMemberRow struct {
	Profile       store.TherapistProfile
	Vacation      store.VacationSummary
	Overtime      store.OvertimeSummary
	Licences      []store.TherapistLicence
	ValidCount    int
	ExpiredCount  int
	ExpiringCount int
}

// matrixCell beschreibt den Qualifikationsstatus eines Behandlers für eine Behandlungsart.
type matrixCell struct {
	Status string // "valid", "expiring", "expired", "none"
	Label  string
}

func buildLicenceMatrix(members []teamMemberRow, types []store.TreatmentType, today string) map[int64]map[int64]matrixCell {
	out := make(map[int64]map[int64]matrixCell, len(members))
	for _, m := range members {
		row := make(map[int64]matrixCell, len(types))
		for _, tt := range types {
			if m.Profile.ProfessionKey != "" && !tt.AllowsProfession(m.Profile.ProfessionKey) {
				row[tt.ID] = matrixCell{Status: "na", Label: "n. z."}
			} else {
				row[tt.ID] = matrixCell{Status: "none", Label: "—"}
			}
		}
		for _, l := range m.Licences {
			if l.TreatmentTypeID == 0 {
				continue
			}
			cur, ok := row[l.TreatmentTypeID]
			if !ok || cur.Status == "na" {
				continue
			}
			switch {
			case !l.Expired(today) && !l.ExpiringSoon(today):
				row[l.TreatmentTypeID] = matrixCell{Status: "valid", Label: "✓"}
			case l.ExpiringSoon(today):
				if cur.Status != "valid" {
					row[l.TreatmentTypeID] = matrixCell{Status: "expiring", Label: "⚠"}
				}
			case l.Expired(today):
				if cur.Status == "none" {
					row[l.TreatmentTypeID] = matrixCell{Status: "expired", Label: "abgel."}
				}
			}
		}
		out[m.Profile.ID] = row
	}
	return out
}

func parseYearParam(r *http.Request) int {
	if y, err := strconv.Atoi(r.URL.Query().Get("jahr")); err == nil && y >= 2000 && y <= 2100 {
		return y
	}
	return time.Now().Year()
}

// parseCarryoverExpiry parst ein Datum wie "31.03." oder "31.03" in Tag und Monat.
func parseCarryoverExpiry(raw string) (day, month int, ok bool) {
	s := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(raw), "."))
	if s == "" {
		return 0, 0, false
	}
	parts := strings.Split(s, ".")
	if len(parts) != 2 {
		return 0, 0, false
	}
	d, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	m, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err1 != nil || err2 != nil || m < 1 || m > 12 || d < 1 || d > 31 {
		return 0, 0, false
	}
	return d, m, true
}

// applyVacationCarryover berechnet den Resturlaub aus dem Vorjahr samt Verfallsdatum.
func (s *Server) applyVacationCarryover(ctx context.Context, profile store.TherapistProfile, vac *store.VacationSummary, absences []store.TherapistAbsence, today string) {
	prevYear := vac.Year - 1
	vac.PrevYear = prevYear
	vac.TotalLeft = vac.VacationLeft

	nowYear := time.Now().Year()
	hiredYear := 0
	if len(profile.HiredAt) >= 4 {
		hiredYear, _ = strconv.Atoi(profile.HiredAt[:4])
	}
	if hiredYear > 0 && hiredYear > prevYear {
		return
	}
	prevVac, prevAbs, err := s.st.VacationSummaryFor(ctx, profile, prevYear)
	if err != nil {
		return
	}
	// Nur übernehmen, wenn der Behandler im Vorjahr tatsächlich Einträge hatte,
	// bereits angestellt war oder das Vorjahr das aktuelle Kalenderjahr ist.
	if len(prevAbs) == 0 && !(hiredYear > 0 && hiredYear <= prevYear) && prevYear != nowYear {
		return
	}
	if prevVac.VacationLeft <= 0 {
		return
	}
	vac.CarryoverDays = prevVac.VacationLeft

	rawExpiry := strings.TrimSpace(s.rawText("vacation_carryover_expiry"))
	var expiryISO string
	if d, m, ok := parseCarryoverExpiry(rawExpiry); ok {
		t := time.Date(vac.Year, time.Month(m), d, 0, 0, 0, 0, time.Local)
		expiryISO = t.Format("2006-01-02")
		vac.CarryoverExpiry = expiryISO
		vac.CarryoverExpired = today > expiryISO
	}

	// Urlaub vor dem Verfallsdatum verbraucht zuerst den Resturlaub aus dem Vorjahr.
	usedBeforeExpiry := 0.0
	for _, a := range absences {
		if a.Kind != "vacation" {
			continue
		}
		if expiryISO == "" || a.DateFrom <= expiryISO {
			usedBeforeExpiry += a.WorkDays
		}
	}
	carryUsed := min(vac.CarryoverDays, usedBeforeExpiry)
	vac.CarryoverUsed = carryUsed
	vac.CarryoverLeft = vac.CarryoverDays - carryUsed
	if vac.CarryoverExpired {
		vac.TotalLeft = float64(vac.Entitlement) - max(0, vac.VacationUsed-carryUsed)
	} else {
		vac.TotalLeft = float64(vac.Entitlement) + vac.CarryoverDays - vac.VacationUsed
	}
}

func (s *Server) adminTeamPage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	year := parseYearParam(r)
	today := time.Now().Format("2006-01-02")

	profiles, err := s.st.TherapistProfiles(ctx)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	allLicences, err := s.st.TherapistLicences(ctx, 0)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	licByTherapist := map[int64][]store.TherapistLicence{}
	for _, l := range allLicences {
		licByTherapist[l.TherapistID] = append(licByTherapist[l.TherapistID], l)
	}
	members := make([]teamMemberRow, 0, len(profiles))
	for _, p := range profiles {
		vac, absences, err := s.st.VacationSummaryFor(ctx, p, year)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		s.applyVacationCarryover(ctx, p, &vac, absences, today)
		ot, err := s.st.OvertimeSummaryFor(ctx, p, absences, year)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		lics := licByTherapist[p.ID]
		var validN, expN, soonN int
		for _, l := range lics {
			switch {
			case l.Expired(today):
				expN++
			case l.ExpiringSoon(today):
				validN++
				soonN++
			default:
				validN++
			}
		}
		members = append(members, teamMemberRow{
			Profile: p, Vacation: vac, Overtime: ot, Licences: lics,
			ValidCount: validN, ExpiredCount: expN, ExpiringCount: soonN,
		})
	}
	types, err := s.st.TreatmentTypes(ctx)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	payerRules, err := s.st.PayerLicenceRules(ctx)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var certTypes []store.TreatmentType
	for _, tt := range types {
		if tt.LicenceRequired {
			certTypes = append(certTypes, tt)
		}
	}
	s.render(w, r, "admin_team", http.StatusOK, map[string]any{
		"Members":                  members,
		"Types":                    types,
		"CertTypes":                certTypes,
		"Matrix":                   buildLicenceMatrix(members, certTypes, today),
		"PayerRules":               payerRules,
		"CarryoverExpirySetting":   strings.TrimSpace(s.rawText("vacation_carryover_expiry")),
		"TeamProfessions":          store.TeamProfessions,
		"AllowedProfessionChoices": store.AllowedProfessionChoices,
		"Year":                     year,
		"PrevYear":                 year - 1,
		"NextYear":                 year + 1,
		"Today":                    today,
		"Error":                    r.URL.Query().Get("fehler"),
		"Saved":                    r.URL.Query().Get("gespeichert") == "1",
	})
}

func (s *Server) adminCreateTherapist(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	hours, err := parseGermanFloat(formText(r, "weekly_hours"))
	if err != nil {
		redirect(w, r, "/admin/team?fehler=%s", urlPathEscape("Wochenstunden ungültig"))
		return
	}
	vacDays := 30
	if raw := formText(r, "annual_vacation_days"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 || n > 365 {
			redirect(w, r, "/admin/team?fehler=%s", urlPathEscape("Urlaubstage ungültig"))
			return
		}
		vacDays = n
	}
	p := store.TherapistProfile{
		Name:               formText(r, "name"),
		Active:             true,
		ProfessionKey:      formText(r, "profession_key"),
		AcademicTitle:      formText(r, "academic_title"),
		Profession:         formText(r, "profession"),
		Email:              formText(r, "email"),
		Phone:              formText(r, "phone"),
		Address:            formText(r, "address"),
		HiredAt:            formText(r, "hired_at"),
		WeeklyHours:        hours,
		AnnualVacationDays: vacDays,
		Notes:              formText(r, "notes"),
	}
	id, err := s.st.CreateTherapistProfile(r.Context(), p)
	if err != nil {
		redirect(w, r, "/admin/team?fehler=%s", urlPathEscape(err.Error()))
		return
	}
	s.audit(r, "create", "therapist", id, 0, auditDetail("Teammitglied angelegt: %s", p.Name))
	redirect(w, r, "/admin/team/%d?gespeichert=1", id)
}

func (s *Server) adminTherapistPage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	profile, err := s.st.TherapistProfile(ctx, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	year := parseYearParam(r)
	today := time.Now().Format("2006-01-02")
	vac, absences, err := s.st.VacationSummaryFor(ctx, profile, year)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.applyVacationCarryover(ctx, profile, &vac, absences, today)
	overtime, err := s.st.OvertimeSummaryFor(ctx, profile, absences, year)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	licences, err := s.st.TherapistLicences(ctx, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	types, err := s.st.TreatmentTypes(ctx)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	slots, err := s.st.TherapistWorkSlots(ctx, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	workGrid := buildWorkGrid(slots, requestLanguage(r))
	calTok, _ := s.st.TherapistCalToken(ctx, id)
	calURL, calPublic := s.therapistCalURL(r, calTok)
	var certChoices, basicTypes []store.TreatmentType
	for _, tt := range types {
		if tt.LicenceRequired {
			if profile.ProfessionKey == "" || tt.AllowsProfession(profile.ProfessionKey) {
				certChoices = append(certChoices, tt)
			}
		} else if profile.ProfessionKey != "" && tt.AllowsProfession(profile.ProfessionKey) {
			basicTypes = append(basicTypes, tt)
		}
	}
	s.render(w, r, "admin_therapist", http.StatusOK, map[string]any{
		"TProf":           profile,
		"ProfessionLabel": store.TeamProfessionLabel(profile.ProfessionKey),
		"TeamProfessions": store.TeamProfessions,
		"Vacation":        vac,
		"Overtime":        overtime,
		"Absences":        absences,
		"Licences":        licences,
		"WorkGrid":        workGrid,
		"CalURL":          calURL,
		"CalWebcal":       webcal(calURL),
		"CalPublic":       calPublic,
		"Types":           types,
		"CertChoices":     certChoices,
		"BasicTypes":      basicTypes,
		"Year":            year,
		"PrevYear":        year - 1,
		"NextYear":        year + 1,
		"Today":           today,
		"Error":           r.URL.Query().Get("fehler"),
		"Saved":           r.URL.Query().Get("gespeichert") == "1",
	})
}

type workGridCell struct {
	Weekday  int
	StartMin int
	Value    string
	Label    string
	Checked  bool
}

type workGridRow struct {
	Label  string
	IsHour bool
	Cells  []workGridCell
}

type workGridData struct {
	Days       []string
	Rows       []workGridRow
	HasAny     bool
	TotalLabel string
}

const workSlotStep = 20

func formatTotalMinutes(totalMin int) string {
	h := totalMin / 60
	m := totalMin % 60
	return fmt.Sprintf("%d:%02d Std./Woche", h, m)
}

func buildWorkGrid(slots []store.WorkSlot, lang uiLanguage) workGridData {
	totalMin := 0
	for _, sl := range slots {
		totalMin += sl.EndMin - sl.StartMin
	}
	isCovered := func(wd, start, end int) bool {
		mid := start + (end-start)/2
		for _, sl := range slots {
			if sl.Weekday == wd && sl.StartMin <= mid && mid < sl.EndMin {
				return true
			}
		}
		return false
	}
	days := []string{"Mo", "Di", "Mi", "Do", "Fr", "Sa", "So"}
	switch lang {
	case "en":
		days = []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}
	case "nl":
		days = []string{"Ma", "Di", "Wo", "Do", "Vr", "Za", "Zo"}
	}
	g := workGridData{
		Days:       days,
		HasAny:     len(slots) > 0,
		TotalLabel: formatTotalMinutes(totalMin),
	}
	for m := 7 * 60; m < 20*60; m += workSlotStep {
		end := m + workSlotStep
		row := workGridRow{
			Label:  fmt.Sprintf("%02d:%02d", m/60, m%60),
			IsHour: m%60 == 0,
			Cells:  make([]workGridCell, 0, 7),
		}
		for wd := 1; wd <= 7; wd++ {
			row.Cells = append(row.Cells, workGridCell{
				Weekday:  wd,
				StartMin: m,
				Value:    fmt.Sprintf("%d:%d:%d", wd, m, end),
				Label:    g.Days[wd-1] + " " + row.Label,
				Checked:  isCovered(wd, m, end),
			})
		}
		g.Rows = append(g.Rows, row)
	}
	return g
}

func (s *Server) adminSaveWorkSlots(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	var slots []store.WorkSlot
	for _, raw := range r.Form["slot"] {
		parts := strings.Split(raw, ":")
		if len(parts) != 2 && len(parts) != 3 {
			continue
		}
		wd, err1 := strconv.Atoi(parts[0])
		start, err2 := strconv.Atoi(parts[1])
		if err1 != nil || err2 != nil || wd < 1 || wd > 7 || start < 0 {
			continue
		}
		end := start + 30
		if len(parts) == 3 {
			e, err3 := strconv.Atoi(parts[2])
			if err3 != nil || e <= start || e > 1440 {
				continue
			}
			end = e
		} else if end > 1440 {
			continue
		}
		slots = append(slots, store.WorkSlot{TherapistID: id, Weekday: wd, StartMin: start, EndMin: end})
	}
	if err := s.st.SetTherapistWorkSlots(r.Context(), id, slots); err != nil {
		redirect(w, r, "/admin/team/%d?fehler=%s#arbeitszeiten", id, url.QueryEscape(err.Error()))
		return
	}
	s.audit(r, "update", "therapist", id, 0, auditDetail("Arbeitszeiten gespeichert: %d Zeitblöcke", len(slots)))
	redirect(w, r, "/admin/team/%d?gespeichert=1#arbeitszeiten", id)
}

func (s *Server) therapistCalURL(r *http.Request, token string) (string, bool) {
	base, public := s.cfg.PublicURL, true
	if base == "" {
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		base, public = scheme+"://"+r.Host, false
	}
	return base + "/kalender/team/" + token + ".ics", public
}

func (s *Server) adminTherapistCalendarQR(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	tok, err := s.st.TherapistCalToken(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	u, _ := s.therapistCalURL(r, tok)
	svg, err := qrSVG(webcal(u))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "private, no-store")
	_, _ = w.Write(svg) //nolint:gosec // G705: SVG wird hier aus dem QR-Raster erzeugt, kein Benutzertext
}

func (s *Server) adminRotateTherapistCalendar(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	if _, err := s.st.RotateTherapistCalToken(r.Context(), id); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r, "update", "therapist", id, 0, "Kalender-Abo-Link erneuert (alter QR-Code ungültig)")
	redirect(w, r, "/admin/team/%d?gespeichert=1#arbeitszeiten", id)
}

// therapistCalendarFeed liefert den persönlichen ICS-Kalender eines Angestellten
// (bewusst ohne Patientennamen und Diagnosen, geschützt durch geheimen Token).
func (s *Server) therapistCalendarFeed(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	token := strings.TrimSuffix(r.PathValue("file"), ".ics")
	profile, err := s.st.TherapistByCalToken(ctx, token)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			s.pause(500 * time.Millisecond)
			http.NotFound(w, r)
			return
		}
		s.fail(w, r, err)
		return
	}
	entries, err := s.st.TherapistFeedEntries(ctx, profile.ID, time.Now().AddDate(0, 0, -30))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	host := "physiobase"
	if i := strings.LastIndex(s.cfg.SMTP.From, "@"); i >= 0 {
		host = s.cfg.SMTP.From[i+1:]
	}
	cal := ical.Calendar{Name: s.practice() + " – " + profile.Name, ProdID: "-//PhysioBase//Dienstplan//DE"}
	for _, a := range entries {
		var summary, desc string
		if a.Kind == "block" {
			summary = "Sperrzeit: " + a.Title
			desc = a.Note
		} else {
			summary = a.Title
			if strings.TrimSpace(summary) == "" {
				summary = "Termin"
			}
			if a.Cancelled {
				summary = "Abgesagt: " + summary
			}
			desc = a.Note
		}
		loc := a.Location
		if loc == "" && a.Kind == "termin" {
			loc = s.address()
		}
		cal.Events = append(cal.Events, ical.Event{
			UID:         a.UID + "@" + host,
			Start:       a.Start,
			End:         a.End(),
			Stamp:       a.Updated,
			AllDay:      a.AllDay,
			Summary:     summary,
			Description: desc,
			Location:    loc,
			Sequence:    a.Sequence,
			Cancelled:   a.Cancelled,
		})
	}
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Content-Disposition", `inline; filename="dienstplan.ics"`)
	w.Header().Set("Cache-Control", "private, max-age=900")
	w.Header().Set("X-Robots-Tag", "noindex")
	_, _ = w.Write(cal.Bytes())
}

type printScheduleDay struct {
	Name          string
	Ranges        []store.WorkRange
	RangesText    string
	Minutes       int
	DurationLabel string
}

func (s *Server) adminPrintWorkSchedule(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	profile, err := s.st.TherapistProfile(ctx, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	year := parseYearParam(r)
	today := time.Now().Format("2006-01-02")
	slots, err := s.st.TherapistWorkSlots(ctx, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	byWD := map[int][]store.WorkSlot{}
	totalMin := 0
	for _, sl := range slots {
		byWD[sl.Weekday] = append(byWD[sl.Weekday], sl)
		totalMin += sl.EndMin - sl.StartMin
	}
	names := []string{"Montag", "Dienstag", "Mittwoch", "Donnerstag", "Freitag", "Samstag", "Sonntag"}
	days := make([]printScheduleDay, 0, 7)
	for wd := 1; wd <= 7; wd++ {
		ranges := store.MergeWorkRanges(byWD[wd])
		var parts []string
		mins := 0
		for _, wr := range ranges {
			parts = append(parts, fmt.Sprintf("%02d:%02d–%02d:%02d", wr.StartMin/60, wr.StartMin%60, wr.EndMin/60, wr.EndMin%60))
			mins += wr.EndMin - wr.StartMin
		}
		days = append(days, printScheduleDay{
			Name:          names[wd-1],
			Ranges:        ranges,
			RangesText:    strings.Join(parts, ", "),
			Minutes:       mins,
			DurationLabel: fmt.Sprintf("%d:%02d Std.", mins/60, mins%60),
		})
	}
	vac, absences, err := s.st.VacationSummaryFor(ctx, profile, year)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.applyVacationCarryover(ctx, profile, &vac, absences, today)
	overtime, err := s.st.OvertimeSummaryFor(ctx, profile, absences, year)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	tok, err := s.st.TherapistCalToken(ctx, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	calURL, calPublic := s.therapistCalURL(r, tok)
	s.render(w, r, "admin_therapist_print", http.StatusOK, map[string]any{
		"TProf":            profile,
		"Address":          s.address(),
		"Today":            today,
		"Year":             year,
		"HasSchedule":      len(slots) > 0,
		"ScheduleDays":     days,
		"WeeklyTotalLabel": formatTotalMinutes(totalMin),
		"Vacation":         vac,
		"Overtime":         overtime,
		"CalURL":           calURL,
		"CalPublic":        calPublic,
	})
}

func (s *Server) adminUpdateTherapist(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	hours, err := parseGermanFloat(formText(r, "weekly_hours"))
	if err != nil {
		redirect(w, r, "/admin/team/%d?fehler=%s", id, urlPathEscape("Wochenstunden ungültig"))
		return
	}
	vacDays := 30
	if raw := formText(r, "annual_vacation_days"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 || n > 365 {
			redirect(w, r, "/admin/team/%d?fehler=%s", id, urlPathEscape("Urlaubstage ungültig"))
			return
		}
		vacDays = n
	}
	p := store.TherapistProfile{
		ID:                 id,
		Name:               formText(r, "name"),
		Active:             r.FormValue("active") == "1",
		ProfessionKey:      formText(r, "profession_key"),
		AcademicTitle:      formText(r, "academic_title"),
		Profession:         formText(r, "profession"),
		Email:              formText(r, "email"),
		Phone:              formText(r, "phone"),
		Address:            formText(r, "address"),
		HiredAt:            formText(r, "hired_at"),
		WeeklyHours:        hours,
		AnnualVacationDays: vacDays,
		Notes:              formText(r, "notes"),
	}
	if err := s.st.UpdateTherapistProfile(r.Context(), p); err != nil {
		redirect(w, r, "/admin/team/%d?fehler=%s", id, urlPathEscape(err.Error()))
		return
	}
	s.audit(r, "update", "therapist", id, 0, auditDetail("Teammitglied bearbeitet: %s", p.Name))
	redirect(w, r, "/admin/team/%d?gespeichert=1", id)
}

func (s *Server) adminAddTherapistAbsence(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	workDays, err := parseGermanFloat(formText(r, "work_days"))
	if err != nil || workDays < 0 || workDays > 365 {
		redirect(w, r, "/admin/team/%d?fehler=%s#urlaub", id, urlPathEscape("Arbeitstage ungültig"))
		return
	}
	hours, err := parseGermanFloat(formText(r, "hours"))
	if err != nil || hours < 0 || hours > 2000 {
		redirect(w, r, "/admin/team/%d?fehler=%s#urlaub", id, urlPathEscape("Stunden ungültig"))
		return
	}
	a := store.TherapistAbsence{
		TherapistID: id,
		Kind:        formText(r, "kind"),
		DateFrom:    formText(r, "date_from"),
		DateTo:      formText(r, "date_to"),
		WorkDays:    workDays,
		Hours:       hours,
		Note:        formText(r, "note"),
	}
	if a.DateTo == "" {
		a.DateTo = a.DateFrom
	}
	// Optional gleichzeitig eine ganztägige Sperrzeit im Kalender anlegen.
	if r.FormValue("create_block") == "1" {
		from, err1 := time.ParseInLocation("2006-01-02", a.DateFrom, time.Local)
		to, err2 := time.ParseInLocation("2006-01-02", a.DateTo, time.Local)
		if err1 == nil && err2 == nil && !to.Before(from) {
			days := int(to.Sub(from).Hours()/24) + 1
			blk := store.CalendarBlock{
				Start:    from,
				Duration: max(1, days) * store.MinutesPerDay,
				AllDay:   true,
				Title:    absenceKindLabel(a.Kind),
				Note:     a.Note,
			}
			if group, err := s.st.CreateCalendarBlockGroup(r.Context(), blk, []int64{id}); err == nil {
				a.BlockGroup = group
			}
		}
	}
	if _, err := s.st.CreateTherapistAbsence(r.Context(), a); err != nil {
		redirect(w, r, "/admin/team/%d?fehler=%s#urlaub", id, urlPathEscape(err.Error()))
		return
	}
	s.audit(r, "create", "absence", id, 0, auditDetail("Abwesenheit (%s) für Behandler #%d: %s bis %s",
		a.Kind, id, a.DateFrom, a.DateTo))
	redirect(w, r, "/admin/team/%d?gespeichert=1#urlaub", id)
}

func (s *Server) adminDeleteTherapistAbsence(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	aid, ok := pathID(r, "aid")
	if !ok {
		http.NotFound(w, r)
		return
	}
	a, err := s.st.DeleteTherapistAbsence(r.Context(), aid)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r, "delete", "absence", aid, 0, auditDetail("Abwesenheit gelöscht (Behandler #%d, %s bis %s)",
		a.TherapistID, a.DateFrom, a.DateTo))
	redirect(w, r, "/admin/team/%d?gespeichert=1#urlaub", a.TherapistID)
}

func (s *Server) adminAddTherapistLicence(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	profile, err := s.st.TherapistProfile(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxCertUpload)
	if err := r.ParseMultipartForm(16 << 20); err != nil { //nolint:gosec // G120: Größe oben per MaxBytesReader begrenzt
		redirect(w, r, "/admin/team/%d?fehler=%s#zertifikate", id, urlPathEscape("Upload fehlgeschlagen (max. 50 MB)"))
		return
	}
	if r.MultipartForm != nil {
		defer func() { _ = r.MultipartForm.RemoveAll() }()
	}

	ttID, _ := formID(r, "treatment_type_id")
	if ttID > 0 {
		tt, err := s.st.TreatmentTypeByID(r.Context(), ttID)
		if err != nil {
			redirect(w, r, "/admin/team/%d?fehler=%s#zertifikate", id, urlPathEscape("Gewählte Behandlungsart wurde nicht gefunden."))
			return
		}
		if profile.ProfessionKey != "" && !tt.AllowsProfession(profile.ProfessionKey) {
			msg := fmt.Sprintf("„%s“ ist für den Beruf „%s“ nicht als GKV-Zertifikatsposition zulässig.", tt.Name, store.TeamProfessionLabel(profile.ProfessionKey))
			redirect(w, r, "/admin/team/%d?fehler=%s#zertifikate", id, urlPathEscape(msg))
			return
		}
	}
	lic := store.TherapistLicence{
		TherapistID:     id,
		TreatmentTypeID: ttID,
		Title:           formText(r, "title"),
		CertNumber:      formText(r, "cert_number"),
		IssuedAt:        formText(r, "issued_at"),
		ValidUntil:      formText(r, "valid_until"),
		Notes:           formText(r, "notes"),
	}

	if r.MultipartForm != nil && len(r.MultipartForm.File["certificate"]) > 0 {
		if s.cfg.Demo {
			redirect(w, r, "/admin/team/%d?fehler=%s#zertifikate", id, urlPathEscape("Im Demo sind Datei-Uploads deaktiviert."))
			return
		}
		fh := r.MultipartForm.File["certificate"][0]
		ext := extOf(fh.Filename)
		if !docExt[ext] {
			redirect(w, r, "/admin/team/%d?fehler=%s#zertifikate", id, urlPathEscape("Dateityp nicht erlaubt (nur PDF oder Bild)."))
			return
		}
		dir := s.certsDir()
		if err := os.MkdirAll(dir, 0o700); err != nil {
			s.fail(w, r, err)
			return
		}
		stored := fmt.Sprintf("t%d-%s%s", id, randomHex(10), ext)
		if err := saveUpload(dir, fh.Open, stored); err != nil {
			s.fail(w, r, err)
			return
		}
		lic.Filename = stored
		lic.OriginalName = filepath.Base(fh.Filename)
		lic.FileSize = fh.Size
	}

	lid, err := s.st.CreateTherapistLicence(r.Context(), lic)
	if err != nil {
		if lic.Filename != "" {
			_ = os.Remove(filepath.Join(s.certsDir(), lic.Filename)) //nolint:gosec // G703: Name vom Server erzeugt
		}
		redirect(w, r, "/admin/team/%d?fehler=%s#zertifikate", id, urlPathEscape(err.Error()))
		return
	}
	s.audit(r, "create", "therapist_licence", lid, 0, auditDetail("Qualifikation/Zertifikat für Behandler #%d hinterlegt (%s)", id, lic.DisplayTitle()))
	redirect(w, r, "/admin/team/%d?gespeichert=1#zertifikate", id)
}

func (s *Server) adminDeleteTherapistLicence(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	lid, ok := pathID(r, "lid")
	if !ok {
		http.NotFound(w, r)
		return
	}
	lic, err := s.st.DeleteTherapistLicence(r.Context(), lid)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if lic.Filename != "" {
		err := os.Remove(filepath.Join(s.certsDir(), lic.Filename)) //nolint:gosec // G703: Name aus der Datenbank
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			s.log.Warn("zertifikat nicht gelöscht", "datei", lic.Filename, "err", err)
		}
	}
	s.audit(r, "delete", "therapist_licence", lid, 0, auditDetail("Qualifikation/Zertifikat entfernt (Behandler #%d)", lic.TherapistID))
	redirect(w, r, "/admin/team/%d?gespeichert=1#zertifikate", lic.TherapistID)
}

func (s *Server) adminServeCertificate(w http.ResponseWriter, r *http.Request) {
	lid, ok := pathID(r, "lid")
	if !ok {
		http.NotFound(w, r)
		return
	}
	lic, err := s.st.TherapistLicenceByID(r.Context(), lid)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if lic.Filename == "" || lic.Filename != filepath.Base(lic.Filename) || strings.HasPrefix(lic.Filename, ".") {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	disposition := "inline"
	if !isPreviewable(lic.Filename) && extOf(lic.Filename) != ".pdf" {
		disposition = "attachment"
	}
	orig := lic.OriginalName
	if orig == "" {
		orig = lic.Filename
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf(`%s; filename*=UTF-8''%s`, disposition, urlPathEscape(orig)))
	http.ServeFile(w, r, filepath.Join(s.certsDir(), lic.Filename)) //nolint:gosec // G703: Name geprüft und aus der DB
}

func (s *Server) adminCreateTreatmentType(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	dur, _ := strconv.Atoi(formText(r, "default_duration"))
	tt := store.TreatmentType{
		Name:               formText(r, "name"),
		Abbr:               formText(r, "abbr"),
		LicenceRequired:    r.FormValue("licence_required") == "1",
		IsGroup:            r.FormValue("is_group") == "1",
		DefaultDuration:    dur,
		SortOrder:          200,
		AllowedProfessions: formText(r, "allowed_professions"),
	}
	if _, err := s.st.CreateTreatmentType(r.Context(), tt); err != nil {
		redirect(w, r, "/admin/team?fehler=%s#behandlungsarten", urlPathEscape(err.Error()))
		return
	}
	redirect(w, r, "/admin/team?gespeichert=1#behandlungsarten")
}

func (s *Server) adminUpdateTreatmentType(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	tid, ok := pathID(r, "tid")
	if !ok {
		http.NotFound(w, r)
		return
	}
	dur, _ := strconv.Atoi(formText(r, "default_duration"))
	tt := store.TreatmentType{
		ID:                 tid,
		Name:               formText(r, "name"),
		Abbr:               formText(r, "abbr"),
		LicenceRequired:    r.FormValue("licence_required") == "1",
		IsGroup:            r.FormValue("is_group") == "1",
		DefaultDuration:    dur,
		AllowedProfessions: formText(r, "allowed_professions"),
	}
	if err := s.st.UpdateTreatmentType(r.Context(), tt); err != nil {
		redirect(w, r, "/admin/team?fehler=%s#behandlungsarten", urlPathEscape(err.Error()))
		return
	}
	redirect(w, r, "/admin/team?gespeichert=1#behandlungsarten")
}

func (s *Server) adminDeleteTreatmentType(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	tid, ok := pathID(r, "tid")
	if !ok {
		http.NotFound(w, r)
		return
	}
	if err := s.st.DeleteTreatmentType(r.Context(), tid); err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, "/admin/team?gespeichert=1#behandlungsarten")
}

func (s *Server) adminSavePayerLicenceRules(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	rules, err := s.st.PayerLicenceRules(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	for _, rule := range rules {
		req := r.FormValue("payer_"+rule.PayerKind) == "1"
		if err := s.st.SetPayerLicenceRequired(r.Context(), rule.PayerKind, req); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	s.audit(r, "update", "payer_licence_rules", 0, 0, "Zertifikatspflicht je Kostenträger aktualisiert")
	redirect(w, r, "/admin/team?gespeichert=1#kostentraeger")
}

// licenceBookingMeta liefert die kompakten Qualifikationsdaten für die
// Terminvergabe (Filter nach gültigen Lizenzen je Kostenträger).
type licenceBookingMeta struct {
	Types      []licenceTypeMeta `json:"types"`
	Payers     map[string]bool   `json:"payers"`
	Therapists map[int64][]int64 `json:"therapists"`
	Labels     map[int64]string  `json:"labels"`
}

type licenceTypeMeta struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Abbr     string `json:"abbr"`
	Required bool   `json:"required"`
}

func (s *Server) buildLicenceBookingMeta(ctx context.Context) (string, []store.TreatmentType, map[int64][]int64) {
	types, err := s.st.TreatmentTypes(ctx)
	if err != nil {
		return "", nil, nil
	}
	rules, err := s.st.PayerLicenceRules(ctx)
	if err != nil {
		return "", types, nil
	}
	today := time.Now().Format("2006-01-02")
	byTherapist, err := s.st.ValidTreatmentTypesByTherapist(ctx, today)
	if err != nil {
		return "", types, nil
	}
	meta := licenceBookingMeta{
		Types:      make([]licenceTypeMeta, 0, len(types)),
		Payers:     make(map[string]bool, len(rules)),
		Therapists: byTherapist,
		Labels:     map[int64]string{},
	}
	abbrByID := map[int64]string{}
	for _, tt := range types {
		meta.Types = append(meta.Types, licenceTypeMeta{
			ID: tt.ID, Name: tt.Name, Abbr: tt.Abbr, Required: tt.LicenceRequired,
		})
		if tt.Abbr != "" {
			abbrByID[tt.ID] = tt.Abbr
		} else {
			abbrByID[tt.ID] = tt.Name
		}
	}
	for _, r := range rules {
		meta.Payers[r.PayerKind] = r.LicenceRequired
	}
	for tid, ttIDs := range byTherapist {
		var parts []string
		for _, id := range ttIDs {
			if lbl := abbrByID[id]; lbl != "" {
				parts = append(parts, lbl)
			}
		}
		if len(parts) > 0 {
			meta.Labels[tid] = strings.Join(parts, ", ")
		}
	}
	raw, err := json.Marshal(meta)
	if err != nil {
		return "", types, byTherapist
	}
	return string(raw), types, byTherapist
}
