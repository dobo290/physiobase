package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// CalendarBlock ist eine Sperrzeit im Kalender (Pause, Fortbildung, Urlaub …).
// Sie gehört zu keinem Patienten. Eine Sperrzeit für mehrere Behandler besteht
// aus mehreren Zeilen mit derselben GroupUID.
type CalendarBlock struct {
	ID            int64
	GroupUID      string
	TherapistID   int64
	TherapistName string
	Start         time.Time
	Duration      int // Minuten (bei AllDay: Tage * 1440)
	AllDay        bool
	Title, Note   string
	Updated       time.Time
}

// End ist das exklusive Ende (ganztägig: über Kalendertage gerechnet).
func (b CalendarBlock) End() time.Time {
	if b.AllDay {
		return b.Start.AddDate(0, 0, b.AllDayDays())
	}
	return b.Start.Add(time.Duration(b.Duration) * time.Minute)
}

// AllDayDays ist die Anzahl der Kalendertage (mind. 1).
func (b CalendarBlock) AllDayDays() int { return max(1, b.Duration/MinutesPerDay) }

// LastDay ist der letzte Tag (Ende exklusiv, daher −1 Minute).
func (b CalendarBlock) LastDay() time.Time { return b.End().Add(-time.Minute) }

const blockSelect = `SELECT b.id, b.group_uid, b.therapist_id, b.starts_at, b.duration_min, b.title, b.note, b.updated_at,
	COALESCE(t.name, ''), b.all_day
	FROM calendar_blocks b LEFT JOIN therapists t ON t.id = b.therapist_id`

func scanBlock(sc scanner) (CalendarBlock, error) {
	var b CalendarBlock
	var start, upd int64
	err := sc.Scan(&b.ID, &b.GroupUID, &b.TherapistID, &start, &b.Duration, &b.Title, &b.Note, &upd, &b.TherapistName, &b.AllDay)
	b.Start, b.Updated = time.Unix(start, 0), time.Unix(upd, 0)
	return b, err
}

func (s *Store) blocks(ctx context.Context, q string, args ...any) ([]CalendarBlock, error) {
	rows, err := s.db.QueryContext(ctx, blockSelect+" "+q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CalendarBlock
	for rows.Next() {
		b, err := scanBlock(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// CalendarBlocksBetween liefert alle Sperrzeiten, die den Zeitraum berühren,
// aufsteigend – wichtig für mehrtägige ganztägige Sperrzeiten (Urlaub …).
func (s *Store) CalendarBlocksBetween(ctx context.Context, from, to time.Time) ([]CalendarBlock, error) {
	return s.blocks(ctx, `WHERE b.starts_at < ? AND b.starts_at + b.duration_min * 60 > ? ORDER BY b.starts_at, b.id`,
		to.Unix(), from.Unix())
}

func (s *Store) CalendarBlock(ctx context.Context, id int64) (CalendarBlock, error) {
	bs, err := s.blocks(ctx, `WHERE b.id = ?`, id)
	if err != nil {
		return CalendarBlock{}, err
	}
	if len(bs) == 0 {
		return CalendarBlock{}, ErrNotFound
	}
	return bs[0], nil
}

// CalendarBlockGroup liefert alle Zeilen einer Sperrzeit (eine je Behandler).
func (s *Store) CalendarBlockGroup(ctx context.Context, groupUID string) ([]CalendarBlock, error) {
	return s.blocks(ctx, `WHERE b.group_uid = ? ORDER BY b.therapist_id`, groupUID)
}

// CalendarBlockGroupForID findet die Gruppe zu einer Zeile.
func (s *Store) CalendarBlockGroupForID(ctx context.Context, id int64) (string, error) {
	var group string
	err := s.db.QueryRowContext(ctx, `SELECT group_uid FROM calendar_blocks WHERE id = ?`, id).Scan(&group)
	if err == sql.ErrNoRows {
		return "", ErrNotFound
	}
	return group, err
}

// CreateCalendarBlockGroup legt eine Sperrzeit für die angegebenen Behandler an.
func (s *Store) CreateCalendarBlockGroup(ctx context.Context, b CalendarBlock, therapistIDs []int64) (string, error) {
	if len(therapistIDs) == 0 {
		return "", ErrNoTherapist
	}
	group := randomToken(12)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	if err := insertBlocks(ctx, tx, group, b, therapistIDs); err != nil {
		tx.Rollback()
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return group, nil
}

// UpdateCalendarBlockGroup ändert Zeit, Dauer, Text und die Behandler einer Sperrzeit.
func (s *Store) UpdateCalendarBlockGroup(ctx context.Context, groupUID string, b CalendarBlock, therapistIDs []int64) error {
	if len(therapistIDs) == 0 {
		return ErrNoTherapist
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	// Einfachster Weg: alte Zeilen der Gruppe ersetzen. Die Gruppen-ID bleibt.
	if _, err := tx.ExecContext(ctx, `DELETE FROM calendar_blocks WHERE group_uid = ?`, groupUID); err != nil {
		tx.Rollback()
		return err
	}
	if err := insertBlocks(ctx, tx, groupUID, b, therapistIDs); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

func insertBlocks(ctx context.Context, tx *sql.Tx, group string, b CalendarBlock, therapistIDs []int64) error {
	for _, tid := range therapistIDs {
		if _, err := tx.ExecContext(ctx, `INSERT INTO calendar_blocks
			(group_uid, therapist_id, starts_at, duration_min, title, note, all_day)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			group, tid, b.Start.Unix(), b.Duration, b.Title, b.Note, b.AllDay); err != nil {
			return err
		}
	}
	return nil
}

// MoveCalendarBlockGroup verschiebt eine Sperrzeit (alle Behandler gemeinsam).
func (s *Store) MoveCalendarBlockGroup(ctx context.Context, groupUID string, start time.Time, duration int, allDay bool) error {
	res, err := s.db.ExecContext(ctx, `UPDATE calendar_blocks SET starts_at = ?, duration_min = ?, all_day = ?, updated_at = unixepoch()
		WHERE group_uid = ?`, start.Unix(), duration, allDay, groupUID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteCalendarBlockRow löscht eine Sperrzeit nur für einen Behandler und liefert
// die Gruppe sowie die verbleibende Anzahl zurück.
func (s *Store) DeleteCalendarBlockRow(ctx context.Context, id int64) (group string, remaining int, err error) {
	if err := s.db.QueryRowContext(ctx, `SELECT group_uid FROM calendar_blocks WHERE id = ?`, id).Scan(&group); err != nil {
		if err == sql.ErrNoRows {
			return "", 0, ErrNotFound
		}
		return "", 0, err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM calendar_blocks WHERE id = ?`, id); err != nil {
		return group, 0, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM calendar_blocks WHERE group_uid = ?`, group).Scan(&remaining); err != nil {
		return group, 0, err
	}
	return group, remaining, nil
}

func (s *Store) DeleteCalendarBlockGroup(ctx context.Context, groupUID string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM calendar_blocks WHERE group_uid = ?`, groupUID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ErrNoTherapist: eine Sperrzeit braucht mindestens einen Behandler.
var ErrNoTherapist = errors.New("bitte mindestens einen Behandler auswählen")
