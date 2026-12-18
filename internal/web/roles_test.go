package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"forge.gpl-nas.de/physiobase/internal/site"
)

// TestReceptionRole: Empfang/Assistenz bearbeitet Termine und Stammdaten, sieht
// aber keine Befunde, keine Wissensbasis und keine Verwaltung.
func TestReceptionRole(t *testing.T) {
	t.Parallel()
	ts, admin := newServer(t)
	login(t, admin, ts.URL)

	r, err := post(admin, ts.URL+"/admin/benutzer", url.Values{
		"username": {"empfang"}, "display_name": {"Empfang"}, "role": {"reception"},
		"password": {"empfang-geheim-1"},
	})
	if err != nil || !strings.HasPrefix(r.Header.Get("Location"), "/admin/benutzer/") {
		t.Fatalf("Empfang anlegen: %v %v", err, r.Header.Get("Location"))
	}
	reception := loginAs(t, ts.URL, "empfang", "empfang-geheim-1")

	// Die Übersicht ist klinisch – die Rolle landet im Kalender.
	if code, _ := body(t, reception, ts.URL+"/"); code != http.StatusSeeOther {
		t.Errorf("Übersicht für Empfang: %d", code)
	}
	for _, p := range []string{"/kalender", "/termine", "/patienten", "/konto"} {
		if code, _ := body(t, reception, ts.URL+p); code != http.StatusOK {
			t.Errorf("Empfang darf %s nicht öffnen: %d", p, code)
		}
	}
	for _, p := range []string{"/wissen", "/befunde", "/handouts", "/abrechnung", "/recall", "/admin", "/admin/benutzer", "/admin/team", "/admin/tarife", "/admin/backup", "/admin/website/aktuelles", "/befund/1"} {
		if code, _ := body(t, reception, ts.URL+p); code != http.StatusNotFound {
			t.Errorf("Empfang sieht %s: %d", p, code)
		}
	}

	// Stammdaten: anlegen, ansehen, speichern – ohne klinische Abschnitte.
	if r, _ := post(reception, ts.URL+"/patienten", url.Values{"name": {"Empfangs Test"}}); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Empfang kann Patienten nicht anlegen: %d", r.StatusCode)
	}
	code, html := body(t, reception, ts.URL+"/patient/1")
	if code != http.StatusOK {
		t.Fatalf("Patientenseite für Empfang: %d", code)
	}
	for _, clinical := range []string{"<h3>Befunde</h3>", "<h3>Behandlungsverlauf</h3>", "<h3>Verordnungen</h3>", "<h3>Dokumente</h3>", "<h3>Zusammenfassungen"} {
		if strings.Contains(html, clinical) {
			t.Errorf("klinischer Abschnitt sichtbar: %s", clinical)
		}
	}
	if !strings.Contains(html, "<h3>Termine</h3>") || !strings.Contains(html, "Stammdaten bearbeiten") {
		t.Error("Termine oder Stammdaten fehlen für Empfang")
	}
	if strings.Contains(html, `href="/wissen"`) || strings.Contains(html, `href="/befunde"`) {
		t.Error("Navigation zeigt klinische Bereiche")
	}
	if r, _ := post(reception, ts.URL+"/patient/1", url.Values{"name": {"Empfangs Test 2"}}); r.StatusCode != http.StatusSeeOther {
		t.Errorf("Empfang kann Stammdaten nicht speichern: %d", r.StatusCode)
	}
	if r, _ := post(reception, ts.URL+"/patient/1/befund", url.Values{}); r.StatusCode != http.StatusNotFound {
		t.Errorf("Empfang kann einen Befund anlegen: %d", r.StatusCode)
	}
	if r, _ := post(reception, ts.URL+"/patienten/import", url.Values{}); r.StatusCode != http.StatusNotFound {
		t.Errorf("Empfang kann Befunde importieren: %d", r.StatusCode)
	}

	// Die Verwaltung zeigt die Rolle an.
	if _, list := body(t, admin, ts.URL+"/admin/benutzer"); !strings.Contains(list, "Empfang/Assistenz") {
		t.Error("Rolle fehlt in der Benutzerliste")
	}
}

