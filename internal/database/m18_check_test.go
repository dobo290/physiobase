package database

import (
	"database/sql"
	"path/filepath"
	"testing"
)

// TestMigration18KeepsDependentData prüft den Befund aus dem Audit: Der Umbau
// von prescriptions darf keine Verordnungsmaßnahmen löschen und keine
// Terminverknüpfungen entfernen (ON DELETE CASCADE/SET NULL bei DROP TABLE).
func TestMigration18KeepsDependentData(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "t.db")

	// Bis Version 17 migrieren, Testdaten anlegen.
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	for _, m := range migrations {
		if m.version > 17 {
			break
		}
		if _, err := db.Exec(m.sql); err != nil {
			t.Fatalf("migration %d: %v", m.version, err)
		}
		if _, err := db.Exec(`INSERT INTO schema_migrations (version) VALUES (?)`, m.version); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO patients (id,name) VALUES (1,'Testpatient')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO prescriptions (id,patient_id,kind,prescription_date,prescribed_units) VALUES (1,1,'gkv','2026-12-01',6)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO prescription_measures (id,prescription_id,position,code,name,prescribed_units,unit_price_cents,copay_cents)
		VALUES (1,1,0,'20501','Krankengymnastik',3,2963,296)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO appointments (id,uid,patient_id,starts_at,prescription_id) VALUES (1,'u1',1,1700000000,1)`); err != nil {
		t.Fatal(err)
	}

	// Restliche Migrationen anwenden.
	if err := migrate(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	var measures, linked int
	if err := db.QueryRow(`SELECT count(*) FROM prescription_measures`).Scan(&measures); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM appointments WHERE prescription_id=1`).Scan(&linked); err != nil {
		t.Fatal(err)
	}
	if measures != 1 {
		t.Errorf("Verordnungsmaßnahmen verloren: %d (erwartet 1)", measures)
	}
	if linked != 1 {
		t.Errorf("Terminverknüpfung verloren: %d (erwartet 1)", linked)
	}
	// Blankoverordnung mit 0 Einheiten muss jetzt erlaubt sein.
	if _, err := db.Exec(`INSERT INTO prescriptions (id,patient_id,kind,prescription_date,blanko,prescribed_units) VALUES (2,1,'gkv','2026-12-02',1,0)`); err != nil {
		t.Errorf("Blankoverordnung mit 0 Einheiten abgelehnt: %v", err)
	}
	// Normale Verordnung mit 0 Einheiten wird von der Store-Validierung geprüft,
	// nicht von der Datenbank – der CHECK ist bewusst >= 0.
}
