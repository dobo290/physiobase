package site

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"forge.gpl-nas.de/physiobase/internal/store"
)

func TestClientIPTrustedProxyAndSpoofing(t *testing.T) {
	t.Parallel()

	// Direkter öffentlicher Client: X-Forwarded-For darf nicht vertraut werden.
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "198.51.100.10:54321"
	r.Header.Set("X-Forwarded-For", "1.2.3.4")
	if got := clientIP(r); got != "198.51.100.10" {
		t.Fatalf("direkter Client mit XFF: got %q, want 198.51.100.10", got)
	}

	// Hinter lokalem Reverse Proxy: gefälschte linke IP ignorieren, rechte nehmen.
	r = httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "127.0.0.1:43210"
	r.Header.Set("X-Forwarded-For", "1.2.3.4, 203.0.113.99")
	if got := clientIP(r); got != "203.0.113.99" {
		t.Fatalf("hinter lokalem Proxy: got %q, want 203.0.113.99", got)
	}

	// Mehrere interne Proxy-Hops: privaten Hop überspringen, echte Client-IP nehmen.
	r = httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "192.168.178.2:43210"
	r.Header.Set("X-Forwarded-For", "9.9.9.9, 203.0.113.77, 10.0.0.5")
	if got := clientIP(r); got != "203.0.113.77" {
		t.Fatalf("Proxy-Kette: got %q, want 203.0.113.77", got)
	}
}

func TestContactLimiterBounded(t *testing.T) {
	t.Parallel()
	lim := newContactLimiter()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	for i := range maxContactLimiterEntries {
		ip := fmt.Sprintf("198.51.%d.%d", i/256, i%256)
		if !lim.allow(ip, now) {
			t.Fatalf("IP %d abgelehnt obwohl noch Platz", i)
		}
	}
	// Über Obergrenze innerhalb des 15-Minuten-Fensters: neue IP wird geblockt, Map wächst nicht weiter.
	if lim.allow("203.0.113.200", now.Add(time.Minute)) {
		t.Fatal("Limiter hat über maxContactLimiterEntries hinaus akzeptiert")
	}
	if len(lim.times) > maxContactLimiterEntries {
		t.Fatalf("Limiter-Map über Obergrenze gewachsen: %d", len(lim.times))
	}
	// Nach Ablauf des Fensters werden veraltete Einträge bereinigt und neue Anfragen wieder erlaubt.
	if !lim.allow("203.0.113.200", now.Add(16*time.Minute)) {
		t.Fatal("Limiter hat abgelaufene Einträge nicht bereinigt")
	}
	if len(lim.times) != 1 {
		t.Fatalf("erwartet 1 aktiven Eintrag nach Sweep, got %d", len(lim.times))
	}
}

func TestValidHostHeaderAndBaseURL(t *testing.T) {
	t.Parallel()
	for _, good := range []string{"praxis.example.org", "praxis.example.org:8443", "127.0.0.1:9914", "[::1]:8080"} {
		if !validHostHeader(good) {
			t.Errorf("gültiger Host abgelehnt: %q", good)
		}
	}
	for _, bad := range []string{"", "evil.org/path", "evil.org\r\nX: 1", "evil.org@other", `evil.org" >`, "evil.org:abc", ".evil.org", "-evil.org"} {
		if validHostHeader(bad) {
			t.Errorf("ungültiger Host akzeptiert: %q", bad)
		}
	}
	r := httptest.NewRequest(http.MethodGet, "/robots.txt", nil)
	r.Host = "evil.org/inject"
	if got := baseURL(r, ""); got != "" {
		t.Fatalf("ungültiger Host-Header reflektiert: %q", got)
	}
}

type stubReader struct{}

func (stubReader) PublicImage(context.Context, int64) (string, []byte, error) {
	return "", nil, store.ErrNotFound
}

func (stubReader) LiveTheme(context.Context) (store.WebsiteTheme, error) {
	return store.WebsiteTheme{}, nil
}

func (stubReader) LiveSlugs(context.Context) (map[string]bool, error) {
	return map[string]bool{"start": true}, nil
}

func (stubReader) PublishedPage(context.Context, string) (store.WebsitePage, error) {
	return store.WebsitePage{}, store.ErrNotFound
}

func (stubReader) WebsiteSetting(context.Context, string) (string, error) { return "", nil }
func (stubReader) RecordWebsiteView(context.Context, string, string, string, string, int, time.Time) error {
	return nil
}

func (stubReader) RecordWebsiteConsent(context.Context, string, string, bool, time.Time) error {
	return nil
}

func TestSiteCrossOriginProtection(t *testing.T) {
	t.Parallel()
	h := Handler(stubReader{}, Options{StatsEnabled: true, SiteURL: "https://praxis.example.org"})

	for _, target := range []string{"/kontakt", "/statistik/einwilligung"} {
		form := url.Values{"aktion": {"accept"}}.Encode()
		req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(form))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		req.Header.Set("Origin", "https://evil.example")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("POST %s mit cross-site: got %d, want 403", target, rec.Code)
		}
	}
}
