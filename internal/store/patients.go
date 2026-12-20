package store

import (
	"context"
	"database/sql"
	"log/slog"
	"strings"
	"time"

	"forge.gpl-nas.de/physiobase/internal/dob"
)

type Patient struct {
	ID                      int64
	Name, Dob, Phone, Notes string
	DobPrecision, DobRaw    string
	Address, Job            string
	Doctor, Doctors         string // Hausarzt / weitere Ärzte
	Insurance               string // Krankenkasse
	PayerSelf, PayerPrivate bool   // Selbstzahler / Privatpatient
	PayerBeihilfe, PayerBG  bool   // Beihilfe / Berufsgenossenschaft
	Email                   string
	EmailConsent            bool // Einwilligung in den Versand von Gesundheitsinformationen per E-Mail
	Archived                bool
	Version                 int64
	Created, Updated        time.Time
	Befunde, Sessions       int
	LastDate                string // letzter Befund oder letzte Behandlung (YYYY-MM-DD)
}

// DobInput liefert den Wert für das Eingabefeld: das gespeicherte Datum, bei
// unlesbaren Altdaten den Originaltext.
func (p Patient) DobInput() string {
	if p.DobPrecision == dob.Unknown && p.DobRaw != "" {
		return p.DobRaw
	}
	return p.Dob
}

type Befund struct {
	ID, PatientID    int64
	Date, Title      string
	FormID           string // Befundbogen (Tabelle forms), z. B. "physiotherapy-icf"
	Data             string // JSON, siehe Paket befund
	Version          int64
	Created, Updated time.Time
}

type BefundSearchHit struct {
	ID, PatientID int64
	PatientName   string
	Date, Title   string
	Excerpt       string
}

type Session struct {
	ID, PatientID    int64
	Date, Goal, Note string
}

// ---------- Patienten ----------

func (s *Store) Patients(ctx context.Context, q string, archived bool) ([]Patient, error) {
	out, _, err := s.patientList(ctx, q, &archived, 500, 0)
	return out, err
}

// PatientPage liefert eine paginierte Liste und die Gesamtzahl der Treffer.
func (s *Store) PatientPage(ctx context.Context, q string, archived bool, limit, offset int) ([]Patient, int, error) {
	return s.patientList(ctx, q, &archived, limit, offset)
}

// AllPatients liefert im Adminbereich alle aktiven und archivierten Patienten.
func (s *Store) AllPatients(ctx context.Context, q string) ([]Patient, error) {
	out, _, err := s.patientList(ctx, q, nil, 0, 0)
	return out, err
}

