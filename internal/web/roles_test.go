package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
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
	for _, p := range []string{"/wissen", "/befunde", "/handouts", "/admin", "/admin/benutzer", "/befund/1"} {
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
