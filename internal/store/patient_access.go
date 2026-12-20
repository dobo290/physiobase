package store

import (
	"context"
	"errors"
	"strings"
	"time"
)

// PatientAccess beschreibt die Zugriffsberrechtigung einer Benutzer*in auf eine
// Patientenakte (entweder regulär zugewiesen oder als befristete Vertretung).
type PatientAccess struct {
	PatientID   int64
	UserID      int64
	Username    string
	DisplayName string
	Kind        string // "assigned" oder "locum"
	ValidUntil  string // YYYY-MM-DD, leer = unbefristet
	GrantedBy   int64
	Note        string
	Created     time.Time
}

// Name liefert den Anzeigenamen oder den Benutzernamen.
func (a PatientAccess) Name() string {
	if a.DisplayName != "" {
		return a.DisplayName
	}
	return a.Username
}

// Expired meldet, ob eine befristete Freigabe vor dem Stichtag abgelaufen ist.
func (a PatientAccess) Expired(today string) bool {
	return a.ValidUntil != "" && a.ValidUntil < today
}

// UserSubstitution beschreibt eine zeitlich begrenzte Vertretung (Locum-Modus):
// SubstituteUserID darf im Zeitraum [DateFrom, DateTo] die der PrincipalUserID
// zugewiesenen Patientenakten öffnen.
type UserSubstitution struct {
	ID               int64
	SubstituteUserID int64
	SubstituteName   string
	PrincipalUserID  int64
	PrincipalName    string
	DateFrom         string // YYYY-MM-DD (inkl.)
	DateTo           string // YYYY-MM-DD (inkl.)
	Note             string
	CreatedBy        int64
	Created          time.Time
}

// ActiveOn meldet, ob die Vertretung am angegebenen Datum (YYYY-MM-DD) gilt.
func (u UserSubstitution) ActiveOn(today string) bool {
	return u.DateFrom != "" && u.DateTo != "" && u.DateFrom <= today && today <= u.DateTo
}

// patientAccessSubquery liefert eine SQL-Bedingung für p.id (Patienten-Alias "p")
// mit exakt 5 Parametern: (userID, today, today, userID, today, today) -> 6 Parameter.
const patientAccessWhereSQL = `(
	EXISTS (
		SELECT 1 FROM patient_access pa
		WHERE pa.patient_id = p.id AND pa.user_id = ?
		  AND (pa.valid_until = '' OR pa.valid_until >= ?)
	)
	OR EXISTS (
		SELECT 1 FROM patient_access pa
		JOIN user_substitutions us ON us.principal_user_id = pa.user_id
		WHERE pa.patient_id = p.id
		  AND pa.kind = 'assigned'
		  AND (pa.valid_until = '' OR pa.valid_until >= ?)
		  AND us.substitute_user_id = ?
		  AND us.date_from <= ? AND us.date_to >= ?
	)
)`

func patientAccessArgs(userID int64, today string) []any {
	return []any{userID, today, today, userID, today, today}
}

// CanAccessPatient prüft serverseitig, ob ein Benutzerkonto eine Patientenakte
// öffnen darf (ASVS V8.2.2, § 203 StGB).
// Admins, Empfang und Redaktion sind von der Fallzuordnung ausgenommen (Empfang
// und Redaktion unterliegen eigenen Routen- und Feldbeschränkungen).
func (s *Store) CanAccessPatient(ctx context.Context, userID int64, role string, patientID int64, scoped bool, today string) (bool, error) {
	if role == "admin" || role == "reception" || role == "editor" || !scoped {
		return true, nil
	}
	if userID <= 0 || patientID <= 0 {
		return false, nil
	}
	if today == "" {
		today = time.Now().Format("2006-01-02")
	}
	var allowed bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM patient_access pa
		WHERE pa.patient_id = ? AND pa.user_id = ?
		  AND (pa.valid_until = '' OR pa.valid_until >= ?)
		UNION ALL
		SELECT 1 FROM patient_access pa
		JOIN user_substitutions us ON us.principal_user_id = pa.user_id
		WHERE pa.patient_id = ?
		  AND pa.kind = 'assigned'
		  AND (pa.valid_until = '' OR pa.valid_until >= ?)
		  AND us.substitute_user_id = ?
		  AND us.date_from <= ? AND us.date_to >= ?
	)`, patientID, userID, today, patientID, today, userID, today, today).Scan(&allowed)
	return allowed, err
}

// AccessiblePatientIDs liefert alle Patienten-IDs, auf die ein Benutzerkonto
// (inkl. aktiver Vertretungen) am Stichtag zugreifen darf.
func (s *Store) AccessiblePatientIDs(ctx context.Context, userID int64, today string) (map[int64]bool, error) {
	if today == "" {
		today = time.Now().Format("2006-01-02")
	}
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT patient_id FROM (
		SELECT pa.patient_id FROM patient_access pa
		WHERE pa.user_id = ? AND (pa.valid_until = '' OR pa.valid_until >= ?)
		UNION
		SELECT pa.patient_id FROM patient_access pa
		JOIN user_substitutions us ON us.principal_user_id = pa.user_id
		WHERE pa.kind = 'assigned'
		  AND (pa.valid_until = '' OR pa.valid_until >= ?)
		  AND us.substitute_user_id = ?
		  AND us.date_from <= ? AND us.date_to >= ?
	)`, userID, today, today, userID, today, today)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var pid int64
		if err := rows.Scan(&pid); err != nil {
			return nil, err
		}
		out[pid] = true
	}
	return out, rows.Err()
}

