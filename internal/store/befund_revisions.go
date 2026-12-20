package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// BefundRevision ist der unveränderliche Inhalt eines Befunds vor einer
// Änderung. § 630f Abs. 2 BGB: "Berichtigungen und Änderungen von Eintragungen
// in der Patientenakte sind nur zulässig, wenn neben dem ursprünglichen Inhalt
// erkennbar bleibt, wann sie vorgenommen worden sind."
type BefundRevision struct {
	ID         int64
	BefundID   int64
	PatientID  int64
	RevisionNo int
	Date       string
	Title      string
	Data       string
	AuthorID   int64
	AuthorName string
	Reason     string
	Created    time.Time
}

// UpdateBefund speichert einen Befund ohne Revisionsdatensatz. Für die
// Patientenakte ist UpdateBefundBy die richtige Methode: sie legt vorher eine
// Revision mit dem bisherigen Inhalt an.
func (s *Store) UpdateBefund(ctx context.Context, b Befund) error {
	return s.UpdateBefundBy(ctx, b, 0, "", "Änderung")
}

// UpdateBefundBy speichert den Befund und schreibt den bisherigen Inhalt als
// Revision. Schreibt der Benutzer nichts Neues, entsteht keine Revision.
func (s *Store) UpdateBefundBy(ctx context.Context, b Befund, authorID int64, authorName, reason string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var old Befund
	var created, updated int64
	err = tx.QueryRowContext(ctx, `SELECT id, patient_id, date, title, form_id, data, version, created_at, updated_at
		FROM befunde WHERE id=?`, b.ID).
		Scan(&old.ID, &old.PatientID, &old.Date, &old.Title, &old.FormID, &old.Data, &old.Version, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if b.Version > 0 && old.Version != b.Version {
		return ErrVersionConflict
	}

	// Nur bei echter inhaltlicher Änderung eine Revision anlegen.
	if old.Date != b.Date || old.Title != b.Title || old.Data != b.Data {
		var next int
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(max(revision_no),0)+1 FROM befund_revisions WHERE befund_id=?`, b.ID).Scan(&next); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO befund_revisions
			(befund_id,patient_id,revision_no,date,title,data,author_id,author_name,reason)
			VALUES (?,?,?,?,?,?,?,?,?)`,
			b.ID, old.PatientID, next, old.Date, old.Title, old.Data,
			nullID(authorID), authorName, reason); err != nil {
			return err
		}
	}

	res, err := tx.ExecContext(ctx, `UPDATE befunde SET date=?, title=?, data=?, version=version+1, updated_at=unixepoch() WHERE id=? AND version=?`,
		b.Date, b.Title, b.Data, b.ID, old.Version)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrVersionConflict
	}
	if _, err := tx.ExecContext(ctx, `UPDATE patients SET updated_at=unixepoch() WHERE id=?`, old.PatientID); err != nil {
		return err
	}
	return tx.Commit()
}

const befundRevisionCols = `id,befund_id,patient_id,revision_no,date,title,data,
	COALESCE(author_id,0),author_name,reason,created_at`

func (s *Store) befundRevisions(ctx context.Context, befundID int64) ([]BefundRevision, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+befundRevisionCols+`
		FROM befund_revisions WHERE befund_id=? ORDER BY revision_no DESC`, befundID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BefundRevision
	for rows.Next() {
		var r BefundRevision
		var created int64
		if err := rows.Scan(&r.ID, &r.BefundID, &r.PatientID, &r.RevisionNo, &r.Date, &r.Title, &r.Data,
			&r.AuthorID, &r.AuthorName, &r.Reason, &created); err != nil {
			return nil, err
		}
		r.Created = time.Unix(created, 0)
		out = append(out, r)
	}
	return out, rows.Err()
}

// BefundRevisions liefert alle früheren Fassungen eines Befunds, neueste zuerst.
func (s *Store) BefundRevisions(ctx context.Context, befundID int64) ([]BefundRevision, error) {
	return s.befundRevisions(ctx, befundID)
}

// BefundRevision liefert eine einzelne frühere Fassung.
func (s *Store) BefundRevision(ctx context.Context, id int64) (BefundRevision, error) {
	var r BefundRevision
	var created int64
	err := s.db.QueryRowContext(ctx, `SELECT `+befundRevisionCols+`
		FROM befund_revisions WHERE id=?`, id).
		Scan(&r.ID, &r.BefundID, &r.PatientID, &r.RevisionNo, &r.Date, &r.Title, &r.Data,
			&r.AuthorID, &r.AuthorName, &r.Reason, &created)
	r.Created = time.Unix(created, 0)
	return r, notFound(err)
}
