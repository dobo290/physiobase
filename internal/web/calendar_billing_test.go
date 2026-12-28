package web

import (
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestPrescriptionPrefillPerMeasureUnitsAndCalendarLinks(t *testing.T) {
	t.Parallel()
	ts, admin := newServer(t)
	login(t, admin, ts.URL)

	// Therapeut, Empfangs-Konto und Patient mit Befund + Verordnung anlegen.
	makeTherapist(t, admin, ts.URL, "Lisa Weber")
	post(admin, ts.URL+"/admin/benutzer", url.Values{
		"username": {"empfangcal"}, "display_name": {"Empfang"}, "role": {"reception"}, "password": {"empfang-geheim-1"},
	})
	reception := loginAs(t, ts.URL, "empfangcal", "empfang-geheim-1")

	post(admin, ts.URL+"/patienten", url.Values{
		"name": {"Klara Beispiel"}, "insurance": {"AOK"}, "address": {"Musterweg 5"},
	})
	post(admin, ts.URL+"/patient/1/befund", url.Values{})

	today := time.Now().Format("2006-01-02")
	resp, _ := post(admin, ts.URL+"/patient/1/rezept", url.Values{
		"kind": {"gkv"}, "prescription_date": {today}, "prescribed_units": {"6"},
		"prescription_fee": {"10,00"}, "insurer_name": {"AOK"}, "house_visit": {"1"},
		"measure_name":       {"Manuelle Lymphdrainage (MLD), 45 Minuten", "Wärmetherapie: Warmpackung"},
		"measure_code":       {"20201", "21501"},
		"measure_units":      {"0", "0"},
		"measure_price":      {"53,94", "16,16"},
		"measure_copay":      {"5,39", "1,62"},
		"measure_source":     {"GKV Anlage 2", "GKV Anlage 2"},
		"measure_valid_from": {"2026-01-01", "2026-01-01"},
		"measure_id":         {"0", "0"},
	})
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/rezept/1" {
		t.Fatalf("Verordnung anlegen: %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}

	// Vorherigen Termin mit Therapeutin Lisa Weber anlegen, damit der Therapeut vorbelegt wird.
	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	makeAppointment(t, admin, ts.URL, yesterday, "09:00", "1", "1", "Ersttermin")

	// Patientenseite mit ?rezept=1 muss Behandlungsart, Dauer (45 Min), Behandler,
	// Kostenträger, Hausbesuch-Ort und Maßnahmen automatisch vorbelegen.
	code, patHTML := body(t, admin, ts.URL+"/patient/1?rezept=1")
	if code != http.StatusOK {
		t.Fatalf("Patientenseite: %d", code)
	}
	decodedPat := html.UnescapeString(patHTML)
	for _, want := range []string{
		`value="Manuelle Lymphdrainage (MLD), 45 Minuten + Wärmetherapie: Warmpackung"`,
		`value="45"`,
		`<option value="1" selected>Lisa Weber</option>`,
		`name="payer" value="GKV (AOK)"`,
		`name="location" value="Musterweg 5 (Hausbesuch)"`,
		`data-rx-prefill`,
	} {
		if !strings.Contains(decodedPat, want) {
			t.Errorf("Patientenseite ?rezept=1 fehlt %q", want)
		}
	}

	// Zwei Maßnahmen mit eigener Einheitenzahl (2x MLD + 1x Warmpackung) anlegen.
	matches := regexp.MustCompile(`name="measures" value="([0-9]+)" data-measure-choice`).FindAllStringSubmatch(patHTML, -1)
	if len(matches) != 2 {
		t.Fatalf("erwartet 2 Maßnahmen, erhalten %d", len(matches))
	}
	m1, m2 := matches[0][1], matches[1][1]
	resp, _ = post(admin, ts.URL+"/termine", url.Values{
		"patient": {"1"}, "date": {yesterday}, "time": {"11:00"}, "duration": {"45"},
		"therapist": {"1"}, "title": {"MLD + Wärme"}, "payer": {"GKV (AOK)"},
		"prescription": {"1"}, "measures": {m1, m2},
		"measure_units_" + m1: {"2"}, "measure_units_" + m2: {"1"},
		"treatment_units": {"1"}, "repeat": {"1"}, "back": {"kalender"},
	})
	if resp.StatusCode != http.StatusSeeOther || !strings.HasPrefix(resp.Header.Get("Location"), "/kalender") {
		t.Fatalf("Termin mit Maßnahmen-Einheiten anlegen: %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}

	// Direkt aus dem Kalender als durchgeführt markieren (back=kalender).
	resp, _ = post(admin, ts.URL+"/termin/2/durchgefuehrt", url.Values{"complete": {"1"}, "back": {"kalender"}})
	if resp.StatusCode != http.StatusSeeOther || !strings.Contains(resp.Header.Get("Location"), "/kalender") {
		t.Fatalf("Durchgeführt aus Kalender: %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}

	// Kalender-Tagesansicht & Editor für Therapeut/Admin:
	// 2*53,94 + 1*16,16 = 124,04 EUR; Zuzahlung 2*5,39 + 1*1,62 = 12,40 EUR.
	code, calHTML := body(t, admin, ts.URL+"/kalender?tag="+yesterday+"&termin=2")
	if code != http.StatusOK {
		t.Fatalf("Kalender: %d", code)
	}
	for _, want := range []string{
		`data-befund="1"`,
		`href="/befund/1"`,
		`href="/patient/1"`,
		`href="/rezept/1"`,
		`124,04 €`,
		`12,40 €`,
		`name="payer" value="GKV (AOK)"`,
		`name="measure_units_` + m1 + `" value="2"`,
		`name="measure_units_` + m2 + `" value="1"`,
	} {
		if !strings.Contains(calHTML, want) {
			t.Errorf("Kalender (Admin) fehlt %q", want)
		}
	}

	// Wochenansicht zeigt ebenfalls direkten Befund-Link für Therapeut/Admin.
	_, weekHTML := body(t, admin, ts.URL+"/kalender?ansicht=woche&tag="+yesterday)
	if !strings.Contains(weekHTML, `class="cal-card-befund" href="/befund/1"`) {
		t.Error("Wochenansicht (Admin) fehlt direkter Befund-Link")
	}

	// Empfangsrolle darf im Kalender KEINE Befund- oder Verordnungs-Links sehen!
	_, recDay := body(t, reception, ts.URL+"/kalender?tag="+yesterday+"&termin=2")
	for _, forbidden := range []string{"data-befund=", `href="/befund/`, `href="/rezept/`} {
		if strings.Contains(recDay, forbidden) {
			t.Errorf("Kalender (Empfang) darf %q nicht enthalten", forbidden)
		}
	}
	_, recWeek := body(t, reception, ts.URL+"/kalender?ansicht=woche&tag="+yesterday)
	if strings.Contains(recWeek, "cal-card-befund") || strings.Contains(recWeek, `href="/befund/`) {
		t.Error("Wochenansicht (Empfang) darf keine Befund-Links zeigen")
	}
}

func TestAdminTariffsAndBillingWorkflow(t *testing.T) {
	t.Parallel()
	ts, admin := newServer(t)
	login(t, admin, ts.URL)

	// 1. Admin legt GKV-Tarifupdate (inkl. Zusatzposition Hausbesuch), Privatpreisliste
	//    und Zuzahlungsregel an.
	r, _ := post(admin, ts.URL+"/admin/tarife", url.Values{
		"profession": {"physiotherapy"}, "payer_kind": {"gkv"},
		"version": {"GKV Physio Update 2026-07"}, "valid_from": {"2026-01-01"},
		"source_url": {"https://www.gkv-spitzenverband.de/test.pdf"},
		"active":     {"1"},
		"rates_csv":  {"20501;Allgemeine Krankengymnastik (KG) Neu;31,50;3,15;treatment;20\n29901;Hausbesuch inkl. Wegegeld;22,40;2,24;supplement;0"},
	})
	if r.StatusCode != http.StatusSeeOther || !strings.Contains(r.Header.Get("Location"), "gespeichert=1") {
		t.Fatalf("GKV-Tarif anlegen: %d %q", r.StatusCode, r.Header.Get("Location"))
	}
	r, _ = post(admin, ts.URL+"/admin/tarife", url.Values{
		"profession": {"physiotherapy"}, "payer_kind": {"private"},
		"version": {"Privatpreisliste 2026"}, "valid_from": {"2026-01-01"},
		"active":    {"1"},
		"rates_csv": {"PRIV-MT;Manuelle Therapie Privat;55,00;0,00;treatment;30"},
	})
	if r.StatusCode != http.StatusSeeOther || !strings.Contains(r.Header.Get("Location"), "gespeichert=1") {
		t.Fatalf("Privatliste anlegen: %d %q", r.StatusCode, r.Header.Get("Location"))
	}
	r, _ = post(admin, ts.URL+"/admin/tarife/zuzahlung", url.Values{
		"valid_from": {"2027-01-01"}, "prescription_fee": {"15,00"}, "percent": {"10"}, "source": {"§ 61 SGB V ab 2027"},
	})
	if r.StatusCode != http.StatusSeeOther || !strings.Contains(r.Header.Get("Location"), "gespeichert=1") {
		t.Fatalf("Zuzahlungsregel anlegen: %d %q", r.StatusCode, r.Header.Get("Location"))
	}

	code, tariffHTML := body(t, admin, ts.URL+"/admin/tarife")
	if code != http.StatusOK {
		t.Fatalf("/admin/tarife: %d", code)
	}
	for _, want := range []string{"GKV Physio Update 2026-07", "Hausbesuch inkl. Wegegeld", "Privatpreisliste 2026", "Manuelle Therapie Privat", "15,00 €"} {
		if !strings.Contains(tariffHTML, want) {
			t.Errorf("/admin/tarife fehlt %q", want)
		}
	}

	// 2. Neues Verordnungsformular übernimmt die aktiven DB-Tarife und Privatpreise.
	post(admin, ts.URL+"/patienten", url.Values{"name": {"Abrechnung Test"}})
	_, newRxHTML := body(t, admin, ts.URL+"/patient/1/rezept/neu?profession=physiotherapy")
	for _, want := range []string{"Allgemeine Krankengymnastik (KG) Neu", "31,50", "Hausbesuch inkl. Wegegeld", "Privatpreisliste 2026", "Manuelle Therapie Privat"} {
		if !strings.Contains(newRxHTML, want) {
			t.Errorf("Neues Verordnungsformular fehlt %q", want)
		}
	}

	// 3. Verordnung + durchgeführter Termin -> Abrechnungsübersicht -> Rechnung -> bezahlt -> Druck.
	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	post(admin, ts.URL+"/patient/1/rezept", url.Values{
		"kind": {"gkv"}, "prescription_date": {yesterday}, "prescribed_units": {"6"},
		"prescription_fee": {"10,00"}, "insurer_name": {"Barmer"},
		"measure_name": {"Allgemeine Krankengymnastik (KG) Neu"}, "measure_code": {"20501"},
		"measure_units": {"6"}, "measure_price": {"31,50"}, "measure_copay": {"3,15"},
		"measure_source": {"GKV Physio Update 2026-07"}, "measure_valid_from": {"2026-01-01"}, "measure_id": {"0"},
	})
	post(admin, ts.URL+"/termine", url.Values{
		"patient": {"1"}, "date": {yesterday}, "time": {"10:00"}, "duration": {"30"},
		"title": {"KG"}, "prescription": {"1"}, "measures": {"1"}, "treatment_units": {"1"}, "repeat": {"1"},
	})
	post(admin, ts.URL+"/termin/1/durchgefuehrt", url.Values{"complete": {"1"}})

	code, openHTML := body(t, admin, ts.URL+"/abrechnung?status=offen")
	if code != http.StatusOK || !strings.Contains(openHTML, "Abrechnung Test") || !strings.Contains(openHTML, "31,50 €") {
		t.Fatalf("/abrechnung?status=offen unerwartet: %d", code)
	}

	// Local DTA validation must not issue an invoice or change the billing state.
	if code, page := body(t, admin, ts.URL+"/rezept/1/abrechnung/dta"); code != http.StatusOK || !strings.Contains(page, "keine versandfähige Datei") {
		t.Fatalf("DTA page: %d", code)
	}
	result, err := post(admin, ts.URL+"/rezept/1/abrechnung/dta", url.Values{"gruppe": {"22"}})
	if err != nil {
		t.Fatal(err)
	}
	if content := readBody(result); !strings.Contains(content, "Prüfhinweise") || strings.Contains(content, "EHE+") {
		t.Fatal("incomplete case was not blocked")
	}
	if _, page := body(t, admin, ts.URL+"/abrechnung?status=offen"); !strings.Contains(page, "Abrechnung Test") {
		t.Fatal("DTA preview changed billing status")
	}

	// Rechnung anlegen
	r, _ = post(admin, ts.URL+"/rezept/1/rechnung", url.Values{
		"invoice_number": {"RE-2026-42"}, "invoice_date": {yesterday},
		"payer": {"GKV (Barmer)"}, "gross": {"31,50"}, "copay": {"13,15"},
		"status": {"billed"}, "note": {"Firefly #42"},
	})
	if r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Rechnung anlegen: %d", r.StatusCode)
	}
	_, billedHTML := body(t, admin, ts.URL+"/abrechnung?status=abgerechnet")
	if !strings.Contains(billedHTML, "RE-2026-42") {
		t.Error("Rechnung RE-2026-42 fehlt in /abrechnung?status=abgerechnet")
	}

	// Als bezahlt markieren
	r, _ = post(admin, ts.URL+"/rechnung/1/bezahlt", url.Values{"back": {"abrechnung"}})
	if r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Rechnung bezahlt: %d", r.StatusCode)
	}
	_, paidHTML := body(t, admin, ts.URL+"/abrechnung?status=bezahlt")
	if !strings.Contains(paidHTML, "RE-2026-42") {
		t.Error("Bezahlte Rechnung fehlt in /abrechnung?status=bezahlt")
	}

	// Druckansicht der Abrechnung
	code, printHTML := body(t, admin, ts.URL+"/rezept/1/abrechnung/druck")
	if code != http.StatusOK || !strings.Contains(printHTML, "RE-2026-42") || !strings.Contains(printHTML, "31,50 €") {
		t.Fatalf("Abrechnungsdruck: %d", code)
	}
}
