package store

import (
	"context"
	"errors"
	"testing"
)

func TestFormsCRUDAndBefundLink(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)

	if _, err := s.Form(ctx, "physiotherapy-icf"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("leere Datenbank: %v", err)
	}
	builtin := Form{
		ID: "physiotherapy-icf", Name: "Eingebaut", Language: "de", Version: "1.0.0",
		Manifest: `{}`, Schema: `{"format":"physiobase-form/1","sections":[]}`, Builtin: true,
	}
	if err := s.SaveForm(ctx, builtin); err != nil {
		t.Fatal(err)
	}
	extra := Form{ID: "ergo", Name: "Ergotherapie", Language: "en", Version: "0.1.0", Manifest: `{}`, Schema: `{}`}
	if err := s.SaveForm(ctx, extra); err != nil {
		t.Fatal(err)
	}
	// Speichern aktualisiert einen vorhandenen Bogen.
	extra.Version = "0.2.0"
	if err := s.SaveForm(ctx, extra); err != nil {
		t.Fatal(err)
	}

	forms, err := s.Forms(ctx)
	if err != nil || len(forms) != 2 {
		t.Fatalf("Forms: %v, %d", err, len(forms))
	}
	got, err := s.Form(ctx, "ergo")
	if err != nil || got.Version != "0.2.0" || got.Builtin {
		t.Fatalf("Form: %+v, %v", got, err)
	}

	if err := s.SetFormDefaultID(ctx, "ergo"); err != nil {
		t.Fatal(err)
	}
	if def, err := s.FormDefaultID(ctx); err != nil || def != "ergo" {
		t.Fatalf("Standardbogen: %q, %v", def, err)
	}
	if err := s.SetFormLanguage(ctx, "en"); err != nil {
		t.Fatal(err)
	}
	if lang, err := s.FormLanguage(ctx); err != nil || lang != "en" {
		t.Fatalf("Sprache: %q, %v", lang, err)
	}

	pid, err := s.CreatePatient(ctx, Patient{Name: "Bogen Test"})
	if err != nil {
		t.Fatal(err)
	}
	id, err := s.CreateBefund(ctx, Befund{PatientID: pid, Date: "2026-12-01", Title: "Erstbefund", FormID: "ergo", Data: `{}`})
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Befund(ctx, id)
	if err != nil || b.FormID != "ergo" {
		t.Fatalf("Befund.FormID: %q, %v", b.FormID, err)
	}
	if n, err := s.BefundeWithForm(ctx, "ergo"); err != nil || n != 1 {
		t.Fatalf("BefundeWithForm: %d, %v", n, err)
	}

	// Ohne Angabe greift der eingebaute Bogen.
	id2, err := s.CreateBefund(ctx, Befund{PatientID: pid, Date: "2026-12-02", Title: "Zweiter", Data: `{}`})
	if err != nil {
		t.Fatal(err)
	}
	if b2, err := s.Befund(ctx, id2); err != nil || b2.FormID != "physiotherapy-icf" {
		t.Fatalf("Standard-Bogen: %q, %v", b2.FormID, err)
	}

	if err := s.DeleteForm(ctx, "ergo"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Form(ctx, "ergo"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Bogen nach dem Löschen: %v", err)
	}
}
