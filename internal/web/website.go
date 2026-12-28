package web

import (
	"errors"
	"fmt"
	"html"
	"net/http"
	"strconv"
	"strings"
	"time"

	"forge.gpl-nas.de/physiobase/internal/mailer"
	"forge.gpl-nas.de/physiobase/internal/site"
	"forge.gpl-nas.de/physiobase/internal/store"
)

func selectedSection(w http.ResponseWriter, r *http.Request) (site.Section, bool) {
	sec, ok := site.Find(r.URL.Query().Get("seite"))
	if !ok {
		http.NotFound(w, r)
	}
	return sec, ok
}

func (s *Server) siteOptions() site.Options {
	return site.Options{
		SiteURL:       s.cfg.SiteURL,
		SiteName:      s.practice(),
		StatsEnabled:  s.cfg.SiteStats,
		SMTP:          s.cfg.SMTP,
		Demo:          s.cfg.Demo,
		SecureCookies: strings.HasPrefix(s.cfg.SiteURL, "https://") || strings.HasPrefix(s.cfg.BaseURL, "https://"),
	}
}

func (s *Server) websiteContactTo(r *http.Request) (string, bool, error) {
	to, err := s.st.WebsiteSetting(r.Context(), store.WebsiteContactSetting)
	if err != nil {
		return "", false, err
	}
	to = strings.TrimSpace(to)
	ready := s.cfg.SMTP.Enabled() && !s.cfg.Demo && mailer.ValidAddress(to)
	return to, ready, nil
}

func (s *Server) websiteDraft(r *http.Request, sec site.Section) (store.WebsitePage, bool, bool, error) {
	p, live, err := s.st.WebsiteDraft(r.Context(), sec.Slug)
	if !errors.Is(err, store.ErrNotFound) {
		return p, live, false, err
	}
	p.Title = sec.Label
	switch sec.Slug {
	case "start":
		p.Title = "Willkommen in unserer Praxis"
		p.Description = "Lernen Sie unsere Praxis kennen und erfahren Sie, wie Sie Ihren ersten Termin vorbereiten können."
		p.Body = `## Gemeinsam Ihre Ziele erreichen

Was möchten Sie im Alltag wieder leichter schaffen? Bei Ihrem ersten Termin besprechen wir Ihre Beschwerden, Ihre Ziele und die nächsten Schritte.

## Ihr erster Besuch

- Bringen Sie bitte Ihre Verordnung mit, falls vorhanden.
- Halten Sie relevante Vorbefunde bereit.
- Notieren Sie sich Fragen, die Sie mit uns besprechen möchten.

## Termine und Kontakt

Bitte vereinbaren Sie vor Ihrem Besuch einen Termin. Teilen Sie uns gerne vorab mit, wenn Sie Unterstützung beim Zugang zur Praxis benötigen.`
	case "impressum":
		p.Body = site.Imprint
		if v := s.address(); v != "" {
			p.Body = strings.Replace(p.Body, "{{Ladungsfähige Anschrift}}", v, 1)
		}
		if v := s.rawText("practice_contact"); v != "" {
			p.Body = strings.Replace(p.Body, "{{E-Mail und weiterer direkter Kontakt}}", v, 1)
		}
	case "datenschutz":
		p.Body = site.Privacy
	}
	return p, false, sec.Slug == "start", nil
}

