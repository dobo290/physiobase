package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestCalendarNotes(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	if err := s.CreateTherapist(ctx, "Anna Schmidt"); err != nil {
		t.Fatal(err)
	}
	ths, err := s.Therapists(ctx, false)
	if err != nil || len(ths) == 0 {
		t.Fatalf("Therapists: %v (%d)", err, len(ths))
	}
	start := time.Date(2026, 3, 2, 14, 0, 0, 0, time.Local)
	id, err := s.CreateNote(ctx, CalendarNote{
		Start: start, Duration: 30, Title: "Anruf", Note: "Herr Müller zurückrufen", TherapistID: ths[0].ID,
	})
	if err != nil {
		t.Fatalf("CreateNote: %v", err)
	}
	n, err := s.Note(ctx, id)
	if err != nil {
		t.Fatalf("Note: %v", err)
	}
	if n.Title != "Anruf" || n.Note == "" || n.TherapistName == "" || n.AllDay {
		t.Fatalf("Notiz unvollständig: %+v", n)
	}
	if !n.End().Equal(start.Add(30 * time.Minute)) {
		t.Fatalf("Ende = %v", n.End())
	}

	// Sichtbar am Tag selbst, nicht am Folgetag.
	day := time.Date(2026, 3, 2, 0, 0, 0, 0, time.Local)
	if ns, _ := s.NotesBetween(ctx, day, day.AddDate(0, 0, 1)); len(ns) != 1 {
		t.Fatalf("NotesBetween Tag: %d", len(ns))
	}
	if ns, _ := s.NotesBetween(ctx, day.AddDate(0, 0, 1), day.AddDate(0, 0, 3)); len(ns) != 0 {
		t.Fatalf("NotesBetween Folgetag: %d", len(ns))
	}

	// Ändern: ganztägig über drei Tage.
	n.AllDay = true
	n.Start = day
	n.Duration = 3 * MinutesPerDay
	n.Note = "Kurzurlaub"
	if err := s.UpdateNote(ctx, n); err != nil {
		t.Fatalf("UpdateNote: %v", err)
	}
	got, _ := s.Note(ctx, id)
	if !got.AllDay || got.AllDayDays() != 3 {
		t.Fatalf("AllDay = %v, Tage = %d", got.AllDay, got.AllDayDays())
	}
	if last := got.LastDay().Format("2006-01-02"); last != "2026-03-04" {
		t.Fatalf("LastDay = %s", last)
	}
	// Ein mehrtägiger Eintrag ist an jedem berührten Tag sichtbar.
	for d := range 3 {
		from := day.AddDate(0, 0, d)
		if ns, _ := s.NotesBetween(ctx, from, from.AddDate(0, 0, 1)); len(ns) != 1 {
			t.Fatalf("Tag %d: %d Notizen", d+1, len(ns))
		}
	}
	// … und auch, wenn das Fenster mitten im Eintrag beginnt.
	if ns, _ := s.NotesBetween(ctx, day.AddDate(0, 0, 2), day.AddDate(0, 0, 3)); len(ns) != 1 {
		t.Fatalf("Fenster im Eintrag: %d", len(ns))
	}

	// Verschieben.
	if err := s.MoveNote(ctx, id, day.AddDate(0, 0, 5), 30, false); err != nil {
		t.Fatalf("MoveNote: %v", err)
	}
	if moved, _ := s.Note(ctx, id); moved.AllDay || !moved.Start.Equal(day.AddDate(0, 0, 5)) {
		t.Fatalf("nach MoveNote: %+v", moved)
	}

	// Löschen.
	if err := s.DeleteNote(ctx, id); err != nil {
		t.Fatalf("DeleteNote: %v", err)
	}
	if _, err := s.Note(ctx, id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("nach DeleteNote: %v", err)
	}
	if err := s.DeleteNote(ctx, id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("zweites DeleteNote: %v", err)
	}
}
