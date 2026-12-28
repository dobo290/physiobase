package web

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"forge.gpl-nas.de/physiobase/internal/store"
)

// TA1 v21 §5.5.3.3: local preview of a standard outpatient case, not an
// interchange. Do not invent missing contractual or routing identifiers.
type (
	dtaProfile struct{ Group, Tariff, Kind, Symptoms, Frequency string }
	dtaPreview struct {
		Problems []string
		Segments []string
	}
)

var (
	dtaID        = regexp.MustCompile("^[0-9]{9}$")
	dtaTariff    = regexp.MustCompile("^[0-9]{2}[A-Z0-9]{3}$")
	dtaCode      = regexp.MustCompile("^[A-Z0-9]{1,5}$")
	dtaDiagnosis = regexp.MustCompile("^[A-Z0-9]{1,4}$")
	dtaICD       = regexp.MustCompile("^[A-Z][0-9]{2}([.][0-9]{1,2})?$")
	dtaSymptoms  = regexp.MustCompile("^[01]{3}0$")
	dtaNumber    = regexp.MustCompile("^[A-Z][0-9]{9}$")
)

func dtaAmount(cents int64) string { return fmt.Sprintf("%d,%02d", cents/100, cents%100) }
func dtaFlag(b bool) string {
	if b {
		return "1"
	}
	return ""
}

