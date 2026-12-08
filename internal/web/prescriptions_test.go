package web

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"forge.gpl-nas.de/physiobase/internal/config"
)

func TestPrescriptionWorkflowAndAppointmentCompletion(t *testing.T) {
	ts, client := newServerCfg(t, func(*config.Config) {})
	login(t, client, ts.URL)
	post(client, ts.URL+"/patienten", url.Values{"name": {"Rezept Testperson"}})

	form := url.Values{
		"kind": {"gkv"}, "prescription_date": {time.Now().Format("2006-01-02")}, "prescribed_units": {"6"},
		"prescription_fee": {"10,00"}, "doctor_name": {"Dr. Beispiel"}, "insurer_name": {"Musterkasse"},
		"diagnosis": {"Rückenschmerzen"}, "icd10": {"M54.5"}, "diagnosis_group": {"WS"},
		"measure_name": {"Krankengymnastik", "Wärmetherapie"}, "measure_code": {"20501", "21517"}, "measure_units": {"0", "0"},
		"measure_price": {"30,50", "6,00"}, "measure_copay": {"5,00", "1,00"}, "measure_source": {"GKV Anlage 2", "GKV Anlage 2"},
		"measure_valid_from": {"2026-01-01", "2026-01-01"}, "measure_id": {"0", "0"},
	}
	resp, _ := post(client, ts.URL+"/patient/1/rezept", form)
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/rezept/1" {
		t.Fatalf("create prescription: %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	code, rxPage := body(t, client, ts.URL+"/rezept/1")
	if code != 200 {
		t.Fatalf("prescription page: %d", code)
	}
	for _, text := range []string{"Verordnung #1", "Krankengymnastik", "GKV-Heilmittelverordnung", "6 Einheiten", "Behandlungsbeginn spätestens", "GKV-Tarifkatalog", "Allgemeine Krankengymnastik"} {
		if !strings.Contains(rxPage, text) {
			t.Errorf("prescription page missing %q", text)
		}
	}

	_, patientPage := body(t, client, ts.URL+"/patient/1?rezept=1")
	measureMatches := regexp.MustCompile(`name="measures" value="([0-9]+)" data-measure-choice`).FindAllStringSubmatch(patientPage, -1)
	if len(measureMatches) != 2 {
		t.Fatalf("expected two prescription measures in appointment form, got %d", len(measureMatches))
	}
	measureIDs := []string{measureMatches[0][1], measureMatches[1][1]}
	appointmentDate := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	appointmentForm := url.Values{
		"patient": {"1"}, "date": {appointmentDate}, "time": {"10:00"}, "duration": {"30"},
		"title": {"KG + Wärme"}, "prescription": {"1"}, "measures": measureIDs, "treatment_units": {"2"},
		"repeat": {"1"}, "back": {"patient"},
	}
	resp, _ = post(client, ts.URL+"/termine", appointmentForm)
	if resp.Header.Get("Location") != "/patient/1#termine" {
		t.Fatalf("create linked appointment: %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	_, appointmentEdit := body(t, client, ts.URL+"/termin/1")
	if !strings.Contains(appointmentEdit, `name="treatment_units" value="2"`) || !strings.Contains(appointmentEdit, `name="prescription"`) || !strings.Contains(appointmentEdit, `name="measures" value="`+measureIDs[0]+`" data-measure-choice checked`) || !strings.Contains(appointmentEdit, `name="measures" value="`+measureIDs[1]+`" data-measure-choice checked`) {
		t.Fatal("appointment editor did not preserve the prescription, measures, and units")
	}
	_, calendarEdit := body(t, client, ts.URL+"/kalender?tag="+appointmentDate+"&termin=1")
	if !strings.Contains(calendarEdit, `name="treatment_units" value="2"`) || !strings.Contains(calendarEdit, `name="prescription"`) || !strings.Contains(calendarEdit, `name="measures" value="`+measureIDs[0]+`" data-measure-choice checked`) || !strings.Contains(calendarEdit, `name="measures" value="`+measureIDs[1]+`" data-measure-choice checked`) {
		t.Fatal("calendar editor did not preserve the prescription, measures, and units")
	}
	resp, _ = post(client, ts.URL+"/termin/1/durchgefuehrt", url.Values{"complete": {"1"}})
	if resp.Header.Get("Location") != "/patient/1#termine" {
		t.Fatalf("complete appointment: %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	code, rxPage = body(t, client, ts.URL+"/rezept/1")
	if code != 200 || !strings.Contains(rxPage, "2 Einheiten") || !strings.Contains(rxPage, "4 Einheiten") {
		t.Fatalf("updated prescription counters missing: status=%d", code)
	}

	resp, _ = post(client, ts.URL+"/rezept/1/abschliessen", url.Values{})
	if !strings.HasPrefix(resp.Header.Get("Location"), "/rezept/1?fehler=") {
		t.Fatalf("closing without reason should be rejected: %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	resp, _ = post(client, ts.URL+"/rezept/1/abschliessen", url.Values{"closure_reason": {"Therapie beendet"}})
	if resp.Header.Get("Location") != "/rezept/1" {
		t.Fatalf("close prescription: %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	_, rxPage = body(t, client, ts.URL+"/rezept/1")
	if !strings.Contains(rxPage, "abgeschlossen am") || !strings.Contains(rxPage, "Therapie beendet") {
		t.Fatal("closed prescription details missing")
	}
}

func TestGKV2026TariffSnapshot(t *testing.T) {
	if gkvTariffValidFrom != "2026-01-01" || !strings.Contains(gkvTariffSource, "Anlage 2") {
		t.Fatalf("unexpected tariff metadata: %s %s", gkvTariffSource, gkvTariffValidFrom)
	}
	for _, want := range []gkvRate{{Code: "20501", PriceCents: 2963, CopayCents: 296}, {Code: "21201", PriceCents: 3559, CopayCents: 356}, {Code: "20708", PriceCents: 5883, CopayCents: 0}} {
		found := false
		for _, rate := range gkvRates2026 {
			if rate.Code == want.Code {
				found = rate.PriceCents == want.PriceCents && rate.CopayCents == want.CopayCents
				break
			}
		}
		if !found {
			t.Errorf("tariff entry %s not found or wrong: %+v", want.Code, want)
		}
	}
	for _, rate := range gkvRates2026 {
		if len(rate.Code) != 5 || rate.Code[0] != '2' || rate.Name == "" {
			t.Errorf("invalid physiotherapy tariff entry: %+v", rate)
		}
	}
}

func TestParseMoneyCents(t *testing.T) {
	for input, want := range map[string]int64{"32,50": 3250, "32.5": 3250, "1.234,56": 123456, "": 0} {
		got, err := parseMoneyCents(input)
		if err != nil || got != want {
			t.Errorf("parseMoneyCents(%q) = %d, %v; want %d", input, got, err, want)
		}
	}
	for _, input := range []string{"1,234", "-1", "abc", "1.2.3"} {
		if _, err := parseMoneyCents(input); err == nil {
			t.Errorf("parseMoneyCents(%q) should fail", input)
		}
	}
}

// TestBlankoPrescriptionHTTPRoundtrip prüft den Web-Pfad: Blankoverordnung
// ohne Einheiten anlegen, laden, Blanko-Kennzeichnung und Befundungsmaßnahmen
// müssen erhalten bleiben (Audit-Befund RX-01/RX-02/RX-03).
func TestBlankoPrescriptionHTTPRoundtrip(t *testing.T) {
	ts, client := newServerCfg(t, func(*config.Config) {})
	login(t, client, ts.URL)
	post(client, ts.URL+"/patienten", url.Values{"name": {"Blankopat"}})

	form := url.Values{
		"kind": {"gkv"}, "prescription_date": {time.Now().Format("2006-01-02")},
		"blanko": {"1"},
		// keine prescribed_units — bei Blanko erlaubt
		"insurer_name": {"Musterkasse"},
		"measure_name": {"Krankengymnastik"}, "measure_code": {"20501"},
		"measure_units": {"3"}, "measure_price": {"29,63"}, "measure_copay": {"2,96"},
		"measure_source": {"GKV Anlage 2"}, "measure_valid_from": {"2026-01-01"},
		"measure_id":                 {"0"},
		"diag_measure_name":          {"Physiotherapeutische Befundaufnahme", "Verlaufsbefund"},
		"diag_measure_code":          {"24001", "24002"},
		"diag_measure_units":         {"1", "1"},
		"diag_measure_price":         {"46,20", "32,40"},
		"diag_measure_copay":         {"4,62", "3,24"},
		"diag_measure_finding_notes": {"Erstbefund", "Abschlusskontrolle"},
		"diag_measure_source":        {"GKV Anlage 2", "GKV Anlage 2"},
		"diag_measure_valid_from":    {"2026-01-01", "2026-01-01"},
		"diag_measure_id":            {"0", "0"},
	}
	resp, _ := post(client, ts.URL+"/patient/1/rezept", form)
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/rezept/1" {
		t.Fatalf("blanko anlegen: %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}

	code, page := body(t, client, ts.URL+"/rezept/1")
	if code != http.StatusOK {
		t.Fatalf("rezeptseite: %d", code)
	}
	for _, want := range []string{
		"Blankoverordnung", "Physiotherapeutische Befundaufnahme", "Verlaufsbefund",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("rezeptseite enthält %q nicht", want)
		}
	}
}

// TestPrescriptionDeletionIsAudited prüft, dass das Löschen einer Verordnung
// im unveränderlichen Protokoll landet (Audit-Befund DI-03/DI-04).
func TestPrescriptionDeletionIsAudited(t *testing.T) {
	ts, client := newServerCfg(t, func(*config.Config) {})
	login(t, client, ts.URL)
	post(client, ts.URL+"/patienten", url.Values{"name": {"Protokollpat"}})
	post(client, ts.URL+"/patient/1/rezept", url.Values{
		"kind": {"gkv"}, "prescription_date": {time.Now().Format("2006-01-02")},
		"prescribed_units": {"6"}, "measure_name": {"Krankengymnastik"},
		"measure_units": {"6"}, "measure_price": {"29,63"}, "measure_id": {"0"},
	})

	if code, _ := body(t, client, ts.URL+"/admin/protokoll"); code != http.StatusOK {
		t.Fatalf("protokollseite: %d", code)
	}
	if resp, _ := post(client, ts.URL+"/admin/rezept/1/loeschen", url.Values{}); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("verordnung löschen: %d", resp.StatusCode)
	}
	_, page := body(t, client, ts.URL+"/admin/protokoll")
	for _, want := range []string{"Löschung", "Verordnung #1 gelöscht", "admin"} {
		if !strings.Contains(page, want) {
			t.Errorf("protokoll enthält %q nicht", want)
		}
	}
}

// TestPrescriptionProfessionsAndFreePrescription: Berufsgruppen werden im Admin
// freigeschaltet, erscheinen dann als Knöpfe, und die freie Verordnung kommt
// ohne Preise, Rezeptgebühr und GKV-Frist aus.
func TestPrescriptionProfessionsAndFreePrescription(t *testing.T) {
	t.Parallel()
	ts, client := newServer(t)
	login(t, client, ts.URL)
	post(client, ts.URL+"/patienten", url.Values{"name": {"Berufsgruppen Test"}})

	// Standard: nur Physio, daneben immer die freie Verordnung.
	_, page := body(t, client, ts.URL+"/patient/1")
	if !strings.Contains(page, `href="/patient/1/rezept/neu?profession=physiotherapy"`) ||
		!strings.Contains(page, `href="/patient/1/rezept/neu?kind=free"`) {
		t.Fatal("Physio- oder Freie-Verordnung-Knopf fehlt")
	}
	for _, unwanted := range []string{"profession=occupational-therapy", "profession=speech-language-pathology"} {
		if strings.Contains(page, unwanted) {
			t.Errorf("nicht freigegebene Berufsgruppe erscheint: %s", unwanted)
		}
	}

	// Ergo in den Einstellungen freischalten.
	if r, _ := post(client, ts.URL+"/admin/einstellungen", url.Values{
		"prof.physiotherapy": {"1"}, "prof.occupational-therapy": {"1"},
		"prof.speech-language-pathology": {"1"},
	}); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Einstellungen speichern: %d", r.StatusCode)
	}
	_, settings := body(t, client, ts.URL+"/admin/einstellungen")
	if !strings.Contains(settings, `name="prof.occupational-therapy" value="1" checked`) {
		t.Fatal("Haken für Ergo fehlt nach dem Speichern")
	}
	_, page = body(t, client, ts.URL+"/patient/1")
	if !strings.Contains(page, `href="/patient/1/rezept/neu?profession=occupational-therapy"`) {
		t.Fatal("Ergo-Knopf fehlt nach dem Freischalten")
	}

	// Kataloge je Berufsgruppe: Ergo und Logo ziehen Maßnahmen und Preise.
	_, ergoForm := body(t, client, ts.URL+"/patient/1/rezept/neu?profession=occupational-therapy")
	if !strings.Contains(ergoForm, "Motorisch-funktionelle Behandlung: Einzelbehandlung") || !strings.Contains(ergoForm, "59,27") {
		t.Error("Ergo-Tarifkatalog fehlt im Formular")
	}
	_, logoForm := body(t, client, ts.URL+"/patient/1/rezept/neu?profession=speech-language-pathology")
	if !strings.Contains(logoForm, "Einzel-Therapie, 45 Minuten") || !strings.Contains(logoForm, "76,06") {
		t.Error("Logo-Tarifkatalog fehlt im Formular")
	}

	// Ergo-Verordnung anlegen.
	date := time.Now().Format("2006-01-02")
	if r, _ := post(client, ts.URL+"/patient/1/rezept", url.Values{
		"kind": {"gkv"}, "profession": {"occupational-therapy"}, "prescription_date": {date},
		"prescribed_units": {"6"}, "prescription_fee": {"10,00"}, "diagnosis": {"Handverletzung"},
		"measure_name": {"Hausaufgabenanleitung"}, "measure_units": {"0"}, "measure_price": {"20,00"},
	}); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Ergo-Verordnung anlegen: %d", r.StatusCode)
	}
	if code, rx := body(t, client, ts.URL+"/rezept/1"); code != 200 || !strings.Contains(rx, "Ergo") || !strings.Contains(rx, "GKV-Heilmittelverordnung") {
		t.Fatalf("Ergo-Verordnung nicht sichtbar: %d", code)
	}

	// Freie Verordnung: keine Preise, keine Rezeptgebühr, keine GKV-Frist.
	if r, _ := post(client, ts.URL+"/patient/1/rezept", url.Values{
		"kind": {"free"}, "profession": {"occupational-therapy"}, "prescription_date": {date},
		"prescribed_units": {"0"}, "prescription_fee": {"10,00"},
		"measure_name": {"Beratung Alltagsanpassung"}, "measure_units": {"0"},
	}); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("freie Verordnung anlegen: %d", r.StatusCode)
	}
	code, free := body(t, client, ts.URL+"/rezept/2")
	if code != 200 || !strings.Contains(free, "Freie Verordnung") || !strings.Contains(free, "Beratung Alltagsanpassung") {
		t.Fatalf("freie Verordnung nicht sichtbar: %d", code)
	}
	for _, unwanted := range []string{"Behandlungsbeginn spätestens", "GKV-Angaben", "Rezeptgebühr"} {
		if strings.Contains(free, unwanted) {
			t.Errorf("freie Verordnung zeigt GKV-Angaben: %s", unwanted)
		}
	}
	_, form := body(t, client, ts.URL+"/patient/1/rezept/neu?kind=free")
	if !strings.Contains(form, `name="kind" value="free"`) {
		t.Error("Formular für die freie Verordnung ist nicht auf die Art festgelegt")
	}
	// Kein Tarifkatalog, keine Preisfelder – Maßnahmen sind reiner Text.
	for _, unwanted := range []string{"data-gkv-rate", "Wert je Einheit", "GKV-Zuzahlung", "Preisquelle"} {
		if strings.Contains(form, unwanted) {
			t.Errorf("freie Verordnung zeigt %q", unwanted)
		}
	}
	if !strings.Contains(form, `name="blanko"`) {
		t.Error("Blanko-Haken fehlt bei der freien Verordnung")
	}

	// Einheiten dürfen über Blanko offen bleiben.
	if r, _ := post(client, ts.URL+"/patient/1/rezept", url.Values{
		"kind": {"free"}, "profession": {"occupational-therapy"}, "prescription_date": {date},
		"blanko": {"1"}, "prescribed_units": {"0"}, "measure_name": {"Beratung ohne Einheiten"},
	}); r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/rezept/3" {
		t.Fatalf("freie Verordnung mit Blanko: %d %q", r.StatusCode, r.Header.Get("Location"))
	}
	if _, blanko := body(t, client, ts.URL+"/rezept/3"); !strings.Contains(blanko, "Verordnet:") || !strings.Contains(blanko, "0 Einheiten") {
		t.Error("Blanko-Verordnung ohne Einheiten nicht sichtbar")
	}

	// Unbekannte Berufsgruppe wird abgelehnt.
	r, _ := post(client, ts.URL+"/patient/1/rezept", url.Values{
		"kind": {"gkv"}, "profession": {"unbekannt"}, "prescription_date": {date}, "prescribed_units": {"6"},
		"measure_name": {"Test"}, "measure_units": {"0"},
	})
	if !strings.Contains(r.Header.Get("Location"), "fehler=") {
		t.Fatalf("unbekannte Berufsgruppe akzeptiert: %s", r.Header.Get("Location"))
	}
}

// TestBlankoAppointmentAndClose ergänzt den Blanko-Rundlauf um Termine: die
// Verordnungsart ist nach der Terminzuordnung gesperrt, und ein Abschluss mit
// offenen Terminen braucht eine Bestätigung.
func TestBlankoAppointmentAndClose(t *testing.T) {
	t.Parallel()
	ts, client := newServer(t)
	login(t, client, ts.URL)
	post(client, ts.URL+"/patienten", url.Values{"name": {"Blanko Termine"}})

	date := time.Now().Format("2006-01-02")
	if r, _ := post(client, ts.URL+"/patient/1/rezept", url.Values{
		"kind": {"gkv"}, "prescription_date": {date}, "blanko": {"1"},
		"measure_name": {"Krankengymnastik"}, "measure_code": {"20501"},
		"measure_units": {"3"}, "measure_price": {"29,63"}, "measure_copay": {"2,96"},
		"measure_id": {"0"},
	}); r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/rezept/1" {
		t.Fatalf("Blanko anlegen: %d %q", r.StatusCode, r.Header.Get("Location"))
	}

	// Termin mit der Verordnung verknüpfen.
	if r, _ := post(client, ts.URL+"/termine", url.Values{
		"patient": {"1"}, "date": {date}, "time": {"09:00"}, "duration": {"30"},
		"title": {"KG"}, "prescription": {"1"}, "treatment_units": {"2"},
	}); r.StatusCode != http.StatusSeeOther || strings.Contains(r.Header.Get("Location"), "fehler=") {
		t.Fatalf("Termin anlegen: %d %q", r.StatusCode, r.Header.Get("Location"))
	}
	if _, page := body(t, client, ts.URL+"/rezept/1"); !strings.Contains(page, "Termine noch nicht durchgeführt:</strong> 2 Einheiten") {
		t.Fatalf("Termin ist nicht mit der Verordnung verknüpft")
	}

	// Verordnungsart ist jetzt gesperrt.
	if r, _ := post(client, ts.URL+"/rezept/1", url.Values{
		"kind": {"private"}, "prescription_date": {date}, "prescribed_units": {"0"},
		"measure_name": {"Krankengymnastik"}, "measure_units": {"3"},
		"measure_price": {"29,63"}, "measure_id": {"0"},
	}); !strings.Contains(r.Header.Get("Location"), "fehler=") {
		t.Fatalf("Verordnungsart ließ sich trotz Termin ändern: %s", r.Header.Get("Location"))
	}

	// Abschluss mit offenem Termin: erst mit Bestätigung.
	if r, _ := post(client, ts.URL+"/rezept/1/abschliessen", url.Values{"closure_reason": {"Ende"}}); !strings.Contains(r.Header.Get("Location"), "fehler=") {
		t.Fatalf("Abschluss ohne Bestätigung akzeptiert: %s", r.Header.Get("Location"))
	}
	if r, _ := post(client, ts.URL+"/rezept/1/abschliessen", url.Values{
		"closure_reason": {"Ende"}, "confirm_planned": {"1"},
	}); r.StatusCode != http.StatusSeeOther || strings.Contains(r.Header.Get("Location"), "fehler=") {
		t.Fatalf("Abschluss mit Bestätigung: %d %q", r.StatusCode, r.Header.Get("Location"))
	}
	if _, page := body(t, client, ts.URL+"/rezept/1"); !strings.Contains(page, "abgeschlossen am") {
		t.Error("Verordnung ist nach dem Abschluss nicht als abgeschlossen markiert")
	}
}
