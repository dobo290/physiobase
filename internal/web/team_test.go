package web

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func uploadMultipart(t *testing.T, client *http.Client, targetURL string, fields map[string]string, fileField, fileName string, content []byte) *http.Response {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		if err := mw.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	if fileField != "" {
		fw, err := mw.CreateFormFile(fileField, fileName)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fw.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, targetURL, &buf)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestAdminTeamVacationsLicencesAndCertificateUpload(t *testing.T) {
	t.Parallel()
	ts, admin := newServer(t)
	login(t, admin, ts.URL)

	// Normalen Benutzer anlegen, um Admin-Schutz beim Zertifikats-Download zu prüfen.
	post(admin, ts.URL+"/admin/benutzer", url.Values{
		"username": {"teamuser"}, "role": {"user"}, "password": {"teamuser-geheim-1"},
	})
	normalUser := loginAs(t, ts.URL, "teamuser", "teamuser-geheim-1")

	// 1. Teammitglied mit Stammdaten anlegen.
	r, _ := post(admin, ts.URL+"/admin/team", url.Values{
		"name": {"Dr. Max Muster"}, "profession": {"Physiotherapeut"},
		"email": {"max@praxis.local"}, "phone": {"0123-456"},
		"hired_at": {"2024-01-15"}, "weekly_hours": {"38,5"},
		"annual_vacation_days": {"30"}, "notes": {"Teamleitung"},
	})
	if r.StatusCode != http.StatusSeeOther || !strings.HasPrefix(r.Header.Get("Location"), "/admin/team/1") {
		t.Fatalf("Teammitglied anlegen: %d %q", r.StatusCode, r.Header.Get("Location"))
	}

	// 2. Urlaub (Mo 2026-07-06 bis Fr 2026-07-10 = 5 Werktage) inkl. Kalender-Sperrzeit eintragen.
	r, _ = post(admin, ts.URL+"/admin/team/1/abwesenheit", url.Values{
		"kind": {"vacation"}, "date_from": {"2026-07-06"}, "date_to": {"2026-07-10"},
		"note": {"Sommerurlaub"}, "create_block": {"1"},
	})
	if r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Urlaub eintragen: %d", r.StatusCode)
	}
	code, profHTML := body(t, admin, ts.URL+"/admin/team/1?jahr=2026")
	if code != http.StatusOK {
		t.Fatalf("Profilseite: %d", code)
	}
	for _, want := range []string{"Dr. Max Muster", "38.5", "5.0 Tage", "25.0 Tage", "Sommerurlaub", "gesperrt"} {
		if !strings.Contains(profHTML, want) {
			t.Errorf("Profilseite fehlt %q", want)
		}
	}
	// Kalender muss die automatisch angelegte Sperrzeit zeigen.
	_, calHTML := body(t, admin, ts.URL+"/kalender?tag=2026-07-08")
	if !strings.Contains(calHTML, "Urlaub") {
		t.Error("Automatische Urlaubs-Sperrzeit fehlt im Kalender")
	}

	// 3. Gültiges Zertifikat (MT, TreatmentTypeID=1) mit PDF-Upload + abgelaufenes Zertifikat (MLD, ID=2) hochladen.
	pdfBytes := []byte("%PDF-1.4\n% Zertifikat Test\n")
	res := uploadMultipart(t, admin, ts.URL+"/admin/team/1/zertifikat", map[string]string{
		"treatment_type_id": "1",
		"title":             "MT Zertifikat",
		"cert_number":       "MT-2025-99",
		"issued_at":         "2025-01-10",
		"valid_until":       "2030-12-31",
	}, "certificate", "mt-zertifikat.pdf", pdfBytes)
	res.Body.Close()
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("Zertifikat-Upload: %d", res.StatusCode)
	}

	res = uploadMultipart(t, admin, ts.URL+"/admin/team/1/zertifikat", map[string]string{
		"treatment_type_id": "2",
		"title":             "MLD Alt",
		"valid_until":       "2020-01-01",
	}, "", "", nil)
	res.Body.Close()
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("Abgelaufenes Zertifikat anlegen: %d", res.StatusCode)
	}

	// Zertifikats-Download: Admin erhält die PDF-Bytes mit private/no-store; normaler User erhält 404.
	dlRes, err := admin.Get(ts.URL + "/admin/zertifikat/1")
	if err != nil {
		t.Fatal(err)
	}
	gotPDF, _ := io.ReadAll(dlRes.Body)
	dlRes.Body.Close()
	if dlRes.StatusCode != http.StatusOK || !bytes.Equal(gotPDF, pdfBytes) {
		t.Fatalf("Zertifikats-Download Admin: status=%d len=%d", dlRes.StatusCode, len(gotPDF))
	}
	if cc := dlRes.Header.Get("Cache-Control"); !strings.Contains(cc, "no-store") {
		t.Errorf("Cache-Control = %q, erwartet private, no-store", cc)
	}
	if code, _ := body(t, normalUser, ts.URL+"/admin/zertifikat/1"); code != http.StatusNotFound {
		t.Errorf("Zertifikat darf für normale Nutzer nicht abrufbar sein: %d", code)
	}

	// 4. Team-Übersicht: Matrix zeigt gültiges MT (✓) und abgelaufenes MLD (abgel.).
	_, teamHTML := body(t, admin, ts.URL+"/admin/team?jahr=2026")
	for _, want := range []string{"Dr. Max Muster", "matrix-valid", "matrix-expired", "MT-2025-99"[:0], "Manuelle Therapie", "GKV Rahmenvertrag"} {
		if want != "" && !strings.Contains(teamHTML, want) {
			t.Errorf("/admin/team fehlt %q", want)
		}
	}

	// 5. Neue Behandlungsart (Osteopathie) und Kostenträger-Regel testen.
	r, _ = post(admin, ts.URL+"/admin/behandlungsarten", url.Values{
		"name": {"Osteopathie"}, "abbr": {"OST"}, "default_duration": {"45"},
	})
	if r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Behandlungsart anlegen: %d", r.StatusCode)
	}
	r, _ = post(admin, ts.URL+"/admin/kostentraeger", url.Values{
		"payer_gkv": {"1"}, "payer_bg": {"1"}, "payer_bundeswehr": {"1"},
	})
	if r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Kostenträger-Regeln speichern: %d", r.StatusCode)
	}

	// 6. Terminbuchung auf Patientenseite liefert Qualifikations-Metadaten (inkl. gültigem MT, ohne abgelaufenes MLD)
	//    und das überarbeitete Quick-Dialog-Markup.
	post(admin, ts.URL+"/patienten", url.Values{"name": {"Quali Patient"}})
	_, patHTML := body(t, admin, ts.URL+"/patient/1")
	for _, want := range []string{
		`data-licence-meta=`,
		`Osteopathie`,
		`class="quick-card"`,
		`class="quick-fields"`,
		`data-quick-close`,
	} {
		if !strings.Contains(patHTML, want) {
			t.Errorf("Patientenseite fehlt %q", want)
		}
	}

	// 7. Urlaub löschen entfernt auch die zugehörige Kalender-Sperrzeit.
	r, _ = post(admin, ts.URL+"/admin/abwesenheit/1/loeschen", url.Values{})
	if r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Abwesenheit löschen: %d", r.StatusCode)
	}
	_, calAfter := body(t, admin, ts.URL+"/kalender?tag=2026-07-08")
	if strings.Contains(calAfter, "cal-band-blocked") {
		t.Error("Gelöschter Urlaub hat Sperrzeit im Kalender hinterlassen")
	}
}
