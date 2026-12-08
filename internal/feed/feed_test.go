package feed

import (
	"context"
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
