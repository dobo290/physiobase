package web

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"rsc.io/qr"

	"forge.gpl-nas.de/physiobase/internal/ical"
	"forge.gpl-nas.de/physiobase/internal/store"
)

var weekdays = [...]string{"So", "Mo", "Di", "Mi", "Do", "Fr", "Sa"}

func dayLabel(t time.Time) string {
	return weekdays[t.Weekday()] + ", " + t.Format("02.01.2006")
}

func startOfDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.Local)
}

// parseAppt liest die Terminfelder mit Präfix ("" für das Bearbeiten-Formular,
// "t.appt.3." für Zeile 3 der Sammel-Eingabe). Der Ort gilt für alle Zeilen.
func (s *Server) parseAppt(r *http.Request, p string) (store.Appointment, error) {
	start, dur, allDay, err := parseWhen(r, p, s.defaultDuration())
	if err != nil {
		return store.Appointment{}, err
	}
	loc := formText(r, p+"location")
	if loc == "" {
		loc = formText(r, "location")
	}
	payer := formText(r, p+"payer")
	if payer == "" {
		payer = formText(r, "payer")
	}
	a := store.Appointment{
		Start: start, Duration: dur, AllDay: allDay,
		Title: formText(r, p+"title"), Location: loc, Note: formText(r, p+"note"), Payer: payer,
	}
	if a.Title == "" {
		a.Title = s.text("appt_default_type")
	}
	a.TherapistID, _ = formID(r, p+"therapist")
	a.PrescriptionID, _ = formID(r, "prescription")
	if units, err := strconv.Atoi(formText(r, "treatment_units")); err == nil && units > 0 {
		a.TreatmentUnits = min(units, 20)
	} else {
		a.TreatmentUnits = 1
	}
	for _, raw := range r.Form["measures"] {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id < 1 {
			return store.Appointment{}, errors.New("ungültige Maßnahme")
		}
		a.MeasureIDs = append(a.MeasureIDs, id)
		mUnits := a.TreatmentUnits
		if rawUnits := formText(r, "measure_units_"+raw); rawUnits != "" {
			u, err := strconv.Atoi(rawUnits)
			if err != nil || u < 1 || u > 20 {
				return store.Appointment{}, errors.New("einheiten je Maßnahme müssen zwischen 1 und 20 liegen")
			}
			mUnits = u
		}
		a.Measures = append(a.Measures, store.AppointmentMeasure{MeasureID: id, Units: mUnits})
	}
	return a, nil
}

func (s *Server) defaultDuration() int {
	if n, err := strconv.Atoi(s.rawText("appt_default_duration")); err == nil && n >= 5 && n <= 480 {
		return n
	}
	return 30
}

// apptFormData füllt die Sammel-Eingabe (Vorgaben aus den Einstellungen).
type apptFormData struct {
	Rows                             []struct{}
	Therapists                       []store.Therapist
	TherapistID                      int64
	Prescriptions                    []store.Prescription
	PrescriptionID                   int64
	MeasureIDs                       []int64
	Patient                          store.Patient
	AutoOpen                         bool
	Types                            []string
	Today, Time, Type, Note, Address string
	Payer, Location                  string
	LicenceMetaJSON                  string
	Duration                         int
	Lang                             uiLanguage
}

var minutesPattern = regexp.MustCompile(`(?i)(\d{2,3})\s*(?:Minuten|Min\.?)`)

// inferMeasureDuration leitet eine sinnvolle Termindauer aus den Maßnahmen einer
// Verordnung ab (z. B. MLD 45/60 Min., KG-Gerät/D1 60 Min., Logo 45 Min.).
func inferMeasureDuration(measures []store.PrescriptionMeasure, fallback int) int {
	if fallback < 5 {
		fallback = 30
	}
	best := 0
	for _, m := range measures {
		d := 0
		if match := minutesPattern.FindStringSubmatch(m.Name); len(match) == 2 {
			if n, err := strconv.Atoi(match[1]); err == nil && n >= 5 && n <= 480 {
				d = n
			}
		}
		if d == 0 {
			switch m.Code {
			case "20205", "54102", "54122", "54104", "54124", "20708", "20728", "20709", "20710", "20720", "20711", "20712":
				d = 30
			case "20201", "54103", "54123":
				d = 45
			case "20202", "20507", "22001", "54105", "54125":
				d = 60
			}
		}
		if d > best {
			best = d
		}
	}
	if best > 0 {
		return best
	}
	return fallback
}

