package web

import (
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

func TestCacheControlGuard(t *testing.T) {
	t.Parallel()
	ts, c := newServer(t)
	login(t, c, ts.URL)
	if r, _ := post(c, ts.URL+"/patienten", url.Values{"name": {"Cache Test"}}); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Patient anlegen: %d", r.StatusCode)
	}
	for _, path := range []string{"/", "/patient/1", "/admin", "/api/quick", "/api/patienten"} {
		res, err := c.Get(ts.URL + path)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		res.Body.Close()
		if cc := res.Header.Get("Cache-Control"); cc != "private, no-store" {
			t.Errorf("%s Cache-Control = %q, erwartet %q", path, cc, "private, no-store")
		}
		if pr := res.Header.Get("Pragma"); pr != "no-cache" {
			t.Errorf("%s Pragma = %q, erwartet %q", path, pr, "no-cache")
		}
	}
	// Statische Dateien dürfen weiterhin gecacht werden.
	res, err := c.Get(ts.URL + "/static/style.css")
	if err != nil {
		t.Fatalf("/static/style.css: %v", err)
	}
	res.Body.Close()
	if cc := res.Header.Get("Cache-Control"); !strings.Contains(cc, "max-age=") {
		t.Errorf("static Cache-Control = %q, erwartet max-age", cc)
	}
}

