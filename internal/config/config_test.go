package config

import (
	"testing"
	"time"
)

func TestLoadRequiresCredentials(t *testing.T) {
	t.Setenv("PHYSIOBASE_ADMIN_STRONG_AUTH", "0")
	t.Setenv("PHYSIOBASE_IDLE_TIMEOUT", "")
	t.Setenv("PHYSIOBASE_USERNAME", "")
	t.Setenv("PHYSIOBASE_PASSWORD_HASH", "")
	if _, err := Load(); err != nil {
		t.Fatalf("ohne Zugangsdaten muss die Konfiguration laden (Benutzer liegen in der DB): %v", err)
	}
	t.Setenv("PHYSIOBASE_USERNAME", "admin")
	t.Setenv("PHYSIOBASE_PASSWORD_HASH", "klartext")
	if _, err := Load(); err == nil {
		t.Fatal("Klartext-Passwort darf nicht akzeptiert werden")
	}
	t.Setenv("PHYSIOBASE_PASSWORD_HASH", "$2a$12$abcdefghijklmnopqrstuv")
	t.Setenv("PHYSIOBASE_DATA_DIR", "/x")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.DBPath != "/x/physiobase.db" || c.MediaDir != "/x/medien" || c.Port != 8080 || c.AdminStrongAuth || c.IdleTimeout != 0 {
		t.Errorf("Defaults falsch: %+v", c)
	}
	t.Setenv("PHYSIOBASE_ADMIN_STRONG_AUTH", "true")
	t.Setenv("PHYSIOBASE_IDLE_TIMEOUT", "30m")
	c, err = Load()
	if err != nil || !c.AdminStrongAuth || c.IdleTimeout != 30*time.Minute {
		t.Errorf("Admin-Strong-Auth / Idle-Timeout: config=%+v err=%v", c, err)
	}
	t.Setenv("PHYSIOBASE_IDLE_TIMEOUT", "invalid")
	if _, err = Load(); err == nil {
		t.Error("ungültiger Idle-Timeout akzeptiert")
	}
	t.Setenv("PHYSIOBASE_IDLE_TIMEOUT", "0")
	t.Setenv("PHYSIOBASE_ADMIN_STRONG_AUTH", "invalid")
	if _, err = Load(); err == nil {
		t.Error("ungültiger Admin-Strong-Auth-Wert akzeptiert")
	}
	t.Setenv("PHYSIOBASE_ADMIN_STRONG_AUTH", "0")
	t.Setenv("PHYSIOBASE_REQUIRE_MFA", "1")
	t.Setenv("PHYSIOBASE_PATIENT_ACCESS", "assigned")
	c, err = Load()
	if err != nil || !c.RequireMFA || c.PatientAccess != "assigned" {
		t.Errorf("RequireMFA / PatientAccess: config=%+v err=%v", c, err)
	}
	t.Setenv("PHYSIOBASE_REQUIRE_MFA", "invalid")
	if _, err = Load(); err == nil {
		t.Error("ungültiges PHYSIOBASE_REQUIRE_MFA akzeptiert")
	}
	t.Setenv("PHYSIOBASE_REQUIRE_MFA", "0")
	t.Setenv("PHYSIOBASE_PATIENT_ACCESS", "bogus")
	if _, err = Load(); err == nil {
		t.Error("ungültiges PHYSIOBASE_PATIENT_ACCESS akzeptiert")
	}
}
