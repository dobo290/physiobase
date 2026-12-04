package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

// TestRetentionPeriodCoversEveryRecordType prüft, dass JEDER Datentyp der
// Patientenakte die Aufbewahrungsfrist begründet. Jeder Fall legt bewusst nur
// diesen einen Typ an – ohne Behandlungsverlauf, ohne Befund. Vorher entstand
// dadurch eine leere Frist und der Löschschutz griff nicht.
func TestRetentionPeriodCoversEveryRecordType(t *testing.T) {
	ctx := context.Background()
	past := time.Now().AddDate(-2, 0, 0).Format("2006-01-02")

	cases := []struct {
		name  string
		setup func(t *testing.T, s *Store, pid, eid int64)
	}{
		{"Befund", func(t *testing.T, s *Store, pid, _ int64) {
			if _, err := s.CreateBefund(ctx, Befund{PatientID: pid, Date: past, Title: "B"}); err != nil {
				t.Fatal(err)
			}
		}},
		{"Behandlungsverlauf", func(t *testing.T, s *Store, pid, _ int64) {
			if err := s.AddSession(ctx, Session{PatientID: pid, Date: past, Note: "KG"}); err != nil {
				t.Fatal(err)
			}
		}},
		{"Verordnung", func(t *testing.T, s *Store, pid, _ int64) {
			if _, err := s.CreatePrescription(ctx, Prescription{
				PatientID: pid, Kind: "gkv", Date: past, PrescribedUnits: 6,
				Measures: []PrescriptionMeasure{{Name: "KG", Units: 6, UnitPriceCents: 1000}},
			}); err != nil {
				t.Fatal(err)
			}
		}},
		{"Dokument", func(t *testing.T, s *Store, pid, _ int64) {
			if err := s.AddDoc(ctx, Doc{PatientID: pid, Filename: "x.pdf", Title: "Arztbrief", Date: past}); err != nil {
				t.Fatal(err)
			}
		}},
		{"Zusammenfassung", func(t *testing.T, s *Store, pid, _ int64) {
			if _, err := s.CreateSummary(ctx, Summary{PatientID: pid, Kind: "gesamt", Date: past, Title: "Z"}); err != nil {
				t.Fatal(err)
			}
		}},
		{"Testdurchführung", func(t *testing.T, s *Store, pid, eid int64) {
			if err := s.AddTestRun(ctx, pid, eid, past, "{}"); err != nil {
				t.Fatal(err)
			}
		}},
		{"Handout", func(t *testing.T, s *Store, pid, _ int64) {
			if _, err := s.CreateHandoutWithNotes(ctx, "Übungen", "", "", pid); err != nil {
				t.Fatal(err)
			}
		}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := newStore(t)
			pid, err := s.CreatePatient(ctx, Patient{Name: "Nur" + c.name})
			if err != nil {
				t.Fatal(err)
			}
			eid, err := s.CreateEntry(ctx, Entry{Kind: "test", Title: "Test"})
			if err != nil {
				t.Fatal(err)
			}
			if err := s.LinkPatientTest(ctx, pid, eid); err != nil {
				t.Fatal(err)
			}
			c.setup(t, s, pid, eid)

			until, blocked, err := s.RetentionState(ctx, pid, 10)
			if err != nil {
				t.Fatal(err)
			}
			if until == "" {
				t.Fatalf("%s: keine Aufbewahrungsfrist berechnet – Löschschutz greift nicht", c.name)
			}
			if !blocked {
				t.Errorf("%s: Frist %s müsste noch laufen", c.name, until)
			}
			// Und die Prüfung innerhalb der Transaktion muss ebenfalls sperren.
			if _, err := s.EnsureDeletable(ctx, pid, 10, false); !errors.Is(err, ErrRetention) {
				t.Errorf("%s: EnsureDeletable = %v, erwartet ErrRetention", c.name, err)
			}
		})
	}
}

// TestDeletionChecksRetentionInsideTransaction prüft, dass die Prüfung in der
// Löschtransaktion selbst sitzt: auch ohne die Meldung im Handler darf nicht
// gelöscht werden.
func TestDeletionChecksRetentionInsideTransaction(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	pid, err := s.CreatePatient(ctx, Patient{Name: "Transaktionsschutz"})
	if err != nil {
		t.Fatal(err)
	}
	past := time.Now().AddDate(-1, 0, 0).Format("2006-01-02")
	if err := s.AddSession(ctx, Session{PatientID: pid, Date: past, Note: "KG"}); err != nil {
		t.Fatal(err)
	}
	e := AuditEntry{Username: "admin", Action: "delete", Entity: "session"}

	// Patient: Löschung muss an der Frist scheitern (vor dem Entfernen des
	// einzigen Eintrags, sonst gibt es korrekterweise keine Frist mehr).
	if err := s.DeletePatientAudited(ctx, pid, 10, false, e); !errors.Is(err, ErrRetention) {
		t.Errorf("DeletePatientAudited = %v, erwartet ErrRetention", err)
	}

	// Verlauf: Löschung muss an der Frist scheitern.
	sess, err := s.Sessions(ctx, pid)
	if err != nil || len(sess) != 1 {
		t.Fatalf("Session: %v %d", err, len(sess))
	}
	if _, err := s.DeleteSessionAudited(ctx, sess[0].ID, 10, false, e); !errors.Is(err, ErrRetention) {
		t.Errorf("DeleteSessionAudited = %v, erwartet ErrRetention", err)
	}
	if got, _ := s.Sessions(ctx, pid); len(got) != 1 {
		t.Error("Eintrag wurde trotz Frist gelöscht")
	}
	// Mit Ausnahme geht es.
	if _, err := s.DeleteSessionAudited(ctx, sess[0].ID, 10, true, e); err != nil {
		t.Errorf("Ausnahme abgelehnt: %v", err)
	}
}