func (s *Store) patientList(ctx context.Context, q string, archived *bool, limit, offset int) ([]Patient, int, error) {
	where := `(? = '' OR p.name LIKE '%' || ? || '%' OR p.dob LIKE '%' || ? || '%' OR p.dob_raw LIKE '%' || ? || '%')`
	args := []any{q, q, q, q}
	if archived != nil {
		where = "p.archived = ? AND " + where
		args = append([]any{*archived}, args...)
	}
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

func scanPatient(sc scanner, withStats bool) (Patient, error) {
	var p Patient
	var c, u int64
	var last sql.NullString
	dest := []any{
		&p.ID, &p.Name, &p.Dob, &p.DobPrecision, &p.DobRaw, &p.Phone, &p.Notes, &p.Email, &p.EmailConsent, &p.Archived, &p.Version, &c, &u,
		&p.Address, &p.Job, &p.Doctor, &p.Doctors, &p.Insurance,
		&p.PayerSelf, &p.PayerPrivate, &p.PayerBeihilfe, &p.PayerBG,
	}
	if withStats {
		dest = append(dest, &p.Befunde, &p.Sessions, &last)
	}
	err := sc.Scan(dest...)
	p.Created, p.Updated, p.LastDate = time.Unix(c, 0), time.Unix(u, 0), last.String
	return p, err
}

func (s *Store) Patient(ctx context.Context, id int64) (Patient, error) {
	p, err := scanPatient(s.db.QueryRowContext(ctx, `SELECT id, name, dob, dob_precision, dob_raw, phone, notes, email, email_consent, archived, version, created_at, updated_at,
		address, job, doctor, doctors, insurance, payer_self, payer_private, payer_beihilfe, payer_bg
		FROM patients WHERE id = ?`, id), false)
	return p, notFound(err)
}

func (s *Store) CreatePatient(ctx context.Context, p Patient) (int64, error) {
	p.normalizeDob(time.Now())
	res, err := s.db.ExecContext(ctx, `INSERT INTO patients
		(name, dob, dob_precision, dob_raw, phone, notes, email, email_consent, address, job, doctor, doctors, insurance,
		 payer_self, payer_private, payer_beihilfe, payer_bg)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.Name, p.Dob, p.DobPrecision, p.DobRaw, p.Phone, p.Notes, p.Email, p.EmailConsent,
		p.Address, p.Job, p.Doctor, p.Doctors, p.Insurance,
		p.PayerSelf, p.PayerPrivate, p.PayerBeihilfe, p.PayerBG)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) UpdatePatient(ctx context.Context, p Patient) error {
	p.normalizeDob(time.Now())
	var (
		res sql.Result
		err error
	)
	if p.Version > 0 {
		res, err = s.db.ExecContext(ctx, `UPDATE patients SET name=?, dob=?, dob_precision=?, dob_raw=?, phone=?, notes=?, email=?, email_consent=?,
			address=?, job=?, doctor=?, doctors=?, insurance=?,
			payer_self=?, payer_private=?, payer_beihilfe=?, payer_bg=?,
			version=version+1, updated_at=unixepoch() WHERE id=? AND version=?`,
			p.Name, p.Dob, p.DobPrecision, p.DobRaw, p.Phone, p.Notes, p.Email, p.EmailConsent,
			p.Address, p.Job, p.Doctor, p.Doctors, p.Insurance,
			p.PayerSelf, p.PayerPrivate, p.PayerBeihilfe, p.PayerBG, p.ID, p.Version)
	} else {
		res, err = s.db.ExecContext(ctx, `UPDATE patients SET name=?, dob=?, dob_precision=?, dob_raw=?, phone=?, notes=?, email=?, email_consent=?,
			address=?, job=?, doctor=?, doctors=?, insurance=?,
			payer_self=?, payer_private=?, payer_beihilfe=?, payer_bg=?,
			version=version+1, updated_at=unixepoch() WHERE id=?`,
			p.Name, p.Dob, p.DobPrecision, p.DobRaw, p.Phone, p.Notes, p.Email, p.EmailConsent,
			p.Address, p.Job, p.Doctor, p.Doctors, p.Insurance,
			p.PayerSelf, p.PayerPrivate, p.PayerBeihilfe, p.PayerBG, p.ID)
	}
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if p.Version > 0 {
			var exists int
			if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM patients WHERE id = ?`, p.ID).Scan(&exists); err == nil && exists > 0 {
				return ErrVersionConflict
			}
		}
		return ErrNotFound
	}
	return nil
}

func (s *Store) SetArchived(ctx context.Context, id int64, archived bool) error {
	_, err := s.db.ExecContext(ctx, `UPDATE patients SET archived=?, updated_at=unixepoch() WHERE id=?`, archived, id)
	return err
}

