// Package config liest die gesamte Konfiguration aus Umgebungsvariablen.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port            int
	SitePort        int    // 0: öffentliche Website aus
	SiteURL         string // öffentliche Adresse der Website (canonical/sitemap), z. B. https://physio.example.com
	SiteStats       bool   // Besucherstatistik nur nach Einwilligung; Standard aus
	DataDir         string
	DBPath          string
	MediaDir        string
	DocsDir         string
	BackupDir       string
	SMTP            SMTP
	Demo            bool          // Demo-Modus: Daten werden beim Abmelden/zurücksetzen gelöscht, Uploads/Mail aus
	AdminStrongAuth bool          // Admin-Konten brauchen kürzlich bestätigte 2FA oder Passkey
	RequireMFA      bool          // Pflicht-MFA (TOTP oder Passkey) für alle Benutzerkonten (ASVS V6.3.3)
	PatientAccess   string        // "", "all" oder "assigned" (patientenbezogene Zugriffsrechte, ASVS V8.2.2)
	IdleTimeout     time.Duration // Sitzungs-Leerlaufzeit (0 = Standard 30 Tage ohne Leerlauf-Ablauf)
	DemoHome        string        // "Zur eigenen Startseite" im Demo-Banner
	DemoStatsFile   string        // dauerhafte Datei für Besucher-Statistik (überlebt Restarts)
	PublicURL       string        // von außen erreichbare Adresse für Kalender-Links (z. B. https://physio.example.com)
	Address         string        // Praxisadresse, Standard-Ort für Termine
	BackupKeep      int
	RetentionYears  int // Aufbewahrungsfrist für Patientendaten (§ 630f BGB), 0 = aus
	Username        string
	PasswordHash    string
	SetupToken      string
	PracticeName    string
	BaseURL         string
	Seed            bool
	LogLevel        slog.Level
	LogJSON         bool
	// FormHosts sind die Hosts, von denen die Verwaltung Befundbögen per URL
	// laden darf (Schutz vor SSRF; https ist zusätzlich Pflicht).
	FormHosts []string
}

// SMTP für den Versand von Zusammenfassungen. Leerer Host = Versand aus.
type SMTP struct {
	Host, User, Password, From string
	Port                       int
	Security                   string // "ssl" (implizites TLS, 465), "starttls" (587) oder "none" (nur Tests/LAN)
}

func (s SMTP) Enabled() bool { return s.Host != "" && s.From != "" }

func (c *Config) IsHTTPS() bool { return strings.HasPrefix(c.BaseURL, "https://") }

func get(k, def string) string {
	if v, ok := os.LookupEnv("PHYSIOBASE_" + k); ok && v != "" {
		return v
	}
	return def
}

// Load liest die Konfiguration. Ohne Benutzername und Passwort-Hash startet die
// App nicht – es gibt keinen Modus ohne Anmeldung.
// DefaultFormHosts: Quellen für Befundbögen. Weitere Hosts lassen sich mit
// PHYSIOBASE_FORM_HOSTS ergänzen (kommagetrennt).
var DefaultFormHosts = []string{
	"raw.githubusercontent.com",
	"github.com",
	"gitlab.com",
	"codeberg.org",
	"forge.gpl-nas.de",
}

