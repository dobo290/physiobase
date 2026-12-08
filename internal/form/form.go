// Package form lädt Befundbögen im Format physiobase-form/1, prüft sie und macht
// sie für die Anwendung nutzbar. Die Bögen kommen aus dem Repository
// therapy-docs (Markdown-Quelle, JSON erzeugt) oder aus einem Upload in der
// Verwaltung.
package form

import (
	"embed"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"forge.gpl-nas.de/physiobase/internal/befund"
)

// Format ist die Kennung, die ein Bogen im Feld "format" tragen muss.
const Format = "physiobase-form/1"

// Limits halten Uploads und URL-Importe klein; ein Bogen braucht deutlich weniger.
const (
	MaxSchemaBytes   = 1 << 20
	MaxManifestBytes = 64 << 10
)

// Package ist ein kompilierter Bogen, so wie er in schema.json steht.
type Package struct {
	Format   string           `json:"format"`
	Sections []befund.Section `json:"sections"`
	Symbols  []befund.Symbol  `json:"symbols,omitempty"`
	Views    []befund.View    `json:"views,omitempty"`
}

// Manifest beschreibt einen Bogen.
type Manifest struct {
	ID                string   `json:"id"`
	Name              string   `json:"name"`
	Version           string   `json:"version"`
	Profession        string   `json:"profession"`
	Language          string   `json:"language"`
	TranslationOf     string   `json:"translation_of,omitempty"`
	Licence           string   `json:"licence"`
	Author            string   `json:"author"`
	Description       string   `json:"description"`
	Homepage          string   `json:"homepage,omitempty"`
	MinimumAppVersion string   `json:"minimum_app_version"`
	ReviewStatus      string   `json:"review_status"`
	Tags              []string `json:"tags,omitempty"`
}

// ToForm macht aus dem Paket das Laufzeitformular.
func (p Package) ToForm() *befund.Form {
	return befund.NewForm(p.Sections, p.Symbols, p.Views)
}

// Parse liest schema.json und manifest.json, prüft beide und liefert sie zurück.
func Parse(schemaJSON, manifestJSON []byte) (Package, Manifest, error) {
	var p Package
	var m Manifest
	if len(schemaJSON) > MaxSchemaBytes {
		return p, m, fmt.Errorf("bogen zu groß (%d Bytes, erlaubt sind %d)", len(schemaJSON), MaxSchemaBytes)
	}
	if len(manifestJSON) > MaxManifestBytes {
		return p, m, fmt.Errorf("manifest zu groß (%d Bytes)", len(manifestJSON))
	}
	if err := json.Unmarshal(schemaJSON, &p); err != nil {
		return p, m, fmt.Errorf("schema.json: %w", err)
	}
	if err := json.Unmarshal(manifestJSON, &m); err != nil {
		return p, m, fmt.Errorf("manifest.json: %w", err)
	}
	if problems := Validate(p, m); len(problems) > 0 {
		return p, m, fmt.Errorf("%s", strings.Join(problems, "; "))
	}
	return p, m, nil
}