func (s *Store) DeletePatient(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM patients WHERE id = ?`, id)
	return err
}

// touchPatient sortiert den Patienten in der Liste nach oben; ein Fehler ist nicht kritisch.
func (s *Store) touchPatient(ctx context.Context, id int64) {
	if _, err := s.db.ExecContext(ctx, `UPDATE patients SET updated_at = unixepoch() WHERE id = ?`, id); err != nil {
		slog.Warn("patient updated_at", "id", id, "err", err)
	}
}

// FindPatient sucht exakt nach Name (+ Geburtsdatum, falls angegeben) – für den Import.
func (s *Store) FindPatient(ctx context.Context, name, dob string) (int64, bool, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, `SELECT id FROM patients WHERE lower(trim(name)) = lower(trim(?))
		AND (? = '' OR dob = '' OR dob = ?) ORDER BY id LIMIT 1`, name, dob, dob).Scan(&id)
	if err == sql.ErrNoRows {
		return 0, false, nil
	}
	return id, err == nil, err
}

// ---------- Befunde ----------

const befundCols = `id, patient_id, date, title, form_id, data, version, created_at, updated_at`

func scanBefund(sc scanner) (Befund, error) {
	var b Befund
	var c, u int64
	err := sc.Scan(&b.ID, &b.PatientID, &b.Date, &b.Title, &b.FormID, &b.Data, &b.Version, &c, &u)
	b.Created, b.Updated = time.Unix(c, 0), time.Unix(u, 0)
	return b, err
}

func (s *Store) Befunde(ctx context.Context, pid int64) ([]Befund, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+befundCols+` FROM befunde WHERE patient_id = ? ORDER BY date DESC, id DESC`, pid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Befund
	for rows.Next() {
		b, err := scanBefund(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Store) Befund(ctx context.Context, id int64) (Befund, error) {
	b, err := scanBefund(s.db.QueryRowContext(ctx, `SELECT `+befundCols+` FROM befunde WHERE id = ?`, id))
	return b, notFound(err)
}

// LatestBefundByPatients liefert den jeweils neuesten Befund (nach Datum, dann ID)
// für die angegebenen Patienten-IDs in einer einzigen Abfrage (z. B. für Kalender-Links).
func (s *Store) LatestBefundByPatients(ctx context.Context, patientIDs []int64) (map[int64]Befund, error) {
	out := make(map[int64]Befund)
	if len(patientIDs) == 0 {
		return out, nil
	}
	seen := make(map[int64]bool, len(patientIDs))
	args := make([]any, 0, len(patientIDs))
	placeholders := make([]string, 0, len(patientIDs))
	for _, id := range patientIDs {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		args = append(args, id)
		placeholders = append(placeholders, "?")
	}
	if len(args) == 0 {
		return out, nil
	}
	// placeholders enthält ausschließlich "?"-Literale.
	q := `SELECT ` + befundCols + ` FROM befunde WHERE patient_id IN (` + strings.Join(placeholders, ",") + `) ORDER BY patient_id, date DESC, id DESC` //nolint:gosec // G202
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		b, err := scanBefund(rows)
		if err != nil {
			return nil, err
		}
		if _, exists := out[b.PatientID]; !exists {
			out[b.PatientID] = b
		}
	}
	return out, rows.Err()
}

// SearchBefunde durchsucht Diagnose und Textfelder der Befunde (JSON1) sowie
// Patientenname und Befundtitel. Nur aktive Patienten werden zurückgegeben.
func (s *Store) SearchBefunde(ctx context.Context, q string, limit int) ([]BefundSearchHit, error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return nil, nil
	}
	if limit < 1 || limit > 200 {
		limit = 50
	}
	like := "%" + q + "%"
	rows, err := s.db.QueryContext(ctx, `SELECT b.id, b.patient_id, p.name, b.date, b.title,
		COALESCE((SELECT CAST(j.value AS TEXT) FROM json_tree(CASE WHEN json_valid(b.data) THEN b.data ELSE '{}' END) j
		          WHERE j.type = 'text' AND CAST(j.value AS TEXT) LIKE ? LIMIT 1), b.title, '')
		FROM befunde b JOIN patients p ON p.id = b.patient_id
		WHERE p.archived = 0 AND (p.name LIKE ? OR b.title LIKE ? OR EXISTS (
			SELECT 1 FROM json_tree(CASE WHEN json_valid(b.data) THEN b.data ELSE '{}' END) j WHERE j.type = 'text' AND CAST(j.value AS TEXT) LIKE ?))
		ORDER BY b.updated_at DESC, b.id DESC LIMIT ?`, like, like, like, like, limit)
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

func (s *Store) CreateBefund(ctx context.Context, b Befund) (int64, error) {
	if b.Date == "" {
		b.Date = time.Now().Format("2006-01-02")
	}
	if strings.TrimSpace(b.Title) == "" {
		b.Title = "Befund"
	}
	if b.Data == "" {
		b.Data = "{}"
	}
	if b.FormID == "" {
		b.FormID = "physiotherapy-icf"
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO befunde (patient_id, date, title, form_id, data) VALUES (?, ?, ?, ?, ?)`,
		b.PatientID, b.Date, b.Title, b.FormID, b.Data)
	if err != nil {
		return 0, err
	}
	s.touchPatient(ctx, b.PatientID)
	return res.LastInsertId()
}

func (s *Store) DeleteBefund(ctx context.Context, id int64) (int64, error) {
	var pid int64
	err := s.db.QueryRowContext(ctx, `DELETE FROM befunde WHERE id = ? RETURNING patient_id`, id).Scan(&pid)
	return pid, notFound(err)
}

// ---------- Behandlungsverlauf ----------

func (s *Store) Sessions(ctx context.Context, pid int64) ([]Session, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, patient_id, date, goal, note FROM sessions
		WHERE patient_id = ? ORDER BY date DESC, id DESC`, pid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Session
	for rows.Next() {
		var x Session
		if err := rows.Scan(&x.ID, &x.PatientID, &x.Date, &x.Goal, &x.Note); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) AddSession(ctx context.Context, x Session) error {
	if x.Date == "" {
		x.Date = time.Now().Format("2006-01-02")
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO sessions (patient_id, date, goal, note) VALUES (?, ?, ?, ?)`, x.PatientID, x.Date, x.Goal, x.Note)
	if err == nil {
		s.touchPatient(ctx, x.PatientID)
	}
	return err
}

