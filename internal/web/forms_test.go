package web

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"forge.gpl-nas.de/physiobase/internal/config"
	"forge.gpl-nas.de/physiobase/internal/form"
)

// exampleForm liefert Manifest und Schema eines mitgelieferten Beispielbogens.
func exampleForm(t *testing.T, id string) ([]byte, []byte, form.Manifest) {
	t.Helper()
	packages, manifests, err := form.Examples()
	if err != nil {
		t.Fatal(err)
	}
	for i := range manifests {
		if manifests[i].ID == id {
			schemaJSON, err := json.Marshal(packages[i])
			if err != nil {
				t.Fatal(err)
			}
			manifestJSON, err := json.Marshal(manifests[i])
			if err != nil {
				t.Fatal(err)
			}
			return manifestJSON, schemaJSON, manifests[i]
		}
	}
	t.Fatalf("Beispielbogen %s fehlt", id)
	return nil, nil, form.Manifest{}
}

func uploadForm(t *testing.T, c *http.Client, base string, manifestJSON, schemaJSON []byte) *http.Response {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fw, err := w.CreateFormFile("manifest", "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	fw.Write(manifestJSON)
	fs, err := w.CreateFormFile("schema", "schema.json")
	if err != nil {
		t.Fatal(err)
	}
	fs.Write(schemaJSON)
	w.Close()
	req, err := http.NewRequest(http.MethodPost, base+"/admin/formulare/upload", &buf)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp
}

// TestInstallFormAndUseIt: Bogen hochladen, mit ihm befund en, Re-Befund aus der
// Liste, Standardbogen wechseln und Löschschutz prüfen.
func TestInstallFormAndUseIt(t *testing.T) {
	t.Parallel()
	ts, admin := newServer(t)
	login(t, admin, ts.URL)

	code, page := body(t, admin, ts.URL+"/admin/formulare")
	if code != http.StatusOK || !strings.Contains(page, "Physiotherapeutischer Befund") {
		t.Fatalf("Verwaltungsseite: %d", code)
	}

	manifestJSON, schemaJSON, manifest := exampleForm(t, "occupational-therapy-icf")
	if r := uploadForm(t, admin, ts.URL, manifestJSON, schemaJSON); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Upload: %d", r.StatusCode)
	}
	if _, page := body(t, admin, ts.URL+"/admin/formulare"); !strings.Contains(page, "Occupational Therapy Assessment") {
		t.Fatal("installierter Bogen fehlt in der Liste")
	}

	// Patient anlegen und einen Befund mit dem installierten Bogen beginnen.
	if r, _ := post(admin, ts.URL+"/patienten", url.Values{"name": {"Bogen Test"}}); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Patient anlegen: %d", r.StatusCode)
	}
	r, err := post(admin, ts.URL+"/patient/1/befund", url.Values{"form": {manifest.ID}})
	if err != nil || r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Befund mit Bogen: %v %d", err, r.StatusCode)
	}
	if code, page := body(t, admin, ts.URL+"/befund/1"); code != http.StatusOK ||
		!strings.Contains(page, "Referral diagnosis") || strings.Contains(page, "Patientendaten") {
		t.Fatalf("Befundseite nutzt nicht den gewählten Bogen: %d", code)
	}

	// Speichern und Re-Befund aus der Liste (Kopie des vorhandenen Befunds).
	if r, _ := post(admin, ts.URL+"/befund/1", url.Values{
		"date": {"2026-12-01"}, "title": {"Erstbefund"},
		"f.diag": {"Lumbalgie"}, "f.order": {"ADL prüfen"},
	}); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Befund speichern: %d", r.StatusCode)
	}
	if r, _ := post(admin, ts.URL+"/patient/1/befund", url.Values{"kopie": {"1"}}); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Re-Befund: %d", r.StatusCode)
	}
	code, page = body(t, admin, ts.URL+"/befund/2")
	if code != http.StatusOK || !strings.Contains(page, "Lumbalgie") || !strings.Contains(page, "Referral diagnosis") {
		t.Fatalf("Re-Befund übernimmt Bogen oder Daten nicht: %d", code)
	}
	if _, list := body(t, admin, ts.URL+"/patient/1"); !strings.Contains(list, "Re-Befund") {
		t.Fatal("Re-Befund-Knopf fehlt in der Liste")
	}

	// Standardbogen wechseln: „+ Erstbefund“ nutzt danach den neuen Bogen.
	if r, _ := post(admin, ts.URL+"/admin/formulare", url.Values{"action": {"default"}, "id": {manifest.ID}}); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Standard setzen: %d", r.StatusCode)
	}
	if r, _ := post(admin, ts.URL+"/patient/1/befund", url.Values{}); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Erstbefund mit Standard: %d", r.StatusCode)
	}
	if _, page := body(t, admin, ts.URL+"/befund/3"); !strings.Contains(page, "Referral diagnosis") {
		t.Fatal("Standardbogen wurde nicht verwendet")
	}

	// Löschschutz: benutzter Bogen, Standardbogen und eingebauter Bogen.
	for _, id := range []string{manifest.ID, "physiotherapy-icf"} {
		r, _ := post(admin, ts.URL+"/admin/formulare", url.Values{"action": {"delete"}, "id": {id}})
		if !strings.Contains(r.Header.Get("Location"), "fehler=") {
			t.Errorf("Bogen %s ließ sich löschen: %s", id, r.Header.Get("Location"))
		}
	}
	if _, page := body(t, admin, ts.URL+"/admin/formulare"); !strings.Contains(page, "Occupational Therapy Assessment") {
		t.Fatal("Bogen wurde trotz Löschschutz entfernt")
	}

	// Der eingebaute Bogen lässt sich nicht ersetzen.
	builtinPackage, builtinManifest := form.Builtin()
	builtinSchema, _ := json.Marshal(builtinPackage)
	builtinManifestJSON, _ := json.Marshal(builtinManifest)
	if r := uploadForm(t, admin, ts.URL, builtinManifestJSON, builtinSchema); !strings.Contains(r.Header.Get("Location"), "fehler=") {
		t.Fatalf("eingebauter Bogen ließ sich ersetzen: %s", r.Header.Get("Location"))
	}

	// Ein nicht installierter Bogen wird beim Anlegen abgelehnt.
	if r, _ := post(admin, ts.URL+"/patient/1/befund", url.Values{"form": {"gibt-es-nicht"}}); r.StatusCode != http.StatusSeeOther ||
		!strings.Contains(r.Header.Get("Location"), "fehler=") {
		t.Fatalf("unbekannter Bogen akzeptiert: %d %s", r.StatusCode, r.Header.Get("Location"))
	}
}

