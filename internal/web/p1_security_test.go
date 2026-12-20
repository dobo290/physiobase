package web

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"forge.gpl-nas.de/physiobase/internal/config"
	"forge.gpl-nas.de/physiobase/internal/store"
)

// TestOptimisticLockingPatientsBefundePrescriptionsSummaries prüft ASVS V2.3.4:
// gleichzeitige Bearbeitungen auf Patient, Befund, Verordnung und Zusammenfassung
// mit veralteter Version werden mit 409 Conflict abgewiesen (kein Lost Update).
func TestOptimisticLockingPatientsBefundePrescriptionsSummaries(t *testing.T) {
	t.Parallel()
	ts, admin, srv := newServerPair(t, nil)
	login(t, admin, ts.URL)
	ctx := t.Context()

	// Patient anlegen
	if r, _ := post(admin, ts.URL+"/patienten", url.Values{"name": {"Lock Patient"}}); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Patient anlegen: %d", r.StatusCode)
	}
	p0, err := srv.st.Patient(ctx, 1)
	if err != nil || p0.Version != 1 {
		t.Fatalf("Patient v1: %+v err=%v", p0, err)
	}

	// 1) Patient: erste Bearbeitung mit version=1 klappt, zweite mit alter version=1 -> 409
	if r, _ := post(admin, ts.URL+"/patient/1", url.Values{
		"name": {"Lock Patient A"}, "version": {"1"},
	}); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Patient Update A: %d", r.StatusCode)
	}
	rConflict, err := post(admin, ts.URL+"/patient/1", url.Values{
		"name": {"Lock Patient B (veraltet)"}, "version": {"1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	bConflict, _ := io.ReadAll(rConflict.Body)
	rConflict.Body.Close()
	if rConflict.StatusCode != http.StatusConflict {
		t.Fatalf("Patient veraltete Version: Status %d, erwartet 409", rConflict.StatusCode)
	}
	if !strings.Contains(string(bConflict), "Bearbeitungskonflikt") {
		t.Error("Konfliktmeldung fehlt in Patient-Antwort")
	}
	pAfter, _ := srv.st.Patient(ctx, 1)
	if pAfter.Name != "Lock Patient A" || pAfter.Version != 2 {
		t.Errorf("Lost Update oder falsche Version: name=%q version=%d", pAfter.Name, pAfter.Version)
	}
	// Mit aktueller version=2 klappt es wieder.
	if r, _ := post(admin, ts.URL+"/patient/1", url.Values{
		"name": {"Lock Patient C"}, "version": {"2"},
	}); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Patient Update C mit v2: %d", r.StatusCode)
	}

	// 2) Befund: parallele Bearbeitung
	if r, _ := post(admin, ts.URL+"/patient/1/befund", url.Values{}); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Befund anlegen: %d", r.StatusCode)
	}
	if r, _ := post(admin, ts.URL+"/befund/1", url.Values{
		"title": {"Befund A"}, "date": {"2026-12-18"}, "version": {"1"},
	}); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Befund Update A: %d", r.StatusCode)
	}
	rb, _ := post(admin, ts.URL+"/befund/1", url.Values{
		"title": {"Befund B veraltet"}, "date": {"2026-12-18"}, "version": {"1"},
	})
	rb.Body.Close()
	if rb.StatusCode != http.StatusConflict {
		t.Fatalf("Befund veraltete Version: Status %d, erwartet 409", rb.StatusCode)
	}
	bef, _ := srv.st.Befund(ctx, 1)
	if bef.Title != "Befund A" || bef.Version != 2 {
		t.Errorf("Befund überschrieben oder Version falsch: title=%q version=%d", bef.Title, bef.Version)
	}

	// 3) Verordnung: parallele Bearbeitung
	rxID, err := srv.st.CreatePrescription(ctx, store.Prescription{
		PatientID:       1,
		Kind:            "gkv",
		Profession:      "physiotherapy",
		Date:            "2026-12-18",
		PrescribedUnits: 6,
		Diagnosis:       "M54.5",
		Measures:        []store.PrescriptionMeasure{{Name: "KG", Kind: "treatment", Units: 6}},
	})
	if err != nil {
		t.Fatalf("Verordnung anlegen: %v", err)
	}
	rxForm := func(diag, ver string) url.Values {
		return url.Values{
			"kind": {"gkv"}, "profession": {"physiotherapy"}, "prescription_date": {"2026-12-18"},
			"prescribed_units": {"6"}, "diagnosis": {diag}, "measure_name": {"KG"}, "measure_units": {"6"},
			"version": {ver},
		}
	}
	if r, _ := post(admin, ts.URL+"/rezept/"+strconv.FormatInt(rxID, 10), rxForm("Diagnose A", "1")); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Verordnung Update A: %d", r.StatusCode)
	}
	rrx, _ := post(admin, ts.URL+"/rezept/"+strconv.FormatInt(rxID, 10), rxForm("Diagnose B veraltet", "1"))
	rrx.Body.Close()
	if rrx.StatusCode != http.StatusConflict {
		t.Fatalf("Verordnung veraltete Version: Status %d, erwartet 409", rrx.StatusCode)
	}
	rxAfter, _ := srv.st.Prescription(ctx, rxID)
	if rxAfter.Diagnosis != "Diagnose A" || rxAfter.Version != 2 {
		t.Errorf("Verordnung überschrieben: diag=%q version=%d", rxAfter.Diagnosis, rxAfter.Version)
	}

	// 4) Zusammenfassung: parallele Bearbeitung
	sumID, err := srv.st.CreateSummary(ctx, store.Summary{
		PatientID: 1, Kind: "gesamt", Date: "2026-12-18", Title: "Summe 1", Body: "Text",
	})
	if err != nil {
		t.Fatalf("Zusammenfassung anlegen: %v", err)
	}
	if r, _ := post(admin, ts.URL+"/zusammenfassung/"+strconv.FormatInt(sumID, 10), url.Values{
		"title": {"Summe A"}, "date": {"2026-12-18"}, "body": {"Neu A"}, "version": {"1"},
	}); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Zusammenfassung Update A: %d", r.StatusCode)
	}
	rs, _ := post(admin, ts.URL+"/zusammenfassung/"+strconv.FormatInt(sumID, 10), url.Values{
		"title": {"Summe B veraltet"}, "date": {"2026-12-18"}, "body": {"Alt B"}, "version": {"1"},
	})
	rs.Body.Close()
	if rs.StatusCode != http.StatusConflict {
		t.Fatalf("Zusammenfassung veraltete Version: Status %d, erwartet 409", rs.StatusCode)
	}
	sumAfter, _ := srv.st.Summary(ctx, sumID)
	if sumAfter.Title != "Summe A" || sumAfter.Version != 2 {
		t.Errorf("Zusammenfassung überschrieben: title=%q version=%d", sumAfter.Title, sumAfter.Version)
	}
}

