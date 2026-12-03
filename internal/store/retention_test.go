package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

// TestRetentionGuard prüft die Aufbewahrungsfrist nach § 630f Abs. 3 BGB:
// zehn Jahre ab der letzten dokumentierten Behandlung.
func TestRetentionGuard(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	pid, err := s.CreatePatient(ctx, Patient{Name: "Fristentest"})
	if err != nil {
		t.Fatal(err)
	}

	// Ohne Behandlung gibt es keine Frist.
	if until, err := s.RetentionUntil(ctx, pid, 10); err != nil || until != "" {
		t.Fatalf("ohne Behandlung: until=%q err=%v", until, err)
	}

	// Behandlung vor drei Jahren -> Frist endet in sieben Jahren.
	threeYearsAgo := time.Now().AddDate(-3, 0, 0).Format("2006-01-02")
	if err := s.AddSession(ctx, Session{PatientID: pid, Date: threeYearsAgo, Note: "KG"}); err != nil {
		t.Fatal(err)
	}
	until, blocked, err := s.RetentionState(ctx, pid, 10)
	if err != nil {
		t.Fatal(err)
	}
	want := time.Now().AddDate(7, 0, 0).Format("2006-01-02")
	if until != want {
		t.Errorf("Frist = %q, erwartet %q", until, want)
	}
	if !blocked {
		t.Error("Löschung müsste gesperrt sein")
	}
	if _, err := s.EnsureDeletable(ctx, pid, 10, false); !errors.Is(err, ErrRetention) {
		t.Errorf("EnsureDeletable = %v, erwartet ErrRetention", err)
	}
	// Ausnahme erlaubt die Löschung.
	if _, err := s.EnsureDeletable(ctx, pid, 10, true); err != nil {
		t.Errorf("Ausnahme wurde abgelehnt: %v", err)
	}

	// Behandlung vor zwölf Jahren -> Frist abgelaufen.
	old := time.Now().AddDate(-12, 0, 0).Format("2006-01-02")
	s2 := newStore(t)
	pid2, err := s2.CreatePatient(ctx, Patient{Name: "Altfall"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s2.AddSession(ctx, Session{PatientID: pid2, Date: old, Note: "KG"}); err != nil {
		t.Fatal(err)
	}
	_, blocked2, err := s2.RetentionState(ctx, pid2, 10)
	if err != nil {
		t.Fatal(err)
	}
	if blocked2 {
		t.Error("abgelaufene Frist darf nicht mehr sperren")
	}

	// Abschalten (0 Jahre) hebt die Sperre auf.
	if _, blockedOff, _ := s.RetentionState(ctx, pid, 0); blockedOff {
		t.Error("RetentionYears=0 darf nicht sperren")
	}
}
