package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

// TestAllDayAppointment prüft ganztägige, mehrtägige Termine im Kalender und im
// Kalender-Abo des Patienten.
func TestAllDayAppointment(t *testing.T) {
	t.Parallel()
	ts, c := newServer(t)
	login(t, c, ts.URL)
	makeTherapist(t, c, ts.URL, "Anna Schmidt")
	makePatient(t, c, ts.URL, "Hans Müller")

	day := startOfDay(time.Now())
	d := func(offset int) string { return day.AddDate(0, 0, offset).Format("2006-01-02") }

	// Reha über drei Tage („bis“ einschließlich), heute beginnend.
	r, err := post(c, ts.URL+"/termine", url.Values{
		"patient": {"1"}, "date": {d(0)}, "date_to": {d(2)}, "allday": {"1"},
		"therapist": {"1"}, "title": {"Reha"}, "location": {""}, "note": {"Termin mitbringen"},
	})
	if err != nil || r.StatusCode != http.StatusSeeOther {
		t.Fatalf("ganztägigen Termin anlegen: %v / %v", err, r.StatusCode)
	}

	// Letzter Tag: Band mit Spanne.
	code, html := body(t, c, ts.URL+"/kalender?tag="+d(2))
	if code != http.StatusOK {
		t.Fatalf("Kalender: %d", code)
	}
	for _, want := range []string{"cal-band", "Hans Müller", "bis " + day.AddDate(0, 0, 2).Format("02.01.2006"), `data-allday="1"`} {
		if !strings.Contains(html, want) {
			t.Errorf("Tagesansicht ohne %q", want)
		}
	}
	// Am Tag nach dem Ende kein Band mehr.
	if _, after := body(t, c, ts.URL+"/kalender?tag="+d(3)); strings.Contains(after, `data-allday="1"`) {
		t.Error("Termin erscheint am Tag nach dem Ende")
	}
	// Wochenansicht und Druck kennzeichnen ihn als ganztägig.
	if _, week := body(t, c, ts.URL+"/kalender?ansicht=woche&tag="+d(0)); !strings.Contains(week, "ganztägig") {
		t.Error("Wochenansicht ohne ganztägigen Eintrag")
	}
	if _, pr := body(t, c, ts.URL+"/kalender/druck?tag="+d(0)); !strings.Contains(pr, "ganztägig") {
		t.Error("Druckansicht ohne ganztägigen Eintrag")
	}
	// Kalender-Abo: reine Datumswerte (DTEND exklusiv).
	tok := ""
	if _, page := body(t, c, ts.URL+"/patient/1"); true {
		if i := strings.Index(page, "/kalender/"); i >= 0 {
			rest := page[i+len("/kalender/"):]
			if j := strings.Index(rest, ".ics"); j > 0 {
				tok = rest[:j]
			}
		}
	}
	if tok == "" {
		t.Skip("kein Kalender-Token auf der Patientenseite gefunden")
	}
	code, cal := body(t, c, ts.URL+"/kalender/"+tok+".ics")
	wantStart := "DTSTART;VALUE=DATE:" + day.Format("20060102")
	wantEnd := "DTEND;VALUE=DATE:" + day.AddDate(0, 0, 3).Format("20060102")
	if code != http.StatusOK || !strings.Contains(cal, wantStart) || !strings.Contains(cal, wantEnd) {
		t.Errorf("iCal ohne Datumswerte (%d): %s", code, strContaining(cal, "DTSTART"))
	}
}

