package web

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"forge.gpl-nas.de/physiobase/internal/database"
	"forge.gpl-nas.de/physiobase/internal/version"
)

const lastRestoreDrillKey = "backup.last_restore_drill"

type backupEntry struct {
	Name    string
	Size    int64
	ModTime time.Time
}

func validBackupFilename(name string) bool {
	if name == "" || filepath.Base(name) != name || strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") {
		return false
	}
	return strings.HasPrefix(name, "physiobase-") && strings.HasSuffix(name, ".db")
}

func listBackupEntries(dir string) ([]backupEntry, error) {
	if dir == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []backupEntry
	for _, e := range entries {
		if e.IsDir() || !validBackupFilename(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, backupEntry{
			Name:    e.Name(),
			Size:    info.Size(),
			ModTime: info.ModTime(),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].ModTime.Equal(out[j].ModTime) {
			return out[i].ModTime.After(out[j].ModTime)
		}
		return out[i].Name > out[j].Name
	})
	return out, nil
}

func (s *Server) backupDir() string {
	if s.cfg.BackupDir != "" {
		return s.cfg.BackupDir
	}
	if s.cfg.DataDir != "" {
		return filepath.Join(s.cfg.DataDir, "backup")
	}
	if s.cfg.DBPath != "" {
		return filepath.Join(filepath.Dir(s.cfg.DBPath), "backup")
	}
	return ""
}

func (s *Server) lastRestoreDrill(r *http.Request) *database.RestoreReport {
	raw, err := s.st.Setting(r.Context(), lastRestoreDrillKey)
	if err != nil || raw == "" {
		return nil
	}
	var rep database.RestoreReport
	if err := json.Unmarshal([]byte(raw), &rep); err != nil {
		return nil
	}
	return &rep
}

func (s *Server) renderAdminBackup(w http.ResponseWriter, r *http.Request, drill *database.RestoreReport, errMsg string) {
	dir := s.backupDir()
	files, err := listBackupEntries(dir)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	lastDrill := drill
	if lastDrill == nil {
		lastDrill = s.lastRestoreDrill(r)
	}
	s.render(w, r, "admin_backup", http.StatusOK, map[string]any{
		"Files":      files,
		"BackupDir":  dir,
		"BackupKeep": s.cfg.BackupKeep,
		"Created":    r.URL.Query().Get("erstellt"),
		"Drill":      drill,
		"LastDrill":  lastDrill,
		"Error":      errMsg,
	})
}

func (s *Server) adminBackupPage(w http.ResponseWriter, r *http.Request) {
	s.renderAdminBackup(w, r, nil, r.URL.Query().Get("fehler"))
}

func (s *Server) adminBackupCreate(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Demo {
		redirect(w, r, "/admin/backup?fehler=%s", urlPathEscape("Backups sind im Demo-Modus deaktiviert."))
		return
	}
	name, err := s.st.BackupSnapshot(r.Context(), s.backupDir(), s.cfg.BackupKeep)
	if err != nil {
		s.log.Error("manuelles backup fehlgeschlagen", "err", err)
		redirect(w, r, "/admin/backup?fehler=%s", urlPathEscape("Sicherung fehlgeschlagen: "+err.Error()))
		return
	}
	base := filepath.Base(name)
	s.audit(r, "create", "backup", 0, 0, auditDetail("Datenbank-Sicherung erstellt und geprüft: %s", base))
	redirect(w, r, "/admin/backup?erstellt=%s", urlPathEscape(base))
}

func (s *Server) resolveBackupPath(dir, reqName string) (string, string, error) {
	if !validBackupFilename(reqName) {
		return "", "", os.ErrNotExist
	}
	entries, err := listBackupEntries(dir)
	if err != nil {
		return "", "", err
	}
	for _, e := range entries {
		if e.Name == reqName {
			return filepath.Join(dir, e.Name), e.Name, nil
		}
	}
	return "", "", os.ErrNotExist
}

// adminBackupVerify führt einen isolierten Wiederherstellungs-Test (Restore-Drill)
// für eine vorhandene Sicherungsdatei durch, ohne die laufende Datenbank zu verändern.
func (s *Server) adminBackupVerify(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Demo {
		redirect(w, r, "/admin/backup?fehler=%s", urlPathEscape("Wiederherstellungs-Tests sind im Demo-Modus deaktiviert."))
		return
	}
	full, matched, err := s.resolveBackupPath(s.backupDir(), r.PathValue("file"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	rep, err := database.RestoreDrill(r.Context(), full)
	if err != nil {
		s.log.Error("wiederherstellungs-test fehlgeschlagen", "datei", matched, "err", err)
		s.audit(r, "verify", "backup", 0, 0, auditDetail("Wiederherstellungs-Test FEHLGESCHLAGEN für %s: %s", matched, err.Error()))
		s.renderAdminBackup(w, r, nil, "Wiederherstellungs-Test fehlgeschlagen: "+err.Error())
		return
	}
	if raw, err := json.Marshal(rep); err == nil {
		_ = s.st.SetSetting(r.Context(), lastRestoreDrillKey, string(raw))
	}
	shaShort := rep.SHA256
	if len(shaShort) > 12 {
		shaShort = shaShort[:12]
	}
	s.audit(r, "verify", "backup", 0, 0, auditDetail(
		"Wiederherstellungs-Test bestanden: %s (Schema %d, %d Patienten, %d Befunde, SHA-256 %s…)",
		matched, rep.SchemaVersion, rep.Counts["patients"], rep.Counts["befunde"], shaShort,
	))
	s.renderAdminBackup(w, r, rep, "")
}

func (s *Server) adminBackupDownload(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Demo {
		http.NotFound(w, r)
		return
	}
	full, matched, err := s.resolveBackupPath(s.backupDir(), r.PathValue("file"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(full) //nolint:gosec // G304: Dateiname stammt direkt aus os.ReadDir(dir)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}
	s.audit(r, "export", "backup", 0, 0, auditDetail("Datenbank-Sicherung heruntergeladen: %s", matched))
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="`+matched+`"`)
	http.ServeContent(w, r, matched, info.ModTime(), f)
}

// apiVersion liefert Version, Build-Commit und Schemaversion der laufenden Instanz
// für reproduzierbare Prüf- und Nachweisberichte (ASVS V16.1.1, nur Admin).
func (s *Server) apiVersion(w http.ResponseWriter, r *http.Request) {
	schemaVer, err := s.st.SchemaVersion(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"version":        version.Version,
		"commit":         version.Commit,
		"build_info":     version.BuildInfo(),
		"schema_version": schemaVer,
	})
}
