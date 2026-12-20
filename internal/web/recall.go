package web

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"forge.gpl-nas.de/physiobase/internal/store"
)

type recallPrescription struct {
	Billing store.PrescriptionBilling
	Reason  string
	Urgent  bool
}

// recallPage bündelt fällige Nachkontrollen, Verordnungen mit Handlungsbedarf
// (Startfrist oder knappe Resteinheiten) und – für Admins – auslaufende
// Team-Zertifikate auf einer kompakten Übersichtsseite.
func (s *Server) recallPage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	now := time.Now()
	days := 14
	if raw := r.URL.Query().Get("tage"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 7 && n <= 365 {
			days = n
		}
	}
	assessments, err := s.openAssessmentsWithDays(ctx, now, days, 50)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	openBilling, err := s.st.BillingOverview(ctx, "open")
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if allowed, scoped, err := s.accessiblePatientSet(r); err != nil {
		s.fail(w, r, err)
		return
	} else if scoped {
		var fAssess []openAssessment
		for _, a := range assessments {
			if allowed[a.PatientID] {
				fAssess = append(fAssess, a)
			}
		}
		assessments = fAssess
		var fBilling []store.PrescriptionBilling
		for _, b := range openBilling {
			if allowed[b.Prescription.PatientID] {
				fBilling = append(fBilling, b)
			}
		}
		openBilling = fBilling
	}
	today := now.Format("2006-01-02")
	soon := now.AddDate(0, 0, 7).Format("2006-01-02")
	var rxRecalls []recallPrescription
	for _, b := range openBilling {
		rx := b.Prescription
		switch {
		case rx.ValidUntil != "" && rx.CompletedUnits == 0 && rx.ValidUntil < today:
			rxRecalls = append(rxRecalls, recallPrescription{
				Billing: b,
				Reason:  "Startfrist überschritten (" + deDate(rx.ValidUntil) + ")",
				Urgent:  true,
			})
		case rx.ValidUntil != "" && rx.CompletedUnits == 0 && rx.ValidUntil <= soon:
			rxRecalls = append(rxRecalls, recallPrescription{
				Billing: b,
				Reason:  "Startfrist läuft ab (" + deDate(rx.ValidUntil) + ")",
				Urgent:  true,
			})
		case !rx.Blanko && rx.PrescribedUnits > 0 && rx.RemainingUnits <= 2:
			reason := fmt.Sprintf("Nur noch %d Einheit(en) offen", rx.RemainingUnits)
			if rx.RemainingUnits <= 0 {
				reason = "Alle verordneten Einheiten erbracht – Abschluss/Folgeverordnung prüfen"
			}
			rxRecalls = append(rxRecalls, recallPrescription{
				Billing: b,
				Reason:  reason,
				Urgent:  rx.RemainingUnits <= 0,
			})
		}
	}
	var licences []store.ExpiringLicence
	if u, ok := currentUser(r); ok && u.IsAdmin() {
		cutoff := now.AddDate(0, 0, 60).Format("2006-01-02")
		if licences, err = s.st.ExpiringLicences(ctx, today, cutoff); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	s.render(w, r, "recall", http.StatusOK, map[string]any{
		"Days":          days,
		"Assessments":   assessments,
		"Prescriptions": rxRecalls,
		"Licences":      licences,
		"Today":         today,
	})
}
