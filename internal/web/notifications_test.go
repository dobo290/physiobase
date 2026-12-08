package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

// TestNotificationCentre: Glocke, Veröffentlichen, Lesezustand je Benutzer,
// Zugriff für Empfang und Schutz der Verwaltung.
func TestNotificationCentre(t *testing.T) {
	t.Parallel()
	ts, admin := newServer(t)
	login(t, admin, ts.URL)

	if code, page := body(t, admin, ts.URL+"/"); code != http.StatusOK || !strings.Contains(page, `class="notify"`) {
		t.Fatalf("Glocke fehlt: %d", code)
	}
	if r, _ := post(admin, ts.URL+"/admin/hinweise", url.Values{
		"title": {"Nächste Wartung"}, "body": {"Am Wochenende."}, "url": {"/hinweise"},
	}); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Hinweis veröffentlichen: %d", r.StatusCode)
	}
	code, page := body(t, admin, ts.URL+"/")
	if code != http.StatusOK || !strings.Contains(page, "Nächste Wartung") || !strings.Contains(page, `notify-badge">1<`) {
		t.Fatalf("Hinweis oder Zähler fehlt: %d", code)
	}
	if _, page := body(t, admin, ts.URL+"/"); !strings.Contains(page, `href="/hinweise"`) || !strings.Contains(page, "Neuigkeiten") {
		t.Error("Sidebar-Tab Neuigkeiten fehlt")
	}
	code, list := body(t, admin, ts.URL+"/hinweise")
	if code != http.StatusOK || !strings.Contains(list, "Nächste Wartung") {
		t.Fatalf("/hinweise: %d", code)
	}
	if !strings.Contains(list, `class="news-day"`) || !strings.Contains(list, time.Now().Format("02.01.2006")) {
		t.Error("Neuigkeiten sind nicht nach Datum gruppiert")
	}
	// Quellenfilter: die Quelle der Praxis zeigt den Hinweis, eine andere nicht.
	if _, filtered := body(t, admin, ts.URL+"/hinweise?quelle=Test"); !strings.Contains(filtered, "Nächste Wartung") {
		t.Error("Quellenfilter zeigt den Hinweis nicht")
	}
	if _, filtered := body(t, admin, ts.URL+"/hinweise?quelle=Andere"); !strings.Contains(filtered, "Keine Neuigkeiten aus dieser Quelle") {
		t.Error("Quellenfilter filtert nicht")
	}
	if _, page := body(t, admin, ts.URL+"/hinweise"); !strings.Contains(page, "Alle Quellen") || !strings.Contains(page, ">Test<") {
		t.Error("Quellenauswahl fehlt")
	}
	if r, _ := post(admin, ts.URL+"/hinweise/1/gelesen", url.Values{}); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("als gelesen: %d", r.StatusCode)
	}
	if _, page := body(t, admin, ts.URL+"/"); strings.Contains(page, `notify-badge`) {
		t.Error("Zähler bleibt nach dem Lesen")
	}

	// Ein neuer Benutzer sieht denselben Hinweis als ungelesen.
	post(admin, ts.URL+"/admin/benutzer", url.Values{"username": {"leser"}, "role": {"user"}, "password": {"leser-geheim-1"}})
	reader := loginAs(t, ts.URL, "leser", "leser-geheim-1")
	if _, page := body(t, reader, ts.URL+"/"); !strings.Contains(page, `notify-badge">1<`) {
		t.Error("neuer Benutzer sieht den Hinweis nicht als ungelesen")
	}
	if r, _ := post(reader, ts.URL+"/hinweise/1/gelesen", url.Values{}); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Benutzer als gelesen: %d", r.StatusCode)
	}

	// Empfang darf Hinweise sehen, aber nicht verwalten.
	post(admin, ts.URL+"/admin/benutzer", url.Values{"username": {"empfang2"}, "role": {"reception"}, "password": {"empfang-geheim-1"}})
	reception := loginAs(t, ts.URL, "empfang2", "empfang-geheim-1")
	if code, _ := body(t, reception, ts.URL+"/hinweise"); code != http.StatusOK {
		t.Errorf("Empfang sieht /hinweise nicht: %d", code)
	}
	if code, _ := body(t, reception, ts.URL+"/admin/hinweise"); code != http.StatusNotFound {
		t.Errorf("Empfang sieht die Verwaltung: %d", code)
	}

	// Feed mit unsicherer Adresse wird abgelehnt.
	if r, _ := post(admin, ts.URL+"/admin/hinweise/feeds", url.Values{
		"name": {"Test"}, "feed_url": {"http://example.org/feed.xml"},
	}); !strings.Contains(r.Header.Get("Location"), "fehler=") {
		t.Errorf("unsichere Feed-Adresse akzeptiert: %s", r.Header.Get("Location"))
	}
	if _, page := body(t, admin, ts.URL+"/admin/hinweise"); !strings.Contains(page, "RSS-Quellen") {
		t.Error("Feed-Verwaltung fehlt")
	}
}

func TestValidNoticeURL(t *testing.T) {
	t.Parallel()
	for raw, want := range map[string]bool{
		"":                     true,
		"/patienten":           true,
		"//evil.example":       false,
		"https://example.org/": true,
		"http://example.org/":  false,
		"javascript:alert(1)":  false,
		"patienten":            false,
	} {
		if got := validNoticeURL(raw); got != want {
			t.Errorf("validNoticeURL(%q) = %v, want %v", raw, got, want)
		}
	}
}
