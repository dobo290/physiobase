package database

import (
	"database/sql"
	"path/filepath"
	"testing"
)

// TestMigration21KeepsUsers: der Tabellenneubau für die Rolle „reception“ darf
// weder Benutzer noch Passkeys verlieren und muss die neue Rolle annehmen.
func TestMigration21KeepsUsers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	for _, m := range migrations {
		if m.version > 20 {
			break
		}
		if _, err := db.Exec(m.sql); err != nil {
			t.Fatalf("version %d: %v", m.version, err)
		}
		if _, err := db.Exec(`INSERT INTO schema_migrations (version) VALUES (?)`, m.version); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO users (username, role, webauthn_id) VALUES ('anna', 'user', x'00')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users (username, role, webauthn_id) VALUES ('chef', 'admin', x'01')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO passkeys (user_id, credential_id, data) VALUES (1, x'02', '{}')`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	db2, err := Open(path)
	if err != nil {
		t.Fatalf("migration: %v", err)
	}
	defer Close(db2)

	var users, passkeys int
	if err := db2.QueryRow(`SELECT count(*) FROM users`).Scan(&users); err != nil {
		t.Fatal(err)
	}
	if err := db2.QueryRow(`SELECT count(*) FROM passkeys`).Scan(&passkeys); err != nil {
		t.Fatal(err)
	}
	if users != 2 || passkeys != 1 {
		t.Fatalf("nach der Migration: %d Benutzer, %d Passkeys", users, passkeys)
	}
	var role string
	if err := db2.QueryRow(`SELECT role FROM users WHERE username = 'anna'`).Scan(&role); err != nil || role != "user" {
		t.Fatalf("Rolle von anna: %q, %v", role, err)
	}
	if _, err := db2.Exec(`INSERT INTO users (username, role, webauthn_id) VALUES ('empfang', 'reception', x'03')`); err != nil {
		t.Fatalf("Rolle reception wird abgelehnt: %v", err)
	}
	if _, err := db2.Exec(`INSERT INTO users (username, role, webauthn_id) VALUES ('root', 'root', x'04')`); err == nil {
		t.Fatal("unbekannte Rolle akzeptiert")
	}
}