// prescriptionAppointmentTitle erzeugt eine knappe Behandlungsart aus den
// Verordnungsmaßnahmen (z. B. „Krankengymnastik + Wärmetherapie“).
func prescriptionAppointmentTitle(rx store.Prescription) string {
	var names []string
	for _, m := range rx.Measures {
		if n := strings.TrimSpace(m.Name); n != "" {
			names = append(names, n)
		}
	}
	if len(names) == 0 {
		return ""
	}
	return strings.Join(names, " + ")
}

// patientPayerLabel fasst den Kostenträger aus den Patientenstammdaten zusammen.
func patientPayerLabel(p store.Patient) string {
	var parts []string
	if p.PayerBG {
		parts = append(parts, "BG")
	}
	if p.PayerPrivate {
		parts = append(parts, "Privat")
	}
	if p.PayerBeihilfe {
		parts = append(parts, "Beihilfe")
	}
	if p.PayerSelf {
		parts = append(parts, "Selbstzahler")
	}
	if len(parts) > 0 {
		if p.Insurance != "" && !p.PayerSelf {
			return strings.Join(parts, " / ") + " (" + p.Insurance + ")"
		}
		return strings.Join(parts, " / ")
	}
	if p.Insurance != "" {
		return "GKV (" + p.Insurance + ")"
	}
	return ""
}

// prescriptionPayerLabel bestimmt den Kostenträger für Termine aus einer Verordnung.
func prescriptionPayerLabel(rx store.Prescription, p store.Patient) string {
	switch rx.Kind {
	case "gkv":
		insurer := strings.TrimSpace(rx.InsurerName)
		if insurer == "" {
			insurer = strings.TrimSpace(p.Insurance)
		}
		if insurer != "" {
			return "GKV (" + insurer + ")"
		}
		return "GKV"
	case "private":
		if p.PayerBeihilfe {
			return "Privat / Beihilfe"
		}
		if insurer := strings.TrimSpace(rx.InsurerName); insurer != "" {
			return "Privat (" + insurer + ")"
		}
		return "Privat"
	case "free":
		if label := patientPayerLabel(p); label != "" {
			return label
		}
		return "Selbstzahler"
	}
	return patientPayerLabel(p)
}

func (f apptFormData) HasMeasure(id int64) bool {
	for _, selected := range f.MeasureIDs {
		if selected == id {
			return true
		}
	}
	return false
}

func (s *Server) apptForm(therapists []store.Therapist) apptFormData {
	var active []store.Therapist
	for _, t := range therapists {
		if t.Active {
			active = append(active, t)
		}
	}
	return apptFormData{
		Rows: make([]struct{}, 3), Therapists: active, Types: s.lines("appt_types"),
		Today: time.Now().Format("2006-01-02"), Time: s.rawText("appt_default_time"), Duration: s.defaultDuration(),
		Type: s.text("appt_default_type"), Note: s.text("appt_default_note"), Address: s.address(),
	}
}

// ---------- Praxisübersicht ----------

type apptDay struct {
	Label string
	Today bool
	Appts []store.Appointment
}

