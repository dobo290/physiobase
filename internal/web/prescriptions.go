package web

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"forge.gpl-nas.de/physiobase/internal/store"
)

// Welche Berufsgruppen eine Praxis anbietet, steht in den Einstellungen.
const prescriptionProfessionsKey = "prescription.professions"

// prescriptionProfessions liefert die freigeschalteten Berufsgruppen in fester
// Reihenfolge. Ist nichts gespeichert, bleibt es bei Physiotherapie.
func (s *Server) prescriptionProfessions(ctx context.Context) ([]store.Profession, error) {
	raw, err := s.st.Setting(ctx, prescriptionProfessionsKey)
	if err != nil {
		return nil, err
	}
	enabled := map[string]bool{}
	for _, id := range strings.Split(raw, ",") {
		if id = strings.TrimSpace(id); id != "" {
			enabled[id] = true
		}
	}
	if len(enabled) == 0 {
		enabled[store.Professions[0].ID] = true
	}
	var out []store.Profession
	for _, prof := range store.Professions {
		if enabled[prof.ID] {
			out = append(out, prof)
		}
	}
	if len(out) == 0 {
		out = append(out, store.Professions[0])
	}
	return out, nil
}

func parseMoneyCents(raw string) (int64, error) {
	s := strings.TrimSpace(strings.ReplaceAll(raw, "€", ""))
	s = strings.ReplaceAll(s, " ", "")
	if s == "" {
		return 0, nil
	}
	if strings.Contains(s, ",") {
		s = strings.ReplaceAll(s, ".", "")
		s = strings.Replace(s, ",", ".", 1)
	}
	parts := strings.Split(s, ".")
	if len(parts) > 2 || parts[0] == "" {
		return 0, errors.New("betrag ungültig; Beispiel: 32,50")
	}
	euros, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || euros < 0 || euros > 1_000_000 {
		return 0, errors.New("betrag ungültig; maximal 1.000.000,00 EUR")
	}
	cents := int64(0)
	if len(parts) == 2 {
		fraction := parts[1]
		if len(fraction) > 2 || fraction == "" {
			return 0, errors.New("betrag ungültig; Beispiel: 32,50")
		}
		if len(fraction) == 1 {
			fraction += "0"
		}
		cents, err = strconv.ParseInt(fraction, 10, 64)
		if err != nil {
			return 0, errors.New("betrag ungültig; Beispiel: 32,50")
		}
	}
	return euros*100 + cents, nil
}

func parseMeasures(r *http.Request, prefix, kind string) ([]store.PrescriptionMeasure, error) {
	names := r.Form[prefix+"name"]
	ids := r.Form[prefix+"id"]
	var out []store.PrescriptionMeasure
	for i, name := range names {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		get := func(key string) string {
			values := r.Form[prefix+key]
			if i >= len(values) {
				return ""
			}
			return strings.TrimSpace(values[i])
		}
		measureUnits := 0
		if raw := get("units"); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 0 || n > 500 {
				return nil, errors.New("einheiten müssen zwischen 0 und 500 liegen")
			}
			measureUnits = n
		}
		price, err := parseMoneyCents(get("price"))
		if err != nil {
			return nil, err
		}
		copay, err := parseMoneyCents(get("copay"))
		if err != nil {
			return nil, err
		}
		measureID := int64(0)
		if i < len(ids) {
			measureID, _ = strconv.ParseInt(ids[i], 10, 64)
		}
		out = append(out, store.PrescriptionMeasure{
			ID: measureID, Position: i, Name: name, Code: get("code"),
			Kind: kind, FindingNotes: get("finding_notes"),
			Units: measureUnits, UnitPriceCents: price, CopayCents: copay,
			PriceSource: get("source"), PriceValidFrom: get("valid_from"),
		})
	}
	return out, nil
}

