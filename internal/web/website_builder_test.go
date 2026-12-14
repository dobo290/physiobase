package web

import (
	"bytes"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"forge.gpl-nas.de/physiobase/internal/site"
)

func TestWebsiteBuilder(t *testing.T) {
	t.Parallel()
	ts, c, s := newServerPair(t, nil)
	pub := httptest.NewServer(site.Handler(s.st, site.Options{}))
	defer pub.Close()
	login(t, c, ts.URL)
	send := func(path string, data url.Values, want int) {
		t.Helper()
		resp, err := post(c, ts.URL+"/admin/website"+path, data)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != want {
			t.Fatalf("POST %s: %d want %d", path, resp.StatusCode, want)
		}
	}
	check := func(address string, status int, contains string) string {
		t.Helper()
		code, b := body(t, c, address)
		if code != status || !strings.Contains(b, contains) {
			t.Fatalf("GET %s: %d, want %d and %q", address, code, status, contains)
		}
		return b
	}
	check(ts.URL+"/admin/website?seite=impressum", 200, "Aufsichtsbehörde")
	check(pub.URL+"/impressum", 404, "")
	check(pub.URL+"/datenschutz", 404, "")
	v := url.Values{"aktion": {"veroeffentlichen"}, "titel": {"Praxis"}, "inhalt": {"{{Anschrift}}"}, "geprueft": {"ja"}}
	send("?seite=impressum", v, 400)
	v.Set("inhalt", "Anbieter Musterpraxis")
	v.Del("geprueft")
	send("?seite=impressum", v, 400)
	v.Set("geprueft", "ja")
	send("?seite=impressum", v, 303)
	v.Set("inhalt", "Datenschutz der Praxis")
	send("?seite=datenschutz", v, 303)
	check(pub.URL+"/datenschutz", 200, "keine Cookies")
	check(pub.URL+"/impressum", 200, `href="/datenschutz"`)
	v.Set("aktion", "modul")
	v.Set("modul", "anfahrt")
	v.Set("inhalt", "Bestehender Inhalt")
	send("?seite=kontakt", v, 303)
	check(pub.URL+"/kontakt", 404, "")
	draft := check(ts.URL+"/admin/website/vorschau?seite=kontakt", 200, "Öffentlicher Nahverkehr")
	if !strings.Contains(draft, "Bestehender Inhalt") {
		t.Fatal("appending block lost draft")
	}
	send("?seite=patienten", v, 404)
	d := url.Values{"aktion": {"entwurf"}, "akzent": {"#123456"}, "text": {"#222222"}, "grund": {"#ffffff"}, "schrift": {"serif"}, "breite": {"breit"}, "navigation": {"mitte"}}
	send("/design", d, 303)
	check(ts.URL+"/admin/website/design.css", 200, "#123456")
	if strings.Contains(check(pub.URL+"/design.css", 200, "#075b50"), "#123456") {
		t.Fatal("draft theme leak")
	}
	d.Set("css", "main img { border-radius: 50%; box-shadow: 0 4px 12px #17373233; }")
	d.Set("hero", "banner")
	d.Set("hero_ausrichtung", "mitte")
	d.Set("ueberschrift_stil", "italic")
	d.Set("aktion", "veroeffentlichen")
	send("/design", d, 303)
	check(pub.URL+"/design.css", 200, "#123456")
	check(pub.URL+"/design.css", 200, "--surface:#eef6f4")
	check(pub.URL+"/design.css", 200, "main img { border-radius: 50%;")
	check(pub.URL+"/impressum", 200, `class="hero-banner hero-align-mitte nav-underline heading-italic"`)
	d.Set("akzent", "url(https://example.org)")
	send("/design", d, 400)
	upload := func(blob []byte, status int) {
		t.Helper()
		var buf bytes.Buffer
		m := multipart.NewWriter(&buf)
		if err := m.WriteField("label", "Behandlungsraum"); err != nil {
			t.Fatal(err)
		}
		f, err := m.CreateFormFile("bild", "praxis.png")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write(blob); err != nil {
			t.Fatal(err)
		}
		if err = m.Close(); err != nil {
			t.Fatal(err)
		}
		req, err := http.NewRequest(http.MethodPost, ts.URL+"/admin/website/bilder", &buf)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", m.FormDataContentType())
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != status {
			t.Fatalf("upload: %d want %d", resp.StatusCode, status)
		}
	}
	upload([]byte("not a PNG"), 400)
	var pic bytes.Buffer
	if err := png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	upload(append(pic.Bytes(), []byte("private metadata")...), 303)
	check(ts.URL+"/admin/website?seite=team", 200, "Behandlungsraum")
	check(pub.URL+"/praxisbilder/1", 404, "")
	v.Set("inhalt", "![Raum](/praxisbilder/1#mitte)")
	v.Set("titelbild", "1")
	v.Set("aktion", "entwurf")
	send("?seite=team", v, 303)
	check(ts.URL+"/admin/website/vorschau?seite=team", 200, `src="/admin/website/bilder/1#mitte"`)
	check(ts.URL+"/admin/website/vorschau?seite=team", 200, `class="page-hero" src="/admin/website/bilder/1"`)
	send("/bilder/1/loeschen", nil, 409)
	v.Set("aktion", "veroeffentlichen")
	send("?seite=team", v, 303)
	check(pub.URL+"/team", 200, `src="/praxisbilder/1#mitte"`)
	check(pub.URL+"/team", 200, `class="page-hero" src="/praxisbilder/1"`)
	if strings.Contains(check(pub.URL+"/praxisbilder/1", 200, "PNG"), "private metadata") {
		t.Fatal("metadata survived re-encoding")
	}
	v.Set("aktion", "zurueckziehen")
	send("?seite=team", v, 303)
	check(pub.URL+"/praxisbilder/1", 404, "")
	check(pub.URL+"/admin/website/bilder/1", 404, "")
	v.Set("aktion", "entwurf")
	v.Set("inhalt", "Ohne Bild")
	v.Set("titelbild", "0")
	send("?seite=team", v, 303)
	send("/bilder/1/loeschen", nil, 303)
}