// TestPerPatientAccessRightsAndLocumMode prüft ASVS V8.2.2, V8.2.3 und V16.3.2:
// patientenbezogene Zugriffsrechte, IDOR-Schutz auf Kind-Ressourcen, Audit-Log
// bei Ablehnung, befristete Fall-Vertretung und Team-Vertretungsmodus (Locum).
func TestPerPatientAccessRightsAndLocumMode(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	ts, admin, srv := newServerPair(t, func(cfg *config.Config) {
		cfg.PatientAccess = "assigned"
	})
	srv.now = func() time.Time { return now }
	login(t, admin, ts.URL)
	ctx := t.Context()

	// Zwei Therapeut*innen anlegen.
	post(admin, ts.URL+"/admin/benutzer", url.Values{
		"username": {"anna"}, "display_name": {"Anna"}, "role": {"user"}, "password": {"anna-sicher-2026"},
	})
	post(admin, ts.URL+"/admin/benutzer", url.Values{
		"username": {"bernd"}, "display_name": {"Bernd"}, "role": {"user"}, "password": {"bernd-sicher-2026"},
	})
	anna := loginAs(t, ts.URL, "anna", "anna-sicher-2026")
	bernd := loginAs(t, ts.URL, "bernd", "bernd-sicher-2026")
	uAnna, _ := srv.st.UserByName(ctx, "anna")
	uBernd, _ := srv.st.UserByName(ctx, "bernd")

	// Anna legt Patient 1 an -> automatische Fallzuordnung an Anna!
	if r, _ := post(anna, ts.URL+"/patienten", url.Values{"name": {"Annas Patient"}}); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Anna legt Patient an: %d", r.StatusCode)
	}
	// Befund, Verordnung, Zusammenfassung und Handout für Patient 1 anlegen.
	if r, _ := post(anna, ts.URL+"/patient/1/befund", url.Values{}); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Befund anlegen: %d", r.StatusCode)
	}
	if r, _ := post(anna, ts.URL+"/befund/1", url.Values{
		"title": {"Lumbago Befund"}, "date": {"2026-12-20"}, "version": {"1"},
	}); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Befund speichern: %d", r.StatusCode)
	}
	rxID, err := srv.st.CreatePrescription(ctx, store.Prescription{
		PatientID: 1, Kind: "gkv", Profession: "physiotherapy", Date: "2026-12-20", PrescribedUnits: 6,
		Diagnosis: "Lumbago", Measures: []store.PrescriptionMeasure{{Name: "KG", Kind: "treatment", Units: 6}},
	})
	if err != nil {
		t.Fatal(err)
	}
	sumID, err := srv.st.CreateSummary(ctx, store.Summary{
		PatientID: 1, Kind: "gesamt", Date: "2026-12-20", Title: "Annas Summe", Body: "Text",
	})
	if err != nil {
		t.Fatal(err)
	}
	hoID, err := srv.st.CreateHandoutWithNotes(ctx, "Annas Übungen", "Annas Patient", "", 1)
	if err != nil {
		t.Fatal(err)
	}
	// Allgemeines Vorlagen-Handout (ohne Patient) muss für Bernd sichtbar bleiben.
	tmplHoID, err := srv.st.CreateHandoutWithNotes(ctx, "Vorlage Rücken", "", "", 0)
	if err != nil {
		t.Fatal(err)
	}

	// Anna sieht ihren Patienten und alle Kind-Ressourcen.
	if code, html := body(t, anna, ts.URL+"/patient/1"); code != http.StatusOK || !strings.Contains(html, "Annas Patient") {
		t.Fatalf("Anna darf eigene Akte nicht öffnen: %d", code)
	}

	// Bernd hat keinen Zugriff: Listen filtern aus, Direktaufrufe liefern 404!
	for _, listPath := range []string{"/patienten", "/api/patienten", "/api/quick", "/befunde?q=Lumbago", "/abrechnung", "/recall", "/handouts"} {
		code, content := body(t, bernd, ts.URL+listPath)
		if code != http.StatusOK {
			t.Fatalf("Bernd %s: Status %d", listPath, code)
		}
		if strings.Contains(content, "Annas Patient") || strings.Contains(content, "Annas Übungen") || strings.Contains(content, "Lumbago Befund") {
			t.Errorf("Bernd sieht fremde Patientendaten unter %s", listPath)
		}
	}
	// Vorlagen-Handout ohne Patientenbindung bleibt für Bernd erreichbar.
	if code, _ := body(t, bernd, ts.URL+"/handout/"+strconv.FormatInt(tmplHoID, 10)); code != http.StatusOK {
		t.Errorf("Vorlagen-Handout sollte erreichbar sein: %d", code)
	}

	for _, forbidden := range []string{
		"/patient/1",
		"/patient/1/vergleich",
		"/befund/1",
		"/befund/1/druck",
		"/befund/1/export",
		"/rezept/" + strconv.FormatInt(rxID, 10),
		"/zusammenfassung/" + strconv.FormatInt(sumID, 10),
		"/handout/" + strconv.FormatInt(hoID, 10),
	} {
		if code, _ := body(t, bernd, ts.URL+forbidden); code != http.StatusNotFound {
			t.Errorf("Bernd darf %s nicht sehen: Status %d, erwartet 404", forbidden, code)
		}
	}
	// Schreibzugriff ebenfalls gesperrt (404).
	if r, _ := post(bernd, ts.URL+"/patient/1", url.Values{"name": {"Hack"}}); r.StatusCode != http.StatusNotFound {
		t.Errorf("Bernd POST /patient/1: %d, erwartet 404", r.StatusCode)
	}

	// Verweigerte Zugriffe stehen im append-only Audit-Log (ASVS V16.3.2).
	entries, err := srv.st.AuditLog(ctx, 1, 200)
	if err != nil {
		t.Fatal(err)
	}
	deniedLogged := false
	for _, e := range entries {
		if e.Action == "denied" && e.Entity == "patient" && e.PatientID == 1 && e.Username == "bernd" {
			deniedLogged = true
			break
		}
	}
	if !deniedLogged {
		t.Error("verweigerter Patientenzugriff wurde nicht im Audit-Log protokolliert")
	}

	// 1) Befristete Einzel-Vertretung (locum) für Bernd bis 2026-12-22:
	if r, _ := post(admin, ts.URL+"/patient/1/zugriff", url.Values{
		"user_id":     {strconv.FormatInt(uBernd.ID, 10)},
		"kind":        {"locum"},
		"valid_until": {"2026-12-22"},
		"note":        {"Vertretung"},
	}); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Admin erteilt Locum-Zugriff: %d", r.StatusCode)
	}
	if code, _ := body(t, bernd, ts.URL+"/patient/1"); code != http.StatusOK {
		t.Fatalf("Bernd sollte mit aktivem Locum-Zugriff 200 erhalten: %d", code)
	}
	// Nach Ablauf der Frist (2026-12-23) wieder gesperrt!
	now = time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	if code, _ := body(t, bernd, ts.URL+"/patient/1"); code != http.StatusNotFound {
		t.Fatalf("abgelaufener Locum-Zugriff hätte 404 liefern müssen: %d", code)
	}
	// Direktzugriff entziehen.
	if r, _ := post(admin, ts.URL+"/patient/1/zugriff/"+strconv.FormatInt(uBernd.ID, 10)+"/loeschen", url.Values{}); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Zugriff entziehen: %d", r.StatusCode)
	}

	// 2) Team-Vertretung (Locum-Modus): Bernd vertritt Anna vom 2026-12-23 bis 2026-12-30.
	if r, _ := post(admin, ts.URL+"/admin/vertretung", url.Values{
		"substitute_user_id": {strconv.FormatInt(uBernd.ID, 10)},
		"principal_user_id":  {strconv.FormatInt(uAnna.ID, 10)},
		"date_from":          {"2026-12-23"},
		"date_to":            {"2026-12-30"},
		"note":               {"Weihnachtsurlaub"},
	}); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Team-Vertretung anlegen: %d", r.StatusCode)
	}
	if code, html := body(t, bernd, ts.URL+"/patient/1"); code != http.StatusOK || !strings.Contains(html, "Annas Patient") {
		t.Fatalf("Bernd sollte über Team-Vertretung Zugriff haben: %d", code)
	}
	if code, html := body(t, bernd, ts.URL+"/patienten"); code != http.StatusOK || !strings.Contains(html, "Annas Patient") {
		t.Errorf("Bernd sollte vertretene Patient*in in /patienten sehen: %d", code)
	}
	// Nach Ablauf der Team-Vertretung wieder gesperrt.
	now = time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	if code, _ := body(t, bernd, ts.URL+"/patient/1"); code != http.StatusNotFound {
		t.Fatalf("abgelaufene Team-Vertretung hätte 404 liefern müssen: %d", code)
	}
}