func prescriptionForm(r *http.Request) (store.Prescription, error) {
	kind := formText(r, "kind")
	if kind != "gkv" && kind != "private" && kind != "free" {
		return store.Prescription{}, errors.New("bitte GKV, Privat- oder freie Verordnung wählen")
	}
	profession := formText(r, "profession")
	if profession == "" {
		profession = "physiotherapy"
	}
	if !store.KnownProfession(profession) {
		return store.Prescription{}, errors.New("bitte eine Berufsgruppe wählen")
	}
	date := formText(r, "prescription_date")
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return store.Prescription{}, errors.New("bitte ein gültiges Verordnungsdatum angeben")
	}
	// Die Blankoverordnung gibt es nur in der Physiotherapie; bei der freien
	// Verordnung bleibt der Haken, um Einheiten offen zu lassen.
	blanko := r.FormValue("blanko") == "1" && (kind == "free" || profession == "physiotherapy")
	units, err := strconv.Atoi(formText(r, "prescribed_units"))
	if kind == "free" {
		if err != nil || units < 0 || units > 500 {
			return store.Prescription{}, errors.New("die Einheitenzahl muss zwischen 0 und 500 liegen")
		}
	} else if !blanko && (err != nil || units < 1 || units > 500) {
		return store.Prescription{}, errors.New("die verordnete Einheitenzahl muss zwischen 1 und 500 liegen")
	}
	fee, err := parseMoneyCents(formText(r, "prescription_fee"))
	if err != nil {
		return store.Prescription{}, err
	}
	p := store.Prescription{
		Kind: kind, Profession: profession, Date: date, Blanko: blanko, PrescribedUnits: units, ValidUntil: formText(r, "valid_until"),
		Urgent: r.FormValue("urgent") == "1", DoctorName: formText(r, "doctor_name"),
		DoctorPractice: formText(r, "doctor_practice"), DoctorLANR: formText(r, "doctor_lanr"), DoctorBSNR: formText(r, "doctor_bsnr"),
		InsurerName: formText(r, "insurer_name"), InsuredNumber: formText(r, "insured_number"), InsuredStatus: formText(r, "insured_status"),
		Diagnosis: formText(r, "diagnosis"), ICD10: formText(r, "icd10"), DiagnosisGroup: formText(r, "diagnosis_group"),
		LeadingSymptom: formText(r, "leading_symptom"), TherapyFrequency: formText(r, "therapy_frequency"),
		HouseVisit:      r.FormValue("house_visit") == "1",
		ReportRequested: r.FormValue("report_requested") == "1", TherapyGoal: formText(r, "therapy_goal"),
		MedicalNotes: formText(r, "medical_notes"), CopayExempt: r.FormValue("copay_exempt") == "1",
		PrescriptionFeeCents: fee,
	}
	if p.Kind != "gkv" || p.CopayExempt {
		p.PrescriptionFeeCents = 0
	}
	if p.Kind == "gkv" {
		p.ValidUntil = "" // GKV-Frist für den Behandlungsbeginn wird aus Datum/Dringlichkeit berechnet.
	}
	if p.Kind == "free" {
		// Freie Verordnung: keine Rezeptgebühr, keine Zuzahlung, keine GKV-Frist.
		p.PrescriptionFeeCents, p.CopayExempt, p.Urgent = 0, false, false
	}
	treatmentMeasures, err := parseMeasures(r, "measure_", "treatment")
	if err != nil {
		return store.Prescription{}, err
	}
	diagnosticMeasures, err := parseMeasures(r, "diag_measure_", "diagnostic")
	if err != nil {
		return store.Prescription{}, err
	}
	p.Measures = treatmentMeasures
	p.DiagnosticMeasures = diagnosticMeasures
	if len(p.Measures) == 0 && len(p.DiagnosticMeasures) == 0 {
		return store.Prescription{}, errors.New("bitte mindestens eine Maßnahme angeben")
	}
	if previous, ok := formID(r, "previous_id"); ok {
		p.PreviousID = previous
	}
	return p, nil
}

