package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"forge.gpl-nas.de/physiobase/internal/config"
)

// TestRetentionOverrideRequiresAdmin prüft den P0-Befund: Die Ausnahme bei der
// vorzeitigen Löschung muss serverseitig auf Admins beschränkt sein. Ein
// normales Konto darf sie auch dann nicht nutzen, wenn es das Formular selbst
// nachbaut.
func TestRetentionOverrideRequiresAdmin(t *testing.T) {
	ts, client := newServerCfg(t, func(c *config.Config) { c.RetentionYears = 10 })
	login(t, client, ts.URL)
	post(client, ts.URL+"/patienten", url.Values{"name": {"Opferpat"}})
	past := time.Now().AddDate(-2, 0, 0).Format("2006-01-02")
	r1 := doPost(t, client, ts.URL+"/patient/1/verlauf", url.Values{"date": {past}, "note": {"KG"}})
	r1.Body.Close()

	// Zweites Konto als normaler Benutzer anlegen.
	r2 := doPost(t, client, ts.URL+"/admin/benutzer", url.Values{
		"username": {"therapeut"}, "display_name": {"Therapeut"}, "role": {"user"},
		"password": {"geheim1234"}, "password2": {"geheim1234"},
	})
	r2.Body.Close()

	// Als normaler Benutzer anmelden (eigener Client, eigene Sitzung).
	userClient := loginAs(t, ts.URL, "therapeut", "geheim1234")

	// Der Benutzer versucht die Ausnahme mit selbstgebautem Formular.
	resp := doPost(t, userClient, ts.URL+"/patient/1/loeschen", url.Values{
		"override":         {"1"},
		"deletion_reason":  {"ich möchte das trotzdem"},
		"confirm_override": {"1"},
	})
	text := readBody(resp)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("Nicht-Admin konnte vorzeitig löschen: Status %d", resp.StatusCode)
	}
	if !strings.Contains(text, "630f") {
		t.Error("Sperrseite wurde nicht angezeigt")
	}
	// Der Patient muss noch existieren.
	if code, _ := body(t, userClient, ts.URL+"/patient/1"); code != http.StatusOK {
		t.Errorf("Patient wurde trotz fehlender Berechtigung gelöscht: %d", code)
	}
}

// TestDeletionAndAuditAreAtomic prüft, dass Löschung und Protokolleintrag
// gemeinsam geschrieben werden: nach dem Löschen existiert der Eintrag.
func TestDeletionAndAuditAreAtomic(t *testing.T) {
	ts, client := newServerCfg(t, nil)
	login(t, client, ts.URL)
	post(client, ts.URL+"/patienten", url.Values{"name": {"Atomikpat"}})
	r := doPost(t, client, ts.URL+"/patient/1/befund", url.Values{"date": {"2026-01-10"}, "title": {"Befund"}})
	r.Body.Close()

	del := doPost(t, client, ts.URL+"/befund/1/loeschen", url.Values{})
	del.Body.Close()
	if del.StatusCode != http.StatusSeeOther {
		t.Fatalf("befund löschen: %d", del.StatusCode)
	}

	_, logPage := body(t, client, ts.URL+"/admin/protokoll")
	if !strings.Contains(logPage, "Befund gelöscht") {
		t.Error("Löschung ohne Protokolleintrag")
	}
	// Und der Eintrag nennt den Benutzer.
	if !strings.Contains(logPage, "admin") {
		t.Error("Protokolleintrag ohne Benutzer")
	}
}

