package database

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// RestoreReport protokolliert das Ergebnis eines praktischen Wiederherstellungs-Tests
// (isoliertes Einspielen einer Sicherungsdatei, Integritäts-, Fremdschlüssel- und
// Schemaprüfung sowie Datensatzzählung).
type RestoreReport struct {
	File          string         `json:"file"`
	SizeBytes     int64          `json:"size_bytes"`
	SHA256        string         `json:"sha256"`
	IntegrityOK   bool           `json:"integrity_ok"`
	ForeignKeysOK bool           `json:"foreign_keys_ok"`
	SchemaVersion int            `json:"schema_version"`
	Counts        map[string]int `json:"counts"`
	DurationMs    int64          `json:"duration_ms"`
	CheckedAt     string         `json:"checked_at"`
}

// Backup schreibt eine konsistente Kopie der laufenden Datenbank (VACUUM INTO).
// Ein einfaches cp der .db-Datei reicht im WAL-Modus NICHT – Daten liegen ggf. noch in -wal.
func Backup(ctx context.Context, db *sql.DB, dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	base := "physiobase-" + time.Now().Format("2006-01-02_150405")
	name := filepath.Join(dir, base+".db")
	for i := 1; i < 100; i++ {
		if _, err := os.Stat(name); os.IsNotExist(err) {
			break
		}
		name = filepath.Join(dir, fmt.Sprintf("%s-%d.db", base, i))
	}
	if _, err := db.ExecContext(ctx, `VACUUM INTO ?`, name); err != nil {
		os.Remove(name)
		return "", fmt.Errorf("backup: %w", err)
	}
	if err := os.Chmod(name, 0o600); err != nil {
		return name, fmt.Errorf("backup rechte: %w", err)
	}
	return name, nil
}

// Verify prüft eine Backup-Datei mit SQLite PRAGMA integrity_check.
func Verify(ctx context.Context, path string) error {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return fmt.Errorf("backup öffnen: %w", err)
	}
	defer db.Close()
	var res string
	if err := db.QueryRowContext(ctx, `PRAGMA integrity_check`).Scan(&res); err != nil {
		return fmt.Errorf("integrity_check: %w", err)
	}
	if res != "ok" {
		return fmt.Errorf("integrity_check fehlgeschlagen: %s", res)
	}
	return nil
}

func copyFileWithHash(src, dst string) (int64, string, error) {
	in, err := os.Open(src) //nolint:gosec // G304: Pfad stammt vom Aufrufer (CLI oder geprüftem Backup-Verzeichnis)
	if err != nil {
		return 0, "", err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600) //nolint:gosec // G304: temporäre Zieldatei
	if err != nil {
		return 0, "", err
	}
	h := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(out, h), in)
	closeErr := out.Close()
	if copyErr != nil {
		return 0, "", copyErr
	}
	if closeErr != nil {
		return 0, "", closeErr
	}
	return n, hex.EncodeToString(h.Sum(nil)), nil
}

// RestoreDrill führt einen vollständigen Wiederherstellungs-Test in einem
// isolierten temporären Verzeichnis durch, ohne die laufende Datenbank zu berühren.
func checkForeignKeys(ctx context.Context, db *sql.DB) (bool, error) {
	rows, err := db.QueryContext(ctx, `PRAGMA foreign_key_check`)
	if err != nil {
		return false, err
	}
	defer func() { _ = rows.Close() }()
	found := rows.Next()
	return found, rows.Err()
}

