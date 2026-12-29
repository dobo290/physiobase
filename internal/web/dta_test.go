package web

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"forge.gpl-nas.de/physiobase/internal/store"
)

func TestValidIK(t *testing.T) {
	valid := []string{
		"260326822", // offizielles Beispiel GKV-Datenaustausch
		"109905003", // KNAPPSCHAFT Hauptverwaltung
	}
	for _, ik := range valid {
		if !validIK(ik) {
			t.Errorf("erwartet gültige IK %q", ik)
		}
	}
	invalid := []string{
		"",
		"26032682",   // zu kurz
		"2603268220", // zu lang
		"260326823",  // falsche Prüfziffer
		"109905004",  // falsche Prüfziffer
		"26032682A",  // kein Ziffernstring
	}
	for _, ik := range invalid {
		if validIK(ik) {
			t.Errorf("erwartet ungültige IK %q", ik)
		}
	}
}

func TestPrepareDTAEnvelopeAndOrder(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.Local)
	rxDate := "2026-12-01"
	apptStart := time.Date(2026, 12, 10, 10, 0, 0, 0, time.Local)
	b := store.PrescriptionBilling{
		Prescription: store.Prescription{
			ID:             42,
			PatientID:      7,
			Profession:     "physiotherapy",
			Kind:           "gkv",
			Status:         "closed",
			Date:           rxDate,
			InsuredNumber:  "A123456789",
			InsuredStatus:  "1000",
			InsurerName:    "AOK+Test:Kasse",
			DoctorBSNR:     "123456789",
			DoctorLANR:     "987654321",
			DiagnosisGroup: "WS",
			ICD10:          "M54.5",
			CopayExempt:    false,
		},
		CompletedAppointments: []store.Appointment{
			{
				ID:             99,
				PatientID:      7,
				PrescriptionID: 42,
				Start:          apptStart,
				Duration:       20,
				CompletedAt:    apptStart.Add(20 * time.Minute),
				ChargeCents:    2500,
				Measures: []store.AppointmentMeasure{
					{Code: "20501", Units: 1, UnitPriceCents: 2500, UnitCopayCents: 250},
				},
			},
		},
		ActualGrossCents:      2500,
		ActualCopayUnitsCents: 250,
		FixedFeeCents:         1000,
		TotalCopayCents:       1250,
	}
	prof := dtaProfile{
		Group:          "22",
		Tariff:         "22000",
		Kind:           "03",
		Symptoms:       "1000",
		Frequency:      "2",
		SenderIK:       "260326822",
		RecipientIK:    "109905003",
		InsurerIK:      "109905003",
		RecipientEmail: "annahme@example.org",
		TAVersion:      "22",
	}

	res := prepareDTA(b, prof, now)
	if len(res.Problems) != 0 {
		t.Fatalf("unerwartete Prüfhinweise: %v", res.Problems)
	}
	if !strings.HasPrefix(res.Segments[0], "UNB+UNOC:3+260326822+109905003+") {
		t.Errorf("UNB unerwartet: %q", res.Segments[0])
	}
	if !strings.HasPrefix(res.Segments[1], "UNH+00042+SLGA:22:0:0'") {
		t.Errorf("UNH unerwartet: %q", res.Segments[1])
	}
	last := res.Segments[len(res.Segments)-1]
	if last != "UNZ+1+00042'" {
		t.Errorf("UNZ unerwartet: %q", last)
	}
	unt := res.Segments[len(res.Segments)-2]
	wantUNT := "UNT+" + strconv.Itoa(len(res.Segments)-2) + "+00042'"
	if unt != wantUNT {
		t.Errorf("UNT=%q, erwartet %q", unt, wantUNT)
	}
	if !strings.Contains(res.OrderText, "UNSIGNIERT / NICHT VERSANDFÄHIG") || !strings.Contains(res.OrderText, "annahme@example.org") {
		t.Errorf("Auftragsdatei-Vorschau unvollständig:\n%s", res.OrderText)
	}

	// Ungültige IK muss gemeldet werden.
	prof.SenderIK = "260326823"
	bad := prepareDTA(b, prof, now)
	if len(bad.Problems) == 0 {
		t.Error("erwartete Fehlermeldung bei ungültiger Praxis-IK")
	}

	// TA 21 gilt inkl. 3-monatiger Übergangsfrist bis 30.04.2027.
	prof.SenderIK = "260326822"
	prof.TAVersion = "21"
	lastValid := time.Date(2027, 4, 30, 10, 0, 0, 0, time.Local)
	if okRes := prepareDTA(b, prof, lastValid); len(okRes.Problems) != 0 {
		t.Errorf("unerwartete Fehlermeldung am 30.04.2027 für TA 21: %v", okRes.Problems)
	}
	afterCutoff := time.Date(2027, 5, 1, 10, 0, 0, 0, time.Local)
	late := prepareDTA(b, prof, afterCutoff)
	if len(late.Problems) == 0 {
		t.Error("erwartete Fehlermeldung für TA 21 ab 01.05.2027")
	}
}