// TestRetentionCoversAllClinicalData prüft den P0-Befund: Der Löschschutz gilt
// nicht nur für Patienten und Befunde, sondern auch für Behandlungsverlauf und
// Dokumente.
func TestRetentionCoversAllClinicalData(t *testing.T) {
	ts, client := newServerCfg(t, func(c *config.Config) { c.RetentionYears = 10 })
	login(t, client, ts.URL)
	post(client, ts.URL+"/patienten", url.Values{"name": {"Schutzpat"}})
	past := time.Now().AddDate(-2, 0, 0).Format("2006-01-02")

	// Behandlungsverlauf anlegen und Löschen versuchen.
	r := doPost(t, client, ts.URL+"/patient/1/verlauf", url.Values{"date": {past}, "note": {"KG"}})
	r.Body.Close()
	del := doPost(t, client, ts.URL+"/verlauf/1/loeschen", url.Values{})
	bodyText := readBody(del)
	if del.StatusCode != http.StatusConflict {
		t.Errorf("Behandlungseintrag wurde vor Fristablauf gelöscht: Status %d", del.StatusCode)
	}
	if !strings.Contains(bodyText, "630f") {
		t.Error("Sperrseite für Behandlungseintrag fehlt")
	}
}

// TestRetentionCoversTestsAndHandouts prüft die P0-Lücke aus dem Assurance
// Report: Testergebnisse und patientengebundene Handouts sind Teil der
// Patientenakte und müssen vor dem Löschen gegen die Aufbewahrungsfrist geprüft
// werden.
func TestRetentionCoversTestsAndHandouts(t *testing.T) {
	ts, client := newServerCfg(t, func(c *config.Config) { c.RetentionYears = 10 })
	login(t, client, ts.URL)
	post(client, ts.URL+"/patienten", url.Values{"name": {"Aktenschutz"}})
	// Bewusst KEIN Behandlungsverlauf: sonst entsteht die Frist daraus und der
	// Test würde auch dann bestehen, wenn Testergebnisse nicht zählen.

	// Ein Test am Patienten (Eintrag 1 ist ein mitgelieferter Test).
	link := doPost(t, client, ts.URL+"/patient/1/test/1", url.Values{})
	link.Body.Close()

	// Testergebnisse entfernen: muss an der Aufbewahrungsfrist scheitern.
	del := doPost(t, client, ts.URL+"/patient/1/test/1/entfernen", url.Values{})
	bodyText := readBody(del)
	if del.StatusCode != http.StatusConflict {
		t.Errorf("Testergebnisse wurden trotz Frist gelöscht: Status %d", del.StatusCode)
	}
	if !strings.Contains(bodyText, "630f") {
		t.Error("Sperrseite für Testergebnisse fehlt")
	}
}

// TestRetentionCoversHandouts prüft patientengebundene Handouts isoliert, ohne
// andere Datensätze, die die Aufbewahrungsfrist bereits begründen würden.
func TestRetentionCoversHandouts(t *testing.T) {
	ts, client := newServerCfg(t, func(c *config.Config) { c.RetentionYears = 10 })
	login(t, client, ts.URL)
	post(client, ts.URL+"/patienten", url.Values{"name": {"Handoutschutz"}})

	// Handout für den Patienten anlegen: nur über die Patientenseite wird es an
	// die Akte gebunden (/handouts legt patientenlose Handouts an).
	mk := doPost(t, client, ts.URL+"/patient/1/handout", url.Values{"title": {"Übungsplan"}})
	mk.Body.Close()
	loc := mk.Header.Get("Location")
	if mk.StatusCode != http.StatusSeeOther || !strings.HasPrefix(loc, "/handout/") {
		t.Fatalf("Handout anlegen: Status %d, Location %q", mk.StatusCode, loc)
	}

	del := doPost(t, client, ts.URL+loc+"/loeschen", url.Values{})
	bodyText := readBody(del)
	if del.StatusCode != http.StatusConflict {
		t.Errorf("Handout wurde trotz Frist gelöscht: Status %d", del.StatusCode)
	}
	if !strings.Contains(bodyText, "630f") {
		t.Error("Sperrseite für Handouts fehlt")
	}
	// Und es muss noch da sein.
	if code, page := body(t, client, ts.URL+"/handouts"); code != http.StatusOK || !strings.Contains(page, "Übungsplan") {
		t.Error("Handout wurde entfernt")
	}
}
