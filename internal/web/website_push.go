package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"forge.gpl-nas.de/physiobase/internal/site"
	"forge.gpl-nas.de/physiobase/internal/store"
)

const (
	websiteNoticeKey       = "live_notice"
	websiteOpeningHoursKey = "opening_hours"
)

func (s *Server) loadWebsiteNotice(ctx context.Context) site.Notice {
	raw, err := s.st.WebsiteSetting(ctx, websiteNoticeKey)
	if err != nil || raw == "" {
		return site.Notice{}
	}
	var n site.Notice
	_ = json.Unmarshal([]byte(raw), &n)
	return n
}

func (s *Server) adminWebsitePushPage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	notice := s.loadWebsiteNotice(ctx)
	hours, err := s.st.WebsiteSetting(ctx, websiteOpeningHoursKey)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	aktuelles, live, err := s.st.WebsiteDraft(ctx, "aktuelles")
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, "admin_website_push", http.StatusOK, map[string]any{
		"Notice":        notice,
		"NoticeVisible": notice.VisibleOn(time.Now().Format("2006-01-02")),
		"OpeningHours":  hours,
		"Aktuelles":     aktuelles,
		"AktuellesLive": live,
		"Enabled":       s.cfg.SitePort != 0,
		"Today":         time.Now().Format("2006-01-02"),
		"Error":         r.URL.Query().Get("fehler"),
		"Saved":         r.URL.Query().Get("gespeichert") == "1",
	})
}

func (s *Server) adminWebsitePushNotice(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	ctx := r.Context()
	if r.FormValue("aktion") == "zurueckziehen" {
		if err := s.st.SetWebsiteSetting(ctx, websiteNoticeKey, ""); err != nil {
			s.fail(w, r, err)
			return
		}
		s.audit(r, "update", "website_notice", 0, 0, "Website-Hinweis zurückgezogen")
		redirect(w, r, "/admin/website/aktuelles?gespeichert=1")
		return
	}
	kind := formText(r, "kind")
	if kind != "vacation" && kind != "hours" && kind != "info" {
		kind = "info"
	}
	title := formText(r, "title")
	bodyText := formText(r, "body")
	if title == "" || bodyText == "" {
		redirect(w, r, "/admin/website/aktuelles?fehler=%s", urlPathEscape("Bitte Titel und Meldungstext angeben."))
		return
	}
	if len([]rune(title)) > 160 || len([]rune(bodyText)) > 2000 {
		redirect(w, r, "/admin/website/aktuelles?fehler=%s", urlPathEscape("Titel (max. 160 Zeichen) oder Text (max. 2.000 Zeichen) zu lang."))
		return
	}
	validFrom := formText(r, "valid_from")
	validUntil := formText(r, "valid_until")
	if validFrom != "" {
		if _, err := time.Parse("2006-01-02", validFrom); err != nil {
			redirect(w, r, "/admin/website/aktuelles?fehler=%s", urlPathEscape("Ungültiges Startdatum."))
			return
		}
	}
	if validUntil != "" {
		if _, err := time.Parse("2006-01-02", validUntil); err != nil {
			redirect(w, r, "/admin/website/aktuelles?fehler=%s", urlPathEscape("Ungültiges Enddatum."))
			return
		}
	}
	if validFrom != "" && validUntil != "" && validUntil < validFrom {
		redirect(w, r, "/admin/website/aktuelles?fehler=%s", urlPathEscape("Das Enddatum darf nicht vor dem Startdatum liegen."))
		return
	}
	n := site.Notice{
		Active:     true,
		Kind:       kind,
		Title:      title,
		Body:       bodyText,
		ValidFrom:  validFrom,
		ValidUntil: validUntil,
	}
	raw, err := json.Marshal(n)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.st.SetWebsiteSetting(ctx, websiteNoticeKey, string(raw)); err != nil {
		s.fail(w, r, err)
		return
	}
	// Optional gleichzeitig auf der Website-Seite „Aktuelles“ veröffentlichen.
	if r.FormValue("also_aktuelles") == "1" {
		page, _, err := s.st.WebsiteDraft(ctx, "aktuelles")
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			s.fail(w, r, err)
			return
		}
		if page.Title == "" {
			page.Title = "Aktuelles"
		}
		entry := "### " + title + "\n\n"
		if validFrom != "" || validUntil != "" {
			span := deDate(validFrom)
			if validUntil != "" && validUntil != validFrom {
				if span != "" {
					span += " – " + deDate(validUntil)
				} else {
					span = "bis " + deDate(validUntil)
				}
			}
			entry += "*" + span + "*\n\n"
		}
		entry += bodyText
		if existing := strings.TrimSpace(page.Body); existing != "" {
			page.Body = entry + "\n\n---\n\n" + existing
		} else {
			page.Body = entry
		}
		if len([]rune(page.Body)) > 20000 {
			page.Body = string([]rune(page.Body)[:20000])
		}
		if err := s.st.SaveWebsitePage(ctx, "aktuelles", page, true); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	s.audit(r, "update", "website_notice", 0, 0, auditDetail("Website-Meldung veröffentlicht: %s", title))
	redirect(w, r, "/admin/website/aktuelles?gespeichert=1")
}

func (s *Server) adminWebsitePushHours(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	hours := formText(r, "opening_hours")
	if len([]rune(hours)) > 2000 {
		redirect(w, r, "/admin/website/aktuelles?fehler=%s", urlPathEscape("Öffnungszeiten-Text zu lang (max. 2.000 Zeichen)."))
		return
	}
	if err := s.st.SetWebsiteSetting(r.Context(), websiteOpeningHoursKey, hours); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r, "update", "website_hours", 0, 0, "Website-Öffnungszeiten aktualisiert")
	redirect(w, r, "/admin/website/aktuelles?gespeichert=1#oeffnungszeiten")
}