// TestDemoSeedsExampleForms: die Demo bringt die Beispielbögen aus dem Repository
// mit, damit sich die Auswahl ohne Installation ausprobieren lässt.
func TestDemoSeedsExampleForms(t *testing.T) {
	t.Parallel()
	ts, c := newServerCfg(t, func(cfg *config.Config) { cfg.Demo = true })
	login(t, c, ts.URL)
	code, page := body(t, c, ts.URL+"/admin/formulare")
	if code != http.StatusOK {
		t.Fatalf("Verwaltungsseite: %d", code)
	}
	for _, want := range []string{"Physiotherapeutischer Befund", "Occupational Therapy Assessment", "Ergotherapeutischer Befund", "Speech and Language Therapy Assessment", "Logopädischer Befund"} {
		if !strings.Contains(page, want) {
			t.Errorf("Demo-Bogen fehlt: %s", want)
		}
	}

	// Die Demo bietet alle Verordnungsarten als Knopf an.
	post(c, ts.URL+"/patienten", url.Values{"name": {"Demo Berufe"}})
	_, patientPage := body(t, c, ts.URL+"/patient/1")
	for _, want := range []string{"?profession=physiotherapy", "?profession=occupational-therapy", "?profession=speech-language-pathology", "kind=free"} {
		if !strings.Contains(patientPage, want) {
			t.Errorf("Demo-Knopf fehlt: %s", want)
		}
	}
}

// TestFormSourceAllowed: nur https, nur freigegebene Hosts, keine Zugangsdaten
// und kein abweichender Port (Schutz vor SSRF).
func TestFormSourceHost(t *testing.T) {
	t.Parallel()
	s := &Server{cfg: &config.Config{FormHosts: []string{"raw.githubusercontent.com", "forge.gpl-nas.de"}}}
	cases := []struct {
		host string
		want string
	}{
		{"raw.githubusercontent.com", "raw.githubusercontent.com"},
		{"RAW.GitHubUserContent.com.", "raw.githubusercontent.com"},
		{"forge.gpl-nas.de", "forge.gpl-nas.de"},
		{"evil.example", ""},
		{"raw.githubusercontent.com.evil.example", ""},
		{"", ""},
	}
	for _, tc := range cases {
		got, ok := s.formSourceHost(tc.host)
		if got != tc.want || ok != (tc.want != "") {
			t.Errorf("formSourceHost(%q) = %q, %v; want %q", tc.host, got, ok, tc.want)
		}
	}
}