// TestFieldLevelAuthorizationReceptionAndEditor prüft ASVS V8.2.3:
// Empfang und Redaktion sehen keine klinischen Fallnotizen und können sie via POST
// nicht überschreiben oder löschen.
func TestFieldLevelAuthorizationReceptionAndEditor(t *testing.T) {
	t.Parallel()
	ts, admin, srv := newServerPair(t, nil)
	login(t, admin, ts.URL)
	ctx := t.Context()

	post(admin, ts.URL+"/patienten", url.Values{"name": {"Feld Test"}})
	post(admin, ts.URL+"/patient/1", url.Values{
		"name": {"Feld Test"}, "phone": {"012345"}, "notes": {"Vertrauliche klinische Notiz"}, "version": {"1"},
	})
	post(admin, ts.URL+"/patient/1/befund", url.Values{})

	post(admin, ts.URL+"/admin/benutzer", url.Values{
		"username": {"empfang2"}, "role": {"reception"}, "password": {"empfang2-sicher-1"},
	})
	post(admin, ts.URL+"/admin/benutzer", url.Values{
		"username": {"redaktion2"}, "role": {"editor"}, "password": {"redaktion2-sicher-1"},
	})
	reception := loginAs(t, ts.URL, "empfang2", "empfang2-sicher-1")
	editor := loginAs(t, ts.URL, "redaktion2", "redaktion2-sicher-1")

	for name, client := range map[string]*http.Client{"reception": reception, "editor": editor} {
		code, html := body(t, client, ts.URL+"/patient/1")
		if code != http.StatusOK {
			t.Fatalf("%s GET /patient/1: %d", name, code)
		}
		if strings.Contains(html, "Vertrauliche klinische Notiz") {
			t.Errorf("%s sieht vertrauliche Fallnotiz", name)
		}
		if strings.Contains(html, `name="notes"`) {
			t.Errorf("%s sieht Notiz-Textarea im Formular", name)
		}
		// Versuch, die Fallnotiz über POST zu überschreiben:
		if r, _ := post(client, ts.URL+"/patient/1", url.Values{
			"name": {"Feld Test Geändert"}, "phone": {"099999"}, "notes": {"GEHACKT"},
		}); r.StatusCode != http.StatusSeeOther {
			t.Fatalf("%s POST /patient/1: %d", name, r.StatusCode)
		}
		p, err := srv.st.Patient(ctx, 1)
		if err != nil {
			t.Fatal(err)
		}
		if p.Notes != "Vertrauliche klinische Notiz" {
			t.Errorf("%s konnte klinische Fallnotiz überschreiben: %q", name, p.Notes)
		}
	}

	// JSON-API /api/patienten gibt Empfang keine klinischen Zähler heraus.
	code, rawJSON := body(t, reception, ts.URL+"/api/patienten")
	if code != http.StatusOK {
		t.Fatalf("reception /api/patienten: %d", code)
	}
	var resp patientListResponse
	if err := json.Unmarshal([]byte(rawJSON), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Patients) != 1 || resp.Patients[0].Befunde != 0 || resp.Patients[0].Sessions != 0 {
		t.Errorf("Empfang erhielt klinische Zähler über API: %+v", resp.Patients)
	}
}