func (s *Server) listAppointments(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	from := startOfDay(time.Now())
	if v := r.URL.Query().Get("von"); v != "" {
		if t, err := time.ParseInLocation("2006-01-02", v, time.Local); err == nil {
			from = t
		}
	}
	days := 14
	therapist, _ := strconv.ParseInt(r.URL.Query().Get("behandler"), 10, 64)
	as, err := s.st.AppointmentsBetween(ctx, from, from.AddDate(0, 0, days), therapist)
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
		var filtered []store.Appointment
		for _, a := range as {
			if a.PatientID == 0 || allowed[a.PatientID] {
				filtered = append(filtered, a)
			}
		}
		as = filtered
	}
	var grouped []apptDay
	for _, a := range as {
		label := dayLabel(a.Start)
		if len(grouped) == 0 || grouped[len(grouped)-1].Label != label {
			grouped = append(grouped, apptDay{Label: label, Today: startOfDay(a.Start).Equal(startOfDay(time.Now()))})
		}
		grouped[len(grouped)-1].Appts = append(grouped[len(grouped)-1].Appts, a)
	}
	therapists, err := s.st.Therapists(ctx, false)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var patients []store.Patient
	if u, isScoped := s.isPatientScopedUser(r); isScoped {
		patients, _, err = s.st.PatientPageForUser(ctx, u.ID, s.currentTime().Format("2006-01-02"), "", false, 500, 0)
	} else {
		patients, err = s.st.Patients(ctx, "", false)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	af := s.apptForm(therapists)
	af.Lang = requestLanguage(r)
	s.render(w, r, "appointments", http.StatusOK, map[string]any{
		"Days": grouped, "From": from.Format("2006-01-02"), "To": from.AddDate(0, 0, days-1),
		"Prev": from.AddDate(0, 0, -days).Format("2006-01-02"), "Next": from.AddDate(0, 0, days).Format("2006-01-02"),
		"Therapists": therapists, "Therapist": therapist, "Patients": patients, "Count": len(as),
		"Today": time.Now().Format("2006-01-02"), "Address": s.address(), "Error": r.URL.Query().Get("fehler"),
		"AF": af,
	})
}

// createAppointment legt einen Termin oder eine Serie an (z. B. 6× wöchentlich für eine Verordnung).
func (s *Server) createAppointment(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	ctx := r.Context()
	pid, ok := formID(r, "patient")
	back := func(msg string) {
		if r.FormValue("back") == "patient" && ok {
			redirect(w, r, "/patient/%d?fehler=%s#termine", pid, urlPathEscape(msg))
			return
		}
		if r.FormValue("back") == "kalender" {
			redirect(w, r, "/kalender?fehler=%s", urlPathEscape(msg))
			return
		}
		redirect(w, r, "/termine?fehler=%s", urlPathEscape(msg))
	}
	if !ok {
		back("Bitte einen Patienten auswählen.")
		return
	}
	if !s.requirePatientAccess(w, r, pid) {
		return
	}
	if _, err := s.st.Patient(ctx, pid); err != nil {
		s.fail(w, r, err)
		return
	}
	// Sammel-Eingabe: Zeilen t.appt.<i>.*, leere Zeilen (ohne Datum) werden übersprungen
	if n, err := strconv.Atoi(r.FormValue("t.appt.n")); err == nil && n > 0 {
		var items []store.Appointment
		for i := range min(n, 100) {
			p := fmt.Sprintf("t.appt.%d.", i)
			if formText(r, p+"date") == "" {
				continue
			}
			a, err := s.parseAppt(r, p)
			if err != nil {
				back(fmt.Sprintf("Zeile %d: %s", i+1, err.Error()))
				return
			}
			a.PatientID = pid
			items = append(items, a)
		}
		if len(items) == 0 {
			back("Bitte mindestens ein Datum eintragen.")
			return
		}
		created, err := s.st.CreateAppointments(ctx, items)
		if err != nil {
			if errors.Is(err, store.ErrPrescriptionUnits) || errors.Is(err, store.ErrPrescriptionClosed) || errors.Is(err, store.ErrPrescriptionWrongOwner) {
				back(err.Error())
			} else {
				s.fail(w, r, err)
			}
			return
		}
		for _, aid := range created {
			s.audit(r, "create", "appointment", aid, pid, "Termin angelegt")
		}
		if r.FormValue("back") == "patient" {
			redirect(w, r, "/patient/%d#termine", pid)
			return
		}
		if r.FormValue("back") == "kalender" {
			redirect(w, r, "/kalender?tag=%s&gespeichert=1", startOfDay(items[0].Start).Format("2006-01-02"))
			return
		}
		redirect(w, r, "/termine?von=%s", startOfDay(items[0].Start).Format("2006-01-02"))
		return
	}
	a, err := s.parseAppt(r, "")
	if err != nil {
		back(err.Error())
		return
	}
	a.PatientID = pid
	count, _ := strconv.Atoi(r.FormValue("repeat"))
	count = max(1, min(count, 40))
	every, _ := strconv.Atoi(r.FormValue("every"))
	every = max(1, min(every, 60))
	var series [40]store.Appointment
	for i := range count {
		series[i] = a
		series[i].Start = a.Start.AddDate(0, 0, i*every) // AddDate hält die Uhrzeit auch über die Zeitumstellung
	}
	created, err := s.st.CreateAppointments(ctx, series[:count])
	if err != nil {
		if errors.Is(err, store.ErrPrescriptionUnits) || errors.Is(err, store.ErrPrescriptionClosed) || errors.Is(err, store.ErrPrescriptionWrongOwner) {
			back(err.Error())
		} else {
			s.fail(w, r, err)
		}
		return
	}
	for _, aid := range created {
		s.audit(r, "create", "appointment", aid, pid, "Termin angelegt")
	}
	if r.FormValue("back") == "patient" {
		redirect(w, r, "/patient/%d#termine", pid)
		return
	}
	if r.FormValue("back") == "kalender" {
		redirect(w, r, "/kalender?tag=%s&gespeichert=1", startOfDay(a.Start).Format("2006-01-02"))
		return
	}
	redirect(w, r, "/termine?von=%s", startOfDay(a.Start).Format("2006-01-02"))
}