func Load() (*Config, error) {
	c := &Config{
		DataDir:      get("DATA_DIR", "./data"),
		Username:     get("USERNAME", ""),
		PasswordHash: get("PASSWORD_HASH", ""),
		SetupToken:   get("SETUP_TOKEN", ""),
		PracticeName: get("PRACTICE_NAME", "PhysioBase"),
		BaseURL:      strings.TrimRight(get("BASE_URL", ""), "/"),
	}
	c.PublicURL = strings.TrimRight(get("PUBLIC_URL", c.BaseURL), "/")
	c.FormHosts = append([]string{}, DefaultFormHosts...)
	for _, host := range strings.Split(get("FORM_HOSTS", ""), ",") {
		if h := strings.ToLower(strings.TrimSpace(host)); h != "" {
			c.FormHosts = append(c.FormHosts, h)
		}
	}
	c.Address = get("PRACTICE_ADDRESS", "")
	c.DBPath = get("DB_PATH", filepath.Join(c.DataDir, "physiobase.db"))
	c.MediaDir = get("MEDIA_DIR", filepath.Join(c.DataDir, "medien"))
	c.DocsDir = get("DOCS_DIR", filepath.Join(c.DataDir, "patienten"))
	c.BackupDir = get("BACKUP_DIR", filepath.Join(c.DataDir, "backup"))

	var err error
	if c.Port, err = strconv.Atoi(get("PORT", "8080")); err != nil || c.Port < 1 || c.Port > 65535 {
		return nil, fmt.Errorf("PHYSIOBASE_PORT ungültig: %q", get("PORT", ""))
	}
	if port := get("SITE_PORT", ""); port != "" {
		c.SitePort, err = strconv.Atoi(port)
		if err != nil || c.SitePort < 1 || c.SitePort > 65535 || c.SitePort == c.Port {
			return nil, errors.New("PHYSIOBASE_SITE_PORT muss ein gültiger, vom App-Port verschiedener Port sein")
		}
	}
	c.SiteURL = strings.TrimRight(get("SITE_URL", ""), "/")
	if v := strings.ToLower(get("SITE_STATS", "off")); v == "on" || v == "true" || v == "1" {
		c.SiteStats = true
	} else if v != "off" && v != "false" && v != "0" {
		return nil, errors.New("PHYSIOBASE_SITE_STATS muss on oder off sein")
	}
	if c.BackupKeep, err = strconv.Atoi(get("BACKUP_KEEP", "14")); err != nil {
		return nil, fmt.Errorf("PHYSIOBASE_BACKUP_KEEP ungültig: %w", err)
	}
	// § 630f Abs. 3 BGB: zehn Jahre nach Abschluss der Behandlung.
	if c.RetentionYears, err = strconv.Atoi(get("RETENTION_YEARS", "10")); err != nil || c.RetentionYears < 0 || c.RetentionYears > 100 {
		return nil, fmt.Errorf("PHYSIOBASE_RETENTION_YEARS ungültig (0 bis 100): %q", get("RETENTION_YEARS", ""))
	}
	c.SMTP = SMTP{
		Host: get("SMTP_HOST", ""), User: get("SMTP_USER", ""), Password: get("SMTP_PASSWORD", ""),
		From: get("SMTP_FROM", get("SMTP_USER", "")), Security: get("SMTP_SECURITY", "starttls"),
	}
	if c.Demo, err = strconv.ParseBool(get("DEMO", "0")); err != nil {
		return nil, fmt.Errorf("PHYSIOBASE_DEMO ungültig: %w", err)
	}
	if c.AdminStrongAuth, err = strconv.ParseBool(get("ADMIN_STRONG_AUTH", "0")); err != nil {
		return nil, fmt.Errorf("PHYSIOBASE_ADMIN_STRONG_AUTH ungültig: %w", err)
	}
	if c.RequireMFA, err = strconv.ParseBool(get("REQUIRE_MFA", "0")); err != nil {
		return nil, fmt.Errorf("PHYSIOBASE_REQUIRE_MFA ungültig: %w", err)
	}
	switch pa := strings.ToLower(strings.TrimSpace(get("PATIENT_ACCESS", ""))); pa {
	case "", "all", "assigned":
		c.PatientAccess = pa
	default:
		return nil, fmt.Errorf("PHYSIOBASE_PATIENT_ACCESS muss all oder assigned sein, nicht %q", pa)
	}
	if raw := strings.ToLower(strings.TrimSpace(get("IDLE_TIMEOUT", ""))); raw != "" && raw != "0" && raw != "off" {
		d, err := time.ParseDuration(raw)
		if err != nil || d < 0 {
			return nil, fmt.Errorf("PHYSIOBASE_IDLE_TIMEOUT ungültig (z. B. 30m oder 2h): %q", raw)
		}
		c.IdleTimeout = d
	}
	c.DemoHome = get("DEMO_HOME_URL", "https://gpl-nas.de")
	c.DemoStatsFile = get("DEMO_STATS_FILE", "")
	if c.SMTP.Port, err = strconv.Atoi(get("SMTP_PORT", "587")); err != nil {
		return nil, fmt.Errorf("PHYSIOBASE_SMTP_PORT ungültig: %w", err)
	}
	switch c.SMTP.Security {
	case "ssl", "starttls", "none":
	default:
		return nil, fmt.Errorf("PHYSIOBASE_SMTP_SECURITY muss ssl, starttls oder none sein, nicht %q", c.SMTP.Security)
	}
	if c.Seed, err = strconv.ParseBool(get("SEED", "1")); err != nil {
		return nil, fmt.Errorf("PHYSIOBASE_SEED ungültig: %w", err)
	}
	if err := c.LogLevel.UnmarshalText([]byte(get("LOG_LEVEL", "info"))); err != nil {
		return nil, fmt.Errorf("PHYSIOBASE_LOG_LEVEL ungültig: %w", err)
	}
	switch f := get("LOG_FORMAT", "text"); f {
	case "text":
	case "json":
		c.LogJSON = true
	default:
		return nil, fmt.Errorf("PHYSIOBASE_LOG_FORMAT muss text oder json sein, nicht %q", f)
	}

	// Benutzer liegen in der Datenbank. USERNAME/PASSWORD_HASH legen beim ersten Start den ersten Admin an.
	if c.PasswordHash != "" && !strings.HasPrefix(c.PasswordHash, "$2") {
		return nil, errors.New("PHYSIOBASE_PASSWORD_HASH ist kein bcrypt-Hash")
	}
	return c, nil
}
