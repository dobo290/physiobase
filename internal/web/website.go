package web

import (
	"net/http"
	"strings"

	"forge.gpl-nas.de/physiobase/internal/site"
	"forge.gpl-nas.de/physiobase/internal/store"
)

func (s *Server) websiteEditor(w http.ResponseWriter, r *http.Request) {
	p, live, err := s.st.WebsiteDraft(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, "admin_website", 200, map[string]any{"Page": p, "Live": live, "Enabled": s.cfg.SitePort != 0})
}

func (s *Server) previewWebsite(w http.ResponseWriter, r *http.Request) {
	p, _, err := s.st.WebsiteDraft(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := site.Render(w, p); err != nil {
		s.fail(w, r, err)
	}
}

func (s *Server) saveWebsite(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Ungültiges oder zu großes Formular", http.StatusBadRequest)
		return
	}
	var err error
	switch action := r.PostForm.Get("aktion"); action {
	case "zurueckziehen":
		err = s.st.UnpublishHome(r.Context())
	case "entwurf", "veroeffentlichen":
		p := store.WebsitePage{Title: strings.TrimSpace(r.PostForm.Get("titel")), Body: r.PostForm.Get("inhalt")}
		if p.Title == "" || len([]rune(p.Title)) > 160 || len([]rune(p.Body)) > 20000 {
			http.Error(w, "Titel (1–160 Zeichen) und Inhalt (höchstens 20.000 Zeichen) prüfen.", http.StatusBadRequest)
			return
		}
		err = s.st.SaveWebsiteHome(r.Context(), p, action == "veroeffentlichen")
	default:
		http.Error(w, "Unbekannte Aktion", http.StatusBadRequest)
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, "/admin/website")
}