func (s *Server) showAppointment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	a, err := s.st.Appointment(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if a.PatientID > 0 && !s.requirePatientAccess(w, r, a.PatientID) {
		return
	}
	therapists, err := s.st.Therapists(r.Context(), false)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	prescriptions, err := s.st.Prescriptions(r.Context(), a.PatientID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, "appointment", http.StatusOK, map[string]any{
		"A": a, "Therapists": therapists, "Prescriptions": prescriptions, "Error": r.URL.Query().Get("fehler"),
		"AskDelete": r.URL.Query().Get("loeschen") == "1", // Löschblock gleich geöffnet
	})
}

func (s *Server) saveAppointment(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	old, err := s.st.Appointment(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if old.PatientID > 0 && !s.requirePatientAccess(w, r, old.PatientID) {
		return
	}
	a, err := s.parseAppt(r, "")
	if err != nil {
		redirect(w, r, "/termin/%d?fehler=%s", id, urlPathEscape(err.Error()))
		return
	}
	a.ID, a.PatientID, a.Cancelled = id, old.PatientID, r.FormValue("cancelled") == "1"
	conflicts, err := s.appointmentConflicts(r.Context(), a)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if len(conflicts) > 0 && r.FormValue("bestaetigen") != "1" {
		therapists, err := s.st.Therapists(r.Context(), false)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		prescriptions, err := s.st.Prescriptions(r.Context(), old.PatientID)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		s.render(w, r, "appointment", http.StatusConflict, map[string]any{
			"A": a, "Therapists": therapists, "Prescriptions": prescriptions, "Conflicts": conflicts,
			"Back": r.FormValue("back"), "Error": "Bitte die Überschneidung prüfen.",
		})
		return
	}
	if err := s.st.UpdateAppointment(r.Context(), a); err != nil {
		s.fail(w, r, err)
		return
	}
	if r.FormValue("back") == "kalender" {
		redirect(w, r, "/kalender?tag=%s&gespeichert=1", startOfDay(a.Start).Format("2006-01-02"))
		return
	}
	redirect(w, r, "/patient/%d#termine", a.PatientID)
}

// toggleCancel sagt einen Termin ab bzw. wieder zu; im Kalender erscheint er als abgesagt.
func (s *Server) toggleCancel(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	a, err := s.st.Appointment(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if a.PatientID > 0 && !s.requirePatientAccess(w, r, a.PatientID) {
		return
	}
	a.Cancelled = !a.Cancelled
	if err := s.st.UpdateAppointment(r.Context(), a); err != nil {
		s.fail(w, r, err)
		return
	}
	if to := r.FormValue("back"); to == "termine" {
		redirect(w, r, "/termine?von=%s", startOfDay(a.Start).Format("2006-01-02"))
		return
	}
	if to := r.FormValue("back"); to == "kalender" {
		redirect(w, r, "/kalender?tag=%s&gespeichert=1", startOfDay(a.Start).Format("2006-01-02"))
		return
	}
	redirect(w, r, "/patient/%d#termine", a.PatientID)
}

func (s *Server) completeAppointment(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	a, err := s.st.Appointment(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if a.PatientID > 0 && !s.requirePatientAccess(w, r, a.PatientID) {
		return
	}
	if r.FormValue("complete") != "1" {
		http.Error(w, "Bitte die Durchführung ausdrücklich bestätigen", http.StatusBadRequest)
		return
	}
	if err := s.st.CompleteAppointment(r.Context(), id, true); err != nil {
		if r.FormValue("back") == "kalender" {
			redirect(w, r, "/kalender?tag=%s&termin=%d&fehler=%s", startOfDay(a.Start).Format("2006-01-02"), id, urlPathEscape(err.Error()))
			return
		}
		redirect(w, r, "/patient/%d?fehler=%s#termine", a.PatientID, urlPathEscape(err.Error()))
		return
	}
	if r.FormValue("back") == "kalender" {
		redirect(w, r, "/kalender?tag=%s&termin=%d&gespeichert=1", startOfDay(a.Start).Format("2006-01-02"), id)
		return
	}
	redirect(w, r, "/patient/%d#termine", a.PatientID)
}

func (s *Server) deleteAppointment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	a, err := s.st.Appointment(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if a.PatientID > 0 && !s.requirePatientAccess(w, r, a.PatientID) {
		return
	}
	day := startOfDay(a.Start).Format("2006-01-02")
	title := a.Title
	pid, err := s.st.DeleteAppointment(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r, "delete", "appointment", id, pid, auditDetail("Termin gelöscht: %s", title))
	if r.FormValue("back") == "kalender" && day != "" {
		redirect(w, r, "/kalender?tag=%s&gespeichert=1", day)
		return
	}
	redirect(w, r, "/patient/%d#termine", pid)
}

// ---------- Behandler ----------

func (s *Server) createTherapist(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	if name := formText(r, "name"); name != "" {
		if err := s.st.CreateTherapist(r.Context(), name); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	redirect(w, r, "/termine#behandler")
}

func (s *Server) updateTherapist(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	id, ok := pathID(r, "id")
	name := formText(r, "name")
	if !ok || name == "" {
		http.Error(w, "Name fehlt", http.StatusBadRequest)
		return
	}
	if err := s.st.UpdateTherapist(r.Context(), store.Therapist{ID: id, Name: name, Active: r.FormValue("active") == "1"}); err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, "/termine#behandler")
}

// ---------- Kalender-Abo ----------

// calURL: Abo-Adresse. Ohne PHYSIOBASE_PUBLIC_URL nur im lokalen Netz erreichbar.
func (s *Server) calURL(r *http.Request, token string) (string, bool) {
	base, public := s.cfg.PublicURL, true
	if base == "" {
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		base, public = scheme+"://"+r.Host, false
	}
	return base + "/kalender/" + token + ".ics", public
}

func webcal(u string) string {
	if i := strings.Index(u, "://"); i >= 0 {
		return "webcal" + u[i:]
	}
	return u
}

// calendarFeed ist öffentlich (Kalender-Apps können sich nicht anmelden) und nur über den
// geheimen Token erreichbar. Er enthält bewusst keine Diagnosen und keinen Patientennamen.
func (s *Server) calendarFeed(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	token := strings.TrimSuffix(r.PathValue("file"), ".ics")
	pid, err := s.st.PatientByCalToken(ctx, token)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			s.pause(500 * time.Millisecond) // Raten unattraktiv machen
			http.NotFound(w, r)
			return
		}
		s.fail(w, r, err)
		return
	}
	as, err := s.st.PatientAppointments(ctx, pid, time.Now().AddDate(0, 0, -90))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	host := "physiobase"
	if i := strings.LastIndex(s.cfg.SMTP.From, "@"); i >= 0 {
		host = s.cfg.SMTP.From[i+1:]
	}
	cal := ical.Calendar{Name: s.practice() + " – Termine", ProdID: "-//PhysioBase//Termine//DE"}
	for _, a := range as {
		var desc []string
		if a.TherapistName != "" {
			desc = append(desc, "Behandlung bei: "+a.TherapistName)
		}
		if a.Note != "" {
			desc = append(desc, "Hinweis: "+a.Note)
		}
		if a.Cancelled {
			desc = append(desc, "Dieser Termin wurde abgesagt.")
		}
		summary := a.Title + " – " + s.practice()
		if a.Cancelled {
			summary = "Abgesagt: " + summary
		}
		loc := a.Location
		if loc == "" {
			loc = s.address()
		}
		cal.Events = append(cal.Events, ical.Event{
			UID: a.UID + "@" + host, Start: a.Start, End: a.End(), Stamp: a.Updated, AllDay: a.AllDay,
			Summary: summary, Description: strings.Join(desc, "\n"), Location: loc,
			Sequence: a.Sequence, Cancelled: a.Cancelled,
		})
	}
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Content-Disposition", `inline; filename="termine.ics"`)
	w.Header().Set("Cache-Control", "private, max-age=900")
	w.Header().Set("X-Robots-Tag", "noindex")
	_, _ = w.Write(cal.Bytes())
}

// qrSVG zeichnet einen QR-Code als SVG (scharf in jeder Druckgröße).
func qrSVG(text string) ([]byte, error) {
	code, err := qr.Encode(text, qr.M)
	if err != nil {
		return nil, err
	}
	const quiet = 4
	n := code.Size + 2*quiet
	var b bytes.Buffer
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges">`, n, n)
	fmt.Fprintf(&b, `<rect width="%d" height="%d" fill="#fff"/><path fill="#000" d="`, n, n)
	for y := range code.Size {
		for x := range code.Size {
			if code.Black(x, y) {
				fmt.Fprintf(&b, "M%d %dh1v1h-1z", x+quiet, y+quiet)
			}
		}
	}
	b.WriteString(`"/></svg>`)
	return b.Bytes(), nil
}

func (s *Server) calendarQR(w http.ResponseWriter, r *http.Request) {
	pid, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	if !s.requirePatientAccess(w, r, pid) {
		return
	}
	tok, err := s.st.CalToken(r.Context(), pid)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	u, _ := s.calURL(r, tok)
	svg, err := qrSVG(webcal(u))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "private, no-store")
	_, _ = w.Write(svg) //nolint:gosec // G705: SVG wird hier aus dem QR-Raster erzeugt, kein Benutzertext
}

