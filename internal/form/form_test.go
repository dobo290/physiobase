package form

import (
	"encoding/json"
	"strings"
	"testing"

	"forge.gpl-nas.de/physiobase/internal/befund"
)

func TestBuiltinRoundTrip(t *testing.T) {
	p, m := Builtin()
	schemaJSON, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	manifestJSON, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	p2, m2, err := Parse(schemaJSON, manifestJSON)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(p2.Sections) != len(p.Sections) {
		t.Errorf("Sektionen: %d statt %d", len(p2.Sections), len(p.Sections))
	}
	if m2.ID != m.ID || m2.Language != m.Language || m2.Name != m.Name {
		t.Errorf("Manifest verändert: %+v", m2)
	}
	f := p2.ToForm()
	if _, ok := f.FieldByKey("diag"); !ok {
		t.Error("Feld diag fehlt im Laufzeitformular")
	}
	if len(f.Tables()) == 0 || len(p2.Views) == 0 {
		t.Error("Tabellen oder Ansichten fehlen")
	}
}

func TestExamples(t *testing.T) {
	packages, manifests, err := Examples()
	if err != nil {
		t.Fatalf("Examples: %v", err)
	}
	if len(packages) != 4 {
		t.Fatalf("%d Beispielbögen, erwartet 4", len(packages))
	}
	langs := map[string]bool{}
	for i := range packages {
		if manifests[i].Language == "" || manifests[i].ID == "" {
			t.Errorf("Manifest %d unvollständig: %+v", i, manifests[i])
		}
		langs[manifests[i].Language] = true
		if got := packages[i].ToForm(); len(got.Sections) == 0 {
			t.Errorf("%s: keine Sektionen", manifests[i].ID)
		}
	}
	if !langs["en"] || !langs["de"] {
		t.Errorf("Sprachen der Beispiele: %v", langs)
	}
}

func TestParseRejects(t *testing.T) {
	goodManifest := Manifest{ID: "demo", Name: "Demo", Language: "de", Version: "1.0.0"}
	good := func() Package {
		return Package{Format: Format, Sections: []befund.Section{{
			ID: "a", Title: "A", Parts: []befund.Part{{
				Fields: []befund.Field{{Key: "x", Label: "X"}, {Key: "s", Label: "S", Type: "select", Options: []string{"", "a"}}},
			}},
		}}}
	}
	marshal := func(p Package, m Manifest) ([]byte, []byte) {
		sp, _ := json.Marshal(p)
		mp, _ := json.Marshal(m)
		return sp, mp
	}

	if _, _, err := Parse(mustMarshal(good(), goodManifest)); err != nil {
		t.Fatalf("gültiger Bogen abgelehnt: %v", err)
	}

	cases := []struct {
		name string
		edit func(*Package, *Manifest)
		want string
	}{
		{"wrong format", func(p *Package, _ *Manifest) { p.Format = "other/1" }, "format"},
		{"no sections", func(p *Package, _ *Manifest) { p.Sections = nil }, "Sektionen"},
		{"missing name", func(_ *Package, m *Manifest) { m.Name = "" }, "name"},
		{"bad id", func(_ *Package, m *Manifest) { m.ID = "Demo Form" }, "id"},
		{"duplicate key", func(p *Package, _ *Manifest) { p.Sections[0].Parts[0].Fields[1].Key = "x" }, "doppelt"},
		{"select without options", func(p *Package, _ *Manifest) { p.Sections[0].Parts[0].Fields[1].Options = nil }, "select"},
		{"unknown depends", func(p *Package, _ *Manifest) {
			f := &p.Sections[0].Parts[0].Fields[0]
			f.DependsOn, f.DependsValue = "fehlt", "1"
		}, "unbekanntem Feld"},
		{"bad symbol", func(p *Package, _ *Manifest) {
			p.Symbols = []befund.Symbol{{Key: "pain", Name: "Schmerz"}}
		}, "Symbol"},
		{"bad view", func(p *Package, _ *Manifest) {
			p.Views = []befund.View{{Name: "Vorne", Image: "x.png"}}
		}, "Ansicht"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, m := good(), goodManifest
			tc.edit(&p, &m)
			_, _, err := Parse(marshal(p, m))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("erwartet Fehler mit %q, bekommen: %v", tc.want, err)
			}
		})
	}
}

func mustMarshal(p Package, m Manifest) ([]byte, []byte) {
	sp, _ := json.Marshal(p)
	mp, _ := json.Marshal(m)
	return sp, mp
}