func TestIdleSessionTimeout(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	ts, c, srv := newServerPair(t, func(cfg *config.Config) {
		cfg.IdleTimeout = 10 * time.Minute
	})
	srv.now = func() time.Time { return now }

	login(t, c, ts.URL)

	// Nach 6 Minuten: noch gültig und Sitzungs-Ablauf verschiebt sich auf +16m.
	now = now.Add(6 * time.Minute)
	if code, _ := body(t, c, ts.URL+"/"); code != http.StatusOK {
		t.Fatalf("nach 6m: Status %d, erwartet 200", code)
	}
	// Weitere 6 Minuten später (t+12m, innerhalb des verlängerten Fensters bis t+16m): weiterhin gültig!
	now = now.Add(6 * time.Minute)
	if code, _ := body(t, c, ts.URL+"/"); code != http.StatusOK {
		t.Fatalf("nach 12m (sliding): Status %d, erwartet 200", code)
	}
	// Nach 11 Minuten ohne Aktivität (t+23m > t+22m): abgelaufen → Redirect auf /login.
	now = now.Add(11 * time.Minute)
	res, err := c.Get(ts.URL + "/")
	if err != nil {
		t.Fatalf("nach Leerlauf: %v", err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/login" {
		t.Errorf("nach Leerlauf: Status %d Location %q, erwartet 303 /login", res.StatusCode, res.Header.Get("Location"))
	}
}

func TestPasswordBlocklist(t *testing.T) {
	t.Parallel()
	for _, weak := range []string{"short", "1234567890", "Passwort123", "physiobase1", "aaaaaaaaaa", "  QWERTZUIOP  "} {
		if err := checkPassword(weak); err == nil {
			t.Errorf("schwaches Passwort %q wurde akzeptiert", weak)
		}
	}
	for _, strong := range []string{"Klinische-Praxis-2026!", "mein sicherer satz 42"} {
		if err := checkPassword(strong); err != nil {
			t.Errorf("gutes Passwort %q wurde abgelehnt: %v", strong, err)
		}
	}
}

func TestRecallPageAndDashboardKPIs(t *testing.T) {
	t.Parallel()
	ts, admin, srv := newServerPair(t, nil)
	login(t, admin, ts.URL)

	if r, _ := post(admin, ts.URL+"/patienten", url.Values{"name": {"Recall Patient"}}); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Patient anlegen: %d", r.StatusCode)
	}
	ctx := t.Context()
	tomorrow := time.Now().AddDate(0, 0, 1).Format("2006-01-02")
	if _, err := srv.st.CreatePrescription(ctx, store.Prescription{
		PatientID:       1,
		Kind:            "gkv",
		Profession:      "physiotherapy",
		Status:          "open",
		Date:            time.Now().Format("2006-01-02"),
		ValidUntil:      tomorrow,
		PrescribedUnits: 6,
		DiagnosisGroup:  "EX",
		ICD10:           "M54.5",
		Measures: []store.PrescriptionMeasure{
			{Position: 1, Code: "20501", Name: "Krankengymnastik", Kind: "treatment", Units: 6, UnitPriceCents: 2800},
		},
	}); err != nil {
		t.Fatalf("Verordnung anlegen: %v", err)
	}

	// Ablaufendes Zertifikat für einen Behandler anlegen.
	tid, err := srv.st.CreateTherapistProfile(ctx, store.TherapistProfile{Name: "Lisa Zertifikat", Active: true})
	if err != nil {
		t.Fatalf("Behandler anlegen: %v", err)
	}
	types, err := srv.st.TreatmentTypes(ctx)
	if err != nil || len(types) == 0 {
		t.Fatalf("Behandlungsarten: %v (%d)", err, len(types))
	}
	if _, err := srv.st.CreateTherapistLicence(ctx, store.TherapistLicence{
		TherapistID:     tid,
		TreatmentTypeID: types[0].ID,
		Title:           "MT-Nachweis",
		ValidUntil:      time.Now().AddDate(0, 0, 10).Format("2006-01-02"),
	}); err != nil {
		t.Fatalf("Zertifikat anlegen: %v", err)
	}

	// Admin sieht Verordnung + Zertifikat auf /recall.
	code, html := body(t, admin, ts.URL+"/recall")
	if code != http.StatusOK {
		t.Fatalf("/recall Admin: %d", code)
	}
	if !strings.Contains(html, "Recall Patient") || !strings.Contains(html, "Startfrist läuft ab") {
		t.Error("/recall zeigt ablaufende Verordnung nicht")
	}
	if !strings.Contains(html, "Lisa Zertifikat") || !strings.Contains(html, "MT-Nachweis") {
		t.Error("/recall Admin zeigt auslaufendes Zertifikat nicht")
	}

	// Normaler Benutzer sieht Verordnung, aber keine Admin-Zertifikate.
	post(admin, ts.URL+"/admin/benutzer", url.Values{
		"username": {"therapeut"}, "role": {"user"}, "password": {"therapeut-geheim-1"},
	})
	user := loginAs(t, ts.URL, "therapeut", "therapeut-geheim-1")
	code, uhtml := body(t, user, ts.URL+"/recall")
	if code != http.StatusOK {
		t.Fatalf("/recall Benutzer: %d", code)
	}
	if !strings.Contains(uhtml, "Recall Patient") {
		t.Error("/recall Benutzer zeigt Verordnung nicht")
	}
	if strings.Contains(uhtml, "MT-Nachweis") {
		t.Error("/recall Benutzer darf Admin-Zertifikate nicht zeigen")
	}

	// Dashboard-KPIs zeigen offene Verordnungen.
	code, dash := body(t, admin, ts.URL+"/")
	if code != http.StatusOK {
		t.Fatalf("Dashboard: %d", code)
	}
	for _, label := range []string{"Termine heute", "Offene Verordnungen", "Offene Abrechnung", "Fällige Recalls"} {
		if !strings.Contains(dash, label) {
			t.Errorf("Dashboard-KPI fehlt: %s", label)
		}
	}
}

