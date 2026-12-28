package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"forge.gpl-nas.de/physiobase/internal/config"
)

func TestFirstStartAndLanguage(t *testing.T) {
	t.Parallel()
	const token = "test-setup-token-only-123456789"
	ts, c, s := newServerPair(t, func(cfg *config.Config) {
		cfg.Username = ""
		cfg.PasswordHash = ""
		cfg.SetupToken = token
	})
	now := time.Now()
	s.now = func() time.Time { return now }
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/login", nil)
	req.Header.Set("Accept-Language", "nl-BE,en;q=0.5")
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.Header.Get("Content-Language") != "nl" || !strings.Contains(res.Header.Get("Cache-Control"), "no-store") {
		t.Fatal(res.Header)
	}
	submit := func(path string, data url.Values, status int) {
		t.Helper()
		res, err := post(c, ts.URL+path, data)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != status {
			t.Fatalf("%s: got %d want %d", path, res.StatusCode, status)
		}
	}
	submit("/sprache", url.Values{"lang": {"zz"}}, 400)
	submit("/sprache", url.Values{"lang": {"en"}}, 303)
	code, body := bodyFor(t, c, ts.URL+"/login")
	if code != 200 || !strings.Contains(body, "Initial setup") || strings.Contains(body, token) {
		t.Fatal("setup language or exposed token")
	}
	form := url.Values{"token": {"wrong"}, "username": {"admin"}, "password": {"example-test-only-123"}}
	submit("/setup", form, 403)
	form.Set("token", token)
	submit("/setup", form, 429)
	now = now.Add(2 * time.Second)
	submit("/setup", form, 303)
	submit("/setup", form, 404)
	if n, err := s.st.CountUsers(t.Context()); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if created, err := s.st.CreateFirstAdmin(t.Context(), "second", "unused"); created || err != nil {
		t.Fatal(created, err)
	}
	_, body = bodyFor(t, c, ts.URL+"/login")
	if !strings.Contains(body, "Sign in") || strings.Contains(body, "Initial setup") {
		t.Fatal("setup did not close")
	}
}

func TestWebsiteExampleAndUnsavedPreview(t *testing.T) {
	t.Parallel()
	ts, c, s := newServerPair(t, nil)
	login(t, c, ts.URL)
	code, body := bodyFor(t, c, ts.URL+"/admin/website")
	if code != 200 || !strings.Contains(body, "Beispielseite") || !strings.Contains(body, "Willkommen in unserer Praxis") {
		t.Fatal("missing example")
	}
	form := url.Values{"aktion": {"vorschau"}, "titel": {"Preview"}, "inhalt": {"**Preview only**"}}
	res, err := post(c, ts.URL+"/admin/website", form)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK || !strings.Contains(res.Header.Get("Content-Security-Policy"), "frame-ancestors 'self'") {
		t.Fatal(res.StatusCode, res.Header)
	}
	if live, err := s.st.LiveSlugs(t.Context()); err != nil || live["start"] {
		t.Fatal("published preview", err)
	}
	_, body = bodyFor(t, c, ts.URL+"/admin/website")
	if strings.Contains(body, "Preview only") || !strings.Contains(body, "Beispielseite") {
		t.Fatal("preview was persisted")
	}
	form.Set("aktion", "entwurf")
	res, err = post(c, ts.URL+"/admin/website", form)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	_, body = bodyFor(t, c, ts.URL+"/admin/website")
	if !strings.Contains(body, "Preview only") || strings.Contains(body, "Beispielseite") {
		t.Fatal("example replaced draft")
	}
}
