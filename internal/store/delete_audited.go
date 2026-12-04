package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Die folgenden Methoden führen eine Löschung und den zugehörigen
// Protokolleintrag in derselben Transaktion aus. Damit gilt: entweder ist beides
// gespeichert oder nichts. Ein Abbruch zwischen Löschung und Protokoll – etwa ein
// Prozessende – kann so keinen unprotokollierten Datenverlust hinterlassen.

// audited löst den Patienteneintrag aus und schreibt den Protokolleintrag.
func (s *Store) audited(ctx context.Context, tx *sql.Tx, e AuditEntry) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO audit_log
		(user_id,username,action,entity,entity_id,patient_id,detail)
		VALUES (?,?,?,?,?,?,?)`,
		nullID(e.UserID), e.Username, e.Action, e.Entity, e.EntityID, nullID(e.PatientID), e.Detail)
	if err != nil {
		return fmt.Errorf("protokolleintrag: %w", err)
	}
	return nil
}

// DeletePatientAudited löscht einen Patienten samt Protokolleintrag.
func (s *Store) DeletePatientAudited(ctx context.Context, id int64, e AuditEntry) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `DELETE FROM patients WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if err := s.audited(ctx, tx, e); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteBefundAudited löscht einen Befund samt Protokolleintrag.
func (s *Store) DeleteBefundAudited(ctx context.Context, id int64, e AuditEntry) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var pid int64
	err = tx.QueryRowContext(ctx, `DELETE FROM befunde WHERE id=? RETURNING patient_id`, id).Scan(&pid)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	if err := s.audited(ctx, tx, e); err != nil {
		return 0, err
	}
	return pid, tx.Commit()
}

// DeleteSessionAudited löscht einen Behandlungseintrag samt Protokolleintrag.
func (s *Store) DeleteSessionAudited(ctx context.Context, id int64, e AuditEntry) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var pid int64
	err = tx.QueryRowContext(ctx, `DELETE FROM sessions WHERE id=? RETURNING patient_id`, id).Scan(&pid)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	if err := s.audited(ctx, tx, e); err != nil {
		return 0, err
	}
	return pid, tx.Commit()
}

// DeletePrescriptionAudited löscht eine Verordnung samt Protokolleintrag.
func (s *Store) DeletePrescriptionAudited(ctx context.Context, id int64, e AuditEntry) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var patientID int64
	err = tx.QueryRowContext(ctx, `SELECT patient_id FROM prescriptions WHERE id=?`, id).Scan(&patientID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM appointment_prescription_measures WHERE prescription_measure_id IN (SELECT id FROM prescription_measures WHERE prescription_id=?)`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM prescription_measures WHERE prescription_id=?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE appointments SET prescription_id=NULL WHERE prescription_id=?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM prescriptions WHERE id=?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE patients SET updated_at=unixepoch() WHERE id=?`, patientID); err != nil {
		return err
	}
	if err := s.audited(ctx, tx, e); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteDocAudited löscht ein Dokument samt Protokolleintrag.
func (s *Store) DeleteDocAudited(ctx context.Context, id int64, e AuditEntry) (Doc, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Doc{}, err
	}
	defer tx.Rollback()
	var d Doc
	err = tx.QueryRowContext(ctx, `DELETE FROM patient_docs WHERE id=? RETURNING id, patient_id, filename`, id).
		Scan(&d.ID, &d.PatientID, &d.Filename)
	if errors.Is(err, sql.ErrNoRows) {
		return Doc{}, ErrNotFound
	}
	if err != nil {
		return Doc{}, err
	}
	if err := s.audited(ctx, tx, e); err != nil {
		return Doc{}, err
	}
	return d, tx.Commit()
}

// DeleteSummaryAudited löscht eine Zusammenfassung samt Protokolleintrag.
func (s *Store) DeleteSummaryAudited(ctx context.Context, id int64, e AuditEntry) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var pid int64
	err = tx.QueryRowContext(ctx, `DELETE FROM summaries WHERE id=? RETURNING patient_id`, id).Scan(&pid)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	if err := s.audited(ctx, tx, e); err != nil {
		return 0, err
	}
	return pid, tx.Commit()
}

// AuditLogAll liefert sämtliche Einträge eines Patienten ohne Obergrenze,
// seitenweise gelesen – für den vollständigen Patientenexport (Art. 15 DSGVO).
func (s *Store) AuditLogAll(ctx context.Context, patientID int64) ([]AuditEntry, error) {
	const page = 500
	var out []AuditEntry
	for offset := 0; ; offset += page {
		batch, err := s.auditLogPage(ctx, patientID, page, offset)
		if err != nil {
			return nil, err
		}
		out = append(out, batch...)
		if len(batch) < page {
			break
		}
	}
	return out, nil
}

// auditLogPage liest eine Seite Protokolleinträge eines Patienten.
func (s *Store) auditLogPage(ctx context.Context, patientID int64, limit, offset int) ([]AuditEntry, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,created_at,COALESCE(user_id,0),username,action,entity,entity_id,COALESCE(patient_id,0),detail
		FROM audit_log WHERE patient_id=? ORDER BY id DESC LIMIT ? OFFSET ?`, patientID, limit, offset)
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

// HandoutOwner liefert den Patienten eines Handouts (0 = nicht patientengebunden).
func (s *Store) HandoutOwner(ctx context.Context, id int64) (int64, error) {
	var pid sql.NullInt64
	err := s.db.QueryRowContext(ctx, `SELECT patient_id FROM handouts WHERE id=?`, id).Scan(&pid)
	if err != nil {
		return 0, notFound(err)
	}
	return pid.Int64, nil
}

// DeleteHandoutAudited löscht ein Handout samt Protokolleintrag.
func (s *Store) DeleteHandoutAudited(ctx context.Context, id int64, e AuditEntry) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `DELETE FROM handouts WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if err := s.audited(ctx, tx, e); err != nil {
		return err
	}
	return tx.Commit()
}

// DeletePatientTestAudited entfernt einen Test samt seinen Durchführungen und
// schreibt den Protokolleintrag in derselben Transaktion. Testergebnisse sind
// Verlaufsmessungen und damit Teil der Patientenakte – die Aufbewahrungsfrist
// gilt auch für sie.
func (s *Store) DeletePatientTestAudited(ctx context.Context, pid, eid int64, e AuditEntry) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM test_runs WHERE patient_id=? AND entry_id=?`, pid, eid); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM patient_tests WHERE patient_id=? AND entry_id=?`, pid, eid)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `UPDATE patients SET updated_at=unixepoch() WHERE id=?`, pid); err != nil {
		return err
	}
	if err := s.audited(ctx, tx, e); err != nil {
		return err
	}
	return tx.Commit()
}
