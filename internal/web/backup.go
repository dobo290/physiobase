package web

import (
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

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

func (s *Server) adminBackupPage(w http.ResponseWriter, r *http.Request) {
	dir := s.backupDir()
	files, err := listBackupEntries(dir)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, "admin_backup", http.StatusOK, map[string]any{
		"Files":      files,
		"BackupDir":  dir,
		"BackupKeep": s.cfg.BackupKeep,
		"Created":    r.URL.Query().Get("erstellt"),
		"Error":      r.URL.Query().Get("fehler"),
	})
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

func (s *Server) adminBackupDownload(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Demo {
		http.NotFound(w, r)
		return
	}
	reqName := r.PathValue("file")
	if !validBackupFilename(reqName) {
		http.NotFound(w, r)
		return
	}
	dir := s.backupDir()
	entries, err := listBackupEntries(dir)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var matched string
	for _, e := range entries {
		if e.Name == reqName {
			matched = e.Name
			break
		}
	}
	if matched == "" {
		http.NotFound(w, r)
		return
	}
	full := filepath.Join(dir, matched)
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
