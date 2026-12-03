package store

import (
	"context"
	"testing"
	"time"
)

// TestAuditLogIsAppendOnly prüft die Kernanforderung aus dem Audit:
// Einträge werden geschrieben, gelesen und können weder geändert noch gelöscht
// werden (Nachvollziehbarkeit nach § 630f BGB).
func TestAuditLogIsAppendOnly(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	patientID, err := s.CreatePatient(ctx, Patient{Name: "Protokolltest"})
	if err != nil {
		t.Fatal(err)
	}

	e := AuditEntry{
		UserID: 1, Username: "admin", Action: "delete", Entity: "patient",
		EntityID: patientID, PatientID: patientID, Detail: "Patient gelöscht: Protokolltest",
	}
	if err := s.LogAudit(ctx, e); err != nil {
		t.Fatalf("eintrag schreiben: %v", err)
	}

	entries, err := s.AuditLog(ctx, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("erwartet 1 Eintrag, hat %d", len(entries))
	}
	got := entries[0]
	if got.Username != "admin" || got.Action != "delete" || got.Entity != "patient" {
		t.Errorf("Eintrag falsch: %+v", got)
	}
	if got.Detail != "Patient gelöscht: Protokolltest" {
		t.Errorf("Detail verloren: %q", got.Detail)
	}
	if time.Since(got.CreatedAt) > time.Minute {
		t.Errorf("Zeitstempel unplausibel: %v", got.CreatedAt)
	}

	// Append-only: Ändern und Löschen müssen von der Datenbank abgewiesen werden.
	if _, err := s.db.ExecContext(ctx, `UPDATE audit_log SET detail='manipuliert' WHERE id=?`, got.ID); err == nil {
		t.Error("UPDATE auf audit_log wurde erlaubt")
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM audit_log WHERE id=?`, got.ID); err == nil {
		t.Error("DELETE auf audit_log wurde erlaubt")
	}
	if _, err := s.AuditLog(ctx, 0, 10); err != nil {
		t.Fatalf("lesen nach abgewiesener Manipulation: %v", err)
	}

	// Filter nach Patient.
	other, err := s.CreatePatient(ctx, Patient{Name: "Anderer"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.LogAudit(ctx, AuditEntry{Username: "admin", Action: "delete", Entity: "patient", PatientID: other}); err != nil {
		t.Fatal(err)
	}
	filtered, err := s.AuditLog(ctx, patientID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(filtered) != 1 || filtered[0].PatientID != patientID {
		t.Errorf("Patientenfilter falsch: %d Einträge", len(filtered))
	}
}
