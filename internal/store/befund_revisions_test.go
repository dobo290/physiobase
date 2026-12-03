package store

import (
	"context"
	"testing"
)

// TestBefundRevisionsAreImmutable prüft § 630f Abs. 2 BGB: Nach jeder Änderung
// bleibt der ursprüngliche Inhalt mit Zeitpunkt und Bearbeiter erhalten, und die
// Fassungen können nicht mehr verändert werden.
func TestBefundRevisionsAreImmutable(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	pid, err := s.CreatePatient(ctx, Patient{Name: "Revisionstest"})
	if err != nil {
		t.Fatal(err)
	}
	id, err := s.CreateBefund(ctx, Befund{PatientID: pid, Date: "2026-01-10", Title: "Erstbefund", Data: `{"diagnose":"Lumbalgie"}`})
	if err != nil {
		t.Fatal(err)
	}

	// Ohne Änderung entsteht keine Revision.
	if err := s.UpdateBefundBy(ctx, Befund{ID: id, PatientID: pid, Date: "2026-01-10", Title: "Erstbefund", Data: `{"diagnose":"Lumbalgie"}`}, 1, "admin", "Test"); err != nil {
		t.Fatal(err)
	}
	revs, err := s.BefundRevisions(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if len(revs) != 0 {
		t.Fatalf("ohne Änderung keine Revision erwartet, hat %d", len(revs))
	}

	// Erste echte Änderung -> Revision 1 mit dem alten Inhalt.
	if err := s.UpdateBefundBy(ctx, Befund{ID: id, PatientID: pid, Date: "2026-01-10", Title: "Erstbefund", Data: `{"diagnose":"Lumbalgie, korrigiert"}`}, 7, "therapeut1", "Korrektur Diagnose"); err != nil {
		t.Fatal(err)
	}
	revs, _ = s.BefundRevisions(ctx, id)
	if len(revs) != 1 {
		t.Fatalf("erwartet 1 Revision, hat %d", len(revs))
	}
	r1 := revs[0]
	if r1.RevisionNo != 1 || r1.AuthorName != "therapeut1" || r1.Reason != "Korrektur Diagnose" {
		t.Errorf("Revision 1 falsch: %+v", r1)
	}
	if r1.Data != `{"diagnose":"Lumbalgie"}` {
		t.Errorf("alter Inhalt nicht erhalten: %q", r1.Data)
	}

	// Zweite Änderung -> Revision 2.
	if err := s.UpdateBefundBy(ctx, Befund{ID: id, PatientID: pid, Date: "2026-01-11", Title: "Erstbefund", Data: `{"diagnose":"Lumbalgie, korrigiert"}`}, 7, "therapeut1", "Datum"); err != nil {
		t.Fatal(err)
	}
	revs, _ = s.BefundRevisions(ctx, id)
	if len(revs) != 2 || revs[0].RevisionNo != 2 {
		t.Fatalf("erwartet 2 Revisionen (neueste zuerst), hat %d", len(revs))
	}

	// Unveränderlichkeit: UPDATE auf eine Revision muss scheitern.
	if _, err := s.db.ExecContext(ctx, `UPDATE befund_revisions SET data='gefälscht' WHERE id=?`, r1.ID); err == nil {
		t.Error("UPDATE auf befund_revisions wurde erlaubt")
	}
	again, err := s.BefundRevision(ctx, r1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if again.Data != `{"diagnose":"Lumbalgie"}` {
		t.Errorf("Revision wurde verändert: %q", again.Data)
	}

	// Der aktuelle Befund trägt den neuen Stand.
	cur, _ := s.Befund(ctx, id)
	if cur.Data != `{"diagnose":"Lumbalgie, korrigiert"}` || cur.Date != "2026-01-11" {
		t.Errorf("aktueller Befund falsch: %+v", cur)
	}
}
