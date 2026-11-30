package store

import (
	"context"
	"testing"
	"time"
)

func TestCalendarBlockGroup(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	if err := s.CreateTherapist(ctx, "Anna"); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateTherapist(ctx, "Bernd"); err != nil {
		t.Fatal(err)
	}
	ths, err := s.Therapists(ctx, true)
	if err != nil || len(ths) != 2 {
		t.Fatalf("Therapists: %v (%d)", err, len(ths))
	}
	start := time.Date(2026, 3, 2, 12, 0, 0, 0, time.Local)
	b := CalendarBlock{Start: start, Duration: 30, Title: "Pause", Note: "Mittag"}
	group, err := s.CreateCalendarBlockGroup(ctx, b, []int64{ths[0].ID, ths[1].ID})
	if err != nil || group == "" {
		t.Fatalf("CreateCalendarBlockGroup: %v", err)
	}
	day := time.Date(2026, 3, 2, 0, 0, 0, 0, time.Local)
	blocks, err := s.CalendarBlocksBetween(ctx, day, day.AddDate(0, 0, 1))
	if err != nil || len(blocks) != 2 {
		t.Fatalf("CalendarBlocksBetween: %v (%d)", err, len(blocks))
	}
	if blocks[0].Title != "Pause" || blocks[0].TherapistName == "" {
		t.Fatalf("Block unvollständig: %+v", blocks[0])
	}
	if g, err := s.CalendarBlockGroupForID(ctx, blocks[0].ID); err != nil || g != group {
		t.Fatalf("GroupForID = %q (%v), erwartet %q", g, err, group)
	}
	// Verschieben gilt für die ganze Gruppe.
	if err := s.MoveCalendarBlockGroup(ctx, group, start.Add(time.Hour), 45, false); err != nil {
		t.Fatal(err)
	}
	blocks, _ = s.CalendarBlocksBetween(ctx, day, day.AddDate(0, 0, 1))
	if len(blocks) != 2 || !blocks[0].Start.Equal(start.Add(time.Hour)) || blocks[0].Duration != 45 {
		t.Fatalf("Verschieben: %+v", blocks)
	}
	// Behandler-Auswahl verkleinern.
	if err := s.UpdateCalendarBlockGroup(ctx, group, b, []int64{ths[0].ID}); err != nil {
		t.Fatal(err)
	}
	blocks, _ = s.CalendarBlocksBetween(ctx, day, day.AddDate(0, 0, 1))
	if len(blocks) != 1 {
		t.Fatalf("nach Verkleinern: %d Blöcke", len(blocks))
	}
	// Einzelne Zeile löschen: die Sperrzeit ist danach ganz weg.
	if _, remaining, err := s.DeleteCalendarBlockRow(ctx, blocks[0].ID); err != nil || remaining != 0 {
		t.Fatalf("DeleteCalendarBlockRow: %v, übrig %d", err, remaining)
	}
	if blocks, _ := s.CalendarBlocksBetween(ctx, day, day.AddDate(0, 0, 1)); len(blocks) != 0 {
		t.Fatalf("nach Einzel-Löschen noch %d Blöcke", len(blocks))
	}
	// Ganze Gruppe löschen.
	group2, err := s.CreateCalendarBlockGroup(ctx, b, []int64{ths[0].ID, ths[1].ID})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteCalendarBlockGroup(ctx, group2); err != nil {
		t.Fatal(err)
	}
	if blocks, _ := s.CalendarBlocksBetween(ctx, day, day.AddDate(0, 0, 1)); len(blocks) != 0 {
		t.Fatalf("nach Gruppen-Löschen noch %d Blöcke", len(blocks))
	}
}
