package web

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"forge.gpl-nas.de/physiobase/internal/feed"
	"forge.gpl-nas.de/physiobase/internal/store"
)

// Hinweis-Links dürfen intern („/pfad“) oder extern (https) sein.
func validNoticeURL(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return true
	}
	if strings.HasPrefix(raw, "/") {
		return !strings.HasPrefix(raw, "//") && !strings.HasPrefix(raw, "/\\")
	}
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Host != ""
}

func (s *Server) notificationsPage(w http.ResponseWriter, r *http.Request) {
	u, ok := currentUser(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	source := strings.TrimSpace(r.URL.Query().Get("quelle"))
	list, err := s.st.Notifications(r.Context(), u.ID, source, 100)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	sources, err := s.st.NotificationSources(r.Context(), u.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, "notifications", http.StatusOK, map[string]any{
		"Groups": groupNews(list), "Unread": countUnread(list),
		"Sources": sources, "SelectedSource": source,
	})
}

// newsDay bündelt Hinweise eines Tages (neueste zuerst).
type newsDay struct {
	Label string
	Items []store.Notification
}

// groupNews gruppiert die bereits sortierten Hinweise nach Tag.
func groupNews(list []store.Notification) []newsDay {
	var out []newsDay
	for _, n := range list {
		at := n.Created
		if !n.Published.IsZero() {
			at = n.Published
		}
		label := at.Local().Format("02.01.2006")
		if len(out) == 0 || out[len(out)-1].Label != label {
			out = append(out, newsDay{Label: label})
		}
		out[len(out)-1].Items = append(out[len(out)-1].Items, n)
	}
	return out
}

func countUnread(list []store.Notification) int {
	n := 0
	for _, x := range list {
		if !x.Read {
			n++
		}
	}
	return n
}

// notificationRead markiert einen Hinweis als gelesen (für die Glocke per fetch).
func (s *Server) notificationRead(w http.ResponseWriter, r *http.Request) {
	u, ok := currentUser(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	if err := s.st.MarkNotificationRead(r.Context(), id, u.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	if r.Header.Get("X-Requested-With") == "fetch" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	redirect(w, r, "/hinweise")
}

func (s *Server) notificationsReadAll(w http.ResponseWriter, r *http.Request) {
	u, ok := currentUser(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if err := s.st.MarkAllNotificationsRead(r.Context(), u.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, "/hinweise")
}

// ---------- Verwaltung ----------

func (s *Server) adminNotificationsPage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	list, err := s.st.Notifications(ctx, 0, "", 100)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	feeds, err := s.st.Feeds(ctx)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	q := r.URL.Query()
	s.render(w, r, "admin_notifications", http.StatusOK, map[string]any{
		"Notifications": list, "Feeds": feeds,
		"Saved": q.Get("gespeichert") == "1", "Error": q.Get("fehler"),
	})
}

func (s *Server) adminNotificationCreate(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	title := formText(r, "title")
	body := formText(r, "body")
	link := formText(r, "url")
	if title == "" {
		redirect(w, r, "/admin/hinweise?fehler=%s", url.QueryEscape("Ein Titel ist erforderlich."))
		return
	}
	if !validNoticeURL(link) {
		redirect(w, r, "/admin/hinweise?fehler=%s", url.QueryEscape("Der Link muss ein interner Pfad (/…) oder eine https-Adresse sein."))
		return
	}
	id, err := s.st.CreateNotification(r.Context(), store.Notification{
		Kind: "info", Title: title, Body: body, URL: link, Source: s.practice(),
		Published: time.Now(),
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r, "create", "notification", id, 0, auditDetail("Hinweis veröffentlicht: %s", title))
	redirect(w, r, "/admin/hinweise?gespeichert=1")
}

func (s *Server) adminNotificationDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	if err := s.st.DeleteNotification(r.Context(), id); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r, "delete", "notification", id, 0, "Hinweis gelöscht")
	redirect(w, r, "/admin/hinweise?gespeichert=1")
}

func (s *Server) adminFeedCreate(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	name := formText(r, "name")
	link := formText(r, "feed_url")
	if name == "" {
		redirect(w, r, "/admin/hinweise?fehler=%s", url.QueryEscape("Ein Name für die Quelle ist erforderlich."))
		return
	}
	if _, err := feed.CheckURL(r.Context(), link); err != nil {
		redirect(w, r, "/admin/hinweise?fehler=%s", url.QueryEscape("Feed-Adresse: "+err.Error()))
		return
	}
	if _, err := s.st.SaveFeed(r.Context(), store.NotificationFeed{Name: name, URL: link, Active: true}); err != nil {
		redirect(w, r, "/admin/hinweise?fehler=%s", url.QueryEscape(err.Error()))
		return
	}
	s.audit(r, "create", "feed", 0, 0, auditDetail("Feed abonniert: %s", link))
	redirect(w, r, "/admin/hinweise?gespeichert=1")
}

func (s *Server) adminFeedDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	if err := s.st.DeleteFeed(r.Context(), id); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r, "delete", "feed", id, 0, "Feed entfernt")
	redirect(w, r, "/admin/hinweise?gespeichert=1")
}

func (s *Server) adminFeedRefresh(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	f, err := s.st.Feed(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	items, err := feed.Fetch(r.Context(), f.URL)
	if err != nil {
		_ = s.st.SetFeedResult(r.Context(), f.ID, err.Error())
		redirect(w, r, "/admin/hinweise?fehler=%s", url.QueryEscape(fmt.Sprintf("Feed %s: %v", f.Name, err)))
		return
	}
	added := 0
	for _, it := range items {
		ext := feed.ItemID(it)
		exists, err := s.st.FeedItemExists(r.Context(), f.ID, ext)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if exists {
			continue
		}
		link := feed.SanitizeItemURL(it.Link)
		title := it.Title
		if title == "" {
			title = link
		}
		if title == "" {
			continue
		}
		if _, err := s.st.CreateNotification(r.Context(), store.Notification{
			Kind: "feed", Title: title, Body: it.Summary, URL: link, Source: f.Name,
			ExternalID: ext, FeedID: f.ID, Published: it.Published,
		}); err != nil {
			s.fail(w, r, err)
			return
		}
		added++
	}
	_ = s.st.SetFeedResult(r.Context(), f.ID, "")
	redirect(w, r, "/admin/hinweise?gespeichert=1")
}
