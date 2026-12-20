package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// TestRouteMatrix prüft die Zugriffskontrolle über alle wichtigen Seiten:
// anonym → Anmeldung, angemeldeter Benutzer → kein /admin, Admin → alles.
// Neue Routen fallen auf, wenn sie hier ergänzt werden müssten.
func TestRouteMatrix(t *testing.T) {
	t.Parallel()
	ts, adminClient := newServer(t)
	login(t, adminClient, ts.URL)
	post(adminClient, ts.URL+"/patienten", url.Values{"name": {"Matrix Test"}})
	post(adminClient, ts.URL+"/patient/1/befund", url.Values{})
	post(adminClient, ts.URL+"/handouts", url.Values{"title": {"Matrix Handout"}})

	// Normalen Benutzer über die Verwaltung anlegen und anmelden.
	post(adminClient, ts.URL+"/admin/benutzer", url.Values{
		"username": {"matrixuser"}, "role": {"user"}, "password": {"matrix-geheim-1"},
	})
	user := loginAs(t, ts.URL, "matrixuser", "matrix-geheim-1")

	admin := []string{
		"/", "/patienten", "/patient/1", "/befunde", "/befund/1", "/termine", "/handouts",
		"/handout/1", "/abrechnung", "/recall", "/konto", "/admin", "/admin/patienten", "/admin/benutzer", "/admin/team", "/admin/einstellungen", "/admin/symbole", "/admin/formulare", "/admin/tarife", "/admin/backup", "/admin/hinweise", "/admin/website", "/admin/website/aktuelles", "/admin/website/vorschau", "/admin/website/statistics",
		"/eintrag/1", "/patient/1/vergleich", "/api/tests?q=Test", "/api/quick", "/api/patienten", "/api/version", "/hinweise",
	}
	// Seiten, die auch ein normaler Benutzer sehen darf.
	shared := map[string]bool{
		"/": true, "/patienten": true, "/patient/1": true, "/befunde": true, "/befund/1": true,
		"/termine": true, "/handouts": true, "/handout/1": true, "/abrechnung": true, "/recall": true, "/konto": true,
		"/eintrag/1": true, "/patient/1/vergleich": true, "/api/tests?q=Test": true, "/api/quick": true, "/api/patienten": true,
		"/hinweise": true,
	}

	for _, path := range admin {
		// anonym: Weiterleitung zur Anmeldung
		res, err := newClientOnly().Get(ts.URL + path)
		if err != nil {
			t.Fatalf("%s anonym: %v", path, err)
		}
		res.Body.Close()
		if !strings.HasPrefix(path, "/api/") && res.StatusCode != http.StatusSeeOther && res.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s anonym: Status %d, erwartet 303/401", path, res.StatusCode)
		}

		// normaler Benutzer
		res, err = user.Get(ts.URL + path)
		if err != nil {
			t.Fatalf("%s Benutzer: %v", path, err)
		}
		res.Body.Close()
		if shared[path] {
			if res.StatusCode != http.StatusOK {
				t.Errorf("%s Benutzer: Status %d, erwartet 200", path, res.StatusCode)
			}
		} else if res.StatusCode != http.StatusNotFound {
			t.Errorf("%s Benutzer: Status %d, erwartet 404 (Verwaltung versteckt)", path, res.StatusCode)
		}

		// Admin
		res, err = adminClient.Get(ts.URL + path)
		if err != nil {
			t.Fatalf("%s Admin: %v", path, err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusOK {
			t.Errorf("%s Admin: Status %d, erwartet 200", path, res.StatusCode)
		}
	}
}

// TestNotFoundAndBadIDs: unbekannte IDs und Pfade dürfen nicht 500 liefern.
func TestNotFoundAndBadIDs(t *testing.T) {
	t.Parallel()
	ts, c := newServer(t)
	login(t, c, ts.URL)
	for _, path := range []string{
		"/eintrag/999999", "/patient/999999", "/befund/999999",
		"/termin/999999", "/handout/999999", "/zusammenfassung/999999", "/patient/0", "/eintrag/abc",
	} {
		res, err := c.Get(ts.URL + path)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusNotFound {
			t.Errorf("%s: Status %d, erwartet 404", path, res.StatusCode)
		}
	}
}