func prepareDTA(b store.PrescriptionBilling, p dtaProfile, now time.Time) dtaPreview {
	var out dtaPreview
	check := func(ok bool, msg string) {
		if !ok {
			out.Problems = append(out.Problems, msg)
		}
	}
	rx := b.Prescription
	check(rx.Kind == "gkv" && !rx.Blanko, "Nur reguläre GKV-Verordnungen ohne Blankoverordnung.")
	check(now.Format(time.DateOnly) >= "2025-10-01" && now.Format(time.DateOnly) < "2027-02-01", "Außerhalb des unterstützten Prüfzeitraums für TA 21. Versionswechsel prüfen.")
	check(rx.Status == "closed", "Verordnung noch nicht abgeschlossen.")
	check(dtaNumber.MatchString(rx.InsuredNumber) && rx.InsuredStatus != "" && rx.InsurerName != "", "Kasse, Versichertennummer oder Versichertenstatus fehlt bzw. ist ungültig.")
	check(dtaID.MatchString(rx.DoctorBSNR) && dtaID.MatchString(rx.DoctorLANR), "Neunstellige BSNR und LANR erforderlich.")
	check(dtaDiagnosis.MatchString(rx.DiagnosisGroup) && dtaICD.MatchString(rx.ICD10), "Diagnosegruppe oder ICD-10 für diesen Standardfall ungültig.")
	date, err := time.Parse(time.DateOnly, rx.Date)
	check(err == nil && !date.IsZero() && rx.Date <= now.Format(time.DateOnly), "Verordnungsdatum ungültig.")
	area := map[string]string{"physiotherapy": "1", "speech-language-pathology": "3", "occupational-therapy": "4"}[rx.Profession]
	check(area == "1" && p.Group == "22" || area == "3" && (p.Group == "23" || p.Group == "24" || p.Group == "25") || area == "4" && p.Group == "26", "Abrechnungscode passt nicht zum Heilmittelbereich.")
	check(dtaTariff.MatchString(p.Tariff), "Vertragliches Tarifkennzeichen (5 Stellen) erforderlich.")
	check(p.Kind == "03" || p.Kind == "04", "Verordnungsart 03 oder 04 erforderlich.")
	check(dtaSymptoms.MatchString(p.Symptoms), "Leitsymptomatik als vierstellige Bitfolge angeben; individuelle Freitexte werden nicht unterstützt.")
	check(len(p.Frequency) == 1 && p.Frequency[0] >= '1' && p.Frequency[0] <= '9', "Höchste verordnete Therapiefrequenz (1–9) erforderlich.")
	check(len(b.CompletedAppointments) > 0, "Keine durchgeführten Termine.")
	var gross, co int64
	for _, a := range b.CompletedAppointments {
		day := a.Start.Local()
		if a.Cancelled || a.CompletedAt.IsZero() || day.Format(time.DateOnly) < rx.Date || day.After(now) || a.PrescriptionID != rx.ID || a.PatientID != rx.PatientID || len(a.Measures) == 0 {
			check(false, fmt.Sprintf("Termin #%d: Zuordnung, Datum oder Positionsdaten ungültig.", a.ID))
			continue
		}
		var subtotal int64
		for _, m := range a.Measures {
			if !dtaCode.MatchString(m.Code) || m.Units < 1 || m.Units > 9999 || m.UnitPriceCents <= 0 || m.UnitPriceCents > 9999999999 || m.UnitCopayCents < 0 || m.UnitCopayCents > m.UnitPriceCents {
				check(false, fmt.Sprintf("Termin #%d: Positionsnummer, Menge oder Preis ungültig.", a.ID))
				continue
			}
			subtotal += int64(m.Units) * m.UnitPriceCents
			seg := fmt.Sprintf("EHE+%s:%s+%s+%d,00+%s+%s", p.Group, p.Tariff, m.Code, m.Units, dtaAmount(m.UnitPriceCents), day.Format("20060102"))
			if !rx.CopayExempt {
				co += int64(m.Units) * m.UnitCopayCents
				seg += "+" + dtaAmount(m.UnitCopayCents)
			}
			out.Segments = append(out.Segments, seg+"'")
		}
		check(subtotal == a.ChargeCents, fmt.Sprintf("Termin #%d: Preis weicht vom gespeicherten Betrag ab.", a.ID))
		gross += subtotal
	}
	check(gross == b.ActualGrossCents && gross > 0 && gross <= 9999999999, "Bruttosumme nicht plausibel.")
	check(co == b.ActualCopayUnitsCents && b.FixedFeeCents >= 0 && b.FixedFeeCents <= gross-co && b.TotalCopayCents == co+b.FixedFeeCents && (!rx.CopayExempt || b.TotalCopayCents == 0), "Zuzahlung widerspricht den gespeicherten Einzelbeträgen oder übersteigt den Bruttowert.")
	if inv := b.LatestInvoice; inv != nil {
		check(inv.GrossCents == gross && inv.CopayCents == b.TotalCopayCents, "Rechnungssummen weichen von den erbrachten Leistungen ab.")
	}
	if len(out.Problems) > 0 {
		out.Segments = nil
		return out
	}
	copay := "3"
	if rx.CopayExempt {
		copay = "1"
	}
	urgent := "0"
	if rx.Urgent {
		urgent = "1"
	}
	zhe := []string{"ZHE", rx.DoctorBSNR, rx.DoctorLANR, date.Format("20060102"), copay, rx.DiagnosisGroup, p.Kind, "", "", "", "", dtaFlag(rx.ReportRequested), dtaFlag(rx.HouseVisit), p.Symptoms, "", urgent, area, p.Frequency}
	bes := "BES+" + dtaAmount(gross)
	if !rx.CopayExempt {
		bes += "+" + dtaAmount(b.TotalCopayCents) + "+" + dtaAmount(co) + "+" + dtaAmount(b.FixedFeeCents)
	}
	out.Segments = append(out.Segments, strings.Join(zhe, "+")+"'", "DIA+"+rx.ICD10+"'", bes+"'")
	return out
}

func (s *Server) dtaPage(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok || s.cfg.Demo {
		http.NotFound(w, r)
		return
	}
	b, err := s.st.PrescriptionBilling(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if b.Prescription.Kind != "gkv" {
		http.NotFound(w, r)
		return
	}
	if !s.requirePatientAccess(w, r, b.Prescription.PatientID) {
		return
	}
	data := map[string]any{"RX": b.Prescription, "Billing": b}
	if r.Method == http.MethodPost {
		if !limitForm(w, r) {
			return
		}
		profile := dtaProfile{Group: r.PostFormValue("gruppe"), Tariff: r.PostFormValue("tarif"), Kind: r.PostFormValue("art"), Symptoms: r.PostFormValue("symptome"), Frequency: r.PostFormValue("frequenz")}
		data["Profile"] = profile
		data["Result"] = prepareDTA(b, profile, s.now())
	}
	s.audit(r, "read", "dta_preview", id, b.Prescription.PatientID, "Lokale GKV-Vorprüfung")
	s.render(w, r, "dta", http.StatusOK, data)
}