// PatientPageForUser liefert eine paginierte Patientenliste, eingeschränkt auf
// Akten, die der Benutzer*in (direkt oder per aktiver Vertretung) zugänglich sind.
func (s *Store) PatientPageForUser(ctx context.Context, userID int64, today, q string, archived bool, limit, offset int) ([]Patient, int, error) {
	if today == "" {
		today = time.Now().Format("2006-01-02")
	}
	where := `p.archived = ? AND ` + patientAccessWhereSQL + ` AND (? = '' OR p.name LIKE '%' || ? || '%' OR p.dob LIKE '%' || ? || '%' OR p.dob_raw LIKE '%' || ? || '%')`
	args := []any{archived}
	args = append(args, patientAccessArgs(userID, today)...)
	args = append(args, q, q, q, q)

	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM patients p WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	query := `SELECT p.id, p.name, p.dob, p.dob_precision, p.dob_raw, p.phone, p.notes, p.email, p.email_consent, p.archived, p.version, p.created_at, p.updated_at, p.address, p.job, p.doctor, p.doctors, p.insurance, p.payer_self, p.payer_private, p.payer_beihilfe, p.payer_bg,
		(SELECT count(*) FROM befunde b WHERE b.patient_id = p.id),
		(SELECT count(*) FROM sessions x WHERE x.patient_id = p.id),
		COALESCE(max((SELECT max(date) FROM befunde b WHERE b.patient_id = p.id),
		             (SELECT max(date) FROM sessions x WHERE x.patient_id = p.id)), '')
		FROM patients p WHERE ` + where + ` ORDER BY p.updated_at DESC, p.id DESC`
	if limit > 0 {
		query += ` LIMIT ? OFFSET ?`
		args = append(args, limit, offset)
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []Patient
	for rows.Next() {
		p, err := scanPatient(rows, true)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, p)
	}
	return out, total, rows.Err()
}

// SearchBefundeForUser durchsucht Befunde ausschließlich innerhalb der für das
// Benutzerkonto freigegebenen Patientenakten.
func (s *Store) SearchBefundeForUser(ctx context.Context, userID int64, today, q string, limit int) ([]BefundSearchHit, error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return nil, nil
	}
	if today == "" {
		today = time.Now().Format("2006-01-02")
	}
	if limit < 1 || limit > 200 {
		limit = 50
	}
	like := "%" + q + "%"
	args := []any{like}
	args = append(args, patientAccessArgs(userID, today)...)
	args = append(args, like, like, like, limit)
	rows, err := s.db.QueryContext(ctx, `SELECT b.id, b.patient_id, p.name, b.date, b.title,
		COALESCE((SELECT CAST(j.value AS TEXT) FROM json_tree(CASE WHEN json_valid(b.data) THEN b.data ELSE '{}' END) j
		          WHERE j.type = 'text' AND CAST(j.value AS TEXT) LIKE ? LIMIT 1), b.title, '')
		FROM befunde b JOIN patients p ON p.id = b.patient_id
		WHERE p.archived = 0 AND `+patientAccessWhereSQL+` AND (p.name LIKE ? OR b.title LIKE ? OR EXISTS (
			SELECT 1 FROM json_tree(CASE WHEN json_valid(b.data) THEN b.data ELSE '{}' END) j WHERE j.type = 'text' AND CAST(j.value AS TEXT) LIKE ?))
		ORDER BY b.updated_at DESC, b.id DESC LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BefundSearchHit
	for rows.Next() {
		var hit BefundSearchHit
		if err := rows.Scan(&hit.ID, &hit.PatientID, &hit.PatientName, &hit.Date, &hit.Title, &hit.Excerpt); err != nil {
			return nil, err
		}
		out = append(out, hit)
	}
	return out, rows.Err()
}

// PatientAccessList liefert alle explizit hinterlegten Zugriffseinträge einer Akte.
func (s *Store) PatientAccessList(ctx context.Context, patientID int64) ([]PatientAccess, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT pa.patient_id, pa.user_id, u.username, u.display_name,
		pa.kind, pa.valid_until, COALESCE(pa.granted_by, 0), pa.note, pa.created_at
		FROM patient_access pa
		JOIN users u ON u.id = pa.user_id
		WHERE pa.patient_id = ?
		ORDER BY CASE pa.kind WHEN 'assigned' THEN 0 ELSE 1 END, u.display_name COLLATE NOCASE, u.username COLLATE NOCASE`, patientID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PatientAccess
	for rows.Next() {
		var a PatientAccess
		var created int64
		if err := rows.Scan(&a.PatientID, &a.UserID, &a.Username, &a.DisplayName,
			&a.Kind, &a.ValidUntil, &a.GrantedBy, &a.Note, &created); err != nil {
			return nil, err
		}
		a.Created = time.Unix(created, 0)
		out = append(out, a)
	}
	return out, rows.Err()
}

