package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"forge.gpl-nas.de/physiobase/internal/site"
)

func TestWebsitePublication(t *testing.T) {
	t.Parallel()
	ts, c, s := newServerPair(t, nil)
	pub := httptest.NewServer(site.Handler(s.st, site.Options{}))
	defer pub.Close()
	login(t, c, ts.URL)
	check := func(address string, status int, contains string) string {
		t.Helper()
		res, err := c.Get(address)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != status || !strings.Contains(string(data), contains) {
			t.Fatalf("%s: status=%d, expected %d and %q", address, res.StatusCode, status, contains)
		}
		if strings.HasPrefix(address, pub.URL) && len(res.Cookies()) != 0 {
			t.Fatal("public site set cookie")
		}
		return string(data)
	}
	save := func(action, title string) {
		t.Helper()
		res, err := post(c, ts.URL+"/admin/website", url.Values{"aktion": {action}, "titel": {title}, "inhalt": {"**Praxis**"}})
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusSeeOther {
			t.Fatalf("%s: %d", action, res.StatusCode)
		}
	}
	save("entwurf", "Entwurf eins")
	check(pub.URL+"/", 404, "")
	check(ts.URL+"/admin/website/vorschau", 200, "<strong>Praxis</strong>")
	save("veroeffentlichen", "Öffentliche Startseite")
	check(pub.URL+"/", 200, "Öffentliche Startseite")
	save("entwurf", "Nur zur Prüfung")
	if strings.Contains(check(pub.URL+"/", 200, "Öffentliche Startseite"), "Nur zur Prüfung") {
		t.Fatal("draft leak")
	}
	check(ts.URL+"/admin/website/vorschau", 200, "Nur zur Prüfung")
	for _, path := range []string{"/admin", "/admin/website/vorschau", "/patienten", "/api/patienten", "/dokumente/test", "/login", "/static/", "/healthz"} {
		check(pub.URL+path, 404, "")
	}
	save("zurueckziehen", "")
	check(pub.URL+"/", 404, "")
	check(ts.URL+"/admin/website/vorschau", 200, "Nur zur Prüfung")
}
