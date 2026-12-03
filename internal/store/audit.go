package store

import (
	"context"
	"time"
)

// AuditEntry ist ein append-only Protokolleintrag: wer hat wann was geändert
// oder gelöscht. Einträge werden nie aktualisiert oder gelöscht – das ist die
// Grundlage für die Nachvollziehbarkeit nach § 630f BGB.
type AuditEntry struct {
	ID        int64
	CreatedAt time.Time
	UserID    int64
	Username  string
	Action    string // create, update, delete, close
	Entity    string // patient, prescription, appointment, befund, session, ...
	EntityID  int64
	PatientID int64
	Detail    string
}

// LogAudit schreibt einen Protokolleintrag. Fehler werden bewusst nicht an den
// Aufrufer weitergereicht: eine fehlgeschlagene Protokollierung darf eine
// fachliche Aktion nicht verhindern, wird aber geloggt (slog im Aufrufer).
func (s *Store) LogAudit(ctx context.Context, e AuditEntry) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO audit_log
		(user_id,username,action,entity,entity_id,patient_id,detail)
		VALUES (?,?,?,?,?,?,?)`,
		nullID(e.UserID), e.Username, e.Action, e.Entity, e.EntityID, nullID(e.PatientID), e.Detail)
	return err
}

// AuditLog liefert die neuesten Einträge, optional gefiltert nach Patient.
func (s *Store) AuditLog(ctx context.Context, patientID int64, limit int) ([]AuditEntry, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	query := `SELECT id,created_at,COALESCE(user_id,0),username,action,entity,entity_id,COALESCE(patient_id,0),detail
		FROM audit_log`
	args := []any{}
	if patientID > 0 {
		query += ` WHERE patient_id=?`
		args = append(args, patientID)
	}
	query += ` ORDER BY id DESC LIMIT ?`
	args = append(args, limit)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AuditEntry
	for rows.Next() {
		var e AuditEntry
		var created int64
		if err := rows.Scan(&e.ID, &created, &e.UserID, &e.Username, &e.Action, &e.Entity,
			&e.EntityID, &e.PatientID, &e.Detail); err != nil {
			return nil, err
		}
		e.CreatedAt = time.Unix(created, 0)
		out = append(out, e)
	}
	return out, rows.Err()
}
