package web

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestPatientDirectoryLiveSearchPaginationAndAdminAll(t *testing.T) {
	t.Parallel()
	ts, c := newServer(t)
	login(t, c, ts.URL)
	for i := 1; i <= 11; i++ {
		name := "Patient " + string(rune('A'+i-1))
		if i == 11 {
			name = "Zora Suchbegriff"
		}
		r, err := post(c, ts.URL+"/patienten", url.Values{"name": {name}})
		if err != nil || r.StatusCode != http.StatusSeeOther {
			t.Fatalf("Patient %d anlegen: %v / %v", i, err, r.StatusCode)
		}
	}

	code, page := body(t, c, ts.URL+"/patienten")
	if code != http.StatusOK || strings.Count(page, `data-patient-row>`) != 8 {
		t.Fatalf("erste Patientenseite: code=%d rows=%d", code, strings.Count(page, `data-patient-row>`))
	}
	for _, want := range []string{"Seite 1 von 2 · 11 Patienten", `href="/patienten?page=2"`, "patients.js"} {
		if !strings.Contains(page, want) {
			t.Errorf("Patientenliste ohne %q", want)
		}
	}

	code, raw := body(t, c, ts.URL+"/api/patienten?page=2")
	if code != http.StatusOK {
		t.Fatalf("API Seite 2: %d", code)
	}
	var response struct {
		Patients []patientListItem `json:"patients"`
		Total    int               `json:"total"`
		Page     int               `json:"page"`
		Pages    int               `json:"pages"`
	}
	if err := json.Unmarshal([]byte(raw), &response); err != nil {
		t.Fatalf("API JSON: %v", err)
	}
	if len(response.Patients) != 3 || response.Total != 11 || response.Page != 2 || response.Pages != 2 {
		t.Errorf("unerwartete Pagination: %+v", response)
	}

	code, raw = body(t, c, ts.URL+"/api/patienten?q=Suchbegriff")
	if code != http.StatusOK || !strings.Contains(raw, "Zora Suchbegriff") || strings.Contains(raw, "Patient A") {
		t.Errorf("Live-Suche filtert nicht serverseitig: %d %s", code, raw)
	}

	code, admin := body(t, c, ts.URL+"/admin")
	if code != http.StatusOK || !strings.Contains(admin, `href="/admin/patienten"`) {
		t.Error("Admin-Startseite ohne Vollverzeichnis-Link")
	}
	code, all := body(t, c, ts.URL+"/admin/patienten")
	if code != http.StatusOK || strings.Count(all, `href="/patient/`) != 11 {
		t.Errorf("Admin-Vollverzeichnis unvollständig: code=%d", code)
	}
	// Jeder Eintrag bietet den Patientenexport (Art. 15 DSGVO).
	if n := strings.Count(all, `/export"`); n < 11 {
		t.Errorf("Export-Links fehlen: %d von 11", n)
	}
}