func prescriptionStartBy(p store.Prescription) string {
	date, err := time.Parse("2006-01-02", p.Date)
	if err != nil {
		return ""
	}
	days := 28
	if p.Urgent {
		days = 14
	}
	return date.AddDate(0, 0, days).Format("2006-01-02")
}

func (s *Server) newPrescriptionForm(w http.ResponseWriter, r *http.Request) {
	patientID, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	if !s.requirePatientAccess(w, r, patientID) {
		return
	}
	p, err := s.st.Patient(r.Context(), patientID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	profession := r.URL.Query().Get("profession")
	if profession == "" {
		profession = "physiotherapy"
	}
	if !store.KnownProfession(profession) {
		profession = "physiotherapy"
	}
	kind := "gkv"
	if r.URL.Query().Get("kind") == "free" {
		kind = "free"
	}
	previousID, _ := strconv.ParseInt(r.URL.Query().Get("folgerezept"), 10, 64)
	today := time.Now().Format("2006-01-02")
	defaultFee := int64(1000)
	if rule, err := s.st.CopayRuleOn(r.Context(), today); err == nil {
		defaultFee = rule.PrescriptionFeeCents
	}
	rx := store.Prescription{
		PatientID: patientID, Kind: kind, Profession: profession, Status: "open", Date: today,
		PrescribedUnits: 6, PrescriptionFeeCents: defaultFee, PreviousID: previousID,
		Measures: []store.PrescriptionMeasure{{}},
	}
	if previousID > 0 {
		if old, err := s.st.Prescription(r.Context(), previousID); err == nil && old.PatientID == patientID {
			rx.Kind, rx.Profession = old.Kind, old.Profession
		}
	}
	previous, err := s.st.Prescriptions(r.Context(), patientID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	professions, err := s.prescriptionProfessions(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	cat := s.effectiveCatalog(r.Context(), rx.Profession, rx.Date)
	privTariff, privRates := s.effectivePrivateRates(r.Context(), rx.Profession, rx.Date)
	s.render(w, r, "prescription", http.StatusOK, map[string]any{
		"P": p, "RX": rx, "New": true, "Previous": previous, "Catalog": cat.Rates,
		"BefundCatalog": cat.Diagnostics, "Professions": professions,
		"PrivateTariff": privTariff, "PrivateRates": privRates,
		"TariffSource": cat.Source, "TariffURL": cat.URL, "TariffValidFrom": cat.ValidFrom,
		"StartBy": prescriptionStartBy(rx), "Error": r.URL.Query().Get("fehler"),
	})
}

func (s *Server) createPrescription(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	patientID, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	if !s.requirePatientAccess(w, r, patientID) {
		return
	}
	p, err := prescriptionForm(r)
	if err != nil {
		redirect(w, r, "/patient/%d/rezept/neu?fehler=%s", patientID, urlPathEscape(err.Error()))
		return
	}
	p.PatientID = patientID
	if _, err := s.st.Patient(r.Context(), patientID); err != nil {
		s.fail(w, r, err)
		return
	}
	id, err := s.st.CreatePrescription(r.Context(), p)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r, "create", "prescription", id, patientID, auditDetail("Verordnung angelegt (%s, %s)", p.Kind, p.Date))
	redirect(w, r, "/rezept/%d", id)
}

func (s *Server) showPrescription(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	s.renderPrescription(w, r, id, http.StatusOK, r.URL.Query().Get("fehler"))
}

func (s *Server) renderPrescription(w http.ResponseWriter, r *http.Request, id int64, status int, errMsg string) {
	rx, err := s.st.Prescription(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !s.requirePatientAccess(w, r, rx.PatientID) {
		return
	}
	p, err := s.st.Patient(r.Context(), rx.PatientID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	previous, err := s.st.Prescriptions(r.Context(), p.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	professions, err := s.prescriptionProfessions(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	cat := s.effectiveCatalog(r.Context(), rx.Profession, rx.Date)
	privTariff, privRates := s.effectivePrivateRates(r.Context(), rx.Profession, rx.Date)
	billing, err := s.st.PrescriptionBilling(r.Context(), rx.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, "prescription", status, map[string]any{
		"P": p, "RX": rx, "New": false, "Previous": previous, "Catalog": cat.Rates,
		"BefundCatalog": cat.Diagnostics, "Professions": professions,
		"PrivateTariff": privTariff, "PrivateRates": privRates,
		"Billing": billing, "DefaultPayer": prescriptionPayerLabel(rx, p),
		"Today":        time.Now().Format("2006-01-02"),
		"TariffSource": cat.Source, "TariffURL": cat.URL, "TariffValidFrom": cat.ValidFrom,
		"StartBy": prescriptionStartBy(rx), "Error": errMsg,
		"Saved": status == http.StatusOK && r.URL.Query().Get("gespeichert") == "1",
	})
}

func (s *Server) updatePrescription(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	old, err := s.st.Prescription(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !s.requirePatientAccess(w, r, old.PatientID) {
		return
	}
	p, err := prescriptionForm(r)
	if err != nil {
		redirect(w, r, "/rezept/%d?fehler=%s", id, urlPathEscape(err.Error()))
		return
	}
	p.ID, p.PatientID, p.Version = id, old.PatientID, formVersion(r)
	if err := s.st.UpdatePrescription(r.Context(), p); err != nil {
		if errors.Is(err, store.ErrVersionConflict) {
			s.renderPrescription(w, r, id, http.StatusConflict, conflictMessage)
			return
		}
		redirect(w, r, "/rezept/%d?fehler=%s", id, urlPathEscape(err.Error()))
		return
	}
	s.audit(r, "update", "prescription", id, old.PatientID, "Verordnung bearbeitet")
	redirect(w, r, "/rezept/%d", id)
}

func (s *Server) adminDeletePrescription(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	var detail string
	var pid int64
	if rx, err := s.st.Prescription(r.Context(), id); err == nil {
		pid = rx.PatientID
		detail = auditDetail("Verordnung #%d gelöscht (%s, %s, %d Einheiten, %d Maßnahmen)",
			rx.ID, rx.Kind, rx.Date, rx.PrescribedUnits, len(rx.Measures)+len(rx.DiagnosticMeasures))
	}
	// Verordnungen sind Teil der Patientenakte und unterliegen derselben Frist.
	if pid > 0 {
		if s.retentionBlocked(w, r, pid, "Die Verordnung") {
			return
		}
	}
	if err := s.st.DeletePrescriptionAudited(r.Context(), id, s.cfg.RetentionYears, false,
		s.auditEntry(r, "delete", "prescription", id, pid, detail)); err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, "/admin/patienten")
}

func (s *Server) closePrescription(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	rx, err := s.st.Prescription(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !s.requirePatientAccess(w, r, rx.PatientID) {
		return
	}
	if rx.PlannedUnits > 0 && r.FormValue("confirm_planned") != "1" {
		redirect(w, r, "/rezept/%d?fehler=%s", id, urlPathEscape("Es gibt noch geplante Termine. Bitte bestätigen, dass sie nicht mehr über diese Verordnung laufen sollen."))
		return
	}
	if err := s.st.ClosePrescription(r.Context(), id, formText(r, "closure_reason")); err != nil {
		redirect(w, r, "/rezept/%d?fehler=%s", id, urlPathEscape(err.Error()))
		return
	}
	s.audit(r, "close", "prescription", id, rx.PatientID,
		auditDetail("Verordnung abgeschlossen (%d von %d Einheiten genutzt): %s",
			rx.CompletedUnits, rx.PrescribedUnits, formText(r, "closure_reason")))
	redirect(w, r, "/rezept/%d", id)
}