var (
	idPattern  = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	keyPattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_./-]*$`)
)

var (
	fieldTypes = []string{"", "text", "area", "select", "check", "nrs"}
	colTypes   = []string{"", "text", "number", "date", "select"}
)

// Validate prüft einen Bogen gegen die Regeln, auf die sich die Anwendung
// verlässt: eindeutige Schlüssel, bekannte Typen, vorhandene depends-Ziele.
func Validate(p Package, m Manifest) []string {
	var out []string
	bad := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }

	if p.Format != Format {
		bad("format ist %q, erwartet %q", p.Format, Format)
	}
	if m.ID == "" {
		bad("manifest: id fehlt")
	} else if !idPattern.MatchString(m.ID) {
		bad("manifest: id %q muss klein, ASCII und mit Bindestrichen geschrieben sein", m.ID)
	}
	if strings.TrimSpace(m.Name) == "" {
		bad("manifest: name fehlt")
	}
	if strings.TrimSpace(m.Language) == "" {
		bad("manifest: language fehlt")
	}
	if len(p.Sections) == 0 {
		bad("keine Sektionen")
	}
	sectionIDs := map[string]bool{}
	fieldKeys := map[string]bool{}
	tableKeys := map[string]bool{}
	for _, sec := range p.Sections {
		if sec.ID == "" || !idPattern.MatchString(sec.ID) {
			bad("Sektion %q: ungültige id", sec.ID)
		} else if sectionIDs[sec.ID] {
			bad("Sektion %q: doppelte id", sec.ID)
		}
		sectionIDs[sec.ID] = true
		if strings.TrimSpace(sec.Title) == "" {
			bad("Sektion %q: Titel fehlt", sec.ID)
		}
		if len(sec.Parts) == 0 {
			bad("Sektion %q: keine Teile", sec.ID)
		}
		for _, part := range sec.Parts {
			where := "Sektion " + sec.ID
			if part.Title != "" {
				where += "/" + part.Title
			}
			if !part.Body && !part.Questionnaires && part.Table == nil && len(part.Fields) == 0 {
				bad("%s: leerer Teil", where)
			}
			for _, f := range part.Fields {
				if f.Key == "" || !keyPattern.MatchString(f.Key) {
					bad("%s: ungültiger Feldschlüssel %q", where, f.Key)
				} else if fieldKeys[f.Key] {
					bad("%s: doppelter Feldschlüssel %q", where, f.Key)
				}
				fieldKeys[f.Key] = true
				if !contains(fieldTypes, f.Type) {
					bad("%s: Feld %q hat unbekannten Typ %q", where, f.Key, f.Type)
				}
				if f.Type == "select" && len(f.Options) == 0 {
					bad("%s: Feld %q ist ein select ohne Optionen", where, f.Key)
				}
			}
			if part.Table == nil {
				continue
			}
			t := part.Table
			if t.Key == "" || !keyPattern.MatchString(t.Key) {
				bad("%s: ungültiger Tabellenschlüssel %q", where, t.Key)
			} else if tableKeys[t.Key] {
				bad("%s: doppelter Tabellenschlüssel %q", where, t.Key)
			}
			tableKeys[t.Key] = true
			if len(t.Cols) == 0 {
				bad("%s: Tabelle %q hat keine Spalten", where, t.Key)
			}
			colKeys := map[string]bool{}
			depends := map[string]string{}
			for _, c := range t.Cols {
				if c.Key == "" || !keyPattern.MatchString(c.Key) {
					bad("%s: Tabelle %q: ungültiger Spaltenschlüssel %q", where, t.Key, c.Key)
				} else if colKeys[c.Key] {
					bad("%s: Tabelle %q: doppelte Spalte %q", where, t.Key, c.Key)
				}
				colKeys[c.Key] = true
				if !contains(colTypes, c.Type) {
					bad("%s: Spalte %q hat unbekannten Typ %q", where, c.Key, c.Type)
				}
				if c.Type == "select" && len(c.Options) == 0 {
					bad("%s: Spalte %q ist ein select ohne Optionen", where, c.Key)
				}
				if c.DependsOnCol != "" {
					depends[c.Key] = c.DependsOnCol
				}
			}
			for col, target := range depends {
				if !colKeys[target] {
					bad("%s: Spalte %q hängt von unbekannter Spalte %q ab", where, col, target)
				}
			}
			for _, name := range append(append([]string{}, t.Match...), t.Diff...) {
				if !colKeys[name] {
					bad("%s: Tabelle %q verweist auf unbekannte Spalte %q", where, t.Key, name)
				}
			}
		}
	}
	deps := map[string]bool{}
	for _, sec := range p.Sections {
		for _, part := range sec.Parts {
			for _, f := range part.Fields {
				if f.DependsOn != "" {
					deps[f.DependsOn] = true
				}
			}
		}
	}
	for key := range deps {
		if !fieldKeys[key] {
			bad("Feld hängt von unbekanntem Feld %q ab", key)
		}
	}
	for _, s := range p.Symbols {
		if s.Key == "" || s.Char == "" || s.Name == "" {
			bad("Symbol %q: Schlüssel, Zeichen und Name müssen gesetzt sein", s.Key)
		}
	}
	for _, v := range p.Views {
		if v.Name == "" || v.Image == "" || v.W <= 0 || v.H <= 0 {
			bad("Ansicht %q: Name, Bild und Größe müssen gesetzt sein", v.Name)
		}
	}
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// BuiltinManifest beschreibt den eingebauten Bogen. Er wird beim ersten Start in
// die Datenbank übernommen und bleibt dort als „builtin“ geschützt.
func BuiltinManifest() Manifest {
	return Manifest{
		ID:                "physiotherapy-icf",
		Name:              "Physiotherapeutischer Befund (ICF-orientiert)",
		Version:           "1.0.0",
		Profession:        "physiotherapy",
		Language:          "de",
		Licence:           "CC-BY-SA-4.0",
		Author:            "PhysioBase",
		Description:       "The assessment form built into PhysioBase: patient data, red and yellow flags, history, inspection, physical examination, ICF problem analysis, prognosis and treatment plan, with optional specialty sections and a body chart.",
		Homepage:          "https://github.com/dobo290/therapy-docs",
		MinimumAppVersion: "0.27.0",
		ReviewStatus:      "not-reviewed",
		Tags:              []string{"icf", "screening", "body-chart", "outcome-measures"},
	}
}

// Builtin ist der einkompilierte Bogen aus internal/befund.
func Builtin() (Package, Manifest) {
	f := befund.DefaultForm()
	return Package{Format: Format, Sections: f.Sections, Symbols: f.Symbols, Views: f.Views}, BuiltinManifest()
}

//go:embed defaults/*.json
var defaults embed.FS

// Examples sind die mitgelieferten Beispielbögen (Ergotherapie und Logopädie,
// je englisch und deutsch) aus dem Repository therapy-docs.
func Examples() ([]Package, []Manifest, error) {
	entries, err := defaults.ReadDir("defaults")
	if err != nil {
		return nil, nil, err
	}
	var names []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".schema.json") {
			names = append(names, strings.TrimSuffix(e.Name(), ".schema.json"))
		}
	}
	sort.Strings(names)
	var packages []Package
	var manifests []Manifest
	for _, name := range names {
		schemaJSON, err := defaults.ReadFile("defaults/" + name + ".schema.json")
		if err != nil {
			return nil, nil, err
		}
		manifestJSON, err := defaults.ReadFile("defaults/" + name + ".manifest.json")
		if err != nil {
			return nil, nil, err
		}
		p, m, err := Parse(schemaJSON, manifestJSON)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", name, err)
		}
		packages = append(packages, p)
		manifests = append(manifests, m)
	}
	return packages, manifests, nil
}
