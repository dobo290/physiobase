package store

import (
	"context"
	"testing"
)

func TestSearchBefundeFindsDiagnosisAndNestedNotes(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	pid, err := s.CreatePatient(ctx, Patient{Name: "Erika Beispiel"})
	if err != nil {
		t.Fatal(err)
	}
	data := `{"fields":{"diag":"LWS-Syndrom","anaIntro":"Schmerzen beim Heben der Einkaufstasche"},"tables":{"timeline":[{"note":"keine neurologischen Ausfälle"}]}}`
	if _, err := s.CreateBefund(ctx, Befund{PatientID: pid, Date: "2026-12-01", Title: "Erstbefund", Data: data}); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"LWS-Syndrom", "Einkaufstasche", "neurologischen"} {
		hits, err := s.SearchBefunde(ctx, q, 20)
		if err != nil {
			t.Fatalf("Suche %q: %v", q, err)
		}
		if len(hits) != 1 || hits[0].PatientName != "Erika Beispiel" {
			t.Errorf("Suche %q: %+v", q, hits)
		}
	}
	if hits, err := s.SearchBefunde(ctx, "", 20); err != nil || len(hits) != 0 {
		t.Errorf("leere Suche: %+v, %v", hits, err)
	}
}
