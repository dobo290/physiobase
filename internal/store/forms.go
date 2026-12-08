package store

import (
	"context"
	"database/sql"
	"time"
)

// Form ist ein installierter Befundbogen. Schema und Manifest liegen als JSON in
// der Datenbank, damit sie ohne Neustart und ohne Dateizugriff verfügbar sind.
type Form struct {
	ID, Name, Language, Profession, Version string
	Manifest, Schema                        string
	Builtin                                 bool
	Installed                               time.Time
}

const formCols = `id, name, language, profession, version, manifest, schema, builtin, installed_at`

func scanForm(sc scanner) (Form, error) {
	var f Form
	var installed int64
	err := sc.Scan(&f.ID, &f.Name, &f.Language, &f.Profession, &f.Version, &f.Manifest, &f.Schema, &f.Builtin, &installed)
	f.Installed = time.Unix(installed, 0)
	return f, err
}

// Forms liefert alle installierten Bögen, alphabetisch.
func (s *Store) Forms(ctx context.Context) ([]Form, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+formCols+` FROM forms ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Form
	for rows.Next() {
		f, err := scanForm(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// Form liefert einen Bogen.
func (s *Store) Form(ctx context.Context, id string) (Form, error) {
	return scanFormErr(s.db.QueryRowContext(ctx, `SELECT `+formCols+` FROM forms WHERE id = ?`, id))
}

func scanFormErr(row *sql.Row) (Form, error) {
	f, err := scanForm(row)
	return f, notFound(err)
}

// SaveForm legt einen Bogen an oder ersetzt ihn (Installation, Aktualisierung).
func (s *Store) SaveForm(ctx context.Context, f Form) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO forms (id, name, language, profession, version, manifest, schema, builtin)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET name=excluded.name, language=excluded.language,
			profession=excluded.profession, version=excluded.version, manifest=excluded.manifest,
			schema=excluded.schema, builtin=excluded.builtin, installed_at=unixepoch()`,
		f.ID, f.Name, f.Language, f.Profession, f.Version, f.Manifest, f.Schema, f.Builtin)
	return err
}

// DeleteForm entfernt einen Bogen.
func (s *Store) DeleteForm(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM forms WHERE id = ?`, id)
	return err
}

// BefundeWithForm zählt die Befunde, die einen Bogen verwenden.
func (s *Store) BefundeWithForm(ctx context.Context, id string) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM befunde WHERE form_id = ?`, id).Scan(&n)
	return n, err
}

const (
	formDefaultKey  = "form.default"
	formLanguageKey = "form.language"
)

// FormDefaultID ist der Standardbogen der Praxis.
func (s *Store) FormDefaultID(ctx context.Context) (string, error) {
	return s.Setting(ctx, formDefaultKey)
}

// SetFormDefaultID legt den Standardbogen fest.
func (s *Store) SetFormDefaultID(ctx context.Context, id string) error {
	return s.SetSetting(ctx, formDefaultKey, id)
}

// FormLanguage ist die Sprache, in der die Verwaltung Bögen bevorzugt anbietet.
func (s *Store) FormLanguage(ctx context.Context) (string, error) {
	return s.Setting(ctx, formLanguageKey)
}

// SetFormLanguage speichert die bevorzugte Sprache.
func (s *Store) SetFormLanguage(ctx context.Context, lang string) error {
	return s.SetSetting(ctx, formLanguageKey, lang)
}
