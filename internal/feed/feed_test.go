package feed

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestParseRSS(t *testing.T) {
	data := []byte(`<?xml version="1.0"?><rss version="2.0"><channel>
		<title>Test</title>
		<item><title>Neue Heilmittelvereinbarung</title><link>https://example.org/a</link>
			<guid>a-1</guid><pubDate>Mon, 07 Dec 2026 08:00:00 +0100</pubDate>
			<description>Preise &amp; Positionen &lt;b&gt;ab 2027&lt;/b&gt;</description></item>
		<item><title>Zweite Meldung</title><link>https://example.org/b</link>
			<description>Text</description></item>
	</channel></rss>`)
	items, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("%d Meldungen", len(items))
	}
	if items[0].Title != "Neue Heilmittelvereinbarung" || items[0].Link != "https://example.org/a" {
		t.Errorf("erste Meldung: %+v", items[0])
	}
	if items[0].Summary != "Preise & Positionen ab 2027" {
		t.Errorf("Beschreibung nicht bereinigt: %q", items[0].Summary)
	}
	if items[0].Published.IsZero() || items[0].Published.Year() != 2026 {
		t.Errorf("Datum: %v", items[0].Published)
	}
	if items[1].Published.IsZero() != true {
		t.Error("fehlendes Datum soll Nullzeit bleiben")
	}
}

func TestParseAtom(t *testing.T) {
	data := []byte(`<feed xmlns="http://www.w3.org/2005/Atom"><title>Test</title>
		<entry><title>Erster Eintrag</title><id>urn:1</id>
		<link href="https://example.org/x"/><updated>2026-12-01T09:30:00Z</updated>
		<summary>Kurz &amp; knapp</summary></entry></feed>`)
	items, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Link != "https://example.org/x" || items[0].GUID != "urn:1" {
		t.Fatalf("%+v", items)
	}
	if !strings.Contains(items[0].Summary, "Kurz") {
		t.Errorf("Summary: %q", items[0].Summary)
	}
	if _, err := Parse([]byte(`<foo/>`)); err == nil {
		t.Error("unbekanntes Format akzeptiert")
	}
}

func TestItemIDStable(t *testing.T) {
	a := Item{Title: "Titel", Link: "https://example.org/a"}
	b := Item{Title: "Titel", Link: "https://example.org/a"}
	if ItemID(a) != ItemID(b) || ItemID(a) == "" {
		t.Errorf("ItemID nicht stabil: %q %q", ItemID(a), ItemID(b))
	}
	if ItemID(a) == ItemID(Item{Title: "Titel", Link: "https://example.org/b"}) {
		t.Error("verschiedene Links ergeben dieselbe Kennung")
	}
}

func TestCheckURL(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, raw := range []string{
		"http://example.org/feed", "https://127.0.0.1/feed", "https://10.0.0.5/feed",
		"https://user:pass@example.org/feed", "https://[::1]/feed", "", "ftp://example.org",
	} {
		if _, err := CheckURL(ctx, raw); err == nil {
			t.Errorf("%q wurde akzeptiert", raw)
		}
	}
}

func TestIsPublicIP(t *testing.T) {
	t.Parallel()
	for _, s := range []string{"1.1.1.1", "93.184.216.34", "2606:2800:220:1:248:1893:25c8:1946"} {
		if !IsPublicIP(net.ParseIP(s)) {
			t.Errorf("öffentliche IP abgelehnt: %s", s)
		}
	}
	for _, s := range []string{
		"127.0.0.1", "10.0.0.1", "172.16.0.1", "192.168.178.1",
		"169.254.169.254", "100.64.0.1", "0.0.0.0", "224.0.0.1",
		"240.0.0.1", "198.18.0.1", "192.0.2.1",
		"::1", "::", "fe80::1", "fc00::1", "ff02::1", "2001:db8::1",
		"::ffff:127.0.0.1", "::ffff:192.168.1.1", "::ffff:100.64.0.1",
	} {
		if IsPublicIP(net.ParseIP(s)) {
			t.Errorf("interne/reservierte IP erlaubt: %s", s)
		}
	}
}

func TestSafeDialContextBlocksInternal(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("secret"))
	}))
	defer srv.Close()

	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	dial := SafeDialContext(&net.Dialer{Timeout: 2 * time.Second})
	if conn, err := dial(context.Background(), "tcp", u.Host); err == nil {
		_ = conn.Close()
		t.Fatal("SafeDialContext hat Verbindung zu 127.0.0.1 erlaubt")
	}
	_, port, _ := net.SplitHostPort(u.Host)
	if conn, err := dial(context.Background(), "tcp", net.JoinHostPort("localhost", port)); err == nil {
		_ = conn.Close()
		t.Fatal("SafeDialContext hat Verbindung zu localhost erlaubt")
	}
}

func TestSafeHTTPClientBlocksUnsafeRedirect(t *testing.T) {
	t.Parallel()
	client := SafeHTTPClient(5*time.Second, nil)
	for _, target := range []string{
		"http://127.0.0.1/secret",
		"https://127.0.0.1/secret",
		"https://169.254.169.254/latest/meta-data/",
		"http://example.org/downgrade",
		"https://user:pass@example.org/feed",
	} {
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, target, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := client.CheckRedirect(req, []*http.Request{req}); err == nil {
			t.Errorf("Redirect auf %q wurde nicht blockiert", target)
		}
	}
	// Mehr als 5 Redirects werden ebenfalls abgebrochen.
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://example.org/loop", nil)
	via := make([]*http.Request, 5)
	if err := client.CheckRedirect(req, via); err == nil {
		t.Error("Redirect-Limit von 5 wurde nicht durchgesetzt")
	}
}

func TestSanitizeItemURL(t *testing.T) {
	t.Parallel()
	for _, ok := range []string{"https://example.org/a", "http://example.org/b?x=1"} {
		if got := SanitizeItemURL(ok); got != ok {
			t.Errorf("SanitizeItemURL(%q) = %q", ok, got)
		}
	}
	for _, bad := range []string{
		"", "javascript:alert(1)", "data:text/html,hi", "//evil.example/phish",
		"/admin/backup", "https://user:pass@example.org/x", "https://example.org/a\r\nX: 1",
	} {
		if got := SanitizeItemURL(bad); got != "" {
			t.Errorf("SanitizeItemURL(%q) = %q, erwartet leer", bad, got)
		}
	}
	// Parse bereinigt unzulässige Links direkt beim Einlesen.
	data := []byte(`<?xml version="1.0"?><rss version="2.0"><channel>
		<item><title>Test</title><link>//evil.example/redirect</link></item>
		<item><title>Intern</title><link>/admin/einstellungen</link></item>
	</channel></rss>`)
	items, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		if it.Link != "" {
			t.Errorf("gefährlicher Feed-Link nicht entfernt: %+v", it)
		}
	}
}
