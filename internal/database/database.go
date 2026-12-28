// Package database öffnet die SQLite-Datei und spielt die Migrationen ein.
package database

import (
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite" // reiner Go-Treiber, kein CGO
)

// Open öffnet (oder erzeugt) die Datenbank. Die Pragmas stehen im DSN, damit sie
// für jede Verbindung gelten – foreign_keys ist in SQLite pro Verbindung.
func Open(path string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return nil, fmt.Errorf("db-ordner anlegen: %w", err)
	}
	dsn := "file:" + (&url.URL{Path: path}).EscapedPath() +
		"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("db öffnen: %w", err)
	}
	// Eine Verbindung: keine SQLITE_BUSY-Konflikte zwischen Schreibern. Für eine
	// Ein-Personen-Anwendung mehr als schnell genug.
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("db ping: %w", err)
	}
	if err := migrate(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("migration: %w", err)
	}
	return db, nil
}

// Close schreibt das WAL zurück in die Hauptdatei und schließt die Datenbank.
func Close(db *sql.DB) error {
	if _, err := db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		db.Close()
		return fmt.Errorf("wal checkpoint: %w", err)
	}
	return db.Close()
}

// Migrationen werden nur angehängt, nie geändert. Jede läuft in einer eigenen
// Transaktion zusammen mit dem Eintrag in schema_migrations.
var migrations = []struct {
	version int
	sql     string
}{
	// fkOffMigrations markiert Migrationen, die eine Tabelle neu aufbauen. Nach dem
	// dokumentierten Verfahren von SQLite (lang_altertable.html#otheralter) müssen
	// die Fremdschlüssel dafür abgeschaltet sein – sonst löst DROP TABLE die
	// ON DELETE-Aktionen der abhängigen Tabellen aus und löscht echte Daten.
	{1, `
CREATE TABLE entries (
    id           INTEGER PRIMARY KEY,
    kind         TEXT NOT NULL,
    title        TEXT NOT NULL,
    summary      TEXT NOT NULL DEFAULT '',
    body         TEXT NOT NULL DEFAULT '',
    region       TEXT NOT NULL DEFAULT '',
    tags         TEXT NOT NULL DEFAULT '',
    dosage       TEXT NOT NULL DEFAULT '',
    patient_text TEXT NOT NULL DEFAULT '',
    created_at   INTEGER NOT NULL DEFAULT (unixepoch()),
    updated_at   INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE INDEX idx_entries_kind ON entries(kind);

-- Volltextsuche; remove_diacritics: "Ubung" findet "Übung"
CREATE VIRTUAL TABLE entries_fts USING fts5(
    title, summary, tags, region, body, patient_text,
    content='entries', content_rowid='id',
    tokenize='unicode61 remove_diacritics 2'
);
CREATE TRIGGER entries_ai AFTER INSERT ON entries BEGIN
    INSERT INTO entries_fts(rowid, title, summary, tags, region, body, patient_text)
    VALUES (new.id, new.title, new.summary, new.tags, new.region, new.body, new.patient_text);
END;
CREATE TRIGGER entries_ad AFTER DELETE ON entries BEGIN
    INSERT INTO entries_fts(entries_fts, rowid, title, summary, tags, region, body, patient_text)
    VALUES ('delete', old.id, old.title, old.summary, old.tags, old.region, old.body, old.patient_text);
END;
CREATE TRIGGER entries_au AFTER UPDATE ON entries BEGIN
    INSERT INTO entries_fts(entries_fts, rowid, title, summary, tags, region, body, patient_text)
    VALUES ('delete', old.id, old.title, old.summary, old.tags, old.region, old.body, old.patient_text);
    INSERT INTO entries_fts(rowid, title, summary, tags, region, body, patient_text)
    VALUES (new.id, new.title, new.summary, new.tags, new.region, new.body, new.patient_text);
END;

-- ungerichtete Verknüpfung, immer mit a < b gespeichert
CREATE TABLE entry_links (
    a INTEGER NOT NULL REFERENCES entries(id) ON DELETE CASCADE,
    b INTEGER NOT NULL REFERENCES entries(id) ON DELETE CASCADE,
    PRIMARY KEY (a, b),
    CHECK (a < b)
) WITHOUT ROWID;
CREATE INDEX idx_links_b ON entry_links(b);

CREATE TABLE sources (
    id       INTEGER PRIMARY KEY,
    entry_id INTEGER NOT NULL REFERENCES entries(id) ON DELETE CASCADE,
    ref      TEXT NOT NULL,
    page     TEXT NOT NULL DEFAULT '',
    url      TEXT NOT NULL DEFAULT '',
    note     TEXT NOT NULL DEFAULT ''
);
CREATE INDEX idx_sources_entry ON sources(entry_id);

CREATE TABLE media (
    id         INTEGER PRIMARY KEY,
    entry_id   INTEGER NOT NULL REFERENCES entries(id) ON DELETE CASCADE,
    filename   TEXT NOT NULL UNIQUE,
    caption    TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE INDEX idx_media_entry ON media(entry_id);

CREATE TABLE handouts (
    id         INTEGER PRIMARY KEY,
    title      TEXT NOT NULL,
    recipient  TEXT NOT NULL DEFAULT '',
    notes      TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL DEFAULT (unixepoch()),
    updated_at INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE TABLE handout_items (
    handout_id INTEGER NOT NULL REFERENCES handouts(id) ON DELETE CASCADE,
    entry_id   INTEGER NOT NULL REFERENCES entries(id) ON DELETE CASCADE,
    pos        INTEGER NOT NULL DEFAULT 0,
    dosage     TEXT NOT NULL DEFAULT '',
    note       TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (handout_id, entry_id)
) WITHOUT ROWID;

CREATE TABLE settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
) WITHOUT ROWID;
`},
	{2, `
CREATE TABLE patients (
    id         INTEGER PRIMARY KEY,
    name       TEXT NOT NULL,
    dob        TEXT NOT NULL DEFAULT '',
    phone      TEXT NOT NULL DEFAULT '',
    notes      TEXT NOT NULL DEFAULT '',
    archived   INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL DEFAULT (unixepoch()),
    updated_at INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE INDEX idx_patients_name ON patients(name COLLATE NOCASE);

-- Befund: feste Spalten für Liste/Sortierung, Inhalt als JSON (Felder, Tabellen, Körperschema).
-- Die Feldschlüssel entsprechen der alten Befundseite, alte JSON-Exporte lassen sich importieren.
CREATE TABLE befunde (
    id         INTEGER PRIMARY KEY,
    patient_id INTEGER NOT NULL REFERENCES patients(id) ON DELETE CASCADE,
    date       TEXT NOT NULL,
    title      TEXT NOT NULL DEFAULT 'Befund',
    data       TEXT NOT NULL DEFAULT '{}',
    created_at INTEGER NOT NULL DEFAULT (unixepoch()),
    updated_at INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE INDEX idx_befunde_patient ON befunde(patient_id, date);

-- Behandlungsverlauf: gehört zum Patienten, nicht zu einem einzelnen Befund
CREATE TABLE sessions (
    id         INTEGER PRIMARY KEY,
    patient_id INTEGER NOT NULL REFERENCES patients(id) ON DELETE CASCADE,
    date       TEXT NOT NULL,
    goal       TEXT NOT NULL DEFAULT '',
    note       TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE INDEX idx_sessions_patient ON sessions(patient_id, date);

-- Wissen ↔ Patient (z. B. Krankheitsbild, Protokoll)
CREATE TABLE patient_entries (
    patient_id INTEGER NOT NULL REFERENCES patients(id) ON DELETE CASCADE,
    entry_id   INTEGER NOT NULL REFERENCES entries(id) ON DELETE CASCADE,
    PRIMARY KEY (patient_id, entry_id)
) WITHOUT ROWID;

ALTER TABLE handouts ADD COLUMN patient_id INTEGER REFERENCES patients(id) ON DELETE SET NULL;
CREATE INDEX idx_handouts_patient ON handouts(patient_id);
`},
	{3, `
-- Eingescannte/fotografierte Unterlagen je Patient (Arztbrief, Verordnung, Bildgebung …)
CREATE TABLE patient_docs (
    id         INTEGER PRIMARY KEY,
    patient_id INTEGER NOT NULL REFERENCES patients(id) ON DELETE CASCADE,
    filename   TEXT NOT NULL UNIQUE,
    original   TEXT NOT NULL DEFAULT '',
    title      TEXT NOT NULL DEFAULT '',
    category   TEXT NOT NULL DEFAULT '',
    date       TEXT NOT NULL,
    size       INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE INDEX idx_patient_docs_patient ON patient_docs(patient_id, date);
`},
	{4, `
-- Zusammenfassungen für Patienten: gesamt oder zu einer Behandlung
CREATE TABLE summaries (
    id         INTEGER PRIMARY KEY,
    patient_id INTEGER NOT NULL REFERENCES patients(id) ON DELETE CASCADE,
    session_id INTEGER REFERENCES sessions(id) ON DELETE SET NULL,
    kind       TEXT NOT NULL CHECK (kind IN ('gesamt', 'sitzung')),
    date       TEXT NOT NULL,
    title      TEXT NOT NULL,
    body       TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL DEFAULT (unixepoch()),
    updated_at INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE INDEX idx_summaries_patient ON summaries(patient_id, date);
`},
	{5, `
ALTER TABLE patients ADD COLUMN email TEXT NOT NULL DEFAULT '';
ALTER TABLE patients ADD COLUMN email_consent INTEGER NOT NULL DEFAULT 0;
-- Versandprotokoll (auch Fehlversuche)
CREATE TABLE mail_log (
    id         INTEGER PRIMARY KEY,
    summary_id INTEGER REFERENCES summaries(id) ON DELETE SET NULL,
    patient_id INTEGER REFERENCES patients(id) ON DELETE CASCADE,
    recipient  TEXT NOT NULL,
    subject    TEXT NOT NULL,
    ok         INTEGER NOT NULL,
    error      TEXT NOT NULL DEFAULT '',
    sent_at    INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE INDEX idx_mail_log_summary ON mail_log(summary_id);
`},
	{6, `
CREATE TABLE therapists (
    id         INTEGER PRIMARY KEY,
    name       TEXT NOT NULL,
    active     INTEGER NOT NULL DEFAULT 1,
    created_at INTEGER NOT NULL DEFAULT (unixepoch())
);

-- Termine. uid + sequence für den Kalender-Feed (Änderungen werden von Kalender-Apps erkannt).
-- note ist ein Hinweis FÜR den Patienten und erscheint im Feed und auf dem Ausdruck.
CREATE TABLE appointments (
    id           INTEGER PRIMARY KEY,
    uid          TEXT NOT NULL UNIQUE,
    patient_id   INTEGER NOT NULL REFERENCES patients(id) ON DELETE CASCADE,
    therapist_id INTEGER REFERENCES therapists(id) ON DELETE SET NULL,
    starts_at    INTEGER NOT NULL,
    duration_min INTEGER NOT NULL DEFAULT 30,
    title        TEXT NOT NULL DEFAULT 'Physiotherapie',
    location     TEXT NOT NULL DEFAULT '',
    note         TEXT NOT NULL DEFAULT '',
    cancelled    INTEGER NOT NULL DEFAULT 0,
    sequence     INTEGER NOT NULL DEFAULT 0,
    created_at   INTEGER NOT NULL DEFAULT (unixepoch()),
    updated_at   INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE INDEX idx_appointments_patient ON appointments(patient_id, starts_at);
CREATE INDEX idx_appointments_start ON appointments(starts_at);

-- Geheimer Link für das Kalender-Abo des Patienten (NULL = noch keiner)
ALTER TABLE patients ADD COLUMN cal_token TEXT;
CREATE UNIQUE INDEX idx_patients_cal_token ON patients(cal_token) WHERE cal_token IS NOT NULL;
`},
	{7, `
-- Benutzer (vorher: ein einziger Login aus der .env – der wird beim ersten Start zum Admin)
CREATE TABLE users (
    id              INTEGER PRIMARY KEY,
    username        TEXT NOT NULL UNIQUE COLLATE NOCASE,
    display_name    TEXT NOT NULL DEFAULT '',
    password_hash   TEXT NOT NULL DEFAULT '',          -- leer = nur Passkey
    role            TEXT NOT NULL DEFAULT 'user' CHECK (role IN ('admin', 'user')),
    active          INTEGER NOT NULL DEFAULT 1,
    session_version INTEGER NOT NULL DEFAULT 1,        -- erhöhen = alle Sitzungen dieses Benutzers beenden
    webauthn_id     BLOB NOT NULL,                     -- zufällige Kennung für Passkeys (kein Name, keine ID)
    created_at      INTEGER NOT NULL DEFAULT (unixepoch()),
    last_login_at   INTEGER
);

-- Passkeys (WebAuthn): data = gespeicherte Credential-Struktur (öffentlicher Schlüssel, Zähler …)
CREATE TABLE passkeys (
    id            INTEGER PRIMARY KEY,
    user_id       INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    credential_id BLOB NOT NULL UNIQUE,
    data          TEXT NOT NULL,
    name          TEXT NOT NULL DEFAULT '',
    created_at    INTEGER NOT NULL DEFAULT (unixepoch()),
    last_used_at  INTEGER
);
CREATE INDEX idx_passkeys_user ON passkeys(user_id);

-- Einmal-Links zum Einrichten (Passkey/Passwort) – gespeichert wird nur der Hash
CREATE TABLE setup_tokens (
    token_hash TEXT PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at INTEGER NOT NULL,
    created_at INTEGER NOT NULL DEFAULT (unixepoch())
);
`},
	{8, `
-- Fragebogen-/Schema-Attribut für Tests (JSON im Bereich befund.Questionnaire)
ALTER TABLE entries ADD COLUMN schema TEXT NOT NULL DEFAULT "";
`},
	{9, `
-- Tests, die einem Patienten zugeordnet sind (unabhaengig von einem Befund)
CREATE TABLE patient_tests (
    patient_id INTEGER NOT NULL REFERENCES patients(id) ON DELETE CASCADE,
    entry_id   INTEGER NOT NULL REFERENCES entries(id) ON DELETE CASCADE,
    created_at INTEGER NOT NULL DEFAULT (unixepoch()),
    PRIMARY KEY (patient_id, entry_id)
) WITHOUT ROWID;

-- Einzeldurchfuehrungen eines Tests (ohne Befund)
CREATE TABLE test_runs (
    id         INTEGER PRIMARY KEY,
    patient_id INTEGER NOT NULL REFERENCES patients(id) ON DELETE CASCADE,
    entry_id   INTEGER NOT NULL REFERENCES entries(id) ON DELETE CASCADE,
    date       TEXT NOT NULL,
    data       TEXT NOT NULL DEFAULT '{}',
    created_at INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE INDEX idx_test_runs_patient ON test_runs(patient_id, entry_id, date);
`},
	{10, `
-- Erweiterte Stammdaten
ALTER TABLE patients ADD COLUMN address TEXT NOT NULL DEFAULT '';
ALTER TABLE patients ADD COLUMN job TEXT NOT NULL DEFAULT '';
ALTER TABLE patients ADD COLUMN doctor TEXT NOT NULL DEFAULT '';
ALTER TABLE patients ADD COLUMN doctors TEXT NOT NULL DEFAULT '';
ALTER TABLE patients ADD COLUMN insurance TEXT NOT NULL DEFAULT '';
ALTER TABLE patients ADD COLUMN payer_self INTEGER NOT NULL DEFAULT 0;
ALTER TABLE patients ADD COLUMN payer_private INTEGER NOT NULL DEFAULT 0;
ALTER TABLE patients ADD COLUMN payer_beihilfe INTEGER NOT NULL DEFAULT 0;
ALTER TABLE patients ADD COLUMN payer_bg INTEGER NOT NULL DEFAULT 0;
`},
	{11, `
-- Optionale Zwei-Faktor-Anmeldung (TOTP): Geheimnis bis zur Bestaetigung, dann aktiv
ALTER TABLE users ADD COLUMN totp_secret TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN totp_enabled INTEGER NOT NULL DEFAULT 0;

-- Wiederherstellungscodes: nur als Hash gespeichert, jeder genau einmal nutzbar
CREATE TABLE totp_recovery (
    id        INTEGER PRIMARY KEY,
    user_id   INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    code_hash TEXT NOT NULL,
    used_at   INTEGER
);
CREATE INDEX idx_totp_recovery_user ON totp_recovery(user_id);
`},
	{12, `
-- Behandler, der zu einem Benutzer gehoert ("nur meine Spalte" im Kalender).
ALTER TABLE users ADD COLUMN therapist_id INTEGER REFERENCES therapists(id) ON DELETE SET NULL;
CREATE INDEX idx_appointments_therapist ON appointments(therapist_id, starts_at);
`},
	{13, `
-- Geburtsdatum mit Genauigkeit: Tag, Monat, Jahr oder aus einem Alter abgeleitet.
-- Altdaten bleiben vorerst leer und werden beim Start normalisiert (store.NormalizeDobs).
ALTER TABLE patients ADD COLUMN dob_precision TEXT NOT NULL DEFAULT '';
ALTER TABLE patients ADD COLUMN dob_raw TEXT NOT NULL DEFAULT '';
`},
	{14, `
-- Sperrzeiten im Kalender (Pause, Fortbildung, Urlaub ...), unabhaengig von Patienten.
-- Eine Sperrzeit fuer mehrere Behandler besteht aus mehreren Zeilen mit derselben group_uid.
CREATE TABLE calendar_blocks (
    id           INTEGER PRIMARY KEY,
    group_uid    TEXT NOT NULL,
    therapist_id INTEGER NOT NULL REFERENCES therapists(id) ON DELETE CASCADE,
    starts_at    INTEGER NOT NULL,
    duration_min INTEGER NOT NULL DEFAULT 30,
    title        TEXT NOT NULL DEFAULT 'Pause',
    note         TEXT NOT NULL DEFAULT '',
    created_at   INTEGER NOT NULL DEFAULT (unixepoch()),
    updated_at   INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE INDEX idx_calendar_blocks_start ON calendar_blocks(starts_at, therapist_id);
CREATE INDEX idx_calendar_blocks_group ON calendar_blocks(group_uid);
`},
	{15, `
-- Ganztägige Einträge (Urlaub, Kurs, Reha …). all_day = 1 bedeutet:
-- starts_at ist Mitternacht des ersten Tages, duration_min = Anzahl Tage * 1440.
ALTER TABLE appointments ADD COLUMN all_day INTEGER NOT NULL DEFAULT 0;
ALTER TABLE calendar_blocks ADD COLUMN all_day INTEGER NOT NULL DEFAULT 0;

-- Freie Notizen im Kalender: kein Patient, keine Sperre – nur ein Merker
-- („Rezept bestellen“, „Herr X anrufen“). Behandler ist optional.
CREATE TABLE calendar_notes (
    id           INTEGER PRIMARY KEY,
    uid          TEXT NOT NULL UNIQUE,
    therapist_id INTEGER REFERENCES therapists(id) ON DELETE CASCADE,
    starts_at    INTEGER NOT NULL,
    duration_min INTEGER NOT NULL DEFAULT 30,
    all_day      INTEGER NOT NULL DEFAULT 0,
    title        TEXT NOT NULL DEFAULT 'Notiz',
    note         TEXT NOT NULL DEFAULT '',
    created_at   INTEGER NOT NULL DEFAULT (unixepoch()),
    updated_at   INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE INDEX idx_calendar_notes_start ON calendar_notes(starts_at);
`},
	{16, `
-- GKV- und Privatverordnungen mit abrechnungsfähigen Wert-Snapshots.
CREATE TABLE prescriptions (
    id                    INTEGER PRIMARY KEY,
    patient_id            INTEGER NOT NULL REFERENCES patients(id) ON DELETE CASCADE,
    previous_id           INTEGER REFERENCES prescriptions(id) ON DELETE SET NULL,
    kind                  TEXT NOT NULL CHECK (kind IN ('gkv', 'private')),
    status                TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'closed')),
    prescription_date     TEXT NOT NULL,
    valid_until            TEXT NOT NULL DEFAULT '',
    urgent                 INTEGER NOT NULL DEFAULT 0,
    prescribed_units       INTEGER NOT NULL DEFAULT 1 CHECK (prescribed_units > 0),
    doctor_name            TEXT NOT NULL DEFAULT '',
    doctor_practice        TEXT NOT NULL DEFAULT '',
    doctor_lanr            TEXT NOT NULL DEFAULT '',
    doctor_bsnr            TEXT NOT NULL DEFAULT '',
    insurer_name           TEXT NOT NULL DEFAULT '',
    insured_number         TEXT NOT NULL DEFAULT '',
    insured_status         TEXT NOT NULL DEFAULT '',
    diagnosis              TEXT NOT NULL DEFAULT '',
    icd10                  TEXT NOT NULL DEFAULT '',
    diagnosis_group        TEXT NOT NULL DEFAULT '',
    leading_symptom        TEXT NOT NULL DEFAULT '',
    therapy_frequency     TEXT NOT NULL DEFAULT '',
    house_visit            INTEGER NOT NULL DEFAULT 0,
    report_requested       INTEGER NOT NULL DEFAULT 0,
    therapy_goal           TEXT NOT NULL DEFAULT '',
    medical_notes          TEXT NOT NULL DEFAULT '',
    copay_exempt           INTEGER NOT NULL DEFAULT 0,
    prescription_fee_cents INTEGER NOT NULL DEFAULT 0 CHECK (prescription_fee_cents >= 0),
    closure_reason         TEXT NOT NULL DEFAULT '',
    closed_at              INTEGER,
    created_at             INTEGER NOT NULL DEFAULT (unixepoch()),
    updated_at             INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE INDEX idx_prescriptions_patient ON prescriptions(patient_id, prescription_date DESC, id DESC);
CREATE INDEX idx_prescriptions_status ON prescriptions(status, prescription_date);

CREATE TABLE prescription_measures (
    id                    INTEGER PRIMARY KEY,
    prescription_id       INTEGER NOT NULL REFERENCES prescriptions(id) ON DELETE CASCADE,
    position              INTEGER NOT NULL DEFAULT 0,
    code                  TEXT NOT NULL DEFAULT '',
    name                  TEXT NOT NULL,
    prescribed_units      INTEGER NOT NULL DEFAULT 0 CHECK (prescribed_units >= 0),
    unit_price_cents      INTEGER NOT NULL DEFAULT 0 CHECK (unit_price_cents >= 0),
    copay_cents           INTEGER NOT NULL DEFAULT 0 CHECK (copay_cents >= 0),
    price_source          TEXT NOT NULL DEFAULT '',
    price_valid_from      TEXT NOT NULL DEFAULT '',
    created_at            INTEGER NOT NULL DEFAULT (unixepoch()),
    UNIQUE (prescription_id, position)
);
CREATE INDEX idx_prescription_measures_rx ON prescription_measures(prescription_id, position);

ALTER TABLE appointments ADD COLUMN prescription_id INTEGER REFERENCES prescriptions(id) ON DELETE SET NULL;
ALTER TABLE appointments ADD COLUMN treatment_units INTEGER NOT NULL DEFAULT 1 CHECK (treatment_units > 0);
ALTER TABLE appointments ADD COLUMN completed_at INTEGER;
ALTER TABLE appointments ADD COLUMN unit_price_cents INTEGER NOT NULL DEFAULT 0 CHECK (unit_price_cents >= 0);
ALTER TABLE appointments ADD COLUMN unit_copay_cents INTEGER NOT NULL DEFAULT 0 CHECK (unit_copay_cents >= 0);
ALTER TABLE appointments ADD COLUMN charge_cents INTEGER NOT NULL DEFAULT 0 CHECK (charge_cents >= 0);
CREATE INDEX idx_appointments_prescription ON appointments(prescription_id, starts_at);

CREATE TABLE appointment_prescription_measures (
    appointment_id        INTEGER NOT NULL REFERENCES appointments(id) ON DELETE CASCADE,
    prescription_measure_id INTEGER NOT NULL REFERENCES prescription_measures(id) ON DELETE RESTRICT,
    name_snapshot         TEXT NOT NULL,
    code_snapshot         TEXT NOT NULL DEFAULT '',
    unit_price_cents      INTEGER NOT NULL CHECK (unit_price_cents >= 0),
    unit_copay_cents      INTEGER NOT NULL CHECK (unit_copay_cents >= 0),
    PRIMARY KEY (appointment_id, prescription_measure_id)
);
CREATE INDEX idx_appointment_prescription_measures_measure ON appointment_prescription_measures(prescription_measure_id);
`},
	{17, `
-- Blankoverordnung: keine feste Einheitenzahl durch den Arzt.
ALTER TABLE prescriptions ADD COLUMN blanko INTEGER NOT NULL DEFAULT 0;
-- Befundungsmaßnahmen: eigene Liste für abrechenbare diagnostische Leistungen.
ALTER TABLE prescription_measures ADD COLUMN kind TEXT NOT NULL DEFAULT 'treatment' CHECK (kind IN ('treatment', 'diagnostic'));
ALTER TABLE prescription_measures ADD COLUMN finding_notes TEXT NOT NULL DEFAULT '';
`},
	{18, `
-- Blankoverordnung erlaubt 0 Einheiten (Therapeut bestimmt nach Befund).
-- SQLite kann einen CHECK nicht direkt ändern -> Tabelle neu aufbauen.
CREATE TABLE prescriptions_new (
    id                    INTEGER PRIMARY KEY,
    patient_id            INTEGER NOT NULL REFERENCES patients(id) ON DELETE CASCADE,
    previous_id           INTEGER REFERENCES prescriptions(id) ON DELETE SET NULL,
    kind                  TEXT NOT NULL CHECK (kind IN ('gkv', 'private')),
    status                TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'closed')),
    prescription_date     TEXT NOT NULL,
    valid_until           TEXT NOT NULL DEFAULT '',
    urgent                INTEGER NOT NULL DEFAULT 0,
    blanko                INTEGER NOT NULL DEFAULT 0,
    prescribed_units      INTEGER NOT NULL DEFAULT 0 CHECK (prescribed_units >= 0),
    doctor_name           TEXT NOT NULL DEFAULT '',
    doctor_practice       TEXT NOT NULL DEFAULT '',
    doctor_lanr           TEXT NOT NULL DEFAULT '',
    doctor_bsnr           TEXT NOT NULL DEFAULT '',
    insurer_name          TEXT NOT NULL DEFAULT '',
    insured_number        TEXT NOT NULL DEFAULT '',
    insured_status        TEXT NOT NULL DEFAULT '',
    diagnosis             TEXT NOT NULL DEFAULT '',
    icd10                 TEXT NOT NULL DEFAULT '',
    diagnosis_group       TEXT NOT NULL DEFAULT '',
    leading_symptom       TEXT NOT NULL DEFAULT '',
    therapy_frequency     TEXT NOT NULL DEFAULT '',
    house_visit           INTEGER NOT NULL DEFAULT 0,
    report_requested      INTEGER NOT NULL DEFAULT 0,
    therapy_goal          TEXT NOT NULL DEFAULT '',
    medical_notes         TEXT NOT NULL DEFAULT '',
    copay_exempt          INTEGER NOT NULL DEFAULT 0,
    prescription_fee_cents INTEGER NOT NULL DEFAULT 0 CHECK (prescription_fee_cents >= 0),
    closure_reason        TEXT NOT NULL DEFAULT '',
    closed_at             INTEGER,
    created_at            INTEGER NOT NULL DEFAULT (unixepoch()),
    updated_at            INTEGER NOT NULL DEFAULT (unixepoch())
);
INSERT INTO prescriptions_new (
    id,patient_id,previous_id,kind,status,prescription_date,valid_until,urgent,blanko,prescribed_units,
    doctor_name,doctor_practice,doctor_lanr,doctor_bsnr,insurer_name,insured_number,insured_status,
    diagnosis,icd10,diagnosis_group,leading_symptom,therapy_frequency,house_visit,report_requested,
    therapy_goal,medical_notes,copay_exempt,prescription_fee_cents,closure_reason,closed_at,created_at,updated_at)
SELECT
    id,patient_id,previous_id,kind,status,prescription_date,valid_until,urgent,blanko,prescribed_units,
    doctor_name,doctor_practice,doctor_lanr,doctor_bsnr,insurer_name,insured_number,insured_status,
    diagnosis,icd10,diagnosis_group,leading_symptom,therapy_frequency,house_visit,report_requested,
    therapy_goal,medical_notes,copay_exempt,prescription_fee_cents,closure_reason,closed_at,created_at,updated_at
FROM prescriptions;
DROP TABLE prescriptions;
ALTER TABLE prescriptions_new RENAME TO prescriptions;
CREATE INDEX idx_prescriptions_patient ON prescriptions(patient_id, prescription_date DESC, id DESC);
CREATE INDEX idx_prescriptions_status ON prescriptions(status, prescription_date);
`},
	{19, `
-- Append-only Protokoll für Änderungen und Löschungen (Audit-Log).
-- Einträge werden nie geändert oder gelöscht (Nachvollziehbarkeit, § 630f BGB).
CREATE TABLE audit_log (
    id         INTEGER PRIMARY KEY,
    created_at INTEGER NOT NULL DEFAULT (unixepoch()),
    user_id    INTEGER,
    username   TEXT NOT NULL DEFAULT '',
    action     TEXT NOT NULL,          -- create, update, delete, close
    entity     TEXT NOT NULL,          -- patient, prescription, befund, ...
    entity_id  INTEGER NOT NULL DEFAULT 0,
    patient_id INTEGER,
    detail     TEXT NOT NULL DEFAULT ''
);
CREATE INDEX idx_audit_log_created ON audit_log(created_at DESC);
CREATE INDEX idx_audit_log_entity ON audit_log(entity, entity_id);
CREATE INDEX idx_audit_log_patient ON audit_log(patient_id, created_at DESC);
-- Protokolleinträge sind unveränderlich.
CREATE TRIGGER audit_log_no_update BEFORE UPDATE ON audit_log
BEGIN
    SELECT RAISE(ABORT, 'audit_log ist unveränderlich');
END;
CREATE TRIGGER audit_log_no_delete BEFORE DELETE ON audit_log
BEGIN
    SELECT RAISE(ABORT, 'audit_log ist unveränderlich');
END;
`},
	{20, `
-- Revisionssichere Befundspeicherung nach § 630f Abs. 2 BGB: Bei jeder Änderung
-- bleibt neben dem neuen Inhalt erkennbar, wie der ursprüngliche Inhalt lautete
-- und wann er geändert wurde. Die Revisionstabelle ist append-only; UPDATE wird
-- von einem Trigger abgewiesen. DELETE bleibt erlaubt, damit das Löschen eines
-- Patienten (nach Ablauf der Aufbewahrungsfrist) seine Historie mitnimmt.
CREATE TABLE befund_revisions (
    id          INTEGER PRIMARY KEY,
    befund_id   INTEGER NOT NULL REFERENCES befunde(id) ON DELETE CASCADE,
    patient_id  INTEGER NOT NULL,
    revision_no INTEGER NOT NULL,
    date        TEXT NOT NULL,
    title       TEXT NOT NULL,
    data        TEXT NOT NULL,
    author_id   INTEGER,
    author_name TEXT NOT NULL DEFAULT '',
    reason      TEXT NOT NULL DEFAULT '',
    created_at  INTEGER NOT NULL DEFAULT (unixepoch()),
    UNIQUE (befund_id, revision_no)
);
CREATE INDEX idx_befund_revisions_befund ON befund_revisions(befund_id, revision_no DESC);
CREATE INDEX idx_befund_revisions_patient ON befund_revisions(patient_id, created_at DESC);
CREATE TRIGGER befund_revisions_no_update BEFORE UPDATE ON befund_revisions
BEGIN
    SELECT RAISE(ABORT, 'befund_revisions ist unveränderlich');
END;
`},
	{21, `
-- Rolle „reception“ (Empfang/Assistenz): Termine und Stammdaten, keine Befunde.
-- SQLite kann CHECK-Constraints nicht ändern, deshalb die Tabelle neu aufbauen
-- (Verfahren: lang_altertable.html#otheralter, siehe fkOffMigrations).
CREATE TABLE users_new (
    id              INTEGER PRIMARY KEY,
    username        TEXT NOT NULL UNIQUE COLLATE NOCASE,
    display_name    TEXT NOT NULL DEFAULT '',
    password_hash   TEXT NOT NULL DEFAULT '',
    role            TEXT NOT NULL DEFAULT 'user' CHECK (role IN ('admin', 'user', 'reception')),
    active          INTEGER NOT NULL DEFAULT 1,
    session_version INTEGER NOT NULL DEFAULT 1,
    webauthn_id     BLOB NOT NULL,
    created_at      INTEGER NOT NULL DEFAULT (unixepoch()),
    last_login_at   INTEGER,
    totp_secret     TEXT NOT NULL DEFAULT '',
    totp_enabled    INTEGER NOT NULL DEFAULT 0,
    therapist_id    INTEGER REFERENCES therapists(id) ON DELETE SET NULL
);
INSERT INTO users_new (id, username, display_name, password_hash, role, active, session_version,
    webauthn_id, created_at, last_login_at, totp_secret, totp_enabled, therapist_id)
SELECT id, username, display_name, password_hash, role, active, session_version,
    webauthn_id, created_at, last_login_at, totp_secret, totp_enabled, therapist_id
FROM users;
DROP TABLE users;
ALTER TABLE users_new RENAME TO users;
`},
	{22, `
-- Modulare Befundbögen: die Formulare liegen in der Datenbank, nicht mehr fest
-- einkompiliert. schema.json und manifest.json kommen aus dem Repository
-- therapy-docs oder aus einem Upload in der Verwaltung.
CREATE TABLE forms (
    id           TEXT PRIMARY KEY,
    name         TEXT NOT NULL,
    language     TEXT NOT NULL DEFAULT '',
    profession   TEXT NOT NULL DEFAULT '',
    version      TEXT NOT NULL DEFAULT '',
    manifest     TEXT NOT NULL DEFAULT '{}',
    schema       TEXT NOT NULL DEFAULT '{}',
    builtin      INTEGER NOT NULL DEFAULT 0,
    installed_at INTEGER NOT NULL DEFAULT (unixepoch())
);
ALTER TABLE befunde ADD COLUMN form_id TEXT NOT NULL DEFAULT 'physiotherapy-icf';
CREATE INDEX idx_befunde_form ON befunde(form_id);
`},
	{23, `
-- Verordnungen für mehrere Berufsgruppen: profession (Physio, Ergo, Logo …) und
-- die Art "free" für eine freie Verordnung ohne festgelegte Preise. SQLite kann
-- CHECK-Constraints nicht ändern, deshalb die Tabelle neu aufbauen (siehe
-- fkOffMigrations).
CREATE TABLE prescriptions_new (
    id                    INTEGER PRIMARY KEY,
    patient_id            INTEGER NOT NULL REFERENCES patients(id) ON DELETE CASCADE,
    previous_id           INTEGER REFERENCES prescriptions(id) ON DELETE SET NULL,
    kind                  TEXT NOT NULL CHECK (kind IN ('gkv', 'private', 'free')),
    profession            TEXT NOT NULL DEFAULT 'physiotherapy',
    status                TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'closed')),
    prescription_date     TEXT NOT NULL,
    valid_until           TEXT NOT NULL DEFAULT '',
    urgent                INTEGER NOT NULL DEFAULT 0,
    blanko                INTEGER NOT NULL DEFAULT 0,
    prescribed_units      INTEGER NOT NULL DEFAULT 0 CHECK (prescribed_units >= 0),
    doctor_name           TEXT NOT NULL DEFAULT '',
    doctor_practice       TEXT NOT NULL DEFAULT '',
    doctor_lanr           TEXT NOT NULL DEFAULT '',
    doctor_bsnr           TEXT NOT NULL DEFAULT '',
    insurer_name          TEXT NOT NULL DEFAULT '',
    insured_number        TEXT NOT NULL DEFAULT '',
    insured_status        TEXT NOT NULL DEFAULT '',
    diagnosis             TEXT NOT NULL DEFAULT '',
    icd10                 TEXT NOT NULL DEFAULT '',
    diagnosis_group       TEXT NOT NULL DEFAULT '',
    leading_symptom       TEXT NOT NULL DEFAULT '',
    therapy_frequency     TEXT NOT NULL DEFAULT '',
    house_visit           INTEGER NOT NULL DEFAULT 0,
    report_requested      INTEGER NOT NULL DEFAULT 0,
    therapy_goal          TEXT NOT NULL DEFAULT '',
    medical_notes         TEXT NOT NULL DEFAULT '',
    copay_exempt          INTEGER NOT NULL DEFAULT 0,
    prescription_fee_cents INTEGER NOT NULL DEFAULT 0 CHECK (prescription_fee_cents >= 0),
    closure_reason        TEXT NOT NULL DEFAULT '',
    closed_at             INTEGER,
    created_at            INTEGER NOT NULL DEFAULT (unixepoch()),
    updated_at            INTEGER NOT NULL DEFAULT (unixepoch())
);
INSERT INTO prescriptions_new (id,patient_id,previous_id,kind,status,prescription_date,valid_until,urgent,blanko,
    prescribed_units,doctor_name,doctor_practice,doctor_lanr,doctor_bsnr,insurer_name,insured_number,insured_status,
    diagnosis,icd10,diagnosis_group,leading_symptom,therapy_frequency,house_visit,report_requested,therapy_goal,
    medical_notes,copay_exempt,prescription_fee_cents,closure_reason,closed_at,created_at,updated_at)
SELECT id,patient_id,previous_id,kind,status,prescription_date,valid_until,urgent,blanko,
    prescribed_units,doctor_name,doctor_practice,doctor_lanr,doctor_bsnr,insurer_name,insured_number,insured_status,
    diagnosis,icd10,diagnosis_group,leading_symptom,therapy_frequency,house_visit,report_requested,therapy_goal,
    medical_notes,copay_exempt,prescription_fee_cents,closure_reason,closed_at,created_at,updated_at
FROM prescriptions;
DROP TABLE prescriptions;
ALTER TABLE prescriptions_new RENAME TO prescriptions;
CREATE INDEX idx_prescriptions_patient ON prescriptions(patient_id, prescription_date DESC, id DESC);
CREATE INDEX idx_prescriptions_status ON prescriptions(status, prescription_date);
`},
	{24, `
-- Benachrichtigungszentrum: Hinweise der Praxis und eingesammelte RSS-Meldungen,
-- mit Lesezustand je Benutzer.
CREATE TABLE notifications (
    id           INTEGER PRIMARY KEY,
    kind         TEXT NOT NULL DEFAULT 'info',
    title        TEXT NOT NULL,
    body         TEXT NOT NULL DEFAULT '',
    url          TEXT NOT NULL DEFAULT '',
    source       TEXT NOT NULL DEFAULT '',
    external_id  TEXT NOT NULL DEFAULT '',
    feed_id      INTEGER REFERENCES notification_feeds(id) ON DELETE CASCADE,
    published_at INTEGER,
    created_at   INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE UNIQUE INDEX idx_notifications_feed_item ON notifications(feed_id, external_id) WHERE feed_id IS NOT NULL;
CREATE INDEX idx_notifications_created ON notifications(created_at DESC);

CREATE TABLE notification_feeds (
    id         INTEGER PRIMARY KEY,
    name       TEXT NOT NULL,
    url        TEXT NOT NULL UNIQUE,
    active     INTEGER NOT NULL DEFAULT 1,
    last_fetch INTEGER,
    last_error TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE TABLE notification_reads (
    notification_id INTEGER NOT NULL REFERENCES notifications(id) ON DELETE CASCADE,
    user_id         INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    read_at         INTEGER NOT NULL DEFAULT (unixepoch()),
    PRIMARY KEY (notification_id, user_id)
);
`},
	{25, `CREATE TABLE website_pages (
    slug TEXT PRIMARY KEY,
    title TEXT NOT NULL, body TEXT NOT NULL,
    live_title TEXT, live_body TEXT
) WITHOUT ROWID;`},
	{26, `CREATE TABLE website_images (
 id INTEGER PRIMARY KEY AUTOINCREMENT, label TEXT NOT NULL, mime TEXT NOT NULL, data BLOB NOT NULL
 );
 CREATE TABLE website_themes (slot TEXT PRIMARY KEY, config TEXT NOT NULL) WITHOUT ROWID;`},
	{27, `
ALTER TABLE website_pages ADD COLUMN description TEXT NOT NULL DEFAULT '';
ALTER TABLE website_pages ADD COLUMN live_description TEXT;
CREATE TABLE website_settings (
 key TEXT PRIMARY KEY, value TEXT NOT NULL
) WITHOUT ROWID;
CREATE TABLE website_pageviews (
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 day TEXT NOT NULL,
 visitor TEXT NOT NULL,
 path TEXT NOT NULL,
 referrer TEXT NOT NULL DEFAULT '',
 status INTEGER NOT NULL DEFAULT 200,
 created_at INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE INDEX idx_website_pageviews_day ON website_pageviews(day, path);
CREATE TABLE website_consents (
 day TEXT NOT NULL,
 visitor TEXT NOT NULL,
 accepted INTEGER NOT NULL,
 PRIMARY KEY (day, visitor)
) WITHOUT ROWID;
`},
	{28, `
ALTER TABLE website_pages ADD COLUMN hero_image INTEGER NOT NULL DEFAULT 0;
ALTER TABLE website_pages ADD COLUMN live_hero_image INTEGER;
`},
	{29, `
-- Kostenträger am Termin (aus Verordnung oder Patientenstammdaten vorbelegbar).
ALTER TABLE appointments ADD COLUMN payer TEXT NOT NULL DEFAULT '';

-- Eigene Einheitenzahl je Maßnahme auf einem Termin (z. B. 2x KG + 1x Wärme).
ALTER TABLE appointment_prescription_measures ADD COLUMN units INTEGER NOT NULL DEFAULT 1 CHECK (units > 0);
UPDATE appointment_prescription_measures
SET units = COALESCE((SELECT treatment_units FROM appointments WHERE appointments.id = appointment_prescription_measures.appointment_id), 1);

-- Versionierte Tarif- und Preislisten (GKV-Updates, Privatpreise, Zusatzpositionen, weitere Kostenträger).
CREATE TABLE tariff_versions (
    id          INTEGER PRIMARY KEY,
    profession  TEXT NOT NULL DEFAULT 'physiotherapy',
    payer_kind  TEXT NOT NULL DEFAULT 'gkv' CHECK (payer_kind IN ('gkv', 'private', 'bg', 'bundeswehr')),
    version     TEXT NOT NULL,
    valid_from  TEXT NOT NULL,
    source_url  TEXT NOT NULL DEFAULT '',
    checksum    TEXT NOT NULL DEFAULT '',
    active      INTEGER NOT NULL DEFAULT 1,
    notes       TEXT NOT NULL DEFAULT '',
    created_at  INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE INDEX idx_tariff_versions_lookup ON tariff_versions(profession, payer_kind, active, valid_from DESC, id DESC);

CREATE TABLE tariff_rates (
    id                INTEGER PRIMARY KEY,
    tariff_version_id INTEGER NOT NULL REFERENCES tariff_versions(id) ON DELETE CASCADE,
    code              TEXT NOT NULL DEFAULT '',
    name              TEXT NOT NULL,
    category          TEXT NOT NULL DEFAULT 'treatment' CHECK (category IN ('treatment', 'diagnostic', 'supplement')),
    unit_price_cents  INTEGER NOT NULL DEFAULT 0 CHECK (unit_price_cents >= 0),
    copay_cents       INTEGER NOT NULL DEFAULT 0 CHECK (copay_cents >= 0),
    duration_min      INTEGER NOT NULL DEFAULT 0 CHECK (duration_min >= 0)
);
CREATE INDEX idx_tariff_rates_version ON tariff_rates(tariff_version_id, category, code, name);

-- Getrennt versionierte Zuzahlungsregeln (feste Rezeptgebühr gilt ab Datum der ersten Behandlung).
CREATE TABLE copay_rules (
    id                     INTEGER PRIMARY KEY,
    valid_from             TEXT NOT NULL UNIQUE,
    prescription_fee_cents INTEGER NOT NULL DEFAULT 1000 CHECK (prescription_fee_cents >= 0),
    percent                INTEGER NOT NULL DEFAULT 10 CHECK (percent >= 0 AND percent <= 100),
    source                 TEXT NOT NULL DEFAULT '',
    created_at             INTEGER NOT NULL DEFAULT (unixepoch())
);
INSERT OR IGNORE INTO copay_rules (valid_from, prescription_fee_cents, percent, source)
VALUES ('2004-01-01', 1000, 10, '§ 61 SGB V (10,00 EUR je Verordnung + 10 % der Heilmittelkosten)');

-- Rechnungen / Abrechnungsstatus je Verordnung.
CREATE TABLE prescription_invoices (
    id              INTEGER PRIMARY KEY,
    prescription_id INTEGER NOT NULL REFERENCES prescriptions(id) ON DELETE CASCADE,
    invoice_number  TEXT NOT NULL DEFAULT '',
    invoice_date    TEXT NOT NULL DEFAULT '',
    payer           TEXT NOT NULL DEFAULT '',
    gross_cents     INTEGER NOT NULL DEFAULT 0 CHECK (gross_cents >= 0),
    copay_cents     INTEGER NOT NULL DEFAULT 0 CHECK (copay_cents >= 0),
    status          TEXT NOT NULL DEFAULT 'billed' CHECK (status IN ('open', 'billed', 'paid', 'cancelled')),
    paid_at         TEXT NOT NULL DEFAULT '',
    note            TEXT NOT NULL DEFAULT '',
    created_at      INTEGER NOT NULL DEFAULT (unixepoch()),
    updated_at      INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE INDEX idx_prescription_invoices_rx ON prescription_invoices(prescription_id, created_at DESC, id DESC);
CREATE INDEX idx_prescription_invoices_status ON prescription_invoices(status, invoice_date DESC);

-- Team / Behandler-Stammdaten, Urlaubsanspruch, Behandlungsarten, Qualifikationen & Zertifikate.
ALTER TABLE therapists ADD COLUMN profession TEXT NOT NULL DEFAULT '';
ALTER TABLE therapists ADD COLUMN email TEXT NOT NULL DEFAULT '';
ALTER TABLE therapists ADD COLUMN phone TEXT NOT NULL DEFAULT '';
ALTER TABLE therapists ADD COLUMN address TEXT NOT NULL DEFAULT '';
ALTER TABLE therapists ADD COLUMN hired_at TEXT NOT NULL DEFAULT '';
ALTER TABLE therapists ADD COLUMN weekly_hours REAL NOT NULL DEFAULT 0;
ALTER TABLE therapists ADD COLUMN annual_vacation_days INTEGER NOT NULL DEFAULT 30 CHECK (annual_vacation_days >= 0);
ALTER TABLE therapists ADD COLUMN notes TEXT NOT NULL DEFAULT '';

CREATE TABLE treatment_types (
    id               INTEGER PRIMARY KEY,
    name             TEXT NOT NULL UNIQUE,
    abbr             TEXT NOT NULL DEFAULT '',
    licence_required INTEGER NOT NULL DEFAULT 0,
    is_group         INTEGER NOT NULL DEFAULT 0,
    default_duration INTEGER NOT NULL DEFAULT 0 CHECK (default_duration >= 0),
    sort_order       INTEGER NOT NULL DEFAULT 0
);

INSERT OR IGNORE INTO treatment_types (name, abbr, licence_required, is_group, default_duration, sort_order) VALUES
    ('Manuelle Therapie', 'MT', 1, 0, 20, 10),
    ('Manuelle Lymphdrainage', 'MLD', 1, 0, 45, 20),
    ('Komplexe physikalische Entstauungstherapie', 'KPE', 1, 0, 60, 30),
    ('KG-ZNS (Bobath / PNF / Vojta)', 'KG-ZNS', 1, 0, 30, 40),
    ('KG-ZNS Kinder / Kinder-Bobath', 'KG-ZNS-K', 1, 0, 30, 50),
    ('Atemtherapie', 'AT', 1, 0, 30, 60),
    ('Physio-Akupunktmassage', 'APM', 1, 0, 30, 70),
    ('Funktionelle Bewegungslehre', 'FBL', 1, 0, 30, 80),
    ('Rückenschule / KGG (Gruppe)', 'KGG', 1, 1, 60, 90),
    ('Krankengymnastik (allgemein)', 'KG', 0, 0, 20, 100),
    ('Klassische Massage', 'KMT', 0, 0, 20, 110),
    ('Wärme- / Kältetherapie', 'WT/KT', 0, 0, 20, 120),
    ('Elektrotherapie', 'ET', 0, 0, 15, 130),
    ('Inhalation', 'INH', 0, 0, 15, 140);

CREATE TABLE payer_licence_rules (
    payer_kind       TEXT PRIMARY KEY CHECK (payer_kind IN ('gkv', 'bg', 'bundeswehr', 'private', 'self', 'beihilfe')),
    label            TEXT NOT NULL,
    licence_required INTEGER NOT NULL DEFAULT 0,
    basis            TEXT NOT NULL DEFAULT ''
) WITHOUT ROWID;

INSERT OR IGNORE INTO payer_licence_rules (payer_kind, label, licence_required, basis) VALUES
    ('gkv', 'GKV (gesetzliche Krankenkassen)', 1, 'GKV Rahmenvertrag § 125 SGB V'),
    ('bg', 'BG / gesetzliche Unfallversicherung', 1, 'UV-Vereinbarung (Pos. 8101–8107)'),
    ('bundeswehr', 'Bundeswehr (Heilfürsorge)', 1, 'vdek-Zulassung / GKV-Katalog'),
    ('private', 'Privatpatienten', 0, 'kein Rahmenvertrag'),
    ('self', 'Selbstzahler', 0, 'kein Rahmenvertrag'),
    ('beihilfe', 'Beihilfe', 0, 'kein Rahmenvertrag');

CREATE TABLE therapist_licences (
    id                INTEGER PRIMARY KEY,
    therapist_id      INTEGER NOT NULL REFERENCES therapists(id) ON DELETE CASCADE,
    treatment_type_id INTEGER REFERENCES treatment_types(id) ON DELETE SET NULL,
    title             TEXT NOT NULL DEFAULT '',
    cert_number       TEXT NOT NULL DEFAULT '',
    issued_at         TEXT NOT NULL DEFAULT '',
    valid_until       TEXT NOT NULL DEFAULT '',
    filename          TEXT NOT NULL DEFAULT '',
    original_name     TEXT NOT NULL DEFAULT '',
    file_size         INTEGER NOT NULL DEFAULT 0,
    notes             TEXT NOT NULL DEFAULT '',
    created_at        INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE INDEX idx_therapist_licences_therapist ON therapist_licences(therapist_id, valid_until);
CREATE INDEX idx_therapist_licences_type ON therapist_licences(treatment_type_id, therapist_id);

CREATE TABLE therapist_absences (
    id           INTEGER PRIMARY KEY,
    therapist_id INTEGER NOT NULL REFERENCES therapists(id) ON DELETE CASCADE,
    kind         TEXT NOT NULL DEFAULT 'vacation' CHECK (kind IN ('vacation', 'training', 'sick', 'other')),
    date_from    TEXT NOT NULL,
    date_to      TEXT NOT NULL,
    work_days    REAL NOT NULL DEFAULT 1 CHECK (work_days >= 0),
    note         TEXT NOT NULL DEFAULT '',
    block_group  TEXT NOT NULL DEFAULT '',
    created_at   INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE INDEX idx_therapist_absences_therapist ON therapist_absences(therapist_id, date_from DESC);
`},
	{30, `
-- Vierte Rolle „editor“ (Redaktion / Praxis-Organisation): Wissensbasis,
-- vollständige Patientenliste (Stammdaten/Archiv) und Website-Schnellmeldungen,
-- ohne klinische Befunde, Abrechnung oder volle Admin-Rechte.
-- Tabellenumbau für CHECK-Constraint -> siehe fkOffMigrations.
CREATE TABLE users_new (
    id              INTEGER PRIMARY KEY,
    username        TEXT NOT NULL UNIQUE COLLATE NOCASE,
    display_name    TEXT NOT NULL DEFAULT '',
    password_hash   TEXT NOT NULL DEFAULT '',
    role            TEXT NOT NULL DEFAULT 'user' CHECK (role IN ('admin', 'user', 'reception', 'editor')),
    active          INTEGER NOT NULL DEFAULT 1,
    session_version INTEGER NOT NULL DEFAULT 1,
    webauthn_id     BLOB NOT NULL,
    created_at      INTEGER NOT NULL DEFAULT (unixepoch()),
    last_login_at   INTEGER,
    totp_secret     TEXT NOT NULL DEFAULT '',
    totp_enabled    INTEGER NOT NULL DEFAULT 0,
    therapist_id    INTEGER REFERENCES therapists(id) ON DELETE SET NULL
);
INSERT INTO users_new (id, username, display_name, password_hash, role, active, session_version,
    webauthn_id, created_at, last_login_at, totp_secret, totp_enabled, therapist_id)
SELECT id, username, display_name, password_hash, role, active, session_version,
    webauthn_id, created_at, last_login_at, totp_secret, totp_enabled, therapist_id
FROM users;
DROP TABLE users;
ALTER TABLE users_new RENAME TO users;
`},
	{31, `
-- Korrektur der GKV-Zertifikatspositionen nach Anlage 7 (§ 125 Abs. 1 SGB V)
-- und strukturierte Grundberufs-Auswahl je Teammitglied (Beruf -> zulässige Zertifikate).
ALTER TABLE therapists ADD COLUMN profession_key TEXT NOT NULL DEFAULT '';
ALTER TABLE therapists ADD COLUMN academic_title TEXT NOT NULL DEFAULT '';
ALTER TABLE treatment_types ADD COLUMN allowed_professions TEXT NOT NULL DEFAULT '';

-- Bestehende Freitext-Berufe sinnvoll auf den Grundberuf abbilden.
UPDATE therapists SET profession_key = 'masseur'
WHERE profession_key = '' AND (lower(profession) LIKE '%masseur%' OR lower(profession) LIKE '%bademeister%');
UPDATE therapists SET profession_key = 'ergotherapeut'
WHERE profession_key = '' AND lower(profession) LIKE '%ergo%';
UPDATE therapists SET profession_key = 'logopaede'
WHERE profession_key = '' AND (lower(profession) LIKE '%logo%' OR lower(profession) LIKE '%sprach%');
UPDATE therapists SET profession_key = 'physiotherapeut'
WHERE profession_key = '' AND (lower(profession) LIKE '%physio%' OR lower(profession) LIKE '%krankengymn%');

-- Falsch als Zertifikatsposition geseedete Alt-Einträge bereinigen (nur wenn ungenutzt).
DELETE FROM treatment_types
WHERE abbr IN ('KPE', 'APM', 'FBL', 'KG-ZNS', 'KG-ZNS-K')
  AND NOT EXISTS (SELECT 1 FROM therapist_licences WHERE treatment_type_id = treatment_types.id);

-- Bestehende Positionen an Anlage 7 / Anlage 1 (§ 125 Abs. 1 SGB V) anpassen.
UPDATE treatment_types
SET name = 'Manuelle Therapie', licence_required = 1, is_group = 0, default_duration = 20, sort_order = 10, allowed_professions = 'physiotherapeut'
WHERE abbr = 'MT';

UPDATE treatment_types
SET name = 'Manuelle Lymphdrainage (MLD / KPE)', licence_required = 1, is_group = 0, default_duration = 45, sort_order = 20, allowed_professions = 'physiotherapeut,masseur'
WHERE abbr = 'MLD';

UPDATE treatment_types
SET name = 'Gerätegestützte Krankengymnastik (KG-Gerät)', licence_required = 1, is_group = 1, default_duration = 60, sort_order = 30, allowed_professions = 'physiotherapeut'
WHERE abbr = 'KGG';

UPDATE treatment_types
SET name = 'KG-Atemtherapie / KG-Muko', abbr = 'KG-AT', licence_required = 0, is_group = 0, default_duration = 30, sort_order = 110, allowed_professions = 'physiotherapeut'
WHERE abbr = 'AT';

UPDATE treatment_types
SET name = 'Krankengymnastik (allgemein)', licence_required = 0, is_group = 0, default_duration = 20, sort_order = 100, allowed_professions = 'physiotherapeut'
WHERE abbr = 'KG';

UPDATE treatment_types
SET name = 'Klassische Massagetherapie', licence_required = 0, is_group = 0, default_duration = 20, sort_order = 120, allowed_professions = 'physiotherapeut,masseur'
WHERE abbr = 'KMT';

UPDATE treatment_types
SET name = 'Wärme- / Kältetherapie', licence_required = 0, is_group = 0, default_duration = 20, sort_order = 140, allowed_professions = 'physiotherapeut,masseur'
WHERE abbr = 'WT/KT';

UPDATE treatment_types
SET name = 'Elektrotherapie / Ultraschall', licence_required = 0, is_group = 0, default_duration = 15, sort_order = 150, allowed_professions = 'physiotherapeut,masseur'
WHERE abbr = 'ET';

UPDATE treatment_types
SET name = 'Inhalation', licence_required = 0, is_group = 0, default_duration = 15, sort_order = 160, allowed_professions = 'physiotherapeut,masseur'
WHERE abbr = 'INH';

-- Fehlende Anlage-7-Zertifikatspositionen (Bobath, Vojta, PNF getrennt nach Konzept & Altersgruppe)
-- sowie Grundausbildungs-Positionen ergänzen.
INSERT OR IGNORE INTO treatment_types (name, abbr, licence_required, is_group, default_duration, sort_order, allowed_professions) VALUES
    ('Manuelle Therapie', 'MT', 1, 0, 20, 10, 'physiotherapeut'),
    ('Manuelle Lymphdrainage (MLD / KPE)', 'MLD', 1, 0, 45, 20, 'physiotherapeut,masseur'),
    ('Gerätegestützte Krankengymnastik (KG-Gerät)', 'KGG', 1, 1, 60, 30, 'physiotherapeut'),
    ('KG-ZNS nach Bobath (Erwachsene)', 'Bobath-E', 1, 0, 30, 40, 'physiotherapeut'),
    ('KG-ZNS nach Bobath (Kinder)', 'Bobath-K', 1, 0, 30, 50, 'physiotherapeut'),
    ('KG-ZNS nach Vojta (Erwachsene)', 'Vojta-E', 1, 0, 30, 60, 'physiotherapeut'),
    ('KG-ZNS nach Vojta (Kinder)', 'Vojta-K', 1, 0, 30, 70, 'physiotherapeut'),
    ('KG-ZNS nach PNF (Erwachsene)', 'PNF', 1, 0, 30, 80, 'physiotherapeut'),
    ('Krankengymnastik (allgemein)', 'KG', 0, 0, 20, 100, 'physiotherapeut'),
    ('KG-Atemtherapie / KG-Muko', 'KG-AT', 0, 0, 30, 110, 'physiotherapeut'),
    ('Klassische Massagetherapie', 'KMT', 0, 0, 20, 120, 'physiotherapeut,masseur'),
    ('Bindegewebs- / Sonderformen Massage', 'BGM', 0, 0, 20, 130, 'physiotherapeut,masseur'),
    ('Wärme- / Kältetherapie', 'WT/KT', 0, 0, 20, 140, 'physiotherapeut,masseur'),
    ('Elektrotherapie / Ultraschall', 'ET', 0, 0, 15, 150, 'physiotherapeut,masseur'),
    ('Inhalation', 'INH', 0, 0, 15, 160, 'physiotherapeut,masseur'),
    ('Motorisch-funktionelle Behandlung', 'MFB', 0, 0, 30, 200, 'ergotherapeut'),
    ('Sensomotorisch-perzeptive Behandlung', 'SPB', 0, 0, 45, 210, 'ergotherapeut'),
    ('Hirnleistungstraining', 'HLT', 0, 0, 30, 220, 'ergotherapeut'),
    ('Psychisch-funktionelle Behandlung', 'PFB', 0, 0, 60, 230, 'ergotherapeut'),
    ('Stimmtherapie', 'ST', 0, 0, 45, 300, 'logopaede'),
    ('Sprechtherapie', 'SP', 0, 0, 45, 310, 'logopaede'),
    ('Sprachtherapie', 'SPR', 0, 0, 45, 320, 'logopaede'),
    ('Schlucktherapie', 'SC', 0, 0, 45, 330, 'logopaede');
`},
	{32, `
-- Optimistic Locking (ASVS V2.3.4): Versionszähler auf den zentralen klinischen
-- Datensätzen verhindern stilles Überschreiben bei gleichzeitiger Bearbeitung.
ALTER TABLE patients ADD COLUMN version INTEGER NOT NULL DEFAULT 1;
ALTER TABLE befunde ADD COLUMN version INTEGER NOT NULL DEFAULT 1;
ALTER TABLE prescriptions ADD COLUMN version INTEGER NOT NULL DEFAULT 1;
ALTER TABLE summaries ADD COLUMN version INTEGER NOT NULL DEFAULT 1;

-- Patientenbezogene Zugriffsrechte & Vertretungsmodus (ASVS V8.2.2, § 203 StGB).
CREATE TABLE patient_access (
    patient_id  INTEGER NOT NULL REFERENCES patients(id) ON DELETE CASCADE,
    user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind        TEXT NOT NULL DEFAULT 'assigned' CHECK (kind IN ('assigned', 'locum')),
    valid_until TEXT NOT NULL DEFAULT '',
    granted_by  INTEGER REFERENCES users(id) ON DELETE SET NULL,
    note        TEXT NOT NULL DEFAULT '',
    created_at  INTEGER NOT NULL DEFAULT (unixepoch()),
    PRIMARY KEY (patient_id, user_id)
);
CREATE INDEX idx_patient_access_user ON patient_access(user_id, valid_until);

CREATE TABLE user_substitutions (
    id                 INTEGER PRIMARY KEY,
    substitute_user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    principal_user_id  INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    date_from          TEXT NOT NULL,
    date_to            TEXT NOT NULL,
    note               TEXT NOT NULL DEFAULT '',
    created_by         INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at         INTEGER NOT NULL DEFAULT (unixepoch()),
    CHECK (substitute_user_id <> principal_user_id)
);
CREATE INDEX idx_user_substitutions_sub ON user_substitutions(substitute_user_id, date_from, date_to);
CREATE INDEX idx_user_substitutions_principal ON user_substitutions(principal_user_id, date_from, date_to);
`},
	{33, `
-- Regelmäßige Arbeitszeiten je Behandler (30-Minuten-Raster, ISO-Wochentag 1=Mo..7=So).
-- Hat ein Behandler keine Einträge, gilt keine Einschränkung im Kalender.
CREATE TABLE therapist_work_slots (
    therapist_id INTEGER NOT NULL REFERENCES therapists(id) ON DELETE CASCADE,
    weekday      INTEGER NOT NULL CHECK (weekday BETWEEN 1 AND 7),
    start_min    INTEGER NOT NULL CHECK (start_min >= 0 AND start_min < 1440),
    end_min      INTEGER NOT NULL CHECK (end_min > start_min AND end_min <= 1440),
    PRIMARY KEY (therapist_id, weekday, start_min)
);
CREATE INDEX idx_therapist_work_slots_t ON therapist_work_slots(therapist_id);
`},
	{34, `
-- Überstundenausgleich als Abwesenheitsart + Stundenspalte (Minusstunden erlaubt).
CREATE TABLE therapist_absences_new (
    id           INTEGER PRIMARY KEY,
    therapist_id INTEGER NOT NULL REFERENCES therapists(id) ON DELETE CASCADE,
    kind         TEXT NOT NULL DEFAULT 'vacation' CHECK (kind IN ('vacation', 'training', 'sick', 'overtime_comp', 'other')),
    date_from    TEXT NOT NULL,
    date_to      TEXT NOT NULL,
    work_days    REAL NOT NULL DEFAULT 1 CHECK (work_days >= 0),
    hours        REAL NOT NULL DEFAULT 0 CHECK (hours >= 0),
    note         TEXT NOT NULL DEFAULT '',
    block_group  TEXT NOT NULL DEFAULT '',
    created_at   INTEGER NOT NULL DEFAULT (unixepoch())
);
INSERT INTO therapist_absences_new (id, therapist_id, kind, date_from, date_to, work_days, hours, note, block_group, created_at)
SELECT id, therapist_id, kind, date_from, date_to, work_days, 0, note, block_group, created_at
FROM therapist_absences;
DROP TABLE therapist_absences;
ALTER TABLE therapist_absences_new RENAME TO therapist_absences;
CREATE INDEX idx_therapist_absences_therapist ON therapist_absences(therapist_id, date_from DESC);
`},
	{35, `
-- Persönlicher Kalender-Abo-Token für Angestellte (QR-Code / ICS-Feed ohne Login).
ALTER TABLE therapists ADD COLUMN cal_token TEXT;
CREATE UNIQUE INDEX idx_therapists_cal_token ON therapists(cal_token) WHERE cal_token IS NOT NULL;
`},
}

