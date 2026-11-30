package store

import (
	"context"
	"errors"
	"time"
)

// CalendarNote ist eine freie Notiz im Kalender: kein Patient, keine Sperre,
// nur ein Merker („Rezept bestellen“, „Herr X anrufen“). Der Behandler ist optional.
type CalendarNote struct {
	ID            int64
	UID           string
	TherapistID   int64
	TherapistName string
	Start         time.Time
	Duration      int // Minuten (bei AllDay: Tage * 1440)
	AllDay        bool
	Title, Note   string
	Updated       time.Time
}

// End ist das exklusive Ende (ganztägig: über Kalendertage gerechnet).
func (n CalendarNote) End() time.Time {
	if n.AllDay {
		return n.Start.AddDate(0, 0, n.AllDayDays())
	}
	return n.Start.Add(time.Duration(n.Duration) * time.Minute)
}

// AllDayDays ist die Anzahl der Kalendertage (mind. 1).
func (n CalendarNote) AllDayDays() int { return max(1, n.Duration/MinutesPerDay) }

// LastDay ist der letzte Tag (Ende exklusiv, daher −1 Minute).
func (n CalendarNote) LastDay() time.Time { return n.End().Add(-time.Minute) }

const noteSelect = `SELECT n.id, n.uid, COALESCE(n.therapist_id, 0), n.starts_at, n.duration_min, n.all_day,
	n.title, n.note, n.updated_at, COALESCE(t.name, '')
	FROM calendar_notes n LEFT JOIN therapists t ON t.id = n.therapist_id`

func scanNote(sc scanner) (CalendarNote, error) {
	var n CalendarNote
	var start, upd int64
	err := sc.Scan(&n.ID, &n.UID, &n.TherapistID, &start, &n.Duration, &n.AllDay,
		&n.Title, &n.Note, &upd, &n.TherapistName)
	n.Start, n.Updated = time.Unix(start, 0), time.Unix(upd, 0)
	return n, err
}

func (s *Store) notes(ctx context.Context, q string, args ...any) ([]CalendarNote, error) {
	rows, err := s.db.QueryContext(ctx, noteSelect+" "+q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CalendarNote
	for rows.Next() {
		n, err := scanNote(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// NotesBetween liefert alle Notizen, die den Zeitraum berühren, aufsteigend.
func (s *Store) NotesBetween(ctx context.Context, from, to time.Time) ([]CalendarNote, error) {
	return s.notes(ctx, `WHERE n.starts_at < ? AND n.starts_at + n.duration_min * 60 > ? ORDER BY n.starts_at, n.id`,
		to.Unix(), from.Unix())
}

func (s *Store) Note(ctx context.Context, id int64) (CalendarNote, error) {
	ns, err := s.notes(ctx, `WHERE n.id = ?`, id)
	if err != nil {
		return CalendarNote{}, err
	}
	if len(ns) == 0 {
		return CalendarNote{}, ErrNotFound
	}
	return ns[0], nil
}

func (s *Store) CreateNote(ctx context.Context, n CalendarNote) (int64, error) {
	res, err := s.db.ExecContext(ctx, `INSERT INTO calendar_notes
		(uid, therapist_id, starts_at, duration_min, all_day, title, note)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		randomToken(16), nullID(n.TherapistID), n.Start.Unix(), n.Duration, n.AllDay, n.Title, n.Note)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) UpdateNote(ctx context.Context, n CalendarNote) error {
	res, err := s.db.ExecContext(ctx, `UPDATE calendar_notes SET therapist_id = ?, starts_at = ?, duration_min = ?,
		all_day = ?, title = ?, note = ?, updated_at = unixepoch() WHERE id = ?`,
		nullID(n.TherapistID), n.Start.Unix(), n.Duration, n.AllDay, n.Title, n.Note, n.ID)
	if err != nil {
		return err
	}
	if c, _ := res.RowsAffected(); c == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteNote(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM calendar_notes WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if c, _ := res.RowsAffected(); c == 0 {
		return ErrNotFound
	}
	return nil
}

// MoveNote verschiebt eine Notiz (Ziehen im Tagesplan).
func (s *Store) MoveNote(ctx context.Context, id int64, start time.Time, duration int, allDay bool) error {
	res, err := s.db.ExecContext(ctx, `UPDATE calendar_notes SET starts_at = ?, duration_min = ?, all_day = ?,
		updated_at = unixepoch() WHERE id = ?`, start.Unix(), duration, allDay, id)
	if err != nil {
		return err
	}
	if c, _ := res.RowsAffected(); c == 0 {
		return ErrNotFound
	}
	return nil
}

// ErrNoteNoTitle: eine Notiz braucht einen Text.
var ErrNoteNoTitle = errors.New("bitte einen Text für die Notiz eintragen")
