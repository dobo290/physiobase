package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestPrescriptionCompletionSnapshotsAndEarlyClose(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	patientID, err := s.CreatePatient(ctx, Patient{Name: "Verordnungstest"})
	if err != nil {
		t.Fatal(err)
	}
	rxID, err := s.CreatePrescription(ctx, Prescription{
		PatientID: patientID, Kind: "gkv", Date: time.Now().Format("2006-01-02"), PrescribedUnits: 4,
		PrescriptionFeeCents: 1000, Measures: []PrescriptionMeasure{
			{Name: "Krankengymnastik", Units: 2, UnitPriceCents: 2500, CopayCents: 500, PriceSource: "GKV-Tarif"},
			{Name: "Wärmetherapie", Units: 2, UnitPriceCents: 500, CopayCents: 100, PriceSource: "GKV-Tarif"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	rx, err := s.Prescription(ctx, rxID)
	if err != nil || len(rx.Measures) != 2 {
		t.Fatalf("load prescription: measures=%d err=%v", len(rx.Measures), err)
	}
	measureIDs := []int64{rx.Measures[0].ID, rx.Measures[1].ID}
	past := time.Now().Add(-time.Hour)
	appointmentID, err := s.CreateAppointment(ctx, Appointment{
		PatientID: patientID, PrescriptionID: rxID, MeasureIDs: measureIDs, TreatmentUnits: 2,
		Start: past, Duration: 30, Title: "KG + Wärme",
	})
	if err != nil {
		t.Fatal(err)
	}
	a, err := s.Appointment(ctx, appointmentID)
	if err != nil || a.UnitPriceCents != 3000 || a.UnitCopayCents != 600 || a.MeasureName != "Krankengymnastik + Wärmetherapie" || len(a.MeasureIDs) != 2 {
		t.Fatalf("appointment multi-measure price snapshot: %+v err=%v", a, err)
	}
	var snapshotCount int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM appointment_prescription_measures WHERE appointment_id=?`, appointmentID).Scan(&snapshotCount); err != nil || snapshotCount != 2 {
		t.Fatalf("expected two billable line snapshots, count=%d err=%v", snapshotCount, err)
	}
	a.Title = "KG + Wärme angepasst"
	if err := s.UpdateAppointment(ctx, a); err != nil {
		t.Fatal(err)
	}
	a, err = s.Appointment(ctx, appointmentID)
	if err != nil || len(a.MeasureIDs) != 2 || a.UnitPriceCents != 3000 {
		t.Fatalf("appointment edit lost its measure lines: %+v err=%v", a, err)
	}
	if err := s.CompleteAppointment(ctx, appointmentID, true); err != nil {
		t.Fatal(err)
	}
	rx, err = s.Prescription(ctx, rxID)
	if err != nil || rx.CompletedUnits != 2 || rx.RemainingUnits != 2 || !rx.HasEstimatedValue || rx.EstimatedValueCents != 6000 || rx.EstimatedCopayCents != 2200 {
		t.Fatalf("prescription accounting: %+v err=%v", rx, err)
	}
	if _, err := s.DeleteAppointment(ctx, appointmentID); err == nil {
		t.Fatal("completed appointment should be retained")
	}

	// Editing the price list keeps the historical appointment's charge snapshot.
	rx.Measures[0].UnitPriceCents = 3500
	if err := s.UpdatePrescription(ctx, rx); err != nil {
		t.Fatal(err)
	}
	a, err = s.Appointment(ctx, appointmentID)
	if err != nil || a.UnitPriceCents != 3000 || a.ChargeCents != 6000 {
		t.Fatalf("historical snapshot changed: %+v err=%v", a, err)
	}

	if _, err := s.CreateAppointment(ctx, Appointment{
		PatientID: patientID, PrescriptionID: rxID, MeasureIDs: measureIDs, TreatmentUnits: 3,
		Start: past.Add(time.Minute), Duration: 30, Title: "Doppelbehandlung",
	}); !errors.Is(err, ErrPrescriptionUnits) {
		t.Fatalf("expected reservation limit error, got %v", err)
	}
	batch := []Appointment{
		{PatientID: patientID, PrescriptionID: rxID, MeasureIDs: measureIDs, TreatmentUnits: 2, Start: time.Now().Add(time.Hour), Duration: 30, Title: "Serie 1"},
		{PatientID: patientID, PrescriptionID: rxID, MeasureIDs: measureIDs, TreatmentUnits: 2, Start: time.Now().Add(2 * time.Hour), Duration: 30, Title: "Serie 2"},
	}
	if _, err := s.CreateAppointments(ctx, batch); !errors.Is(err, ErrPrescriptionUnits) {
		t.Fatalf("expected atomic batch reservation failure, got %v", err)
	}
	var appointmentCount int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM appointments WHERE prescription_id=?`, rxID).Scan(&appointmentCount); err != nil || appointmentCount != 1 {
		t.Fatalf("failed batch left partial appointments: count=%d err=%v", appointmentCount, err)
	}

	futureID, err := s.CreateAppointment(ctx, Appointment{
		PatientID: patientID, PrescriptionID: rxID, MeasureIDs: measureIDs, TreatmentUnits: 1,
		Start: time.Now().Add(24 * time.Hour), Duration: 30, Title: "Folgetermin",
	})
	if err != nil {
		t.Fatal(err)
	}
	rx, err = s.Prescription(ctx, rxID)
	if err != nil || rx.PlannedUnits != 1 { // fehlgeschlagene Überbuchung zählt nicht als durchgeführt
		t.Fatalf("planned units: %+v err=%v", rx, err)
	}
	if err := s.ClosePrescription(ctx, rxID, ""); err == nil {
		t.Fatal("closing with unused units requires a reason")
	}
	if err := s.ClosePrescription(ctx, rxID, "Behandlung beendet"); err != nil {
		t.Fatal(err)
	}
	future, err := s.Appointment(ctx, futureID)
	if err != nil {
		t.Fatal(err)
	}
	future.Start = time.Now().Add(-time.Hour)
	if err := s.UpdateAppointment(ctx, future); err != nil {
		t.Fatal(err)
	}
	if err := s.CompleteAppointment(ctx, futureID, true); !errors.Is(err, ErrPrescriptionClosed) {
		t.Fatalf("closed prescription accepted a treatment: %v", err)
	}
}

// TestBlankoPrescriptionRoundtrip deckt die P0-Befunde aus dem Audit ab:
// Blankoverordnung ohne feste Einheiten, Kennzeichnung bleibt erhalten,
// diagnostische Maßnahmen inklusive Befundungsgrund überleben Create+Load.
func TestBlankoPrescriptionRoundtrip(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	patientID, err := s.CreatePatient(ctx, Patient{Name: "Blankotest"})
	if err != nil {
		t.Fatal(err)
	}

	rxID, err := s.CreatePrescription(ctx, Prescription{
		PatientID: patientID, Kind: "gkv", Blanko: true,
		Date: time.Now().Format("2006-01-02"), PrescribedUnits: 0,
		Measures: []PrescriptionMeasure{
			{Name: "Krankengymnastik", Kind: "treatment", Units: 3, UnitPriceCents: 2963, CopayCents: 296},
		},
		DiagnosticMeasures: []PrescriptionMeasure{
			{
				Name: "Physiotherapeutische Befundaufnahme", Kind: "diagnostic", Units: 1,
				UnitPriceCents: 4620, CopayCents: 462, FindingNotes: "Erstbefund, Schmerzanamnese",
			},
			{
				Name: "Verlaufsbefund", Kind: "diagnostic", Units: 1,
				UnitPriceCents: 3240, CopayCents: 324, FindingNotes: "Abschlusskontrolle",
			},
		},
	})
	if err != nil {
		t.Fatalf("blanko anlegen: %v", err)
	}

	rx, err := s.Prescription(ctx, rxID)
	if err != nil {
		t.Fatalf("blanko laden: %v", err)
	}
	if !rx.Blanko {
		t.Error("blanko-Kennzeichnung ging beim Anlegen verloren")
	}
	if rx.PrescribedUnits != 0 {
		t.Errorf("blanko soll ohne feste Einheiten gespeichert sein, hat %d", rx.PrescribedUnits)
	}
	if len(rx.Measures) != 1 {
		t.Errorf("erwartet 1 Behandlungsmaßnahme, hat %d", len(rx.Measures))
	}
	if len(rx.DiagnosticMeasures) != 2 {
		t.Fatalf("erwartet 2 Befundungsmaßnahmen, hat %d", len(rx.DiagnosticMeasures))
	}
	found := map[string]string{}
	for _, m := range rx.DiagnosticMeasures {
		if m.Kind != "diagnostic" {
			t.Errorf("Maßnahme %q hat kind=%q", m.Name, m.Kind)
		}
		found[m.Name] = m.FindingNotes
	}
	if found["Physiotherapeutische Befundaufnahme"] != "Erstbefund, Schmerzanamnese" {
		t.Errorf("Befundungsgrund fehlt: %q", found["Physiotherapeutische Befundaufnahme"])
	}
	if found["Verlaufsbefund"] != "Abschlusskontrolle" {
		t.Errorf("Befundungsgrund fehlt: %q", found["Verlaufsbefund"])
	}

	// Bearbeiten: Kennzeichnung und diagnostische Maßnahmen müssen erhalten bleiben.
	rx.PrescribedUnits = 0
	rx.Diagnosis = "Lumbalgie"
	if err := s.UpdatePrescription(ctx, rx); err != nil {
		t.Fatalf("blanko bearbeiten: %v", err)
	}
	again, err := s.Prescription(ctx, rxID)
	if err != nil {
		t.Fatal(err)
	}
	if !again.Blanko {
		t.Error("blanko-Kennzeichnung ging beim Bearbeiten verloren")
	}
	if len(again.DiagnosticMeasures) != 2 {
		t.Errorf("Befundungsmaßnahmen gingen beim Bearbeiten verloren: %d", len(again.DiagnosticMeasures))
	}

	// Normale Verordnung ohne Einheiten muss weiterhin abgelehnt werden.
	if _, err := s.CreatePrescription(ctx, Prescription{
		PatientID: patientID, Kind: "gkv", Date: time.Now().Format("2006-01-02"), PrescribedUnits: 0,
		Measures: []PrescriptionMeasure{{Name: "KG", Units: 1, UnitPriceCents: 1000}},
	}); err == nil {
		t.Error("normale Verordnung ohne Einheiten wurde akzeptiert")
	}
}

// TestPrescriptionProfessionAndFreeKind: Berufsgruppe und freie Verordnung
// werden gespeichert und validiert.
func TestPrescriptionProfessionAndFreeKind(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	pid, err := s.CreatePatient(ctx, Patient{Name: "Beruf Test"})
	if err != nil {
		t.Fatal(err)
	}
	base := Prescription{
		PatientID: pid, Date: "2026-12-01", Kind: "gkv", Profession: "occupational-therapy",
		PrescribedUnits: 6, Measures: []PrescriptionMeasure{{Name: "Training", Units: 6, UnitPriceCents: 2000}},
	}
	id, err := s.CreatePrescription(ctx, base)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	got, err := s.Prescription(ctx, id)
	if err != nil || got.Profession != "occupational-therapy" || got.Kind != "gkv" {
		t.Fatalf("roundtrip: %+v, %v", got, err)
	}

	// Freie Verordnung ohne Einheiten und Preise.
	free := base
	free.Kind, free.PrescribedUnits = "free", 0
	free.Measures = []PrescriptionMeasure{{Name: "Beratung"}}
	if _, err := s.CreatePrescription(ctx, free); err != nil {
		t.Fatalf("freie Verordnung: %v", err)
	}

	// Unbekannte Berufsgruppe und unbekannte Art werden abgelehnt.
	invalid := base
	invalid.Profession = "unbekannt"
	if _, err := s.CreatePrescription(ctx, invalid); err == nil {
		t.Error("unbekannte Berufsgruppe akzeptiert")
	}
	invalid = base
	invalid.Kind = "sonstiges"
	if _, err := s.CreatePrescription(ctx, invalid); err == nil {
		t.Error("unbekannte Verordnungsart akzeptiert")
	}

	// Ohne Angabe bleibt es bei Physiotherapie.
	legacy := base
	legacy.Profession = ""
	id2, err := s.CreatePrescription(ctx, legacy)
	if err != nil {
		t.Fatal(err)
	}
	if p, err := s.Prescription(ctx, id2); err != nil || p.Profession != "physiotherapy" {
		t.Fatalf("Standard-Berufsgruppe: %q, %v", p.Profession, err)
	}
}