func TestAdminBackupUI(t *testing.T) {
	t.Parallel()
	ts, admin, srv := newServerPair(t, func(cfg *config.Config) {
		cfg.BackupDir = t.TempDir()
	})
	login(t, admin, ts.URL)

	// Manuelles Backup über /admin/backup erstellen.
	r, err := post(admin, ts.URL+"/admin/backup", url.Values{})
	if err != nil {
		t.Fatalf("POST /admin/backup: %v", err)
	}
	loc := r.Header.Get("Location")
	if r.StatusCode != http.StatusSeeOther || !strings.Contains(loc, "erstellt=physiobase-") {
		t.Fatalf("Backup-Erstellung fehlgeschlagen: status=%d location=%q", r.StatusCode, loc)
	}
	u, err := url.Parse(loc)
	if err != nil {
		t.Fatalf("Location parsen: %v", err)
	}
	filename := u.Query().Get("erstellt")

	// Liste enthält die neue Sicherung.
	code, html := body(t, admin, ts.URL+"/admin/backup")
	if code != http.StatusOK || !strings.Contains(html, filename) {
		t.Fatalf("GET /admin/backup: status=%d, Datei %q fehlt", code, filename)
	}

	// Download liefert gültige SQLite-Datei mit private, no-store.
	res, err := admin.Get(ts.URL + "/admin/backup/" + filename)
	if err != nil {
		t.Fatalf("Download: %v", err)
	}
	data, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("Download Status: %d", res.StatusCode)
	}
	if cc := res.Header.Get("Cache-Control"); cc != "private, no-store" {
		t.Errorf("Download Cache-Control = %q", cc)
	}
	if !strings.HasPrefix(string(data), "SQLite format 3") {
		t.Errorf("Download ist keine SQLite-Datei (%d Bytes)", len(data))
	}

	// Ungültige Dateinamen werden mit 404 abgewiesen.
	for _, bad := range []string{"other.db", "physiobase-missing.db", "..%2Fphysiobase.db"} {
		res, err := admin.Get(ts.URL + "/admin/backup/" + bad)
		if err != nil {
			t.Fatalf("bad %s: %v", bad, err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusNotFound {
			t.Errorf("bad %s: Status %d, erwartet 404", bad, res.StatusCode)
		}
	}

	// Audit-Log dokumentiert Erstellung und Download.
	logs, err := srv.st.AuditLog(t.Context(), 0, 20)
	if err != nil {
		t.Fatalf("AuditLog: %v", err)
	}
	var backupEvents int
	for _, e := range logs {
		if e.Entity == "backup" {
			backupEvents++
		}
	}
	if backupEvents < 2 {
		t.Errorf("Audit-Log für Backup unvollständig: count=%d", backupEvents)
	}
}

func TestHandoutTemplateOneClickApply(t *testing.T) {
	t.Parallel()
	ts, admin, srv := newServerPair(t, nil)
	login(t, admin, ts.URL)

	ctx := t.Context()
	// Eine Übung + eine allgemeine Handout-Vorlage anlegen.
	eid, err := srv.st.CreateEntry(ctx, store.Entry{
		Kind:   "uebung",
		Title:  "Kniebeuge an der Wand",
		Dosage: "3 × 10",
	})
	if err != nil {
		t.Fatalf("Übung anlegen: %v", err)
	}
	tid, err := srv.st.CreateHandoutWithNotes(ctx, "Knie-Basisprogramm", "", "Schmerzfrei üben.", 0)
	if err != nil {
		t.Fatalf("Vorlage anlegen: %v", err)
	}
	if err := srv.st.AddHandoutItem(ctx, tid, eid); err != nil {
		t.Fatalf("Übung zur Vorlage: %v", err)
	}

	if r, _ := post(admin, ts.URL+"/patienten", url.Values{"name": {"Vorlagen Patient"}}); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Patient anlegen: %d", r.StatusCode)
	}

	// Patientenseite zeigt die Vorlage im Auswahlfeld.
	_, patHTML := body(t, admin, ts.URL+"/patient/1")
	if !strings.Contains(patHTML, "Knie-Basisprogramm") || !strings.Contains(patHTML, `name="template_id"`) {
		t.Error("Handout-Vorlage fehlt auf der Patientenseite")
	}

	// Mit einem Klick für den Patienten übernehmen.
	r, err := post(admin, ts.URL+"/patient/1/handout", url.Values{"template_id": {strconv.FormatInt(tid, 10)}})
	if err != nil {
		t.Fatalf("Vorlage übernehmen: %v", err)
	}
	loc := r.Header.Get("Location")
	if r.StatusCode != http.StatusSeeOther || !strings.HasPrefix(loc, "/handout/") {
		t.Fatalf("Redirect erwartet: status=%d location=%q", r.StatusCode, loc)
	}
	code, hHTML := body(t, admin, ts.URL+loc)
	if code != http.StatusOK {
		t.Fatalf("neues Patienten-Handout: %d", code)
	}
	if !strings.Contains(hHTML, "Knie-Basisprogramm") || !strings.Contains(hHTML, "Kniebeuge an der Wand") || !strings.Contains(hHTML, "Vorlagen Patient") {
		t.Error("übernommenes Handout enthält Titel, Übung oder Patient nicht")
	}
}
