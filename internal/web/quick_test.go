package web

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// TestQuickDialog prüft den Schnell-Anlage-Dialog: Datenquelle, Vorhandensein
// im Layout (jede Seite) und dass die Formulare an die bestehenden Endpunkte gehen.
func TestQuickDialog(t *testing.T) {
	t.Parallel()
	ts, c := newServer(t)
	login(t, c, ts.URL)
	makeTherapist(t, c, ts.URL, "Anna Schmidt")
	makePatient(t, c, ts.URL, "Hans Müller")

	// /api/quick liefert Patienten, Behandler und Vorgaben.
	code, raw := body(t, c, ts.URL+"/api/quick")
	if code != http.StatusOK {
		t.Fatalf("/api/quick: %d", code)
	}
	var data struct {
		Patients []struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"patients"`
		Therapists []struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"therapists"`
		Defaults struct {
			Date     string `json:"date"`
			Time     string `json:"time"`
			Duration int    `json:"duration"`
			Type     string `json:"type"`
		} `json:"defaults"`
	}
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		t.Fatalf("JSON: %v (%s)", err, raw)
	}
	if len(data.Patients) != 1 || data.Patients[0].Name != "Hans Müller" {
		t.Errorf("Patienten: %+v", data.Patients)
	}
	if len(data.Therapists) != 1 || data.Therapists[0].Name != "Anna Schmidt" {
		t.Errorf("Behandler: %+v", data.Therapists)
	}
	if len(data.Defaults.Date) != 10 || data.Defaults.Duration < 5 {
		t.Errorf("Vorgaben: %+v", data.Defaults)
	}

	// Der Dialog steckt im Layout, also auf jeder Seite – hier die Übersicht.
	_, dash := body(t, c, ts.URL+"/")
	for _, want := range []string{
		`id="quick"`, `data-quick-pane="termin"`, `data-quick-pane="block"`,
		`data-quick-pane="notiz"`, `action="/termine"`, `action="/kalender/block"`,
		`action="/kalender/notiz"`, `data-quick="termin"`,
	} {
		if !strings.Contains(dash, want) {
			t.Errorf("Übersicht ohne %q", want)
		}
	}
	// Auch auf einer Patientenseite verfügbar.
	if _, page := body(t, c, ts.URL+"/patient/1"); !strings.Contains(page, `id="quick"`) {
		t.Error("Patientenseite ohne Schnell-Dialog")
	}
	// Kalenderkopf: „+ Termin“ öffnet den Dialog mit dem aufgerufenen Tag – auch in
	// der Wochenansicht, wo es kein Raster-Menü gibt (dort springt die Ansicht
	// sonst auf den Montag).
	for _, view := range []string{"tag", "woche"} {
		_, cal := body(t, c, ts.URL+"/kalender?tag=2026-05-06&ansicht="+view)
		if !strings.Contains(cal, `data-quick="termin" data-quick-date="2026-05-06"`) {
			t.Errorf("Kalenderkopf (%s) ohne Schnell-Anlage mit dem aufgerufenen Tag", view)
		}
	}
}

// TestQuickDialogCreates legt über die Dialog-Formulare an: Termin, Sperrzeit und
// Notiz gehen an dieselben Endpunkte wie die Formulare der Terminseite.
func TestQuickDialogCreates(t *testing.T) {
	t.Parallel()
	ts, c := newServer(t)
	login(t, c, ts.URL)
	makeTherapist(t, c, ts.URL, "Anna Schmidt")
	makePatient(t, c, ts.URL, "Hans Müller")

	// Termin wie im Dialog (eine Zeile der Sammel-Eingabe).
	r, err := post(c, ts.URL+"/termine", url.Values{
		"t.appt.n": {"1"}, "back": {"kalender"}, "patient": {"1"},
		"t.appt.0.date": {"2026-05-04"}, "t.appt.0.time": {"09:30"}, "t.appt.0.duration": {"45"},
		"t.appt.0.therapist": {"1"}, "t.appt.0.title": {"KG"},
	})
	if err != nil || r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Termin: %v / %v", err, r.StatusCode)
	}
	// Ganztägige Sperrzeit.
	if r, err := post(c, ts.URL+"/kalender/block", url.Values{
		"title": {"Urlaub"}, "date": {"2026-05-04"}, "date_to": {"2026-05-06"}, "allday": {"1"},
		"therapists": {"1"},
	}); err != nil || r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Sperrzeit: %v / %v", err, r.StatusCode)
	}
	// Notiz.
	if r, err := post(c, ts.URL+"/kalender/notiz", url.Values{
		"note": {"Rezept bestellen"}, "date": {"2026-05-04"}, "time": {"08:00"}, "duration": {"15"},
	}); err != nil || r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Notiz: %v / %v", err, r.StatusCode)
	}

	_, html := body(t, c, ts.URL+"/kalender?tag=2026-05-05")
	for _, want := range []string{"Urlaub", "Rezept bestellen"} {
		if !strings.Contains(html, want) {
			t.Errorf("Kalender ohne %q", want)
		}
	}
}
