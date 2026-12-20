package web

import (
	"net/http"
	"time"

	"forge.gpl-nas.de/physiobase/internal/store"
)

func billingStatusLabel(s string) string {
	switch s {
	case "open":
		return "offen"
	case "billed":
		return "abgerechnet"
	case "paid":
		return "bezahlt"
	case "cancelled":
		return "storniert"
	}
	return s
}

func (s *Server) billingOverviewPage(w http.ResponseWriter, r *http.Request) {
	rawFilter := r.URL.Query().Get("status")
	var storeFilter string
	switch rawFilter {
	case "offen", "open":
		rawFilter = "offen"
		storeFilter = "open"
	case "abgerechnet", "billed":
		rawFilter = "abgerechnet"
		storeFilter = "billed"
	case "bezahlt", "paid":
		rawFilter = "bezahlt"
		storeFilter = "paid"
	default:
		rawFilter = "alle"
		storeFilter = "all"
	}
	allItems, err := s.st.BillingOverview(r.Context(), "all")
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if allowed, scoped, err := s.accessiblePatientSet(r); err != nil {
		s.fail(w, r, err)
		return
	} else if scoped {
		var filtered []store.PrescriptionBilling
		for _, it := range allItems {
			if allowed[it.Prescription.PatientID] {
				filtered = append(filtered, it)
			}
		}
		allItems = filtered
	}
	var openCount, billedCount, paidCount int
	var openGross, billedGross, paidGross int64
	var shown []store.PrescriptionBilling
	for _, it := range allItems {
		switch it.BillingStatus {
		case "open":
			openCount++
			openGross += it.ActualGrossCents
		case "billed":
			billedCount++
			if it.LatestInvoice != nil {
				billedGross += it.LatestInvoice.GrossCents
			} else {
				billedGross += it.ActualGrossCents
			}
		case "paid":
			paidCount++
			if it.LatestInvoice != nil {
				paidGross += it.LatestInvoice.GrossCents
			} else {
				paidGross += it.ActualGrossCents
			}
		}
		if storeFilter == "all" || it.BillingStatus == storeFilter {
			shown = append(shown, it)
		}
	}
	s.render(w, r, "billing", http.StatusOK, map[string]any{
		"Items":       shown,
		"Filter":      rawFilter,
		"TotalCount":  len(allItems),
		"OpenCount":   openCount,
		"BilledCount": billedCount,
		"PaidCount":   paidCount,
		"OpenGross":   openGross,
		"BilledGross": billedGross,
		"PaidGross":   paidGross,
		"Today":       time.Now().Format("2006-01-02"),
		"Error":       r.URL.Query().Get("fehler"),
		"Saved":       r.URL.Query().Get("gespeichert") == "1",
	})
}

func (s *Server) createPrescriptionInvoice(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	rxID, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	rx, err := s.st.Prescription(r.Context(), rxID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !s.requirePatientAccess(w, r, rx.PatientID) {
		return
	}
	gross, err := parseMoneyCents(formText(r, "gross"))
	if err != nil {
		redirect(w, r, "/rezept/%d?fehler=%s#abrechnung", rxID, urlPathEscape(err.Error()))
		return
	}
	copay, err := parseMoneyCents(formText(r, "copay"))
	if err != nil {
		redirect(w, r, "/rezept/%d?fehler=%s#abrechnung", rxID, urlPathEscape(err.Error()))
		return
	}
	inv := store.PrescriptionInvoice{
		PrescriptionID: rxID,
		InvoiceNumber:  formText(r, "invoice_number"),
		InvoiceDate:    formText(r, "invoice_date"),
		Payer:          formText(r, "payer"),
		GrossCents:     gross,
		CopayCents:     copay,
		Status:         formText(r, "status"),
		PaidAt:         formText(r, "paid_at"),
		Note:           formText(r, "note"),
	}
	id, err := s.st.CreatePrescriptionInvoice(r.Context(), inv)
	if err != nil {
		redirect(w, r, "/rezept/%d?fehler=%s#abrechnung", rxID, urlPathEscape(err.Error()))
		return
	}
	s.audit(r, "create", "invoice", id, rx.PatientID,
		auditDetail("Rechnung %s zu Verordnung #%d erfasst (%s, %d ct)", inv.InvoiceNumber, rxID, inv.Status, inv.GrossCents))
	if r.FormValue("back") == "abrechnung" {
		redirect(w, r, "/abrechnung?gespeichert=1")
		return
	}
	redirect(w, r, "/rezept/%d?gespeichert=1#abrechnung", rxID)
}

func (s *Server) markInvoicePaid(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	inv, err := s.st.PrescriptionInvoice(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if owner, err := s.st.InvoiceOwner(r.Context(), id); err != nil {
		s.fail(w, r, err)
		return
	} else if !s.requirePatientAccess(w, r, owner) {
		return
	}
	paidAt := formText(r, "paid_at")
	if err := s.st.MarkPrescriptionInvoicePaid(r.Context(), id, paidAt); err != nil {
		redirect(w, r, "/rezept/%d?fehler=%s#abrechnung", inv.PrescriptionID, urlPathEscape(err.Error()))
		return
	}
	if rx, err := s.st.Prescription(r.Context(), inv.PrescriptionID); err == nil {
		s.audit(r, "update", "invoice", id, rx.PatientID,
			auditDetail("Rechnung %s (Verordnung #%d) als bezahlt markiert", inv.InvoiceNumber, inv.PrescriptionID))
	}
	if r.FormValue("back") == "abrechnung" {
		redirect(w, r, "/abrechnung?gespeichert=1")
		return
	}
	redirect(w, r, "/rezept/%d?gespeichert=1#abrechnung", inv.PrescriptionID)
}

func (s *Server) cancelInvoice(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	inv, err := s.st.PrescriptionInvoice(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if owner, err := s.st.InvoiceOwner(r.Context(), id); err != nil {
		s.fail(w, r, err)
		return
	} else if !s.requirePatientAccess(w, r, owner) {
		return
	}
	if err := s.st.CancelPrescriptionInvoice(r.Context(), id); err != nil {
		s.fail(w, r, err)
		return
	}
	if rx, err := s.st.Prescription(r.Context(), inv.PrescriptionID); err == nil {
		s.audit(r, "update", "invoice", id, rx.PatientID,
			auditDetail("Rechnung %s (Verordnung #%d) storniert", inv.InvoiceNumber, inv.PrescriptionID))
	}
	if r.FormValue("back") == "abrechnung" {
		redirect(w, r, "/abrechnung?gespeichert=1")
		return
	}
	redirect(w, r, "/rezept/%d?gespeichert=1#abrechnung", inv.PrescriptionID)
}

func (s *Server) printPrescriptionBilling(w http.ResponseWriter, r *http.Request) {
	rxID, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	billing, err := s.st.PrescriptionBilling(r.Context(), rxID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !s.requirePatientAccess(w, r, billing.Prescription.PatientID) {
		return
	}
	p, err := s.st.Patient(r.Context(), billing.Prescription.PatientID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, "billing_print", http.StatusOK, map[string]any{
		"P":       p,
		"Billing": billing,
		"RX":      billing.Prescription,
		"Address": s.address(),
		"Today":   time.Now(),
	})
}