func (s *Store) DeleteSession(ctx context.Context, id int64) (int64, error) {
	var pid int64
	err := s.db.QueryRowContext(ctx, `DELETE FROM sessions WHERE id = ? RETURNING patient_id`, id).Scan(&pid)
	return pid, notFound(err)
}

// ---------- Wissen ↔ Patient ----------

func (s *Store) PatientEntries(ctx context.Context, pid int64) ([]Entry, error) {
	return s.entries(ctx, `SELECT `+entryCols+` FROM patient_entries pe JOIN entries e ON e.id = pe.entry_id
		WHERE pe.patient_id = ? ORDER BY e.kind, e.title COLLATE NOCASE`, pid)
}

func (s *Store) LinkPatientEntry(ctx context.Context, pid, eid int64) error {
	_, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO patient_entries (patient_id, entry_id) VALUES (?, ?)`, pid, eid)
	return err
}

func (s *Store) UnlinkPatientEntry(ctx context.Context, pid, eid int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM patient_entries WHERE patient_id = ? AND entry_id = ?`, pid, eid)
	return err
}

// EntriesOfKind z. B. alle Tests als Vorschlagsliste im Befund.
func (s *Store) EntriesOfKind(ctx context.Context, kinds ...string) ([]Entry, error) {
	if len(kinds) == 0 {
		return s.entries(ctx, `SELECT `+entryCols+` FROM entries e ORDER BY e.kind, e.title COLLATE NOCASE`)
	}
	ph := strings.TrimSuffix(strings.Repeat("?,", len(kinds)), ",")
	args := make([]any, len(kinds))
	for i, k := range kinds {
		args[i] = k
	}
	return s.entries(ctx, `SELECT `+entryCols+` FROM entries e WHERE e.kind IN (`+ph+`) ORDER BY e.kind, e.title COLLATE NOCASE`, args...)
}

// ---------- Handouts je Patient ----------

func (s *Store) HandoutsForPatient(ctx context.Context, pid int64) ([]Handout, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT h.id, h.title, h.recipient, h.notes, h.created_at, h.updated_at,
		(SELECT count(*) FROM handout_items i WHERE i.handout_id = h.id)
		FROM handouts h WHERE h.patient_id = ? ORDER BY h.updated_at DESC`, pid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Handout
	for rows.Next() {
		var h Handout
		var c, u int64
		if err := rows.Scan(&h.ID, &h.Title, &h.Recipient, &h.Notes, &c, &u, &h.Count); err != nil {
			return nil, err
		}
		h.Created, h.Updated = time.Unix(c, 0), time.Unix(u, 0)
		out = append(out, h)
	}
	return out, rows.Err()
}

// HandoutPatient liefert den zugeordneten Patienten eines Handouts (0 = keiner).
func (s *Store) HandoutPatient(ctx context.Context, hid int64) (int64, string, error) {
	var pid sql.NullInt64
	var name sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT h.patient_id, p.name FROM handouts h LEFT JOIN patients p ON p.id = h.patient_id
		WHERE h.id = ?`, hid).Scan(&pid, &name)
	return pid.Int64, name.String, notFound(err)
}

// QuestionnaireTests: Tests, die einen Fragebogen tragen (kind 'test' + schema gefüllt).
func (s *Store) QuestionnaireTests(ctx context.Context) ([]Entry, error) {
	return s.entries(ctx, `SELECT `+entryCols+` FROM entries e WHERE e.kind = 'test' AND e.schema <> '' ORDER BY e.title COLLATE NOCASE`)
}

// ---------- Tests am Patienten ----------

// TestRun ist eine einzelne Durchführung eines Tests (ohne Befund).
type TestRun struct {
	ID        int64
	PatientID int64
	EntryID   int64
	Date      string
	Data      string
}

// PatientTests liefert die einem Patienten zugeordneten Tests (alphabetisch).
func (s *Store) PatientTests(ctx context.Context, pid int64) ([]Entry, error) {
	return s.entries(ctx, `SELECT `+entryCols+` FROM patient_tests pt
		JOIN entries e ON e.id = pt.entry_id
		WHERE pt.patient_id = ? ORDER BY e.title COLLATE NOCASE`, pid)
}

