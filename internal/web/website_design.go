package web

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"strconv"
	"strings"

	"forge.gpl-nas.de/physiobase/internal/site"
	"forge.gpl-nas.de/physiobase/internal/store"
)

func (s *Server) previewWebsiteCSS(w http.ResponseWriter, r *http.Request) {
	site.ThemeCSS(s.st.DraftTheme)(w, r)
}

func (s *Server) websiteImage(w http.ResponseWriter, r *http.Request) {
	site.Image(s.st.DraftImage)(w, r)
}

func (s *Server) saveWebsiteTheme(w http.ResponseWriter, r *http.Request) {
	sec, ok := selectedSection(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Ungültiges Design", http.StatusBadRequest)
		return
	}
	get := r.PostForm.Get
	t := store.NormalizeWebsiteTheme(store.WebsiteTheme{
		Accent: get("akzent"), Secondary: get("sekundaer"), Background: get("grund"),
		Surface: get("flaeche"), Text: get("text"), Muted: get("gedaempft"),
		Font: get("schrift"), HeadingFont: get("ueberschrift_schrift"), Width: get("breite"),
		Nav: get("navigation"), NavStyle: get("navigation_stil"), Hero: get("hero"),
		HeadingStyle: get("ueberschrift_stil"), Radius: get("radius"), Spacing: get("abstand"), HeroAlign: get("hero_ausrichtung"), CSS: get("css"),
	})
	action := get("aktion")
	if !site.ValidTheme(t) || (action != "entwurf" && action != "veroeffentlichen") {
		http.Error(w, "Ungültige Farben, Designauswahl oder CSS-Regeln. Bitte die unterstützten Angaben prüfen.", http.StatusBadRequest)
		return
	}
	if err := s.st.SaveWebsiteTheme(r.Context(), t, action == "veroeffentlichen"); err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, "/admin/website?seite=%s", sec.Slug)
}

var websiteDecoder = make(chan struct{}, 1)

func (s *Server) uploadWebsiteImage(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Demo {
		http.Error(w, "Bild-Uploads sind in der Demo deaktiviert.", http.StatusForbidden)
		return
	}
	sec, ok := selectedSection(w, r)
	if !ok {
		return
	}
	select {
	case websiteDecoder <- struct{}{}:
		defer func() { <-websiteDecoder }()
	default:
		http.Error(w, "Ein anderes Bild wird verarbeitet. Bitte erneut versuchen.", http.StatusTooManyRequests)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, (5<<20)+(32<<10))
	if err := r.ParseMultipartForm(6 << 20); err != nil {
		http.Error(w, "Ungültiger Upload (maximal 5 MiB).", http.StatusBadRequest)
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	label := strings.TrimSpace(r.PostForm.Get("label"))
	if label == "" || len([]rune(label)) > 120 || strings.ContainsAny(label, "\r\n") {
		http.Error(w, "Bitte eine einzeilige Bildbeschreibung angeben (höchstens 120 Zeichen).", http.StatusBadRequest)
		return
	}
	f, h, err := r.FormFile("bild")
	if err != nil {
		http.Error(w, "Bitte ein Bild auswählen.", http.StatusBadRequest)
		return
	}
	defer func() { _ = f.Close() }()
	if h.Size > 5<<20 {
		http.Error(w, "Bild zu groß (maximal 5 MiB).", http.StatusBadRequest)
		return
	}
	cfg, format, err := image.DecodeConfig(f)
	if err != nil || (format != "jpeg" && format != "png") || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 4096 || cfg.Height > 4096 || cfg.Width*cfg.Height > 8_000_000 {
		http.Error(w, "Nur JPEG oder PNG bis 8 Megapixel und 4096 Pixel Kantenlänge.", http.StatusBadRequest)
		return
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		s.fail(w, r, err)
		return
	}
	im, _, err := image.Decode(f)
	if err != nil {
		http.Error(w, "Das Bild konnte nicht gelesen werden.", http.StatusBadRequest)
		return
	}
	// Re-encode pixels only; do not expose EXIF, GPS, original filenames or trailing data.
	var buf bytes.Buffer
	if format == "jpeg" {
		err = jpeg.Encode(&buf, im, &jpeg.Options{Quality: 86})
	} else {
		err = png.Encode(&buf, im)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if buf.Len() > 5<<20 {
		http.Error(w, "Bild nach Verarbeitung zu groß. Bitte verkleinern.", http.StatusBadRequest)
		return
	}
	err = s.st.AddWebsiteImage(r.Context(), label, "image/"+format, buf.Bytes())
	if errors.Is(err, store.ErrWebsiteImageLimit) {
		http.Error(w, "Bildspeicher voll. Bitte unbenutzte Bilder entfernen.", http.StatusBadRequest)
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, "/admin/website?seite=%s", sec.Slug)
}

func (s *Server) deleteWebsiteImage(w http.ResponseWriter, r *http.Request) {
	sec, ok := selectedSection(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	removed, err := s.st.RemoveWebsiteImage(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !removed {
		http.Error(w, "Bild nicht gefunden oder noch in einem Entwurf oder einer veröffentlichten Seite verwendet.", http.StatusConflict)
		return
	}
	redirect(w, r, "/admin/website?seite=%s", sec.Slug)
}