// TestMandatoryMFAEnforcement prüft ASVS V6.3.3 (PHYSIOBASE_REQUIRE_MFA=1):
// alle Konten müssen einen zweiten Faktor einrichten und verwenden.
func TestMandatoryMFAEnforcement(t *testing.T) {
	t.Parallel()
	ts, admin, srv := newServerPair(t, func(cfg *config.Config) {
		cfg.RequireMFA = true
	})

	// Admin anlegen (Bootstrap), Passwort-Login ohne MFA -> landet auf /konto?mfa=pflicht#2fa.
	rLogin, err := post(admin, ts.URL+"/login", url.Values{"username": {"admin"}, "password": {"geheim123"}})
	if err != nil {
		t.Fatal(err)
	}
	rLogin.Body.Close()
	if rLogin.StatusCode != http.StatusSeeOther || !strings.HasPrefix(rLogin.Header.Get("Location"), "/konto?mfa=pflicht") {
		t.Fatalf("Login ohne MFA sollte auf /konto?mfa=pflicht leiten: %d %q", rLogin.StatusCode, rLogin.Header.Get("Location"))
	}

	// Zugriff auf App-Seiten bleibt blockiert, bis ein Faktor eingerichtet ist.
	for _, blocked := range []string{"/", "/patienten", "/api/patienten", "/admin"} {
		res, err := admin.Get(ts.URL + blocked)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusSeeOther || !strings.HasPrefix(res.Header.Get("Location"), "/konto?mfa=pflicht") {
			t.Errorf("%s ohne MFA: %d %q, erwartet Redirect auf /konto?mfa=pflicht", blocked, res.StatusCode, res.Header.Get("Location"))
		}
	}

	// /konto zeigt den Pflicht-Hinweis und erlaubt TOTP-Einrichtung.
	code, kontoHTML := body(t, admin, ts.URL+"/konto")
	if code != http.StatusOK || !strings.Contains(kontoHTML, "Zwei-Faktor-Anmeldung erforderlich") {
		t.Fatalf("/konto ohne Pflicht-Hinweis: %d", code)
	}
	doPost(t, admin, ts.URL+"/konto/2fa/start", url.Values{}).Body.Close()
	_, setupHTML := body(t, admin, ts.URL+"/konto")
	m := secretRE.FindStringSubmatch(setupHTML)
	if len(m) != 2 {
		t.Fatalf("TOTP-Geheimnis nicht gefunden")
	}
	secret := m[1]
	rConf := doPost(t, admin, ts.URL+"/konto/2fa/bestaetigen", url.Values{"code": {codeAt(t, secret, 0)}})
	rConf.Body.Close()
	if rConf.StatusCode != http.StatusOK {
		t.Fatalf("TOTP bestätigen: %d", rConf.StatusCode)
	}

	// Nach TOTP-Bestätigung ist die Sitzung MFA-geprüft -> App voll nutzbar!
	if code, _ := body(t, admin, ts.URL+"/"); code != http.StatusOK {
		t.Fatalf("Startseite nach TOTP-Aktivierung: %d, erwartet 200", code)
	}

	// Abschalten des letzten Faktors wird bei RequireMFA verweigert.
	rDis := doPost(t, admin, ts.URL+"/konto/2fa/loeschen", url.Values{"current": {"geheim123"}})
	rDis.Body.Close()
	if !strings.Contains(rDis.Header.Get("Location"), "fehler=") {
		t.Errorf("Abschalten des letzten MFA-Faktors wurde nicht verweigert: %q", rDis.Header.Get("Location"))
	}
	uAdmin, _ := srv.st.UserByName(t.Context(), "admin")
	if !uAdmin.TOTPEnabled {
		t.Fatal("TOTP wurde trotz RequireMFA abgeschaltet")
	}

	// Abmelden und neu anmelden -> 2FA-Zwischenschritt -> danach 200 auf /.
	logout(t, admin, ts.URL)
	fresh := newClientOnly()
	r2, _ := post(fresh, ts.URL+"/login", url.Values{"username": {"admin"}, "password": {"geheim123"}})
	r2.Body.Close()
	if r2.Header.Get("Location") != "/login/2fa" {
		t.Fatalf("Login mit TOTP sollte auf /login/2fa leiten, bekam %q", r2.Header.Get("Location"))
	}
	r2fa, _ := post(fresh, ts.URL+"/login/2fa", url.Values{"code": {codeAt(t, secret, 0)}})
	r2fa.Body.Close()
	if r2fa.StatusCode != http.StatusSeeOther || r2fa.Header.Get("Location") != "/" {
		t.Fatalf("2FA-Abschluss: %d %q", r2fa.StatusCode, r2fa.Header.Get("Location"))
	}
	if code, _ := body(t, fresh, ts.URL+"/"); code != http.StatusOK {
		t.Fatalf("Startseite nach 2FA-Login: %d", code)
	}

	// Altes/ohne-MFA 4-Teile-Cookie für Benutzer mit aktivem TOTP wird abgewiesen.
	exp := time.Now().Add(time.Hour).Unix()
	staleCookie := &http.Cookie{
		Name:  sessionCookie,
		Value: strconv.FormatInt(uAdmin.ID, 10) + "." + strconv.FormatInt(uAdmin.SessionVersion, 10) + "." + strconv.FormatInt(exp, 10) + "." + srv.mac(uAdmin.ID, uAdmin.SessionVersion, exp),
	}
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/", nil)
	req.AddCookie(staleCookie)
	resp, err := newClientOnly().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/login" {
		t.Errorf("4-Teile-Cookie ohne MFA wurde akzeptiert: %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
}

// TestAdminBackupRestoreDrillAndVersionAPI prüft den UI-Wiederherstellungs-Test
// unter /admin/backup sowie den Nachweis-Endpunkt /api/version.
func TestAdminBackupRestoreDrillAndVersionAPI(t *testing.T) {
	t.Parallel()
	ts, admin, srv := newServerPair(t, func(cfg *config.Config) {
		cfg.BackupDir = t.TempDir()
	})
	login(t, admin, ts.URL)

	// Patient anlegen, damit der Drill echte Datensätze zählt.
	post(admin, ts.URL+"/patienten", url.Values{"name": {"Drill UI Patient"}})

	// Backup erstellen
	r, err := post(admin, ts.URL+"/admin/backup", url.Values{})
	if err != nil {
		t.Fatal(err)
	}
	loc := r.Header.Get("Location")
	r.Body.Close()
	u, _ := url.Parse(loc)
	file := u.Query().Get("erstellt")
	if file == "" {
		t.Fatalf("Backup-Dateiname fehlt in %q", loc)
	}

	// Wiederherstellungs-Test über die Admin-UI ausführen.
	rDrill, err := post(admin, ts.URL+"/admin/backup/"+file+"/pruefen", url.Values{})
	if err != nil {
		t.Fatal(err)
	}
	drillBody, _ := io.ReadAll(rDrill.Body)
	rDrill.Body.Close()
	if rDrill.StatusCode != http.StatusOK {
		t.Fatalf("Restore-Drill UI Status %d, erwartet 200", rDrill.StatusCode)
	}
	html := string(drillBody)
	for _, want := range []string{"Wiederherstellungs-Test bestanden", "PRAGMA integrity_check = ok", "PRAGMA foreign_key_check = ok", file} {
		if !strings.Contains(html, want) {
			t.Errorf("Restore-Drill-Antwort enthält nicht %q", want)
		}
	}

	// Audit-Log enthält den verify-Eintrag.
	logs, err := srv.st.AuditLog(t.Context(), 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	foundVerify := false
	for _, e := range logs {
		if e.Action == "verify" && e.Entity == "backup" && strings.Contains(e.Detail, file) {
			foundVerify = true
			break
		}
	}
	if !foundVerify {
		t.Error("Restore-Drill wurde nicht im Audit-Log vermerkt")
	}

	// /api/version: Admin erhält Version, Commit und Schemaversion mit no-store; normaler Benutzer -> 404.
	res, err := admin.Get(ts.URL + "/api/version")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("/api/version Admin: %d", res.StatusCode)
	}
	if cc := res.Header.Get("Cache-Control"); cc != "private, no-store" {
		t.Errorf("/api/version Cache-Control = %q", cc)
	}
	var vi struct {
		Version       string `json:"version"`
		Commit        string `json:"commit"`
		SchemaVersion int    `json:"schema_version"`
	}
	if err := json.Unmarshal(raw, &vi); err != nil {
		t.Fatalf("/api/version JSON: %v", err)
	}
	if vi.Version == "" || vi.SchemaVersion < 32 {
		t.Errorf("/api/version unerwartet: %+v", vi)
	}

	post(admin, ts.URL+"/admin/benutzer", url.Values{
		"username": {"normuser"}, "role": {"user"}, "password": {"normuser-sicher-1"},
	})
	norm := loginAs(t, ts.URL, "normuser", "normuser-sicher-1")
	if code, _ := body(t, norm, ts.URL+"/api/version"); code != http.StatusNotFound {
		t.Errorf("/api/version für Benutzer: %d, erwartet 404", code)
	}
}