func (s *Server) websiteEditor(w http.ResponseWriter, r *http.Request) {
	sec, ok := selectedSection(w, r)
	if !ok {
		return
	}
	p, live, example, err := s.websiteDraft(r, sec)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	theme, err := s.st.DraftTheme(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	images, err := s.st.WebsiteImages(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	type picture struct {
		store.WebsiteImage
		Snippet string
	}
	var pictures []picture
	for _, im := range images {
		label := strings.NewReplacer("[", "&#91;", "]", "&#93;", "\\", "&#92;").Replace(html.EscapeString(im.Label))
		pictures = append(pictures, picture{im, fmt.Sprintf("![%s](/praxisbilder/%d)", label, im.ID)})
	}
	contactTo, contactReady, err := s.websiteContactTo(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, "admin_website", 200, map[string]any{
		"Design": theme, "Pictures": pictures, "Page": p, "Live": live, "Example": example,
		"Enabled": s.cfg.SitePort != 0, "Section": sec, "Sections": site.Sections, "Blocks": site.Blocks,
		"ContactTo": contactTo, "ContactReady": contactReady, "MailConfigured": s.cfg.SMTP.Enabled(), "StatsEnabled": s.cfg.SiteStats,
	})
}

func (s *Server) previewWebsite(w http.ResponseWriter, r *http.Request) {
	sec, ok := selectedSection(w, r)
	if !ok {
		return
	}
	p, _, _, err := s.websiteDraft(r, sec)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.renderWebsitePreview(w, r, sec, p)
}

func (s *Server) renderWebsitePreview(w http.ResponseWriter, r *http.Request, sec site.Section, p store.WebsitePage) {
	live, err := s.st.LiveSlugs(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	live[sec.Slug] = true
	_, contactReady, err := s.websiteContactTo(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	theme, err := s.st.DraftTheme(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	heroURL := ""
	if p.HeroImage > 0 {
		heroURL = fmt.Sprintf("/admin/website/bilder/%d", p.HeroImage)
	}
	hours, _ := s.st.WebsiteSetting(r.Context(), websiteOpeningHoursKey)
	var noticePtr *site.Notice
	if n := s.loadWebsiteNotice(r.Context()); n.VisibleOn(time.Now().Format("2006-01-02")) {
		noticePtr = &n
	}
	if err := site.Render(w, p, sec, live, site.View{
		Preview: true, StatsEnabled: s.cfg.SiteStats, ContactEnabled: contactReady,
		Description: p.Description, SiteName: s.practice(), Theme: theme, HeroImageURL: heroURL,
		Notice: noticePtr, OpeningHours: hours,
	}); err != nil {
		s.fail(w, r, err)
	}
}

func (s *Server) saveWebsite(w http.ResponseWriter, r *http.Request) {
	sec, ok := selectedSection(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Ungültiges oder zu großes Formular", http.StatusBadRequest)
		return
	}
	var err error
	switch action := r.PostForm.Get("aktion"); action {
	case "zurueckziehen":
		err = s.st.UnpublishPage(r.Context(), sec.Slug)
	case "entwurf", "veroeffentlichen", "modul", "vorschau":
		hero := int64(0)
		if raw := r.PostForm.Get("titelbild"); raw != "" {
			parsed, convErr := strconv.ParseInt(raw, 10, 64)
			if convErr != nil || parsed < 0 {
				http.Error(w, "Ungültiges Titelbild.", http.StatusBadRequest)
				return
			}
			hero = parsed
		}
		if hero > 0 {
			exists, err := s.st.HasWebsiteImage(r.Context(), hero)
			if err != nil {
				s.fail(w, r, err)
				return
			}
			if !exists {
				http.Error(w, "Das gewählte Titelbild existiert nicht mehr.", http.StatusBadRequest)
				return
			}
		}
		p := store.WebsitePage{
			Title:       strings.TrimSpace(r.PostForm.Get("titel")),
			Body:        r.PostForm.Get("inhalt"),
			Description: strings.TrimSpace(strings.ReplaceAll(r.PostForm.Get("beschreibung"), "\r\n", " ")),
			HeroImage:   hero,
		}
		if action == "modul" {
			var added bool
			for _, block := range site.Blocks {
				if block.Key == r.PostForm.Get("modul") {
					p.Body = strings.TrimSpace(strings.TrimSpace(p.Body) + "\n\n" + block.Text)
					added = true
					break
				}
			}
			if !added {
				http.Error(w, "Bitte ein Inhaltsmodul auswählen.", http.StatusBadRequest)
				return
			}
		}
		if p.Title == "" || len([]rune(p.Title)) > 160 || len([]rune(p.Body)) > 20000 || len([]rune(p.Description)) > 300 {
			http.Error(w, "Titel (1–160 Zeichen), Beschreibung (höchstens 300 Zeichen) und Inhalt (höchstens 20.000 Zeichen) prüfen.", http.StatusBadRequest)
			return
		}
		if action == "vorschau" {
			s.renderWebsitePreview(w, r, sec, p)
			return
		}
		if action == "veroeffentlichen" && sec.Legal && (strings.TrimSpace(p.Body) == "" || strings.Contains(p.Body, "{{") || strings.Contains(p.Body, "}}") || r.PostForm.Get("geprueft") != "ja") {
			http.Error(w, "Bitte alle Vorlagenfelder ausfüllen oder nicht zutreffende Angaben entfernen und die Prüfung bestätigen.", http.StatusBadRequest)
			return
		}
		err = s.st.SaveWebsitePage(r.Context(), sec.Slug, p, action == "veroeffentlichen")
	default:
		http.Error(w, "Unbekannte Aktion", http.StatusBadRequest)
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, "/admin/website?seite=%s", sec.Slug)
}

func (s *Server) saveWebsiteContact(w http.ResponseWriter, r *http.Request) {
	sec, ok := selectedSection(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Ungültiges Formular", http.StatusBadRequest)
		return
	}
	to := strings.TrimSpace(r.PostForm.Get("kontakt"))
	if to != "" && !mailer.ValidAddress(to) {
		http.Error(w, "Bitte eine gültige E-Mail-Adresse für das Kontaktformular angeben.", http.StatusBadRequest)
		return
	}
	if err := s.st.SetWebsiteSetting(r.Context(), store.WebsiteContactSetting, to); err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, "/admin/website?seite=%s", sec.Slug)
}
