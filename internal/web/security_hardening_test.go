package web

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	physiobase "forge.gpl-nas.de/physiobase"
	"forge.gpl-nas.de/physiobase/internal/config"
)

func TestLoginSemaphoreReleasedBeforePause(t *testing.T) {
	t.Parallel()
	ts, _, s := newServerPair(t, nil)

	entered := make(chan struct{}, maxConcurrentLogins*2)
	release := make(chan struct{})
	s.pause = func(time.Duration) {
		entered <- struct{}{}
		select {
		case <-release:
		case <-time.After(10 * time.Second):
		}
	}

	// Mehr Fehlversuche gleichzeitig starten als maxConcurrentLogins erlaubt:
	// Alle müssen während ihrer pause() den Semaphor bereits freigegeben haben.
	var wg sync.WaitGroup
	badAttempts := maxConcurrentLogins + 2
	for range badAttempts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
			res, err := post(c, ts.URL+"/login", url.Values{"username": {"admin"}, "password": {"falsch"}})
			if err != nil {
				t.Errorf("bad login request: %v", err)
				return
			}
			_ = res.Body.Close()
			if res.StatusCode != http.StatusUnauthorized {
				t.Errorf("bad login status = %d, want 401", res.StatusCode)
			}
		}()
	}

	// Warten, bis mindestens maxConcurrentLogins Fehlversuche in pause() stecken.
	for range maxConcurrentLogins {
		select {
		case <-entered:
		case <-time.After(5 * time.Second):
			close(release)
			t.Fatal("Fehlversuche haben pause() nicht erreicht")
		}
	}

	// Während die Fehlversuche pausieren, muss ein legitimer Login sofort durchgehen (kein 429).
	goodClient := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := post(goodClient, ts.URL+"/login", url.Values{"username": {"admin"}, "password": {"geheim123"}})
	close(release)
	wg.Wait()
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("legitimer Login während Fehlversuch-Pause blockiert: status=%d, want 303", res.StatusCode)
	}
}

func TestPasskeyCeremonyCap(t *testing.T) {
	t.Parallel()
	_, _, s := newServerPair(t, func(c *config.Config) {
		c.BaseURL = "https://praxis.example.org"
	})

	for i := range maxPublicCeremonies {
		rec := httptest.NewRecorder()
		if !s.putCeremony(rec, ceremony{}) {
			t.Fatalf("öffentliche Zeremonie %d abgelehnt", i)
		}
	}
	// Weitere unauthentifizierte Zeremonie wird geblockt (kein unbegrenztes RAM-Wachstum).
	if s.putCeremony(httptest.NewRecorder(), ceremony{}) {
		t.Fatal("öffentliche Zeremonie über Obergrenze hinaus akzeptiert")
	}
	// Angemeldete Benutzer*innen (userID > 0) bleiben trotzdem handlungsfähig.
	if !s.putCeremony(httptest.NewRecorder(), ceremony{userID: 1}) {
		t.Fatal("authentifizierte Zeremonie durch öffentliche Flut blockiert")
	}
}

func TestFormHTTPClientBlocksDisallowedRedirect(t *testing.T) {
	t.Parallel()
	_, _, s := newServerPair(t, func(c *config.Config) {
		c.FormHosts = []string{"raw.githubusercontent.com"}
	})
	client := s.formHTTPClient()
	for _, target := range []string{
		"http://127.0.0.1/manifest.json",
		"https://127.0.0.1/manifest.json",
		"https://evil.example/manifest.json",
		"http://raw.githubusercontent.com/org/repo/manifest.json",
		"https://raw.githubusercontent.com:8443/org/repo/manifest.json",
		"https://user:pass@raw.githubusercontent.com/org/repo/manifest.json",
	} {
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, target, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := client.CheckRedirect(req, []*http.Request{req}); err == nil {
			t.Errorf("Formular-Redirect auf %q wurde nicht blockiert", target)
		}
	}
}

