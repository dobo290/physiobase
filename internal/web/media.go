package web

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"forge.gpl-nas.de/physiobase/internal/store"
)

var errInvalidFileContent = errors.New("dateiinhalt passt nicht zur dateiendung")

// checkMagicBytes prüft die ersten Bytes (Dateisignatur) gegen die erlaubte
// Dateiendung, damit getarnte Dateien (z. B. HTML/Skript als .pdf oder .jpg)
// bereits beim Upload abgewiesen werden.
func checkMagicBytes(ext string, h []byte) bool {
	if len(h) == 0 {
		return false
	}
	switch ext {
	case ".pdf":
		trimmed := bytes.TrimLeft(h, " \t\r\n\xef\xbb\xbf")
		return bytes.HasPrefix(trimmed, []byte("%PDF-"))
	case ".jpg", ".jpeg":
		return len(h) >= 3 && h[0] == 0xFF && h[1] == 0xD8 && h[2] == 0xFF
	case ".png":
		return bytes.HasPrefix(h, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'})
	case ".gif":
		return bytes.HasPrefix(h, []byte("GIF87a")) || bytes.HasPrefix(h, []byte("GIF89a"))
	case ".webp":
		return len(h) >= 12 && string(h[0:4]) == "RIFF" && string(h[8:12]) == "WEBP"
	case ".tif", ".tiff":
		return bytes.HasPrefix(h, []byte{'I', 'I', 0x2A, 0x00}) ||
			bytes.HasPrefix(h, []byte{'M', 'M', 0x00, 0x2A}) ||
			bytes.HasPrefix(h, []byte{'I', 'I', 0x2B, 0x00}) ||
			bytes.HasPrefix(h, []byte{'M', 'M', 0x00, 0x2B})
	case ".heic", ".heif", ".mp4", ".m4v":
		return len(h) >= 12 && string(h[4:8]) == "ftyp"
	case ".mov":
		if len(h) < 8 {
			return false
		}
		box := string(h[4:8])
		return box == "ftyp" || box == "moov" || box == "mdat" || box == "wide" || box == "free" || box == "skip"
	case ".webm":
		return bytes.HasPrefix(h, []byte{0x1A, 0x45, 0xDF, 0xA3})
	default:
		return false
	}
}

const maxUpload = 1 << 30 // 1 GB pro Upload (Videos)

var (
	imageExt = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".webp": true}
	videoExt = map[string]bool{".mp4": true, ".webm": true, ".mov": true, ".m4v": true}
)

func extOf(f string) string { return strings.ToLower(filepath.Ext(f)) }
func isImage(f string) bool { return imageExt[extOf(f)] }
func isVideo(f string) bool { return videoExt[extOf(f)] }

func allowedUpload(f string) bool {
	e := extOf(f)
	return imageExt[e] || videoExt[e] || e == ".pdf"
}

func (s *Server) uploadMedia(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Demo {
		http.Error(w, "Im Demo sind Uploads deaktiviert.", http.StatusForbidden)
		return
	}
	ctx := r.Context()
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	if _, err := s.st.Entry(ctx, id); err != nil {
		s.fail(w, r, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload)
	// Nur 32 MB im Speicher, der Rest landet in Temp-Dateien
	if err := r.ParseMultipartForm(32 << 20); err != nil { //nolint:gosec // G120: Größe oben per MaxBytesReader begrenzt
		http.Error(w, "Upload fehlgeschlagen (max. 1 GB)", http.StatusBadRequest)
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	caption := formText(r, "caption")
	for _, fh := range r.MultipartForm.File["files"] {
		if !allowedUpload(fh.Filename) {
			http.Error(w, "Dateityp nicht erlaubt: "+fh.Filename+" (Bilder, Videos, PDF)", http.StatusBadRequest)
			return
		}
		name := fmt.Sprintf("%d-%s%s", id, randomHex(8), extOf(fh.Filename))
		if err := saveUpload(s.cfg.MediaDir, fh.Open, name); err != nil {
			if errors.Is(err, errInvalidFileContent) {
				http.Error(w, "Dateiinhalt passt nicht zur Dateiendung: "+fh.Filename, http.StatusBadRequest)
				return
			}
			s.fail(w, r, err)
			return
		}
		c := caption
		if c == "" {
			c = strings.TrimSuffix(filepath.Base(fh.Filename), filepath.Ext(fh.Filename))
		}
		if err := s.st.AddMedia(ctx, store.Media{EntryID: id, Filename: name, Caption: c}); err != nil {
			os.Remove(filepath.Join(s.cfg.MediaDir, name)) //nolint:gosec // G703: Name vom Server erzeugt
			s.fail(w, r, err)
			return
		}
	}
	redirect(w, r, "/eintrag/%d#medien", id)
}

// saveUpload prüft die Dateisignatur (Magic Bytes), schreibt erst in eine
// Temp-Datei und benennt dann um, damit nie halbe oder getarnte Dateien unter
// dem endgültigen Namen liegen.
func saveUpload(dir string, open func() (multipart.File, error), name string) error {
	src, err := open()
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()
	head := make([]byte, 512)
	n, err := io.ReadFull(src, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return err
	}
	head = head[:n]
	if !checkMagicBytes(extOf(name), head) {
		return errInvalidFileContent
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".upload-*")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(head); err != nil {
		_ = tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if _, err := io.Copy(tmp, src); err != nil {
		_ = tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	// CreateTemp legt die Datei mit 0600 an; ausgeliefert wird sie nur über die App.
	return os.Rename(tmp.Name(), filepath.Join(dir, name)) //nolint:gosec // G703: Name vom Server erzeugt
}

func (s *Server) deleteMedia(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	m, err := s.st.DeleteMedia(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := os.Remove(filepath.Join(s.cfg.MediaDir, m.Filename)); err != nil && !errors.Is(err, os.ErrNotExist) {
		s.log.Warn("medium nicht gelöscht", "datei", m.Filename, "err", err)
	}
	redirect(w, r, "/eintrag/%d#medien", m.EntryID)
}

func (s *Server) serveMedia(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("file")
	// Nur Dateien ausliefern, die in der Datenbank stehen – kein Pfad-Trick möglich.
	if name != filepath.Base(name) || strings.HasPrefix(name, ".") {
		http.NotFound(w, r)
		return
	}
	known, err := s.st.MediaKnown(r.Context(), name)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !known {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=86400")
	if extOf(name) == ".pdf" {
		w.Header().Set("Content-Disposition", "inline")
	}
	// ServeFile unterstützt Range-Requests → Videos sind spulbar.
	http.ServeFile(w, r, filepath.Join(s.cfg.MediaDir, name)) //nolint:gosec // G703: Name geprüft und in der DB bekannt
}