// GrantPatientAccess legt einen Zugriffseintrag an oder aktualisiert ihn.
func (s *Store) GrantPatientAccess(ctx context.Context, a PatientAccess) error {
	if a.PatientID <= 0 || a.UserID <= 0 {
		return errors.New("patient und Benutzer*in müssen angegeben sein")
	}
	kind := strings.TrimSpace(a.Kind)
	if kind != "assigned" && kind != "locum" {
		kind = "assigned"
	}
	validUntil := strings.TrimSpace(a.ValidUntil)
	if validUntil != "" {
		if _, err := time.Parse("2006-01-02", validUntil); err != nil {
			return errors.New("gültig-bis muss ein gültiges Datum (JJJJ-MM-TT) sein")
		}
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO patient_access (patient_id, user_id, kind, valid_until, granted_by, note)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(patient_id, user_id) DO UPDATE SET
			kind = excluded.kind,
			valid_until = excluded.valid_until,
			granted_by = excluded.granted_by,
			note = excluded.note`,
		a.PatientID, a.UserID, kind, validUntil, nullID(a.GrantedBy), strings.TrimSpace(a.Note))
	return err
}

// RevokePatientAccess entfernt den Zugriff einer Benutzer*in auf eine Akte.
func (s *Store) RevokePatientAccess(ctx context.Context, patientID, userID int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM patient_access WHERE patient_id = ? AND user_id = ?`, patientID, userID)
	return err
}

// UserSubstitutions liefert alle angelegten Team-Vertretungen (neueste zuerst).
func (s *Store) UserSubstitutions(ctx context.Context) ([]UserSubstitution, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT us.id, us.substitute_user_id,
		CASE WHEN sub.display_name <> '' THEN sub.display_name ELSE sub.username END,
		us.principal_user_id,
		CASE WHEN pri.display_name <> '' THEN pri.display_name ELSE pri.username END,
		us.date_from, us.date_to, us.note, COALESCE(us.created_by, 0), us.created_at
		FROM user_substitutions us
		JOIN users sub ON sub.id = us.substitute_user_id
		JOIN users pri ON pri.id = us.principal_user_id
		ORDER BY us.date_to DESC, us.date_from DESC, us.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UserSubstitution
	for rows.Next() {
		var u UserSubstitution
		var created int64
		if err := rows.Scan(&u.ID, &u.SubstituteUserID, &u.SubstituteName,
			&u.PrincipalUserID, &u.PrincipalName,
			&u.DateFrom, &u.DateTo, &u.Note, &u.CreatedBy, &created); err != nil {
			return nil, err
		}
		u.Created = time.Unix(created, 0)
		out = append(out, u)
	}
	return out, rows.Err()
}

// CreateUserSubstitution legt eine zeitlich begrenzte Vertretung an.
func (s *Store) CreateUserSubstitution(ctx context.Context, u UserSubstitution) (int64, error) {
	if u.SubstituteUserID <= 0 || u.PrincipalUserID <= 0 {
		return 0, errors.New("vertreter*in und zu vertretende Person müssen gewählt sein")
	}
	if u.SubstituteUserID == u.PrincipalUserID {
		return 0, errors.New("eine Person kann sich nicht selbst vertreten")
	}
	from, err1 := time.Parse("2006-01-02", strings.TrimSpace(u.DateFrom))
	to, err2 := time.Parse("2006-01-02", strings.TrimSpace(u.DateTo))
	if err1 != nil || err2 != nil || to.Before(from) {
		return 0, errors.New("bitte einen gültigen Zeitraum (Von ≤ Bis) angeben")
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO user_substitutions
		(substitute_user_id, principal_user_id, date_from, date_to, note, created_by)
		VALUES (?, ?, ?, ?, ?, ?)`,
		u.SubstituteUserID, u.PrincipalUserID, strings.TrimSpace(u.DateFrom), strings.TrimSpace(u.DateTo),
		strings.TrimSpace(u.Note), nullID(u.CreatedBy))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// DeleteUserSubstitution beendet/löscht eine Vertretungsregel.
func (s *Store) DeleteUserSubstitution(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM user_substitutions WHERE id = ?`, id)
	return err
}

// InvoiceOwner liefert die Patienten-ID zu einer Rechnung.
func (s *Store) InvoiceOwner(ctx context.Context, invoiceID int64) (int64, error) {
	var pid int64
	err := s.db.QueryRowContext(ctx, `SELECT rx.patient_id
		FROM prescription_invoices inv
		JOIN prescriptions rx ON rx.id = inv.prescription_id
		WHERE inv.id = ?`, invoiceID).Scan(&pid)
	return pid, notFound(err)
}
