package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"forge.gpl-nas.de/physiobase/internal/config"
)

// TestRetentionBlocksPatientDeletion prüft die Aufbewahrungssperre nach
// § 630f Abs. 3 BGB im Web-Pfad: Löschen wird abgelehnt, die Ausnahme nur mit
// Begründung akzeptiert und protokolliert.
func TestRetentionBlocksPatientDeletion(t *testing.T) {
	ts, client := newServerCfg(t, func(c *config.Config) { c.RetentionYears = 10 })
	login(t, client, ts.URL)
	resp0 := doPost(t, client, ts.URL+"/patienten", url.Values{"name": {"Aufbewahrungspat"}})
	resp0.Body.Close()

	// Eine Behandlung vor drei Jahren -> Frist läuft noch.
	past := time.Now().AddDate(-3, 0, 0).Format("2006-01-02")
	resp1 := doPost(t, client, ts.URL+"/patient/1/verlauf", url.Values{"date": {past}, "note": {"KG"}})
	resp1.Body.Close()

	// Ohne Ausnahme: Löschung wird verweigert.
	resp := doPost(t, client, ts.URL+"/patient/1/loeschen", url.Values{})
	bodyText := readBody(resp)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("Löschung ohne Ausnahme: Status %d, erwartet 409", resp.StatusCode)
	}
	for _, want := range []string{"630f", "Aufbewahrung", "Löschung nicht möglich"} {
		if !strings.Contains(bodyText, want) {
			t.Errorf("Sperrseite enthält %q nicht", want)
		}
	}

	// Ausnahme ohne Begründung: weiterhin gesperrt.
	noReason := doPost(t, client, ts.URL+"/patient/1/loeschen", url.Values{"override": {"1"}})
	noReason.Body.Close()
	if noReason.StatusCode != http.StatusConflict {
		t.Fatalf("Ausnahme ohne Grund: Status %d", noReason.StatusCode)
	}

	// Ausnahme mit Begründung: Löschung erfolgt und wird protokolliert.
	resp = doPost(t, client, ts.URL+"/patient/1/loeschen", url.Values{
		"override": {"1"}, "deletion_reason": {"wirksames Löschverlangen nach Art. 17 DSGVO"},
		"confirm_override": {"1"},
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("Ausnahme mit Grund: Status %d", resp.StatusCode)
	}
	_, logPage := body(t, client, ts.URL+"/admin/protokoll")
	if !strings.Contains(logPage, "vorzeitig gelöscht") {
		t.Error("vorzeitige Löschung wurde nicht als Ausnahme protokolliert")
	}
	if !strings.Contains(logPage, "Löschverlangen") {
		t.Error("Löschgrund fehlt im Protokoll")
	}
}

// TestPatientAccessIsAudited prüft, dass das Öffnen einer Akte protokolliert wird.
func TestPatientAccessIsAudited(t *testing.T) {
	ts, client := newServerCfg(t, nil)
	login(t, client, ts.URL)
	rp := doPost(t, client, ts.URL+"/patienten", url.Values{"name": {"Zugriffsprotokoll"}})
	rp.Body.Close()
	body(t, client, ts.URL+"/patient/1")

	_, logPage := body(t, client, ts.URL+"/admin/protokoll")
	if !strings.Contains(logPage, "Zugriff") {
		t.Error("Lesezugriff wurde nicht protokolliert")
	}
	if !strings.Contains(logPage, "Patientenakte geöffnet") {
		t.Error("Zugriffsdetail fehlt")
	}
}

// TestBefundRevisionIsVisible prüft den Web-Pfad der Revisionssicherung:
// Nach dem Speichern ist die frühere Fassung abrufbar.
func TestBefundRevisionIsVisible(t *testing.T) {
	ts, client := newServerCfg(t, nil)
	login(t, client, ts.URL)
	post(client, ts.URL+"/patienten", url.Values{"name": {"Revisionspat"}})

	r := doPost(t, client, ts.URL+"/patient/1/befund", url.Values{
		"date": {"2026-01-10"}, "title": {"Erstbefund"},
	})
	r.Body.Close()
	if r.StatusCode != http.StatusSeeOther {
		t.Fatalf("befund anlegen: %d", r.StatusCode)
	}

	// Zweites Speichern mit geändertem Titel erzeugt eine Revision.
	r2 := doPost(t, client, ts.URL+"/befund/1", url.Values{
		"date": {"2026-01-10"}, "title": {"Erstbefund korrigiert"},
		"change_reason": {"Titel korrigiert"},
	})
	r2.Body.Close()
	if r2.StatusCode != http.StatusSeeOther {
		t.Fatalf("befund speichern: %d", r2.StatusCode)
	}

	code, page := body(t, client, ts.URL+"/befund/1")
	if code != http.StatusOK {
		t.Fatalf("befundseite: %d", code)
	}
	for _, want := range []string{"Frühere Fassungen", "Revision 1", "Titel korrigiert"} {
		if !strings.Contains(page, want) {
			t.Errorf("befundseite enthält %q nicht", want)
		}
	}

	code, revPage := body(t, client, ts.URL+"/befund/1/version/1")
	if code != http.StatusOK {
		t.Fatalf("revisionsseite: %d", code)
	}
	if !strings.Contains(revPage, "Frühere Fassung") || !strings.Contains(revPage, "Erstbefund") {
		t.Error("Revisionsseite zeigt den alten Inhalt nicht")
	}
}
