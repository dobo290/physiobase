package web

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"forge.gpl-nas.de/physiobase/internal/store"
)

// TA1 v21/v22 (§ 302 SGB V): local preview and test-file generator for a
// standard outpatient case. Intentionally unsigned and NOT suitable for live
// GKV submission (requires ITSG X.509 certificate, PKCS#7/CMS encryption,
// official Kostenträgerdatei routing, and Datenannahmestelle acceptance test).
type (
	dtaProfile struct {
		Group          string
		Tariff         string
		Kind           string
		Symptoms       string
		Frequency      string
		SenderIK       string
		RecipientIK    string
		InsurerIK      string
		RecipientEmail string
		TAVersion      string // "21" (bis 31.01.2027) oder "22" (Vorbereitung ab 01.02.2027)
	}
	dtaPreview struct {
		Problems  []string
		Segments  []string // vollständige lokale EDIFACT-Nachrichtenhülle (UNB..UNZ)
		BodyCount int      // Anzahl Nutzdatensegmente (UNH..UNT)
		OrderText string   // lokale .auf-Auftragsdatei-Vorschau (unsigniert)
		TAVersion string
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

// validIK prüft ein 9-stelliges Institutionskennzeichen inkl. Prüfziffer nach § 293 SGB V
// (Modulo-10 mit Gewichtung 1,2,1,2,1,2 von rechts nach links über Stellen 3–8; Prüfziffer = Summe mod 10).
func validIK(ik string) bool {
	if !dtaID.MatchString(ik) {
		return false
	}
	sum := 0
	weights := [6]int{2, 1, 2, 1, 2, 1} // für Indizes 2..7 (Stellen 3..8)
	for i := range 6 {
		d := int(ik[2+i] - '0')
		p := d * weights[i]
		if p >= 10 {
			p = p/10 + p%10
		}
		sum += p
	}
	check := sum % 10
	return int(ik[8]-'0') == check
}

func dtaSanitize(s string) string {
	r := strings.NewReplacer("'", " ", "+", " ", ":", " ", "?", " ", "\r", " ", "\n", " ")
	return strings.TrimSpace(r.Replace(s))
}

func prepareDTA(b store.PrescriptionBilling, p dtaProfile, now time.Time) dtaPreview {
	if p.TAVersion == "" {
		p.TAVersion = "21"
	}
	out := dtaPreview{TAVersion: p.TAVersion}
	check := func(ok bool, msg string) {
		if !ok {
			out.Problems = append(out.Problems, msg)
		}
	}
	rx := b.Prescription
	today := now.Format(time.DateOnly)
	check(rx.Kind == "gkv" && !rx.Blanko, "Nur reguläre GKV-Verordnungen ohne Blankoverordnung.")
	switch p.TAVersion {
	case "21":
		check(today >= "2025-10-01" && today < "2027-05-01", "Außerhalb des unterstützten Gültigkeitszeitraums für TA 21 (inkl. Übergangsfrist bis 30.04.2027). Auf TA 22 wechseln.")
	case "22":
		// Vorbereitungsmodus für TA 22 (gültig ab 01.02.2027).
	default:
		check(false, "TA-Version muss 21 oder 22 sein.")
	}
	if p.SenderIK != "" {
		check(validIK(p.SenderIK), "Praxis-IK (Absender) ist ungültig (9 Ziffern + Prüfziffer nach § 293 SGB V).")
	}
	if p.RecipientIK != "" {
		check(validIK(p.RecipientIK), "Datenannahmestellen-IK (Empfänger) ist ungültig (9 Ziffern + Prüfziffer nach § 293 SGB V).")
	}
	if p.InsurerIK != "" {
		check(validIK(p.InsurerIK), "Kostenträger-IK ist ungültig (9 Ziffern + Prüfziffer nach § 293 SGB V).")
	}
	check(rx.Status == "closed", "Verordnung noch nicht abgeschlossen.")
	check(dtaNumber.MatchString(rx.InsuredNumber) && rx.InsuredStatus != "" && rx.InsurerName != "", "Kasse, Versichertennummer oder Versichertenstatus fehlt bzw. ist ungültig.")
	check(dtaID.MatchString(rx.DoctorBSNR) && dtaID.MatchString(rx.DoctorLANR), "Neunstellige BSNR und LANR erforderlich.")
	check(dtaDiagnosis.MatchString(rx.DiagnosisGroup) && dtaICD.MatchString(rx.ICD10), "Diagnosegruppe oder ICD-10 für diesen Standardfall ungültig.")
	date, err := time.Parse(time.DateOnly, rx.Date)
	check(err == nil && !date.IsZero() && rx.Date <= today, "Verordnungsdatum ungültig.")
	area := map[string]string{"physiotherapy": "1", "speech-language-pathology": "3", "occupational-therapy": "4"}[rx.Profession]
	check(area == "1" && p.Group == "22" || area == "3" && (p.Group == "23" || p.Group == "24" || p.Group == "25") || area == "4" && p.Group == "26", "Abrechnungscode passt nicht zum Heilmittelbereich.")
	check(dtaTariff.MatchString(p.Tariff), "Vertragliches Tarifkennzeichen (5 Stellen) erforderlich.")
	check(p.Kind == "03" || p.Kind == "04", "Verordnungsart 03 oder 04 erforderlich.")
	check(dtaSymptoms.MatchString(p.Symptoms), "Leitsymptomatik als vierstellige Bitfolge angeben; individuelle Freitexte werden nicht unterstützt.")
	check(len(p.Frequency) == 1 && p.Frequency[0] >= '1' && p.Frequency[0] <= '9', "Höchste verordnete Therapiefrequenz (1–9) erforderlich.")
	check(len(b.CompletedAppointments) > 0, "Keine durchgeführten Termine.")

	var eheSegs []string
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
			eheSegs = append(eheSegs, seg+"'")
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
		return out
	}

	sender := p.SenderIK
	if sender == "" {
		sender = "000000000"
	}
	recipient := p.RecipientIK
	if recipient == "" {
		recipient = "000000000"
	}
	insurer := p.InsurerIK
	if insurer == "" {
		insurer = "000000000"
	}
	ref := fmt.Sprintf("%05d", rx.ID%100000)
	dateYMD := now.Format("20060102")
	timeHM := now.Format("1504")
	invNo := fmt.Sprintf("PRUEF-%d", rx.ID)
	if b.LatestInvoice != nil && strings.TrimSpace(b.LatestInvoice.InvoiceNumber) != "" {
		invNo = dtaSanitize(b.LatestInvoice.InvoiceNumber)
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

	// Nachrichtensegmente (UNH..UNT) für lokale SLLA-B-Vorschau.
	body := []string{
		fmt.Sprintf("UNH+%s+SLGA:%s:0:0'", ref, p.TAVersion),
		fmt.Sprintf("FKT+01++%s+%s+%s'", sender, insurer, recipient),
		fmt.Sprintf("REC+%s:0+%s+1'", invNo, dateYMD),
		fmt.Sprintf("INV+%s+%s++%s'", rx.InsuredNumber, rx.InsuredStatus, dtaSanitize(rx.InsurerName)),
		fmt.Sprintf("NAD+%s'", dtaSanitize(rx.InsurerName)),
	}
	body = append(body, eheSegs...)
	body = append(body, strings.Join(zhe, "+")+"'", "DIA+"+rx.ICD10+"'", bes+"'")
	// UNT zählt alle Segmente inkl. UNH und UNT selbst.
	out.BodyCount = len(body) + 1
	body = append(body, fmt.Sprintf("UNT+%d+%s'", out.BodyCount, ref))

	// Austauschhülle (UNB..UNZ) – Kennzeichnung als Testdatei ("T" im UNB-Testindikator).
	logicalName := fmt.Sprintf("ESLA%04d", rx.ID%10000)
	unb := fmt.Sprintf("UNB+UNOC:3+%s+%s+%s:%s+%s+B+%s+2'", sender, recipient, dateYMD, timeHM, ref, logicalName)
	unz := fmt.Sprintf("UNZ+1+%s'", ref)
	out.Segments = append([]string{unb}, body...)
	out.Segments = append(out.Segments, unz)

	// Lokale .auf-Auftragsdatei-Vorschau (nur Dokumentation, unsigniert, nicht versandfähig).
	rawLen := len(strings.Join(out.Segments, "\n"))
	recipientMail := dtaSanitize(p.RecipientEmail)
	if recipientMail == "" {
		recipientMail = "(nicht hinterlegt)"
	}
	out.OrderText = strings.Join([]string{
		"=== LOKALE AUFTRAGSDATEI-VORSCHAU (.auf) – UNSIGNIERT / NICHT VERSANDFÄHIG ===",
		"Verfahrenskennung : ESLA (TA " + p.TAVersion + ", Testindikator T)",
		"Dateiname         : " + logicalName,
		"Absender-IK       : " + sender,
		"Empfänger-IK      : " + recipient,
		"Kostenträger-IK   : " + insurer,
		"Ziel-E-Mail       : " + recipientMail,
		"Erstelldatum      : " + now.Format("02.01.2006 15:04"),
		fmt.Sprintf("Dateigröße (roh)  : %d Bytes (%d EDIFACT-Segmente)", rawLen, len(out.Segments)),
		"Rechnung / Brutto : " + invNo + " / " + dtaAmount(gross) + " EUR (Zuzahlung " + dtaAmount(b.TotalCopayCents) + " EUR)",
		"Signatur/Verschl. : FEHLT (kein ITSG-Zertifikat, kein PKCS#7/CMS)",
		"Annahmetest       : NICHT DURCHGEFÜHRT – nicht an Krankenkassen senden!",
	}, "\n")
	return out
}

func (s *Server) dtaProfileFromRequest(r *http.Request) dtaProfile {
	defSender := strings.TrimSpace(s.rawText("practice_ik"))
	defRecipient := strings.TrimSpace(s.rawText("practice_dta_recipient_ik"))
	defMail := strings.TrimSpace(s.rawText("practice_dta_email"))
	defTA := strings.TrimSpace(s.rawText("practice_dta_ta_version"))
	if defTA != "22" {
		defTA = "21"
	}
	if r.Method != http.MethodPost {
		return dtaProfile{
			SenderIK:       defSender,
			RecipientIK:    defRecipient,
			RecipientEmail: defMail,
			TAVersion:      defTA,
		}
	}
	ta := strings.TrimSpace(r.PostFormValue("ta_version"))
	if ta == "" {
		ta = defTA
	}
	return dtaProfile{
		Group:          strings.TrimSpace(r.PostFormValue("gruppe")),
		Tariff:         strings.ToUpper(strings.TrimSpace(r.PostFormValue("tarif"))),
		Kind:           strings.TrimSpace(r.PostFormValue("art")),
		Symptoms:       strings.TrimSpace(r.PostFormValue("symptome")),
		Frequency:      strings.TrimSpace(r.PostFormValue("frequenz")),
		SenderIK:       strings.TrimSpace(r.PostFormValue("sender_ik")),
		RecipientIK:    strings.TrimSpace(r.PostFormValue("recipient_ik")),
		InsurerIK:      strings.TrimSpace(r.PostFormValue("insurer_ik")),
		RecipientEmail: strings.TrimSpace(r.PostFormValue("recipient_email")),
		TAVersion:      ta,
	}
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
	profile := s.dtaProfileFromRequest(r)
	data := map[string]any{"RX": b.Prescription, "Billing": b, "Profile": profile}
	if r.Method == http.MethodPost {
		if !limitForm(w, r) {
			return
		}
		profile = s.dtaProfileFromRequest(r)
		res := prepareDTA(b, profile, s.now())
		data["Profile"] = profile
		data["Result"] = res

		if dl := r.PostFormValue("download"); (dl == "edifact" || dl == "auf") && len(res.Problems) == 0 {
			var content, filename string
			if dl == "edifact" {
				content = strings.Join(res.Segments, "\n") + "\n"
				filename = fmt.Sprintf("PRUEFDATEI-NICHT-VERSENDEN-rezept-%d-ta%s.txt", id, res.TAVersion)
			} else {
				content = res.OrderText + "\n"
				filename = fmt.Sprintf("PRUEFDATEI-NICHT-VERSENDEN-rezept-%d.auf.txt", id)
			}
			s.audit(r, "export", "dta_preview", id, b.Prescription.PatientID, auditDetail("Lokale DTA-Prüfdatei heruntergeladen (%s, TA %s)", dl, res.TAVersion))
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
			w.Header().Set("Cache-Control", "private, no-store")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			_, _ = w.Write([]byte(content))
			return
		}
	}
	s.audit(r, "read", "dta_preview", id, b.Prescription.PatientID, "Lokale GKV-Vorprüfung")
	s.render(w, r, "dta", http.StatusOK, data)
}