func TestCheckSVGAllowlist(t *testing.T) {
	t.Parallel()
	// Das mitgelieferte Standard-Logo und ein normales Verlaufs-Logo müssen passieren.
	builtinLogo, err := physiobase.StaticFS.ReadFile("web/static/logo.svg")
	if err != nil {
		t.Fatal(err)
	}
	if err := checkSVG(builtinLogo); err != nil {
		t.Fatalf("Standard-Logo abgelehnt: %v", err)
	}
	validGradient := []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100">
		<defs><linearGradient id="g"><stop offset="0%" stop-color="#1f3b57"/></linearGradient></defs>
		<style>.s { fill: url(#g); }</style>
		<rect class="s" width="100" height="100"/>
	</svg>`)
	if err := checkSVG(validGradient); err != nil {
		t.Fatalf("gültiges Verlaufs-SVG abgelehnt: %v", err)
	}

	// Unsichere SVG-Varianten müssen alle abgewiesen werden.
	for name, bad := range map[string]string{
		"script":         `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`,
		"foreignObject":  `<svg xmlns="http://www.w3.org/2000/svg"><foreignObject><div/></foreignObject></svg>`,
		"animate":        `<svg xmlns="http://www.w3.org/2000/svg"><animate attributeName="href" to="javascript:alert(1)"/></svg>`,
		"set":            `<svg xmlns="http://www.w3.org/2000/svg"><set attributeName="onmouseover" to="alert(1)"/></svg>`,
		"onload":         `<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"><rect/></svg>`,
		"external_xlink": `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink"><use xlink:href="https://evil.example/x.svg#a"/></svg>`,
		"entity_js":      `<svg xmlns="http://www.w3.org/2000/svg"><use href="&#x6a;avascript:alert(1)"/></svg>`,
		"doctype":        `<!DOCTYPE svg [<!ENTITY x "y">]><svg xmlns="http://www.w3.org/2000/svg"/>`,
		"xml_stylesheet": `<?xml-stylesheet type="text/xsl" href="https://evil.example/a.xsl"?><svg xmlns="http://www.w3.org/2000/svg"/>`,
		"css_import":     `<svg xmlns="http://www.w3.org/2000/svg"><style>@import url("https://evil.example/a.css");</style></svg>`,
		"css_ext_url":    `<svg xmlns="http://www.w3.org/2000/svg"><rect style="fill: url(https://evil.example/a.png)"/></svg>`,
		"image_element":  `<svg xmlns="http://www.w3.org/2000/svg"><image href="https://evil.example/track.png"/></svg>`,
		"non_svg_root":   `<html><body>nope</body></html>`,
	} {
		if err := checkSVG([]byte(bad)); err == nil {
			t.Errorf("unsicheres SVG (%s) wurde akzeptiert", name)
		}
	}
}

func TestUploadMagicBytesValidation(t *testing.T) {
	t.Parallel()
	ts, c := newServer(t)
	login(t, c, ts.URL)
	post(c, ts.URL+"/patienten", url.Values{"name": {"Magic Test"}})

	uploadTo := func(endpoint, name string, data []byte) int {
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		fw, _ := w.CreateFormFile("files", name)
		_, _ = io.Copy(fw, bytes.NewReader(data))
		_ = w.Close()
		req, _ := http.NewRequest(http.MethodPost, ts.URL+endpoint, &buf)
		req.Header.Set("Content-Type", w.FormDataContentType())
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		res, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		return res.StatusCode
	}

	// Getarntes HTML als .pdf oder .jpg wird abgewiesen.
	if code := uploadTo("/patient/1/dokumente", "fake.pdf", []byte("<html><script>alert(1)</script></html>")); code != http.StatusBadRequest {
		t.Fatalf("getarntes PDF akzeptiert: status=%d, want 400", code)
	}
	if code := uploadTo("/patient/1/dokumente", "fake.jpg", []byte("not a jpeg at all")); code != http.StatusBadRequest {
		t.Fatalf("getarntes JPG akzeptiert: status=%d, want 400", code)
	}
	// Echtes PNG-Header-Muster wird akzeptiert.
	pngBytes := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n', 0, 0, 0, 13}
	if code := uploadTo("/patient/1/dokumente", "foto.png", pngBytes); code != http.StatusSeeOther {
		t.Fatalf("gültiges PNG abgelehnt: status=%d, want 303", code)
	}
	// Auch im Wissens-Medien-Upload werden falsche Inhalte abgelehnt.
	if code := uploadTo("/eintrag/1/medien", "fake.mp4", []byte("<html>nope</html>")); code != http.StatusBadRequest {
		t.Fatalf("getarntes MP4 im Medien-Upload akzeptiert: status=%d, want 400", code)
	}
}