func (s *Server) rotateCalendar(w http.ResponseWriter, r *http.Request) {
	pid, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	if !s.requirePatientAccess(w, r, pid) {
		return
	}
	if _, err := s.st.RotateCalToken(r.Context(), pid); err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, "/patient/%d#termine", pid)
}

func (s *Server) printAppointments(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	pid, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	if !s.requirePatientAccess(w, r, pid) {
		return
	}
	p, err := s.st.Patient(ctx, pid)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	as, err := s.st.PatientAppointments(ctx, pid, startOfDay(time.Now()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	tok, err := s.st.CalToken(ctx, pid)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	u, public := s.calURL(r, tok)
	s.render(w, r, "appointments_print", http.StatusOK, map[string]any{
		"P": p, "Appts": as, "CalURL": u, "Public": public, "Address": s.address(), "Today": time.Now(),
	})
}

// patientAppointmentData für die Patientenseite.
func (s *Server) patientAppointmentData(r *http.Request, p store.Patient) (map[string]any, error) {
	ctx := r.Context()
	pid := p.ID
	all, err := s.st.PatientAppointments(ctx, pid, time.Time{})
	if err != nil {
		return nil, err
	}
	now := time.Now()
	var upcoming, past []store.Appointment
	for _, a := range all {
		if a.End().After(now) {
			upcoming = append(upcoming, a)
		} else {
			past = append(past, a)
		}
	}
	for i, j := 0, len(past)-1; i < j; i, j = i+1, j-1 { // vergangene: neueste zuerst
		past[i], past[j] = past[j], past[i]
	}
	therapists, err := s.st.Therapists(ctx, true)
	if err != nil {
		return nil, err
	}
	af := s.apptForm(therapists)
	af.Lang = requestLanguage(r)
	af.Patient = p
	af.Payer = patientPayerLabel(p)
	if metaJSON, tts, _ := s.buildLicenceBookingMeta(ctx); metaJSON != "" {
		af.LicenceMetaJSON = metaJSON
		seenType := map[string]bool{}
		for _, t := range af.Types {
			seenType[strings.ToLower(t)] = true
		}
		for _, tt := range tts {
			if !seenType[strings.ToLower(tt.Name)] {
				af.Types = append(af.Types, tt.Name)
				seenType[strings.ToLower(tt.Name)] = true
			}
		}
	}
	if u, ok := currentUser(r); ok && u.TherapistID > 0 {
		af.TherapistID = u.TherapistID
	}
	af.Prescriptions, err = s.st.PrescriptionOptions(ctx, pid)
	if err != nil {
		return nil, err
	}
	for _, raw := range r.URL.Query()["massnahme"] {
		if id, err := strconv.ParseInt(raw, 10, 64); err == nil && id > 0 {
			af.MeasureIDs = append(af.MeasureIDs, id)
		}
	}
	if id, ok := formID(r, "rezept"); ok {
		for _, rx := range af.Prescriptions {
			if rx.ID == id {
				af.PrescriptionID = id
				af.AutoOpen = true
				if title := prescriptionAppointmentTitle(rx); title != "" {
					af.Type = title
				}
				af.Duration = inferMeasureDuration(rx.Measures, af.Duration)
				af.Payer = prescriptionPayerLabel(rx, p)
				if rx.HouseVisit {
					if p.Address != "" {
						af.Location = p.Address + " (Hausbesuch)"
					} else {
						af.Location = "Hausbesuch"
					}
				}
				if tid, err := s.st.LastTherapistForPrescription(ctx, rx.ID); err == nil && tid > 0 {
					af.TherapistID = tid
				} else if tid, err := s.st.LastTherapistForPatient(ctx, pid); err == nil && tid > 0 {
					af.TherapistID = tid
				}
				if len(af.MeasureIDs) == 0 {
					for _, m := range rx.Measures {
						af.MeasureIDs = append(af.MeasureIDs, m.ID)
					}
				}
				break
			}
		}
	}
	tok, err := s.st.CalToken(ctx, pid)
	if err != nil {
		return nil, err
	}
	u, public := s.calURL(r, tok)
	return map[string]any{
		"Upcoming": upcoming, "Past": past, "Therapists": therapists, "AF": af,
		// webcal:// kennt html/template nicht als sicheres Schema; die Adresse bauen wir selbst.
		"CalURL": u, "Webcal": template.URL(webcal(u)), "CalPublic": public, "Address": s.address(), //nolint:gosec // G203
	}, nil
}
