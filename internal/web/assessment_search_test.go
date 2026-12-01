package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestAssessmentSearchFindsDiagnosisAndNotes(t *testing.T) {
	t.Parallel()
	ts, c := newServer(t)
	login(t, c, ts.URL)
	post(c, ts.URL+"/patienten", url.Values{"name": {"Erika Beispiel"}})
	if r, err := post(c, ts.URL+"/patient/1/befund", url.Values{"title": {"Erstbefund"}}); err != nil || r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Befund anlegen: %v / %v", err, r.StatusCode)
	}
	if r, err := post(c, ts.URL+"/befund/1", url.Values{
		"date": {"2026-12-01"}, "title": {"Erstbefund"},
		"f.diag": {"LWS-Syndrom"}, "f.anaIntro": {"Schmerzen beim Heben der Einkaufstasche"},
	}); err != nil || r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Befund speichern: %v / %v", err, r.StatusCode)
	}
	for _, query := range []string{"LWS-Syndrom", "Einkaufstasche"} {
		code, page := body(t, c, ts.URL+"/befunde?q="+url.QueryEscape(query))
		if code != http.StatusOK || !strings.Contains(page, "Erika Beispiel") || !strings.Contains(page, `href="/befund/1"`) {
			t.Errorf("Befundsuche %q: code=%d page missing result", query, code)
		}
	}
	if code, page := body(t, c, ts.URL+"/befunde?q=unbekannt"); code != http.StatusOK || !strings.Contains(page, "Keine passenden Befunde") {
		t.Errorf("leere Befundsuche: %d", code)
	}
	if code, page := body(t, c, ts.URL+"/befunde"); code != http.StatusOK || !strings.Contains(page, "Gib mindestens einen Suchbegriff ein") {
		t.Errorf("Startseite Befundsuche: %d", code)
	}
}
