package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ErrRetention ist der Fehler, wenn eine Löschung vor Ablauf der gesetzlichen
// Aufbewahrungsfrist versucht wird.
var ErrRetention = errors.New("aufbewahrungsfrist läuft noch")

// RetentionUntil berechnet das Datum, ab dem gelöscht werden darf (§ 630f Abs. 3
// BGB). Die Frist beginnt mit der letzten dokumentierten Behandlung – also dem
// spätesten Datum aus Befunden, Behandlungsverlauf, Terminen, Verordnungen,
// Dokumenten, Zusammenfassungen, Testdurchführungen und Handouts.
// Ein leeres Ergebnis bedeutet: keine Frist (abgeschaltet oder keine Behandlung).
func (s *Store) RetentionUntil(ctx context.Context, patientID int64, years int) (string, error) {
	if years <= 0 {
		return "", nil
	}
	// Jede Quelle, die zur Patientenakte gehört, zählt mit. Fehlt eine hier, kann
	// eine Akte ohne die übrigen Belege eine leere Frist bekommen – und wäre dann
	// löschbar, obwohl sie aufbewahrungspflichtige Inhalte hat.
	var last sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT max(d) FROM (
		SELECT max(date) AS d FROM befunde WHERE patient_id=? AND date<>''
		UNION ALL SELECT max(date) FROM sessions WHERE patient_id=? AND date<>''
		UNION ALL SELECT date(starts_at,'unixepoch','localtime') FROM appointments WHERE patient_id=? AND cancelled=0
		UNION ALL SELECT max(prescription_date) FROM prescriptions WHERE patient_id=?
		UNION ALL SELECT max(date) FROM patient_docs WHERE patient_id=? AND date<>''
		UNION ALL SELECT max(date) FROM summaries WHERE patient_id=? AND date<>''
		UNION ALL SELECT max(date) FROM test_runs WHERE patient_id=? AND date<>''
		UNION ALL SELECT date(created_at,'unixepoch','localtime') FROM handouts WHERE patient_id=?
	)`, patientID, patientID, patientID, patientID, patientID, patientID, patientID, patientID).Scan(&last)
	if err != nil {
		return "", err
	}
	if !last.Valid || last.String == "" {
		return "", nil
	}
	d, err := time.Parse("2006-01-02", last.String)
	if err != nil {
		// Unlesbares Datum: keine Frist berechnen, aber auch nicht irreführend
		// sperren. Der Aufrufer sieht einen leeren Wert.
		return "", fmt.Errorf("datum %q nicht lesbar: %w", last.String, err)
	}
	return d.AddDate(years, 0, 0).Format("2006-01-02"), nil
}

// RetentionState liefert das Sperrdatum und ob eine Löschung derzeit blockiert ist.
func (s *Store) RetentionState(ctx context.Context, patientID int64, years int) (until string, blocked bool, err error) {
	until, err = s.RetentionUntil(ctx, patientID, years)
	if err != nil || until == "" {
		return until, false, err
	}
	today := time.Now().Format("2006-01-02")
	return until, today < until, nil
}

// EnsureDeletable prüft die Aufbewahrungsfrist. Ist sie noch nicht abgelaufen und
// liegt keine dokumentierte Ausnahme vor, wird ErrRetention zurückgegeben.
// override muss vom Aufrufer nur bei einer bewussten, protokollierten Ausnahme
// (Art. 17 DSGVO) gesetzt werden.
func (s *Store) EnsureDeletable(ctx context.Context, patientID int64, years int, override bool) (string, error) {
	until, blocked, err := s.RetentionState(ctx, patientID, years)
	if err != nil {
		return until, err
	}
	if blocked && !override {
		return until, fmt.Errorf("%w (bis %s)", ErrRetention, until)
	}
	return until, nil
}

// AuditRetentionUntil liefert das Datum, bis zu dem ein Protokolleintrag
// aufzubewahren ist. Protokolleinträge dokumentieren Änderungen an der
// Patientenakte und teilen daher deren Aufbewahrungsfrist (§ 630f Abs. 3 BGB):
// solange die Akte aufzubewahren ist, muss auch nachvollziehbar bleiben, wer sie
// verändert hat. Einträge ohne Patientenbezug (Systemereignisse) folgen der
// längsten Frist und werden nicht automatisch entfernt.
func (s *Store) AuditRetentionUntil(ctx context.Context, patientID int64, years int) (string, error) {
	if patientID <= 0 {
		return "", nil
	}
	return s.RetentionUntil(ctx, patientID, years)
}
