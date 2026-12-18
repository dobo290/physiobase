package web

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"forge.gpl-nas.de/physiobase/internal/befund"
	"forge.gpl-nas.de/physiobase/internal/dob"
	"forge.gpl-nas.de/physiobase/internal/mailer"
	"forge.gpl-nas.de/physiobase/internal/store"
)

var isoDate = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func validDate(s string) string {
	if isoDate.MatchString(s) {
		return s
	}
	return time.Now().Format("2006-01-02")
}

// ---------- Patientenliste ----------

const patientListPageSize = 8

type patientListItem struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Dob      string `json:"dob"`
	Befunde  int    `json:"befunde"`
	Sessions int    `json:"sessions"`
	LastDate string `json:"lastDate"`
}

type patientListResponse struct {
	Patients []patientListItem `json:"patients"`
	Total    int               `json:"total"`
	Page     int               `json:"page"`
	Pages    int               `json:"pages"`
}

func patientListItems(ps []store.Patient) []patientListItem {
	out := make([]patientListItem, 0, len(ps))
	for _, p := range ps {
		out = append(out, patientListItem{
			ID: p.ID, Name: p.Name, Dob: dobLabel(p), Befunde: p.Befunde,
			Sessions: p.Sessions, LastDate: deDate(p.LastDate),
		})
	}
	return out
}

func parsePatientPage(raw string) int {
	page, err := strconv.Atoi(raw)
	if err != nil || page < 1 {
		return 1
	}
	return page
}

func patientPageHref(q string, archived bool, page int) string {
	v := url.Values{}
	if q != "" {
		v.Set("q", q)
	}
	if archived {
		v.Set("archiv", "1")
	}
	if page > 1 {
		v.Set("page", strconv.Itoa(page))
	}
	if encoded := v.Encode(); encoded != "" {
		return "/patienten?" + encoded
	}
	return "/patienten"
}

func (s *Server) listPatients(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	archived := r.URL.Query().Get("archiv") == "1"
	page := parsePatientPage(r.URL.Query().Get("page"))
	ps, total, err := s.st.PatientPage(r.Context(), q, archived, patientListPageSize, (page-1)*patientListPageSize)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	pages := max(1, (total+patientListPageSize-1)/patientListPageSize)
	if page > pages {
		page = pages
		ps, _, err = s.st.PatientPage(r.Context(), q, archived, patientListPageSize, (page-1)*patientListPageSize)
		if err != nil {
			s.fail(w, r, err)
			return
		}
	}
	s.render(w, r, "patients", http.StatusOK, map[string]any{
		"Patients": ps, "Q": q, "Archived": archived, "Imported": r.URL.Query().Get("importiert"),
		"Total": total, "Page": page, "Pages": pages, "PrevPage": max(1, page-1), "NextPage": min(pages, page+1),
		"HasPrev": page > 1, "HasNext": page < pages,
		"PrevHref": patientPageHref(q, archived, max(1, page-1)), "NextHref": patientPageHref(q, archived, min(pages, page+1)),
	})
}

// apiPatients sucht und paginiert live, ohne die Patientenseite neu zu laden.
func (s *Server) apiPatients(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	archived := r.URL.Query().Get("archiv") == "1"
	page := parsePatientPage(r.URL.Query().Get("page"))
	ps, total, err := s.st.PatientPage(r.Context(), q, archived, patientListPageSize, (page-1)*patientListPageSize)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	pages := max(1, (total+patientListPageSize-1)/patientListPageSize)
	if page > pages {
		page = pages
		ps, _, err = s.st.PatientPage(r.Context(), q, archived, patientListPageSize, (page-1)*patientListPageSize)
		if err != nil {
			s.fail(w, r, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, patientListResponse{Patients: patientListItems(ps), Total: total, Page: page, Pages: pages})
}

func (s *Server) adminAllPatients(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	ps, err := s.st.AllPatients(r.Context(), q)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, "admin_patients", http.StatusOK, map[string]any{"Patients": ps, "Q": q})
}

// patientMeta liest die erweiterten Stammdaten aus dem Formular.
func patientMeta(r *http.Request, p *store.Patient) {
	p.Address = formText(r, "address")
	p.Job = formText(r, "job")
	p.Doctor = formText(r, "doctor")
	p.Doctors = formText(r, "doctors")
	p.Insurance = formText(r, "insurance")
	p.PayerSelf = r.FormValue("payer_self") == "1"
	p.PayerPrivate = r.FormValue("payer_private") == "1"
	p.PayerBeihilfe = r.FormValue("payer_beihilfe") == "1"
	p.PayerBG = r.FormValue("payer_bg") == "1"
}

func (s *Server) createPatient(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	dobDate, dobPrecision, dobRaw := dob.Parse(formText(r, "dob"), time.Now())
	p := store.Patient{
		Name: formText(r, "name"), Dob: dobDate, DobPrecision: dobPrecision, DobRaw: dobRaw,
		Phone: formText(r, "phone"),
		Email: formText(r, "email"), EmailConsent: r.FormValue("email_consent") == "1",
	}
	patientMeta(r, &p)
	if p.Name == "" {
		http.Error(w, "Name fehlt", http.StatusBadRequest)
		return
	}
	if p.Email != "" && !mailer.ValidAddress(p.Email) {
		http.Error(w, "Ungültige E-Mail-Adresse", http.StatusBadRequest)
		return
	}
	id, err := s.st.CreatePatient(r.Context(), p)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, "/patient/%d", id)
}