// fkOffMigrations: Migrationen, die mit abgeschalteten Fremdschlüsseln laufen.
var fkOffMigrations = map[int]bool{18: true, 21: true, 23: true, 30: true, 34: true}

func migrate(db *sql.DB) error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY)`); err != nil {
		return err
	}
	var current int
	if err := db.QueryRow(`SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&current); err != nil {
		return err
	}
	// Schutz gegen Rueckschritt: Eine Datenbank, die von einer neueren Version
	// geschrieben wurde, kennt Spalten, die dieses Binary nicht anlegt. Statt spaeter
	// mit kryptischen SQL-Fehlern zu scheitern, hier klar abbrechen.
	if head := len(migrations); current > head {
		return fmt.Errorf("die Datenbank hat Schemaversion %d, dieses Programm kennt nur %d – bitte die neuere PhysioBase-Version starten", current, head)
	}
	for _, m := range migrations {
		if m.version <= current {
			continue
		}
		if err := runMigration(db, m.version, m.sql, fkOffMigrations[m.version]); err != nil {
			return err
		}
	}
	return nil
}

// runMigration spielt eine Migration ein. Bei fkOff werden die Fremdschlüssel
// außerhalb der Transaktion abgeschaltet, nach dem Commit wieder eingeschaltet
// und die Konsistenz mit foreign_key_check geprüft.
func runMigration(db *sql.DB, version int, stmt string, fkOff bool) error {
	if fkOff {
		if _, err := db.Exec(`PRAGMA foreign_keys=OFF`); err != nil {
			return fmt.Errorf("version %d: fremdschlüssel abschalten: %w", version, err)
		}
		defer func() { _, _ = db.Exec(`PRAGMA foreign_keys=ON`) }()
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(stmt); err != nil {
		return fmt.Errorf("version %d: %w", version, err)
	}
	if fkOff {
		broken, err := hasForeignKeyViolation(tx)
		if err != nil {
			return fmt.Errorf("version %d: foreign_key_check: %w", version, err)
		}
		if broken {
			return fmt.Errorf("version %d: fremdschlüssel nach dem Umbau verletzt", version)
		}
	}
	if _, err := tx.Exec(`INSERT INTO schema_migrations (version) VALUES (?)`, version); err != nil {
		return err
	}
	return tx.Commit()
}

// hasForeignKeyViolation meldet, ob foreign_key_check Befunde liefert.
func hasForeignKeyViolation(tx *sql.Tx) (bool, error) {
	rows, err := tx.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	found := rows.Next()
	return found, rows.Err()
}