// TestRoleNormalisation: ein unbekannter Rollenwert wird zu „user“, nicht zu einer
// neuen Rolle.
func TestRoleNormalisation(t *testing.T) {
	t.Parallel()
	ts, admin := newServer(t)
	login(t, admin, ts.URL)
	if r, _ := post(admin, ts.URL+"/admin/benutzer", url.Values{"username": {"fremd"}, "role": {"root"}, "password": {"fremd-geheim-1"}}); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("anlegen: %d", r.StatusCode)
	}
	fremd := loginAs(t, ts.URL, "fremd", "fremd-geheim-1")
	if code, _ := body(t, fremd, ts.URL+"/wissen"); code != http.StatusOK {
		t.Errorf("unbekannte Rolle verhält sich nicht wie ein Benutzer: %d", code)
	}
}

// TestEditorRole: 4. Rolle „editor“ (Redaktion / Praxis-Organisation) pflegt die
// Wissensbasis, sieht die vollständige Patientenliste (Stammdaten/Archiv, ohne Export)
// und darf Website-Hinweise & Öffnungszeiten veröffentlichen. Klinische Inhalte,
// Kalender, Abrechnung und die übrige Verwaltung bleiben gesperrt (404).
func TestEditorRole(t *testing.T) {
	t.Parallel()
	ts, admin, srv := newServerPair(t, nil)
	login(t, admin, ts.URL)

	// Ausgangsdaten: Patient + veröffentlichte Website-Startseite.
	if r, _ := post(admin, ts.URL+"/patienten", url.Values{"name": {"Redaktions Test"}}); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Patient anlegen: %d", r.StatusCode)
	}
	if r, _ := post(admin, ts.URL+"/admin/website?seite=start", url.Values{
		"titel": {"Willkommen"}, "inhalt": {"Praxistext"}, "aktion": {"veroeffentlichen"},
	}); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Startseite veröffentlichen: %d", r.StatusCode)
	}

	r, err := post(admin, ts.URL+"/admin/benutzer", url.Values{
		"username": {"redaktion"}, "display_name": {"Redaktion"}, "role": {"editor"},
		"password": {"redaktion-geheim-1"},
	})
	if err != nil || !strings.HasPrefix(r.Header.Get("Location"), "/admin/benutzer/") {
		t.Fatalf("Redaktion anlegen: %v %v", err, r.Header.Get("Location"))
	}
	editor := loginAs(t, ts.URL, "redaktion", "redaktion-geheim-1")

	// Startseite leitet auf /wissen um.
	if code, _ := body(t, editor, ts.URL+"/"); code != http.StatusSeeOther {
		t.Errorf("Übersicht für Redaktion: %d, erwartet 303", code)
	}
	for _, p := range []string{"/wissen", "/eintrag/1", "/admin", "/admin/patienten", "/admin/website/aktuelles", "/patient/1", "/konto", "/hinweise"} {
		if code, _ := body(t, editor, ts.URL+p); code != http.StatusOK {
			t.Errorf("Redaktion darf %s nicht öffnen: %d", p, code)
		}
	}
	for _, p := range []string{
		"/befunde", "/befund/1", "/kalender", "/termine", "/handouts", "/abrechnung", "/recall",
		"/admin/benutzer", "/admin/team", "/admin/tarife", "/admin/backup", "/admin/website",
		"/admin/protokoll", "/admin/einstellungen", "/admin/patient/1/export",
	} {
		if code, _ := body(t, editor, ts.URL+p); code != http.StatusNotFound {
			t.Errorf("Redaktion sieht %s: %d, erwartet 404", p, code)
		}
	}

	// Teil-Admin zeigt nur die freigegebenen Bereiche.
	_, adminHTML := body(t, editor, ts.URL+"/admin")
	if !strings.Contains(adminHTML, "/admin/patienten") || !strings.Contains(adminHTML, "/admin/website/aktuelles") {
		t.Error("Redaktion-Admin fehlen freigegebene Karten")
	}
	for _, forbidden := range []string{"/admin/benutzer", "/admin/backup", "/admin/team", "/admin/tarife", "/admin/protokoll"} {
		if strings.Contains(adminHTML, forbidden) {
			t.Errorf("Redaktion-Admin zeigt gesperrten Link: %s", forbidden)
		}
	}

	// Vollständige Patientenliste ohne klinischen Export.
	_, patListHTML := body(t, editor, ts.URL+"/admin/patienten")
	if !strings.Contains(patListHTML, "Redaktions Test") {
		t.Error("Patient fehlt in /admin/patienten für Redaktion")
	}
	if strings.Contains(patListHTML, "/export") {
		t.Error("Export-Link darf für Redaktion nicht sichtbar sein")
	}

	// Patientenseite: nur Stammdaten, weder klinische Abschnitte noch Termine.
	_, patHTML := body(t, editor, ts.URL+"/patient/1")
	for _, hidden := range []string{"<h3>Befunde</h3>", "<h3>Behandlungsverlauf</h3>", "<h3>Verordnungen</h3>", "<h3>Termine</h3>"} {
		if strings.Contains(patHTML, hidden) {
			t.Errorf("Patientenseite zeigt für Redaktion verbotenen Abschnitt: %s", hidden)
		}
	}
	if r, _ := post(editor, ts.URL+"/patient/1", url.Values{"name": {"Redaktions Test Neu"}}); r.StatusCode != http.StatusSeeOther {
		t.Errorf("Redaktion kann Stammdaten nicht speichern: %d", r.StatusCode)
	}
	if r, _ := post(editor, ts.URL+"/patient/1/befund", url.Values{}); r.StatusCode != http.StatusNotFound {
		t.Errorf("Redaktion darf keinen Befund anlegen: %d", r.StatusCode)
	}

	// Website-Schnellmeldung (Betriebsurlaub) & Öffnungszeiten pushen und öffentlich prüfen.
	if r, _ := post(editor, ts.URL+"/admin/website/aktuelles", url.Values{
		"kind":           {"vacation"},
		"title":          {"Betriebsurlaub Weihnachten"},
		"body":           {"Die Praxis bleibt vom 24.12. bis 02.01. geschlossen."},
		"also_aktuelles": {"1"},
	}); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Website-Meldung veröffentlichen: %d", r.StatusCode)
	}
	if r, _ := post(editor, ts.URL+"/admin/website/aktuelles/oeffnungszeiten", url.Values{
		"opening_hours": {"Mo–Do 08:00–18:00\nFr 08:00–13:00"},
	}); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Öffnungszeiten speichern: %d", r.StatusCode)
	}

	pub := site.Handler(srv.st, srv.siteOptions())
	rec := httptest.NewRecorder()
	pub.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("öffentliche Startseite: %d", rec.Code)
	}
	pubHTML := rec.Body.String()
	if !strings.Contains(pubHTML, "site-notice") || !strings.Contains(pubHTML, "Betriebsurlaub Weihnachten") {
		t.Error("veröffentlichtes Hinweisbanner fehlt auf der öffentlichen Website")
	}
	if !strings.Contains(pubHTML, "site-hours") || !strings.Contains(pubHTML, "Mo–Do 08:00–18:00") {
		t.Error("veröffentlichte Öffnungszeiten fehlen auf der öffentlichen Website")
	}
	// „Aktuelles“-Seite wurde ebenfalls befüllt und veröffentlicht.
	recNews := httptest.NewRecorder()
	pub.ServeHTTP(recNews, httptest.NewRequest(http.MethodGet, "/aktuelles", nil))
	if recNews.Code != http.StatusOK || !strings.Contains(recNews.Body.String(), "Betriebsurlaub Weihnachten") {
		t.Errorf("Aktuelles-Seite: Status %d, Inhalt fehlt", recNews.Code)
	}

	// Hinweis wieder zurückziehen → verschwindet sofort.
	if r, _ := post(editor, ts.URL+"/admin/website/aktuelles", url.Values{"aktion": {"zurueckziehen"}}); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Hinweis zurückziehen: %d", r.StatusCode)
	}
	recAfter := httptest.NewRecorder()
	pub.ServeHTTP(recAfter, httptest.NewRequest(http.MethodGet, "/", nil))
	if strings.Contains(recAfter.Body.String(), "Betriebsurlaub Weihnachten") {
		t.Error("zurückgezogener Hinweis erscheint weiterhin auf der Website")
	}
}
