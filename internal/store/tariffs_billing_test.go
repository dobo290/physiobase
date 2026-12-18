package store

import (
	"context"
	"testing"
	"time"
)

func TestPerMeasureUnitsAndServiceDateTariff(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)

	pid, err := s.CreatePatient(ctx, Patient{Name: "Tarif Patient"})
	if err != nil {
		t.Fatal(err)
	}
	// Verordnung aus Dezember 2025 mit altem Tarifstand 2025-01-01.
	rxID, err := s.CreatePrescription(ctx, Prescription{
		PatientID: pid, Kind: "gkv", Profession: "physiotherapy",
		Date: "2025-12-15", PrescribedUnits: 6, PrescriptionFeeCents: 1000,
		InsurerName: "AOK",
		Measures: []PrescriptionMeasure{
			{Code: "20501", Name: "Krankengymnastik", Units: 0, UnitPriceCents: 2800, CopayCents: 280, PriceSource: "GKV 2025", PriceValidFrom: "2025-01-01"},
			{Code: "21501", Name: "Warmpackung", Units: 0, UnitPriceCents: 1500, CopayCents: 150, PriceSource: "GKV 2025", PriceValidFrom: "2025-01-01"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	rx, err := s.Prescription(ctx, rxID)
	if err != nil {
		t.Fatal(err)
	}
	mKG, mWarm := rx.Measures[0].ID, rx.Measures[1].ID

	// Termin 1 am 20.12.2025: 2x KG + 1x Warmpackung, zählt 1 Einheit auf das Rezeptkontingent.
	day1 := time.Date(2025, 12, 20, 10, 0, 0, 0, time.Local)
	a1ID, err := s.CreateAppointment(ctx, Appointment{
		PatientID: pid, Start: day1, Duration: 40, Title: "KG + Wärme", Payer: "GKV (AOK)",
		PrescriptionID: rxID, TreatmentUnits: 1,
		Measures: []AppointmentMeasure{
			{MeasureID: mKG, Units: 2},
			{MeasureID: mWarm, Units: 1},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	// Termin 2 am 10.01.2026 (nach Tarifwechsel zum 01.01.2026): 1x KG + 1x Warmpackung.
	day2 := time.Date(2026, 1, 10, 10, 0, 0, 0, time.Local)
	a2ID, err := s.CreateAppointment(ctx, Appointment{
		PatientID: pid, Start: day2, Duration: 30, Title: "KG + Wärme", Payer: "GKV (AOK)",
		PrescriptionID: rxID, TreatmentUnits: 1,
		Measures: []AppointmentMeasure{
			{MeasureID: mKG, Units: 1},
			{MeasureID: mWarm, Units: 1},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Admin importiert neuen GKV-Tarif ab 01.01.2026.
	tvID, err := s.CreateTariffVersion(ctx, TariffVersion{
		Profession: "physiotherapy", PayerKind: "gkv",
		Version: "GKV Physio 2026", ValidFrom: "2026-01-01", Active: true,
	}, []TariffRate{
		{Code: "20501", Name: "Krankengymnastik", Category: "treatment", UnitPriceCents: 3000, CopayCents: 300},
		{Code: "21501", Name: "Warmpackung", Category: "treatment", UnitPriceCents: 1600, CopayCents: 160},
	})
	if err != nil || tvID == 0 {
		t.Fatalf("CreateTariffVersion: %d %v", tvID, err)
	}

	// Termin 1 (20.12.2025) abschließen -> muss alten Preis 2025 behalten: 2*2800 + 1*1500 = 7100.
	if err := s.CompleteAppointment(ctx, a1ID, true); err != nil {
		t.Fatal(err)
	}
	a1, err := s.Appointment(ctx, a1ID)
	if err != nil {
		t.Fatal(err)
	}
	if a1.ChargeCents != 7100 {
		t.Errorf("Termin 1 brutto = %d, erwartet 7100", a1.ChargeCents)
	}
	if a1.CopayChargeCents() != 710 {
		t.Errorf("Termin 1 Zuzahlung = %d, erwartet 710", a1.CopayChargeCents())
	}
	if a1.Payer != "GKV (AOK)" {
		t.Errorf("Termin 1 Payer = %q", a1.Payer)
	}

	// Termin 2 (10.01.2026) abschließen -> muss neuen Tarif 2026 ziehen: 1*3000 + 1*1600 = 4600.
	if err := s.CompleteAppointment(ctx, a2ID, true); err != nil {
		t.Fatal(err)
	}
	a2, err := s.Appointment(ctx, a2ID)
	if err != nil {
		t.Fatal(err)
	}
	if a2.ChargeCents != 4600 {
		t.Errorf("Termin 2 brutto = %d, erwartet 4600", a2.ChargeCents)
	}
	if a2.CopayChargeCents() != 460 {
		t.Errorf("Termin 2 Zuzahlung = %d, erwartet 460", a2.CopayChargeCents())
	}

	// Gespeicherte Verordnung und Termin 1 dürfen durch den Tarifimport nicht umgeschrieben worden sein.
	rxAfter, err := s.Prescription(ctx, rxID)
	if err != nil {
		t.Fatal(err)
	}
	if rxAfter.Measures[0].UnitPriceCents != 2800 {
		t.Errorf("Verordnungs-Snapshot wurde verändert: %d", rxAfter.Measures[0].UnitPriceCents)
	}
	if rxAfter.CompletedUnits != 2 {
		t.Errorf("CompletedUnits = %d, erwartet 2 (einmal je Termin)", rxAfter.CompletedUnits)
	}
}

func TestCopayRuleByFirstDeliveredTreatmentAndInvoices(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)

	// Zuzahlungsregel ab 2026-01-01 auf 15,00 EUR setzen (wie 01.01.2027-Szenario).
	if err := s.UpsertCopayRule(ctx, CopayRule{
		ValidFrom: "2026-01-01", PrescriptionFeeCents: 1500, Percent: 10, Source: "Testregel 2026",
	}); err != nil {
		t.Fatal(err)
	}

	pid, err := s.CreatePatient(ctx, Patient{Name: "Zuzahlung Patient"})
	if err != nil {
		t.Fatal(err)
	}
	// Verordnung aus Dezember 2025, aber erste Behandlung erst im Januar 2026!
	rxID, err := s.CreatePrescription(ctx, Prescription{
		PatientID: pid, Kind: "gkv", Profession: "physiotherapy",
		Date: "2025-12-20", PrescribedUnits: 6, PrescriptionFeeCents: 1000,
		InsurerName: "TK",
		Measures:    []PrescriptionMeasure{{Code: "20501", Name: "KG", UnitPriceCents: 3000, CopayCents: 300}},
	})
	if err != nil {
		t.Fatal(err)
	}
	rx, _ := s.Prescription(ctx, rxID)
	aID, err := s.CreateAppointment(ctx, Appointment{
		PatientID: pid, Start: time.Date(2026, 1, 5, 9, 0, 0, 0, time.Local), Duration: 30,
		Title: "KG", PrescriptionID: rxID, TreatmentUnits: 1,
		Measures: []AppointmentMeasure{{MeasureID: rx.Measures[0].ID, Units: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CompleteAppointment(ctx, aID, true); err != nil {
		t.Fatal(err)
	}

	billing, err := s.PrescriptionBilling(ctx, rxID)
	if err != nil {
		t.Fatal(err)
	}
	if billing.FirstTreatmentDate != "2026-01-05" {
		t.Errorf("FirstTreatmentDate = %q", billing.FirstTreatmentDate)
	}
	if billing.FixedFeeCents != 1500 {
		t.Errorf("FixedFeeCents = %d, erwartet 1500 (Regel ab 1. Behandlung)", billing.FixedFeeCents)
	}
	if billing.TotalCopayCents != 1800 {
		t.Errorf("TotalCopayCents = %d, erwartet 1800 (1500 + 300)", billing.TotalCopayCents)
	}
	if billing.BillingStatus != "open" {
		t.Errorf("BillingStatus = %q, erwartet open", billing.BillingStatus)
	}

	// Rechnung anlegen -> Status "billed", danach "paid".
	invID, err := s.CreatePrescriptionInvoice(ctx, PrescriptionInvoice{
		PrescriptionID: rxID, InvoiceNumber: "RE-2026-01", InvoiceDate: "2026-01-10",
		Payer: "TK", GrossCents: billing.ActualGrossCents, CopayCents: billing.TotalCopayCents,
		Status: "billed",
	})
	if err != nil {
		t.Fatal(err)
	}
	billed, err := s.BillingOverview(ctx, "billed")
	if err != nil || len(billed) != 1 || billed[0].LatestInvoice.ID != invID {
		t.Fatalf("BillingOverview(billed): %d %v", len(billed), err)
	}
	if err := s.MarkPrescriptionInvoicePaid(ctx, invID, "2026-01-20"); err != nil {
		t.Fatal(err)
	}
	paid, err := s.BillingOverview(ctx, "paid")
	if err != nil || len(paid) != 1 || paid[0].LatestInvoice.PaidAt != "2026-01-20" {
		t.Fatalf("BillingOverview(paid): %d %v", len(paid), err)
	}
}