// ---------- Patient ----------

func (s *Server) showPatient(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	p, err := s.st.Patient(ctx, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	// Lesezugriff auf die Patientenakte protokollieren (Nachvollziehbarkeit,
	// Art. 5 Abs. 2 und Art. 32 DSGVO). Es wird nur der Aufruf der Akte selbst
	// erfasst, nicht jeder Unterschritt, damit das Protokoll lesbar bleibt.
	s.audit(r, "read", "patient", id, id, auditDetail("Patientenakte geöffnet: %s", p.Name))
	bs, err := s.st.Befunde(ctx, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	sessions, err := s.st.Sessions(ctx, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	prescriptions, err := s.st.Prescriptions(ctx, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	linked, err := s.st.PatientEntries(ctx, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	linkable, err := s.st.EntriesOfKind(ctx, "krankheitsbild", "protokoll", "notiz", "test")
	if err != nil {
		s.fail(w, r, err)
		return
	}
	handouts, err := s.st.HandoutsForPatient(ctx, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	handoutTemplates, err := s.st.HandoutTemplates(ctx)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	docs, err := s.st.Docs(ctx, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	summaries, err := s.st.Summaries(ctx, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	qhist, err := s.questionnaireHistory(ctx, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	ptests, err := s.patientTests(ctx, id, bs)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	histories, err := s.testHistories(ctx, id, bs)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	appt, err := s.patientAppointmentData(r, p)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	// Verlauf der Kernwerte über alle Befunde (älteste zuerst)
	type trendRow struct {
		Date, Title             string
		Now, Worst, PSFS, Tests string
		Pain                    string
		ID                      int64
	}
	var trend []trendRow
	for i := len(bs) - 1; i >= 0; i-- {
		d, _ := befund.Parse(bs[i].Data)
		trend = append(trend, trendRow{
			ID: bs[i].ID, Date: bs[i].Date, Title: bs[i].Title,
			Now: d.Get("pain_now"), Worst: d.Get("pain_worst"), PSFS: befund.PSFSMean(d),
			Tests: fmt.Sprint(len(d.Tables["measures"])), Pain: befund.PainSummary(d),
		})
	}
	// Bestätigung zum Entfernen eines Tests (?entfernen=<test-id>#tests)
	var removeTest *patientTest
	if v := r.URL.Query().Get("entfernen"); v != "" {
		if eid, err := strconv.ParseInt(v, 10, 64); err == nil {
			for i := range ptests {
				if ptests[i].EntryID == eid {
					removeTest = &ptests[i]
					break
				}
			}
		}
	}
	// Lange Listen nicht komplett rendern: die neuesten 20, der Rest auf Wunsch.
	// Die Berechnungen oben (Tests, Fragebogenverlauf, Trend) brauchen weiterhin alle
	// Befunde, deshalb wird nur die Ausgabe gekuerzt.
	const recentLimit = 20
	all := r.URL.Query().Get("alle") == "1"
	befundeShown, moreBefunde := bs, 0
	if !all && len(bs) > recentLimit {
		befundeShown, moreBefunde = bs[:recentLimit], len(bs)
	}
	sessionsShown, moreSessions := sessions, 0
	if !all && len(sessions) > recentLimit {
		sessionsShown, moreSessions = sessions[:recentLimit], len(sessions)
	}
	choices, err := s.formChoices(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	defaultFormName := ""
	for _, c := range choices {
		if c.Default {
			defaultFormName = c.Name
		}
	}
	professions, err := s.prescriptionProfessions(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, "patient", http.StatusOK, map[string]any{
		"P": p, "Befunde": befundeShown, "Sessions": sessionsShown, "Prescriptions": prescriptions,
		"MoreBefunde": moreBefunde, "MoreSessions": moreSessions, "AllHref": "/patient/" + strconv.FormatInt(id, 10) + "?alle=1",
		"Linked": linked, "Linkable": linkable,
		"RemoveTest": removeTest,
		"Handouts":   handouts, "HandoutTemplates": handoutTemplates, "Trend": trend, "Today": time.Now().Format("2006-01-02"),
		"Docs": docs, "DocCategories": s.lines("doc_categories"), "Summaries": summaries, "Appt": appt, "QHist": qhist, "Tests": ptests,
		"TH":        seriesByEntry(histories),
		"Retention": s.retentionInfo(r, id),
		"Error":     r.URL.Query().Get("fehler"),
		"Forms":     choices, "DefaultFormName": defaultFormName, "PrescriptionProfessions": professions,
	})
}

func (s *Server) updatePatient(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	dobDate, dobPrecision, dobRaw := dob.Parse(formText(r, "dob"), time.Now())
	p := store.Patient{
		ID: id, Name: formText(r, "name"), Dob: dobDate, DobPrecision: dobPrecision, DobRaw: dobRaw,
		Phone: formText(r, "phone"), Notes: formText(r, "notes"),
		Email: formText(r, "email"), EmailConsent: r.FormValue("email_consent") == "1",
	}
	patientMeta(r, &p)
	if p.Name == "" {
		http.Error(w, "Name fehlt", http.StatusBadRequest)
		return
	}
	if p.Email != "" && !mailer.ValidAddress(p.Email) {
		http.Error(w, "Ungültige E-Mail-Adresse", http.StatusBadRequest)
		return
	}
	if err := s.st.UpdatePatient(r.Context(), p); err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, "/patient/%d", id)
}

func (s *Server) archivePatient(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	if err := s.st.SetArchived(r.Context(), id, r.FormValue("archiv") == "1"); err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, "/patient/%d", id)
}

func (s *Server) deletePatient(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	var pname string
	if p, err := s.st.Patient(r.Context(), id); err == nil {
		pname = p.Name
	}
	// Aufbewahrungsfrist nach § 630f Abs. 3 BGB.
	until, blocked, err := s.st.RetentionState(r.Context(), id, s.cfg.RetentionYears)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	override := r.FormValue("override") == "1"
	reason := formText(r, "deletion_reason")
	if blocked {
		// Eine vorzeitige Löschung darf nur ein Admin veranlassen – die Prüfung
		// muss serverseitig erfolgen, das Formular ist nur ausgeblendet.
		u, _ := currentUser(r)
		if !override || u.Role != "admin" || reason == "" {
			s.retentionNotice(w, r, id, pname, until)
			return
		}
	}
	files, err := s.st.DocFiles(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	detail := auditDetail("Patient gelöscht: %s", pname)
	if blocked {
		detail = auditDetail("Patient vorzeitig gelöscht (Ausnahme, Frist bis %s): %s – Grund: %s", until, pname, reason)
	}
	if err := s.st.DeletePatientAudited(r.Context(), id, s.cfg.RetentionYears, blocked && override,
		s.auditEntry(r, "delete", "patient", id, id, detail)); err != nil {
		s.fail(w, r, err)
		return
	}
	for _, f := range files {
		s.removeDocFile(f)
	}
	redirect(w, r, "/patienten")
}

func (s *Server) addSession(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	x := store.Session{PatientID: id, Date: validDate(formText(r, "date")), Goal: formText(r, "goal"), Note: formText(r, "note")}
	if x.Goal != "" || x.Note != "" {
		if err := s.st.AddSession(r.Context(), x); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	redirect(w, r, "/patient/%d#verlauf", id)
}

func (s *Server) deleteSession(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	// Behandlungsverlauf ist Teil der Patientenakte und aufbewahrungspflichtig.
	owner, err := s.sessionOwner(r, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if s.retentionBlocked(w, r, owner, "Der Behandlungseintrag") {
		return
	}
	pid, err := s.st.DeleteSessionAudited(r.Context(), id, s.cfg.RetentionYears, false,
		s.auditEntry(r, "delete", "session", id, owner, "Behandlungseintrag gelöscht"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, "/patient/%d#verlauf", pid)
}

func (s *Server) linkPatientEntry(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	id, ok1 := pathID(r, "id")
	eid, ok2 := formID(r, "entry")
	if !ok1 || !ok2 {
		http.Error(w, "Bitte einen Eintrag auswählen", http.StatusBadRequest)
		return
	}
	if err := s.st.LinkPatientEntry(r.Context(), id, eid); err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, "/patient/%d#wissen", id)
}

func (s *Server) unlinkPatientEntry(w http.ResponseWriter, r *http.Request) {
	id, ok1 := pathID(r, "id")
	eid, ok2 := pathID(r, "eid")
	if !ok1 || !ok2 {
		http.NotFound(w, r)
		return
	}
	if err := s.st.UnlinkPatientEntry(r.Context(), id, eid); err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, "/patient/%d#wissen", id)
}

func (s *Server) createPatientHandout(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	p, err := s.st.Patient(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	title := formText(r, "title")
	if tid, ok := formID(r, "template_id"); ok {
		hid, err := s.st.CopyHandoutForPatient(r.Context(), tid, p.ID, p.Name, title)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		redirect(w, r, "/handout/%d", hid)
		return
	}
	if title == "" {
		title = "Heimübungsprogramm"
	}
	hid, err := s.st.CreateHandoutWithNotes(r.Context(), title, p.Name, s.text("handout_default_notes"), p.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, "/handout/%d", hid)
}

// ---------- Befund ----------

// newBefund: leer oder als Kopie des letzten Befunds (Wiederbefund – nur Werte neu messen).
func (s *Server) newBefund(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	ctx := r.Context()
	pid, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	if _, err := s.st.Patient(ctx, pid); err != nil {
		s.fail(w, r, err)
		return
	}
	b := store.Befund{PatientID: pid, Date: time.Now().Format("2006-01-02"), Title: "Erstbefund"}
	if src, ok := formID(r, "kopie"); ok {
		old, err := s.st.Befund(ctx, src)
		if err != nil || old.PatientID != pid {
			http.Error(w, "Vorlage nicht gefunden", http.StatusBadRequest)
			return
		}
		b.Data, b.Title, b.FormID = old.Data, "Wiederbefund", old.FormID
	} else {
		wanted := formText(r, "form")
		if wanted == "" {
			def, err := s.st.FormDefaultID(ctx)
			if err != nil {
				s.fail(w, r, err)
				return
			}
			wanted = def
		}
		rec, err := s.st.Form(ctx, wanted)
		if err != nil {
			redirect(w, r, "/patient/%d?fehler=%s", pid, url.QueryEscape("Diesen Befundbogen gibt es nicht."))
			return
		}
		b.FormID = rec.ID
		b.Title = "Erstbefund"
	}
	if t := formText(r, "title"); t != "" {
		b.Title = t
	}
	id, err := s.st.CreateBefund(ctx, b)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, "/befund/%d", id)
}

func (s *Server) loadBefund(w http.ResponseWriter, r *http.Request) (store.Befund, store.Patient, befund.Data, bool) {
	ctx := r.Context()
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return store.Befund{}, store.Patient{}, befund.Data{}, false
	}
	b, err := s.st.Befund(ctx, id)
	if err != nil {
		s.fail(w, r, err)
		return b, store.Patient{}, befund.Data{}, false
	}
	p, err := s.st.Patient(ctx, b.PatientID)
	if err != nil {
		s.fail(w, r, err)
		return b, p, befund.Data{}, false
	}
	d, err := befund.Parse(b.Data)
	if err != nil {
		s.fail(w, r, err)
		return b, p, d, false
	}
	return b, p, d, true
}

func (s *Server) showBefund(w http.ResponseWriter, r *http.Request) {
	b, p, d, ok := s.loadBefund(w, r)
	if !ok {
		return
	}
	tests, err := s.st.EntriesOfKind(r.Context(), "test")
	if err != nil {
		s.fail(w, r, err)
		return
	}
	linked, err := s.st.PatientTests(r.Context(), p.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	qes, err := s.befundQuestionnaires(r.Context(), linked, d)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	prev, err := s.prevScores(r.Context(), p.ID, b.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	lf, err := s.loadForm(r.Context(), b.FormID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	syms, err := s.symbolsFor(r.Context(), lf)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	revisions, err := s.st.BefundRevisions(r.Context(), b.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, "befund", http.StatusOK, map[string]any{
		"B": b, "P": p, "D": d, "F": lf.F, "Form": lf.Rec, "Sections": lf.F.Sections, "Symbols": syms, "Views": lf.F.Views,
		"Tests": tests, "Measures": befund.Measures, "Saved": r.URL.Query().Get("gespeichert") == "1",
		"Q": qes, "PrevScores": prev, "Revisions": revisions,
	})
}

// linkBefundTest verknüpft einen Test mit dem Patienten (aus dem Suchfeld im Befund).
func (s *Server) linkBefundTest(w http.ResponseWriter, r *http.Request) {
	b, p, _, ok := s.loadBefund(w, r)
	if !ok {
		return
	}
	eid, err := strconv.ParseInt(strings.TrimSpace(r.FormValue("test_id")), 10, 64)
	if err != nil || eid <= 0 {
		http.Redirect(w, r, fmt.Sprintf("/befund/%d", b.ID), http.StatusSeeOther)
		return
	}
	if err := s.st.LinkPatientTest(r.Context(), p.ID, eid); err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/befund/%d#q-%d", b.ID, eid), http.StatusSeeOther)
}

// unlinkBefundTest entfernt die Verknüpfung wieder.
func (s *Server) unlinkBefundTest(w http.ResponseWriter, r *http.Request) {
	b, p, _, ok := s.loadBefund(w, r)
	if !ok {
		return
	}
	eid, ok := pathID(r, "eid")
	if !ok {
		http.NotFound(w, r)
		return
	}
	if err := s.st.UnlinkPatientTest(r.Context(), p.ID, eid); err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/befund/%d", b.ID), http.StatusSeeOther)
}

func (s *Server) saveBefund(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formular ungültig oder zu groß", http.StatusBadRequest)
		return
	}
	b, _, _, ok := s.loadBefund(w, r)
	if !ok {
		return
	}
	b.Date = validDate(formText(r, "date"))
	b.Title = formText(r, "title")
	if b.Title == "" {
		b.Title = "Befund"
	}
	lf, err := s.loadForm(r.Context(), b.FormID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	b.Data = lf.F.FromForm(r.PostForm).JSON()
	author := store.User{}
	if u, ok := currentUser(r); ok {
		author = u
	}
	if err := s.st.UpdateBefundBy(r.Context(), b, author.ID, author.Username, formText(r, "change_reason")); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r, "update", "befund", b.ID, b.PatientID, auditDetail("Befund gespeichert: %s", b.Title))
	if r.FormValue("next") == "druck" {
		redirect(w, r, "/befund/%d/druck", b.ID)
		return
	}
	redirect(w, r, "/befund/%d?gespeichert=1", b.ID)
}

func (s *Server) deleteBefund(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	var btitle string
	var bpatient int64
	if b, err := s.st.Befund(r.Context(), id); err == nil {
		btitle, bpatient = b.Title, b.PatientID
	}
	if bpatient > 0 && s.retentionBlocked(w, r, bpatient, "Der Befund") {
		return
	}
	pid, err := s.st.DeleteBefundAudited(r.Context(), id, s.cfg.RetentionYears, false,
		s.auditEntry(r, "delete", "befund", id, bpatient, auditDetail("Befund gelöscht: %s", btitle)))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, "/patient/%d", pid)
}

func (s *Server) printBefund(w http.ResponseWriter, r *http.Request) {
	b, p, d, ok := s.loadBefund(w, r)
	if !ok {
		return
	}
	var sessions []store.Session
	if r.URL.Query().Get("verlauf") == "1" {
		var err error
		if sessions, err = s.st.Sessions(r.Context(), p.ID); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	qes, err := s.questionnaireEntries(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	lf, err := s.loadForm(r.Context(), b.FormID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	syms, err := s.symbolsFor(r.Context(), lf)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, "befund_print", http.StatusOK, map[string]any{
		"B": b, "P": p, "D": d, "F": lf.F, "Form": lf.Rec, "Sections": lf.F.Sections, "Views": lf.F.Views,
		"Sessions": sessions, "Today": time.Now(), "Q": qes, "UsedSymbols": usedSymbols(d, syms),
	})
}

// Export im eigenen Format (lässt sich wieder importieren).
type exportFile struct {
	Format  string          `json:"format"`
	Patient exportPatient   `json:"patient"`
	Date    string          `json:"date"`
	Title   string          `json:"title"`
	Form    string          `json:"form,omitempty"` // Befundbogen; fehlt in älteren Exporten
	Data    json.RawMessage `json:"data"`
}
type exportPatient struct {
	Name string `json:"name"`
	Dob  string `json:"dob"`
}

const exportFormat = "physiobase-befund-1"

func (s *Server) exportBefund(w http.ResponseWriter, r *http.Request) {
	b, p, _, ok := s.loadBefund(w, r)
	if !ok {
		return
	}
	name := strings.Map(func(c rune) rune {
		if c == ' ' || c == '/' || c == '\\' || c == '"' {
			return '_'
		}
		return c
	}, p.Name)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="Befund_%s_%s.json"`, name, b.Date))
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(exportFile{Format: exportFormat, Patient: exportPatient{p.Name, p.Dob}, Date: b.Date, Title: b.Title, Form: b.FormID, Data: json.RawMessage(b.Data)}); err != nil {
		s.log.Error("export", "befund", b.ID, "err", err)
	}
}

// ---------- Vergleich ----------

func (s *Server) compareBefunde(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	pid, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	p, err := s.st.Patient(ctx, pid)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	bs, err := s.st.Befunde(ctx, pid)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	data := map[string]any{"P": p, "Befunde": bs}
	if len(bs) >= 2 {
		// Standard: ältester (Baseline) gegen neuesten
		aID, bID := bs[len(bs)-1].ID, bs[0].ID
		if v, ok := formID(r, "a"); ok {
			aID = v
		}
		if v, ok := formID(r, "b"); ok {
			bID = v
		}
		var A, B *store.Befund
		for i := range bs {
			if bs[i].ID == aID {
				A = &bs[i]
			}
			if bs[i].ID == bID {
				B = &bs[i]
			}
		}
		if A != nil && B != nil {
			da, _ := befund.Parse(A.Data)
			db, _ := befund.Parse(B.Data)
			lf, err := s.loadForm(ctx, A.FormID)
			if err != nil {
				s.fail(w, r, err)
				return
			}
			if B.FormID != A.FormID {
				data["FormMismatch"] = true
			}
			fields, tables := lf.F.Compare(da, db)
			// Punkt-Fragebögen: Summen der beiden Befunde gegenüberstellen
			qes, err := s.questionnaireEntries(ctx)
			if err != nil {
				s.fail(w, r, err)
				return
			}
			for _, qe := range qes {
				id := fmt.Sprint(qe.ID)
				fa, fb := da.Q[id], db.Q[id]
				if len(fa.Values) == 0 && len(fb.Values) == 0 {
					continue
				}
				show := func(f befund.QFill) string {
					if len(f.Values) == 0 {
						return "–"
					}
					t := fmt.Sprintf("%d von %d", f.Sum(), qe.Q.MaxTotal())
					if dl := qe.Q.DirectionLabel(); dl != "" {
						t += " (" + dl + ")"
					}
					if !f.Complete(qe.Q) {
						t += " (unvollständig)"
					}
					return t
				}
				fields = append(fields, befund.FieldDiff{Section: "Fragebögen", Label: qe.Title, A: show(fa), B: show(fb)})
			}
			data["A"], data["B"], data["Fields"], data["Tables"] = A, B, fields, tables
		}
	}
	s.render(w, r, "compare", http.StatusOK, data)
}

// ---------- Import alter Befunde ----------

func (s *Server) importBefunde(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	r.Body = http.MaxBytesReader(w, r.Body, 50<<20)
	if err := r.ParseMultipartForm(8 << 20); err != nil { //nolint:gosec // G120: Größe oben per MaxBytesReader begrenzt
		http.Error(w, "Upload fehlgeschlagen", http.StatusBadRequest)
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	var count int
	var errs []string
	for _, fh := range r.MultipartForm.File["files"] {
		f, err := fh.Open()
		if err != nil {
			errs = append(errs, fh.Filename+": "+err.Error())
			continue
		}
		raw, err := io.ReadAll(io.LimitReader(f, 10<<20))
		_ = f.Close()
		if err != nil {
			errs = append(errs, fh.Filename+": "+err.Error())
			continue
		}
		if err := s.importOne(r, raw); err != nil {
			errs = append(errs, fh.Filename+": "+err.Error())
			continue
		}
		count++
	}
	if len(errs) > 0 {
		s.log.Warn("import teilweise fehlgeschlagen", "fehler", logValues(errs))
		ps, _ := s.st.Patients(ctx, "", false)
		s.render(w, r, "patients", http.StatusBadRequest, map[string]any{
			"Patients": ps, "Imported": fmt.Sprint(count), "ImportErrors": errs,
		})
		return
	}
	redirect(w, r, "/patienten?importiert=%d", count)
}

func (s *Server) importOne(r *http.Request, raw []byte) error {
	ctx := r.Context()
	var probe struct {
		Format string `json:"format"`
	}
	_ = json.Unmarshal(raw, &probe) // kein eigenes Format → alte Befundseite

	var name, dobText, date, title, formID string
	var data befund.Data
	var sessions []befund.Row
	if probe.Format == exportFormat {
		var ef exportFile
		if err := json.Unmarshal(raw, &ef); err != nil {
			return err
		}
		d, err := befund.Parse(string(ef.Data))
		if err != nil {
			return err
		}
		d.Stamps = befund.CleanStamps(d.Stamps)
		name, dobText, date, title, data, formID = ef.Patient.Name, ef.Patient.Dob, ef.Date, ef.Title, d, ef.Form
	} else {
		l, err := befund.ParseLegacy(raw)
		if err != nil {
			return err
		}
		name, dobText, date, title, data, sessions = l.Name, l.Dob, l.Date, "Befund (Import)", l.Data, l.Sessions
	}
	if strings.TrimSpace(name) == "" {
		name = "Unbekannt (Import)"
	}
	dobDate, dobPrecision, dobRaw := dob.Parse(dobText, time.Now())
	pid, found, err := s.st.FindPatient(ctx, name, dobDate)
	if err != nil {
		return err
	}
	if !found {
		if pid, err = s.st.CreatePatient(ctx, store.Patient{Name: name, Dob: dobDate, DobPrecision: dobPrecision, DobRaw: dobRaw}); err != nil {
			return err
		}
	}
	if formID == "" {
		formID = builtinFormID
	}
	if _, err := s.st.Form(ctx, formID); err != nil {
		formID = builtinFormID // unbekannter Bogen im Export → eingebauter
	}
	if _, err := s.st.CreateBefund(ctx, store.Befund{PatientID: pid, Date: validDate(date), Title: title, FormID: formID, Data: data.JSON()}); err != nil {
		return err
	}
	for _, x := range sessions {
		if x["goal"] == "" && x["note"] == "" {
			continue
		}
		if err := s.st.AddSession(ctx, store.Session{PatientID: pid, Date: validDate(x["date"]), Goal: x["goal"], Note: x["note"]}); err != nil {
			return err
		}
	}
	return nil
}

// showBefundRevision zeigt eine frühere Fassung eines Befunds (Lesezugriff).
func (s *Server) showBefundRevision(w http.ResponseWriter, r *http.Request) {
	revID, ok := pathID(r, "rev")
	if !ok {
		http.NotFound(w, r)
		return
	}
	rev, err := s.st.BefundRevision(r.Context(), revID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	p, err := s.st.Patient(r.Context(), rev.PatientID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	d, err := befund.Parse(rev.Data)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	orig, err := s.st.Befund(r.Context(), rev.BefundID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	lf, err := s.loadForm(r.Context(), orig.FormID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	syms, err := s.symbolsFor(r.Context(), lf)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r, "read", "befund_revision", rev.ID, rev.PatientID,
		auditDetail("Frühere Befundfassung angesehen: %s, Revision %d", rev.Title, rev.RevisionNo))
	s.render(w, r, "befund_revision", http.StatusOK, map[string]any{
		"R": rev, "P": p, "D": d, "F": lf.F, "Form": lf.Rec, "Sections": lf.F.Sections, "Symbols": syms, "Views": lf.F.Views,
	})
}
