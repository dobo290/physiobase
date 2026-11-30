package store

import (
	"context"
	"testing"
	"time"
)

// TestAllDayEntries prüft die Speicherung und die Überlappungsabfragen für
// ganztägige Termine und Sperrzeiten über mehrere Tage.
func TestAllDayEntries(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	if _, err := s.CreatePatient(ctx, Patient{Name: "Hans Müller"}); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateTherapist(ctx, "Anna Schmidt"); err != nil {
		t.Fatal(err)
	}
	ps, _ := s.Patients(ctx, "", false)
	ths, _ := s.Therapists(ctx, false)
	pid, tid := ps[0].ID, ths[0].ID

	day := time.Date(2026, 3, 2, 0, 0, 0, 0, time.Local)
	// Reha: drei ganze Tage für einen Patienten.
	a := Appointment{
		PatientID: pid, TherapistID: tid, Start: day, Duration: 3 * MinutesPerDay,
		AllDay: true, Title: "Reha",
	}
	id, err := s.CreateAppointment(ctx, a)
	if err != nil {
		t.Fatalf("CreateAppointment: %v", err)
	}
	got, err := s.Appointment(ctx, id)
	if err != nil {
		t.Fatalf("Appointment: %v", err)
	}
	if !got.AllDay || got.AllDayDays() != 3 {
		t.Fatalf("AllDay = %v, Tage = %d", got.AllDay, got.AllDayDays())
	}
	if last := got.LastDay().Format("2006-01-02"); last != "2026-03-04" {
		t.Fatalf("LastDay = %s", last)
	}
	// An jedem berührten Tag sichtbar, am Tag danach nicht mehr.
	for d := range 3 {
		from := day.AddDate(0, 0, d)
		if as, _ := s.AppointmentsBetween(ctx, from, from.AddDate(0, 0, 1), 0); len(as) != 1 {
			t.Fatalf("Tag %d: %d Termine", d+1, len(as))
		}
	}
	if as, _ := s.AppointmentsBetween(ctx, day.AddDate(0, 0, 3), day.AddDate(0, 0, 4), 0); len(as) != 0 {
		t.Fatalf("Tag danach: %d Termine", len(as))
	}
	// Auch wenn das Fenster mitten im Eintrag beginnt.
	if as, _ := s.AppointmentsBetween(ctx, day.AddDate(0, 0, 2), day.AddDate(0, 0, 3), 0); len(as) != 1 {
		t.Fatalf("Fenster im Eintrag: %d", len(as))
	}

	// Sperrzeit Urlaub vom 5. bis 7.
	b := CalendarBlock{Start: day.AddDate(0, 0, 3), Duration: 3 * MinutesPerDay, AllDay: true, Title: "Urlaub"}
	group, err := s.CreateCalendarBlockGroup(ctx, b, []int64{tid})
	if err != nil {
		t.Fatalf("CreateCalendarBlockGroup: %v", err)
	}
	bs, err := s.CalendarBlocksBetween(ctx, day.AddDate(0, 0, 4), day.AddDate(0, 0, 5))
	if err != nil || len(bs) != 1 {
		t.Fatalf("CalendarBlocksBetween: %v (%d)", err, len(bs))
	}
	if !bs[0].AllDay || bs[0].AllDayDays() != 3 {
		t.Fatalf("Sperrzeit AllDay = %v, Tage = %d", bs[0].AllDay, bs[0].AllDayDays())
	}
	// Verschieben behält ganztägig.
	if err := s.MoveCalendarBlockGroup(ctx, group, day.AddDate(0, 0, 10), 2*MinutesPerDay, true); err != nil {
		t.Fatal(err)
	}
	bs, _ = s.CalendarBlocksBetween(ctx, day.AddDate(0, 0, 10), day.AddDate(0, 0, 11))
	if len(bs) != 1 || !bs[0].AllDay || bs[0].AllDayDays() != 2 {
		t.Fatalf("nach Verschieben: %+v", bs)
	}
}