func RestoreDrill(ctx context.Context, backupPath string) (*RestoreReport, error) {
	start := time.Now()
	tmpDir, err := os.MkdirTemp("", "physiobase-restore-drill-*")
	if err != nil {
		return nil, fmt.Errorf("temp-verzeichnis: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	tmpDB := filepath.Join(tmpDir, "restored.db")
	size, sum, err := copyFileWithHash(backupPath, tmpDB)
	if err != nil {
		return nil, fmt.Errorf("sicherung kopieren: %w", err)
	}
	if size == 0 {
		return nil, errors.New("sicherungsdatei ist leer")
	}

	// Erst rohe Integrität prüfen, dann über Open() (inkl. WAL & Migrationen) öffnen.
	if err := Verify(ctx, tmpDB); err != nil {
		return nil, err
	}
	db, err := Open(tmpDB)
	if err != nil {
		return nil, fmt.Errorf("wiederhergestellte Datenbank öffnen: %w", err)
	}
	defer func() { _ = Close(db) }()

	var integrity string
	if err := db.QueryRowContext(ctx, `PRAGMA integrity_check`).Scan(&integrity); err != nil {
		return nil, fmt.Errorf("integrity_check nach Öffnen: %w", err)
	}
	if integrity != "ok" {
		return nil, fmt.Errorf("integrity_check fehlgeschlagen: %s", integrity)
	}

	hasFKViolation, err := checkForeignKeys(ctx, db)
	if err != nil {
		return nil, fmt.Errorf("foreign_key_check: %w", err)
	}
	if hasFKViolation {
		return nil, errors.New("foreign_key_check meldet verletzte Fremdschlüssel")
	}

	var schemaVersion int
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&schemaVersion); err != nil {
		return nil, fmt.Errorf("schemaversion lesen: %w", err)
	}

	counts := make(map[string]int)
	for _, tbl := range []string{"users", "patients", "befunde", "sessions", "prescriptions", "appointments", "audit_log"} {
		var n int
		// tbl stammt ausschließlich aus der festen Allowlist oben.
		if err := db.QueryRowContext(ctx, `SELECT count(*) FROM `+tbl).Scan(&n); err != nil { //nolint:gosec // G202: feste Tabellenliste
			return nil, fmt.Errorf("tabelle %s zählen: %w", tbl, err)
		}
		counts[tbl] = n
	}

	return &RestoreReport{
		File:          filepath.Base(backupPath),
		SizeBytes:     size,
		SHA256:        sum,
		IntegrityOK:   true,
		ForeignKeysOK: true,
		SchemaVersion: schemaVersion,
		Counts:        counts,
		DurationMs:    time.Since(start).Milliseconds(),
		CheckedAt:     time.Now().Format(time.RFC3339),
	}, nil
}

// RestoreFromBackup spielt eine geprüfte Sicherung offline auf targetDBPath ein.
// Vor dem Ersetzen wird die Sicherung per RestoreDrill geprüft und – falls eine
// Zieldatenbank existiert – eine Vorsichts-Sicherung in preBackupDir abgelegt.
func RestoreFromBackup(ctx context.Context, backupPath, targetDBPath, preBackupDir string) (string, *RestoreReport, error) {
	rep, err := RestoreDrill(ctx, backupPath)
	if err != nil {
		return "", nil, fmt.Errorf("sicherung ungültig (Abbruch vor Wiederherstellung): %w", err)
	}
	var preBackup string
	if _, err := os.Stat(targetDBPath); err == nil && preBackupDir != "" {
		if err := os.MkdirAll(preBackupDir, 0o700); err != nil {
			return "", nil, fmt.Errorf("backup-ordner: %w", err)
		}
		preBackup = filepath.Join(preBackupDir, "pre-restore-"+time.Now().Format("2006-01-02_150405")+".db")
		if _, _, err := copyFileWithHash(targetDBPath, preBackup); err != nil {
			return "", nil, fmt.Errorf("vorsichtssicherung fehlgeschlagen: %w", err)
		}
	}
	targetDir := filepath.Dir(targetDBPath)
	if err := os.MkdirAll(targetDir, 0o750); err != nil {
		return preBackup, nil, err
	}
	staged := targetDBPath + ".restore-tmp"
	if _, _, err := copyFileWithHash(backupPath, staged); err != nil {
		_ = os.Remove(staged)
		return preBackup, nil, fmt.Errorf("ziel schreiben: %w", err)
	}
	_ = os.Remove(targetDBPath + "-wal")
	_ = os.Remove(targetDBPath + "-shm")
	if err := os.Rename(staged, targetDBPath); err != nil {
		_ = os.Remove(staged)
		return preBackup, nil, fmt.Errorf("zieldatei ersetzen: %w", err)
	}
	if err := Verify(ctx, targetDBPath); err != nil {
		return preBackup, nil, fmt.Errorf("nachprüfung der wiederhergestellten Datenbank: %w", err)
	}
	return preBackup, rep, nil
}

// Prune behält die neuesten keep Backups.
func Prune(dir string, keep int) error {
	files, err := filepath.Glob(filepath.Join(dir, "physiobase-*.db"))
	if err != nil {
		return err
	}
	sort.Strings(files) // Zeitstempel im Namen → chronologisch
	for i := 0; i < len(files)-keep; i++ {
		if strings.HasPrefix(filepath.Base(files[i]), "physiobase-") {
			os.Remove(files[i])
		}
	}
	return nil
}

// RunBackups: sofort beim Start, danach alle 24 h, bis ctx endet.
func RunBackups(ctx context.Context, db *sql.DB, dir string, keep int, log *slog.Logger) {
	if keep <= 0 {
		log.Info("automatische backups deaktiviert")
		return
	}
	run := func() {
		name, err := Backup(ctx, db, dir)
		if err != nil {
			log.Error("backup fehlgeschlagen", "err", err)
			return
		}
		if err := Prune(dir, keep); err != nil {
			log.Warn("alte backups nicht gelöscht", "err", err)
		}
		log.Info("backup erstellt", "datei", name)
	}
	run()
	t := time.NewTicker(24 * time.Hour)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			run()
		}
	}
}