// LinkPatientTest ordnet einen Test dem Patienten zu (idempotent).
func (s *Store) LinkPatientTest(ctx context.Context, pid, eid int64) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT OR IGNORE INTO patient_tests (patient_id, entry_id) VALUES (?, ?)`, pid, eid)
	return err
}

// UnlinkPatientTest entfernt die Zuordnung.
func (s *Store) UnlinkPatientTest(ctx context.Context, pid, eid int64) error {
	_, err := s.db.ExecContext(ctx,
		`DELETE FROM patient_tests WHERE patient_id = ? AND entry_id = ?`, pid, eid)
	return err
}

// DeleteTestRuns entfernt alle Durchführungen eines Tests bei einem Patienten.
func (s *Store) DeleteTestRuns(ctx context.Context, pid, eid int64) error {
	_, err := s.db.ExecContext(ctx,
		`DELETE FROM test_runs WHERE patient_id = ? AND entry_id = ?`, pid, eid)
	return err
}

// AddTestRun speichert eine Testdurchführung.
func (s *Store) AddTestRun(ctx context.Context, pid, eid int64, date, data string) error {
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO test_runs (patient_id, entry_id, date, data) VALUES (?, ?, ?, ?)`,
		pid, eid, date, data)
	return err
}

// TestRuns liefert alle Durchführungen eines Tests (neueste zuerst).
func (s *Store) TestRuns(ctx context.Context, pid, eid int64) ([]TestRun, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, patient_id, entry_id, date, data
		FROM test_runs WHERE patient_id = ? AND entry_id = ? ORDER BY date DESC, id DESC`, pid, eid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TestRun
	for rows.Next() {
		var r TestRun
		if err := rows.Scan(&r.ID, &r.PatientID, &r.EntryID, &r.Date, &r.Data); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// LatestTestRuns liefert je Test die neueste Durchführung.
func (s *Store) LatestTestRuns(ctx context.Context, pid int64) (map[int64]TestRun, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT r.id, r.patient_id, r.entry_id, r.date, r.data
		FROM test_runs r
		JOIN (SELECT entry_id, MAX(date) AS d FROM test_runs WHERE patient_id = ? GROUP BY entry_id) m
		  ON m.entry_id = r.entry_id AND m.d = r.date
		WHERE r.patient_id = ?
		ORDER BY r.id DESC`, pid, pid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]TestRun{}
	for rows.Next() {
		var r TestRun
		if err := rows.Scan(&r.ID, &r.PatientID, &r.EntryID, &r.Date, &r.Data); err != nil {
			return nil, err
		}
		if _, ok := out[r.EntryID]; !ok {
			out[r.EntryID] = r
		}
	}
	return out, rows.Err()
}

// SearchTests sucht Tests nach Titel (für das Suchfeld im Befund).
func (s *Store) SearchTests(ctx context.Context, q string, limit int) ([]Entry, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	return s.entries(ctx, `SELECT `+entryCols+` FROM entries e
		WHERE e.kind = 'test' AND e.title LIKE ? COLLATE NOCASE
		ORDER BY e.title COLLATE NOCASE LIMIT ?`, "%"+q+"%", limit)
}

// normalizeDob ergänzt fehlende Genauigkeit, damit auch Aufrufer ohne
// dob.Parse (Importe, Tests) ein sauberes Datum speichern.
func (p *Patient) normalizeDob(now time.Time) {
	if p.DobPrecision != "" {
		return
	}
	p.Dob, p.DobPrecision, p.DobRaw = dob.Parse(p.Dob, now)
}

// NormalizeDobs ergänzt bei Altdaten die Genauigkeit und rechnet Altersangaben
// in ein Geburtsjahr um. Läuft beim Start; mehrfaches Aufrufen ist harmlos.
func (s *Store) NormalizeDobs(ctx context.Context, now time.Time) (int, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, dob FROM patients WHERE dob_precision = '' AND dob <> ''`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	type row struct {
		id  int64
		dob string
	}
	var todo []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.dob); err != nil {
			return 0, err
		}
		todo = append(todo, r)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for _, r := range todo {
		date, precision, raw := dob.Parse(r.dob, now)
		if precision == "" {
			continue
		}
		if _, err := s.db.ExecContext(ctx,
			`UPDATE patients SET dob=?, dob_precision=?, dob_raw=? WHERE id=?`,
			date, precision, raw, r.id); err != nil {
			return 0, err
		}
	}
	return len(todo), nil
}

// SessionOwner liefert den Patienten eines Behandlungseintrags (für die
// Aufbewahrungsprüfung vor dem Löschen).
func (s *Store) SessionOwner(ctx context.Context, id int64) (int64, error) {
	var pid int64
	err := s.db.QueryRowContext(ctx, `SELECT patient_id FROM sessions WHERE id=?`, id).Scan(&pid)
	return pid, notFound(err)
}
