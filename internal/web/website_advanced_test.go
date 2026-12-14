package web

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"forge.gpl-nas.de/physiobase/internal/config"
	"forge.gpl-nas.de/physiobase/internal/site"
)

func TestWebsiteSEOContactAndStats(t *testing.T) {
	t.Parallel()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	var mu sync.Mutex
	var mails []string
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				rd := bufio.NewReader(c)
				say := func(s string) { _, _ = fmt.Fprintf(c, "%s\r\n", s) }
				say("220 fake")
				inData := false
				for {
					line, err := rd.ReadString('\n')
					if err != nil {
						return
					}
					if inData {
						if line == ".\r\n" {
							inData = false
							say("250 ok")
							continue
						}
						mu.Lock()
						mails = append(mails, line)
						mu.Unlock()
						continue
					}
					switch cmd := strings.ToUpper(strings.TrimSpace(line)); {
					case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
						say("250 fake")
					case cmd == "DATA":
						inData = true
						say("354 go")
					case cmd == "QUIT":
						say("221 bye")
						return
					default:
						say("250 ok")
					}
				}
			}(conn)
		}
	}()
	host, port, _ := net.SplitHostPort(ln.Addr().String())
	var portNum int
	fmt.Sscanf(port, "%d", &portNum)
	ts, admin, s := newServerPair(t, func(c *config.Config) {
		c.SiteStats = true
		c.SiteURL = "https://praxis.example.org"
		c.SMTP = config.SMTP{Host: host, Port: portNum, Security: "none", From: "praxis@example.org"}
	})
	pub := httptest.NewServer(site.Handler(s.st, s.siteOptions()))
	defer pub.Close()
	login(t, admin, ts.URL)
	pubJar, _ := cookiejar.New(nil)
	pubClient := &http.Client{Jar: pubJar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	save := func(sec, title, desc, body, action string, want int) {
		t.Helper()
		resp, err := post(admin, ts.URL+"/admin/website?seite="+sec, url.Values{"aktion": {action}, "titel": {title}, "beschreibung": {desc}, "inhalt": {body}, "geprueft": {"ja"}})
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != want {
			t.Fatalf("save %s/%s: %d want %d", sec, action, resp.StatusCode, want)
		}
	}
	save("team", "Team", "Unser Team stellt sich vor.", "Wir sind ein Team.", "veroeffentlichen", http.StatusSeeOther)
	save("leistungen", "Leistungen", "Leistungen im Überblick.", "Noch im Entwurf.", "entwurf", http.StatusSeeOther)
	save("impressum", "Impressum", "Impressum der Praxis.", "Praxis Sonnenschein, Musterstraße 1", "veroeffentlichen", http.StatusSeeOther)
	save("datenschutz", "Datenschutz", "Datenschutz der Praxis.", "Verantwortlicher: Praxis Sonnenschein.", "veroeffentlichen", http.StatusSeeOther)
	save("kontakt", "Kontakt", "Kontakt und Anfahrt.", "Telefon: 01234 56789", "veroeffentlichen", http.StatusSeeOther)
	r, err := post(admin, ts.URL+"/admin/website/kontakt?seite=kontakt", url.Values{"kontakt": {"praxis@example.org"}})
	if err != nil || r.StatusCode != http.StatusSeeOther {
		t.Fatalf("contact recipient: %v %v", r, err)
	}
	resp, err := pubClient.Get(pub.URL + "/team")
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	body := string(data)
	for _, want := range []string{
		`<meta name="description" content="Unser Team stellt sich vor.">`,
		`<link rel="canonical" href="https://praxis.example.org/team">`,
		`property="og:title" content="Team"`,
		`property="og:url" content="https://praxis.example.org/team"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("SEO missing %q in %s", want, body[:min(len(body), 500)])
		}
	}
	if len(resp.Cookies()) != 0 {
		t.Fatal("stats set cookies before consent")
	}
	if !strings.Contains(body, "physiobase_site_consent") && !strings.Contains(body, "Statistik akzeptieren") {
		t.Fatal("stats banner missing")
	}
	// robots/sitemap/public privacy text
	for _, tc := range []struct{ path, want string }{
		{"/robots.txt", "Sitemap: https://praxis.example.org/sitemap.xml"},
		{"/sitemap.xml", "<loc>https://praxis.example.org/team</loc>"},
		{"/datenschutz", "physiobase_site_stats"},
	} {
		code, content := bodyFor(t, pubClient, pub.URL+tc.path)
		if code != 200 || !strings.Contains(content, tc.want) {
			t.Fatalf("%s: %d missing %q", tc.path, code, tc.want)
		}
	}
	_, sitemap := bodyFor(t, pubClient, pub.URL+"/sitemap.xml")
	if strings.Contains(sitemap, "/leistungen") {
		t.Fatal("draft in sitemap")
	}
	// Contact page: form shows note; honeypot is ignored; valid message sends.
	_, contact := bodyFor(t, pubClient, pub.URL+"/kontakt")
	for _, want := range []string{"Kontaktformular", "senden Sie keine Gesundheits- oder Behandlungsdaten", `name="website"`, `action="/kontakt"`} {
		if !strings.Contains(contact, want) {
			t.Fatalf("contact form missing %q", want)
		}
	}
	// Honeypot must not send.
	resp, err = post(pubClient, pub.URL+"/kontakt", url.Values{"name": {"Bot"}, "email": {"bot@example.org"}, "nachricht": {"spam"}, "website": {"https://spam.example"}})
	if err != nil || resp.StatusCode != http.StatusSeeOther || !strings.HasPrefix(resp.Header.Get("Location"), "/kontakt?gesendet=1") {
		t.Fatalf("honeypot response: %v %v", resp, err)
	}
	resp.Body.Close()
	mu.Lock()
	if len(mails) != 0 {
		mu.Unlock()
		t.Fatal("honeypot sent mail")
	}
	mu.Unlock()
	resp, err = post(pubClient, pub.URL+"/kontakt", url.Values{"name": {"Erika Muster"}, "email": {"erika@example.org"}, "nachricht": {"Bitte um Termin."}})
	if err != nil || resp.StatusCode != http.StatusSeeOther || !strings.HasPrefix(resp.Header.Get("Location"), "/kontakt?gesendet=1") {
		t.Fatalf("contact send: %v %v", resp, err)
	}
	resp.Body.Close()
	deadline := time.Now().Add(2 * time.Second)
	for {
		mu.Lock()
		text := strings.Join(mails, "")
		mu.Unlock()
		if strings.Contains(text, "Bitte um Termin.") {
			if !strings.Contains(text, "Erika Muster") || !strings.Contains(text, "erika@example.org") {
				t.Fatalf("mail missing sender data: %s", text)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("contact mail not received")
		}
		time.Sleep(20 * time.Millisecond)
	}
	// Reject is remembered and sets no tracking.
	resp, err = post(pubClient, pub.URL+"/statistik/einwilligung", url.Values{"aktion": {"reject"}, "zurueck": {"/team"}})
	if err != nil || resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/team" {
		t.Fatalf("reject: %v %v", resp, err)
	}
	resp.Body.Close()
	if !strings.Contains(fmt.Sprint(resp.Cookies()), "declined") {
		t.Fatal("reject cookie missing")
	}
	// Accept and count one page view and one 404 with a referring domain.
	pubJar2, _ := cookiejar.New(nil)
	pubClient2 := &http.Client{Jar: pubJar2, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err = post(pubClient2, pub.URL+"/statistik/einwilligung", url.Values{"aktion": {"accept"}, "zurueck": {"/team"}})
	if err != nil || resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("accept: %v %v", resp, err)
	}
	resp.Body.Close()
	req, _ := http.NewRequest(http.MethodGet, pub.URL+"/team", nil)
	req.Header.Set("Referer", "https://www.google.de/search?q=praxis")
	resp, err = pubClient2.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("team after accept: %v %v", resp, err)
	}
	resp.Body.Close()
	resp, err = pubClient2.Get(pub.URL + "/nicht-vorhanden")
	if err != nil || resp.StatusCode != http.StatusNotFound {
		t.Fatalf("404: %v %v", resp, err)
	}
	resp.Body.Close()
	// Admin stats page shows charts and recorded values.
	code, statsHTML := bodyFor(t, admin, ts.URL+"/admin/website/statistics")
	if code != 200 || !strings.Contains(statsHTML, "<svg") || !strings.Contains(statsHTML, "Meistbesuchte Seiten") {
		t.Fatalf("stats page: %d", code)
	}
	for _, want := range []string{"/team", "google.de", "/nicht-vorhanden"} {
		if !strings.Contains(statsHTML, want) {
			t.Fatalf("stats page missing %q", want)
		}
	}
}

func bodyFor(t *testing.T, c *http.Client, u string) (int, string) {
	t.Helper()
	resp, err := c.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}