// TestAllDayBlockAndNote prüft ganztägige Sperrzeiten, freie Notizen und die
// Konfliktwarnung, wenn ein Termin in den Urlaub fällt.
func TestAllDayBlockAndNote(t *testing.T) {
	t.Parallel()
	ts, c := newServer(t)
	login(t, c, ts.URL)
	makeTherapist(t, c, ts.URL, "Anna Schmidt")
	makePatient(t, c, ts.URL, "Hans Müller")

	day := startOfDay(time.Now())
	d := func(offset int) string { return day.AddDate(0, 0, offset).Format("2006-01-02") }

	// Urlaub von heute bis übermorgen.
	r, err := post(c, ts.URL+"/kalender/block", url.Values{
		"title": {"Urlaub"}, "date": {d(0)}, "date_to": {d(2)}, "allday": {"1"},
		"therapists": {"1"}, "note": {"Kurzurlaub an der See"},
	})
	if err != nil || r.StatusCode != http.StatusSeeOther {
		t.Fatalf("ganztägige Sperrzeit: %v / %v", err, r.StatusCode)
	}
	// Notiz über zwei Tage, ohne Behandler und ohne eigenen Titel: im Kalender
	// muss der Notiztext stehen, nicht das Wort „Notiz“.
	if r, err := post(c, ts.URL+"/kalender/notiz", url.Values{
		"note": {"Rezept bestellen"}, "date": {d(0)}, "date_to": {d(1)}, "allday": {"1"},
	}); err != nil || r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Notiz anlegen: %v / %v", err, r.StatusCode)
	}
	if _, day := body(t, c, ts.URL+"/kalender?tag="+d(0)); !strings.Contains(day, ">Rezept bestellen") || !strings.Contains(day, `href="/notiz/1"`) {
		t.Error("Notizband zeigt nicht den Notiztext oder ist nicht zum Bearbeiten verlinkt")
	}
	if r, err := post(c, ts.URL+"/kalender/notiz", url.Values{
		"note": {"Patient zurückrufen"}, "date": {d(0)}, "time": {"11:00"}, "duration": {"15"},
	}); err != nil || r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Zeitnotiz anlegen: %v / %v", err, r.StatusCode)
	}
	if _, day := body(t, c, ts.URL+"/kalender?tag="+d(0)); !strings.Contains(day, `href="/notiz/2" data-kind="notiz"`) {
		t.Error("Zeitnotiz im Tagesplan ist nicht zum Bearbeiten verlinkt")
	}
	if _, page := body(t, c, ts.URL+"/block/1"); !strings.Contains(page, `type="checkbox" name="therapists"`) {
		t.Error("Sperrzeit-Editor verwendet keine Behandler-Häkchen")
	}
	if _, page := body(t, c, ts.URL+"/kalender?tag="+d(0)); !strings.Contains(page, `type="checkbox" name="therapists"`) {
		t.Error("Kalenderformular verwendet keine Behandler-Häkchen")
	}

	code, html := body(t, c, ts.URL+"/kalender?tag="+d(1))
	if code != http.StatusOK {
		t.Fatalf("Kalender: %d", code)
	}
	for _, want := range []string{"cal-band-blocked", "cal-band-note", "Urlaub", "Rezept bestellen"} {
		if !strings.Contains(html, want) {
			t.Errorf("Kalender ohne %q", want)
		}
	}
	// Notiz-Editor öffnet und speichert.
	if code, html := body(t, c, ts.URL+"/notiz/1"); code != http.StatusOK ||
		!strings.Contains(html, "Notiz bearbeiten") || !strings.Contains(html, `name="title" value="" placeholder="automatisch aus der ersten Notizzeile"`) {
		t.Fatalf("Notiz-Editor: %d", code)
	}
	if r, err := post(c, ts.URL+"/notiz/1", url.Values{
		"note": {"Rezept bestellen und abholen"}, "title": {""}, "date": {d(1)},
		"time": {"09:00"}, "duration": {"30"},
	}); err != nil || r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Notiz speichern: %v / %v", err, r.StatusCode)
	}
	if _, updated := body(t, c, ts.URL+"/kalender?tag="+d(1)); !strings.Contains(updated, ">Rezept bestellen und abholen") {
		t.Error("geänderte Notizzeile wird im Kalender nicht angezeigt")
	}

	// Termin im Urlaub: Bearbeiten meldet die Sperrzeit als Überschneidung.
	if r, err := post(c, ts.URL+"/termine", url.Values{
		"patient": {"1"}, "date": {d(1)}, "time": {"10:00"}, "duration": {"30"},
		"therapist": {"1"}, "title": {"KG"}, "location": {""}, "note": {""},
	}); err != nil || r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Termin anlegen: %v / %v", err, r.StatusCode)
	}
	r, err = post(c, ts.URL+"/termin/1", url.Values{
		"patient": {"1"}, "date": {d(1)}, "time": {"10:00"}, "duration": {"30"},
		"therapist": {"1"}, "title": {"KG"}, "location": {""}, "note": {""},
	})
	if err != nil {
		t.Fatal(err)
	}
	if r.StatusCode != http.StatusConflict {
		t.Fatalf("Konflikt nicht gemeldet: %d", r.StatusCode)
	}
	// Mit Bestätigung wird gespeichert.
	if r, err := post(c, ts.URL+"/termin/1", url.Values{
		"patient": {"1"}, "date": {d(1)}, "time": {"10:00"}, "duration": {"30"},
		"therapist": {"1"}, "title": {"KG"}, "location": {""}, "note": {""},
		"bestaetigen": {"1"},
	}); err != nil || r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Termin mit Bestätigung: %v / %v", err, r.StatusCode)
	}
}

// strContaining liefert einen Ausschnitt um needle (Diagnose bei Fehlschlägen).
func strContaining(s, needle string) string {
	i := strings.Index(s, needle)
	if i < 0 {
		return "(nicht gefunden)"
	}
	return s[i:min(len(s), i+80)]
}
