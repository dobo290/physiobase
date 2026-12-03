package web

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"forge.gpl-nas.de/physiobase/internal/store"
)

// exportSection beschreibt einen auswählbaren Teil des Patientenexports.
type exportSection struct {
	Key, Label, Hint string
}

var exportSections = []exportSection{
	{"stammdaten", "Stammdaten", "Name, Geburtsdatum, Kontakt, Kostenträger, Notizen"},
	{"befunde", "Befunde", "Alle Befunde mit Feldern, Tabellen und Körperschemata"},
	{"revisionen", "Frühere Befundfassungen", "Jede gespeicherte Vorfassung mit Bearbeiter und Zeitpunkt"},
	{"verlauf", "Behandlungsverlauf", "Einträge mit Datum, Ziel und Notiz"},
	{"termine", "Termine", "Alle Termine, auch abgesagte, mit Behandler und Status"},
	{"verordnungen", "Verordnungen", "GKV- und Privatverordnungen mit Maßnahmen und Preisen"},
	{"tests", "Tests und Assessments", "Zugeordnete Tests und ihre Einzeldurchführungen"},
	{"zusammenfassungen", "Zusammenfassungen", "Für den Patienten erstellte Zusammenfassungen"},
	{"dokumente", "Dokumente", "Hochgeladene Unterlagen, einschließlich der Originaldateien"},
	{"protokoll", "Protokoll", "Wer wann auf die Akte zugegriffen oder sie geändert hat"},
}

// adminPatientExport zeigt die Auswahl für den Patientenexport.
func (s *Server) adminPatientExport(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	p, err := s.st.Patient(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, "patient_export", http.StatusOK, map[string]any{
		"P": p, "Sections": exportSections, "Error": r.URL.Query().Get("fehler"),
	})
}

// exportWriter sammelt die Dateien für das ZIP.
type exportWriter struct {
	zw   *zip.Writer
	root string
	err  error
}

func (e *exportWriter) addJSON(name string, v any) {
	if e.err != nil {
		return
	}
	f, err := e.zw.Create(e.root + "/" + name)
	if err != nil {
		e.err = err
		return
	}
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	e.err = enc.Encode(v)
}

func (e *exportWriter) addText(name, text string) {
	if e.err != nil {
		return
	}
	f, err := e.zw.Create(e.root + "/" + name)
	if err != nil {
		e.err = err
		return
	}
	_, e.err = f.Write([]byte(text))
}

func (e *exportWriter) addFile(name, src string) {
	if e.err != nil {
		return
	}
	data, err := os.ReadFile(src) //nolint:gosec // G304: Pfad aus dem Datenverzeichnis, Name aus der Datenbank
	if err != nil {
		return // fehlende Datei überspringen, der Export bleibt nutzbar
	}
	f, err := e.zw.Create(e.root + "/" + name)
	if err != nil {
		e.err = err
		return
	}
	_, e.err = f.Write(data)
}

// downloadPatientExport erzeugt das ZIP mit den gewählten Teilen.
func (s *Server) downloadPatientExport(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	p, err := s.st.Patient(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	chosen := map[string]bool{}
	for _, c := range r.Form["teil"] {
		chosen[c] = true
	}
	if len(chosen) == 0 {
		redirect(w, r, "/admin/patient/%d/export?fehler=%s", id,
			urlPathEscape("Bitte mindestens einen Teil auswählen."))
		return
	}

	ctx := r.Context()
	slug := exportSlug(p.Name)
	root := fmt.Sprintf("%s-%d-%s", slug, p.ID, time.Now().Format("2006-01-02"))

	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition",
		fmt.Sprintf(`attachment; filename="patient-%d-%s.zip"`, p.ID, time.Now().Format("2006-01-02")))
	w.Header().Set("Cache-Control", "no-store")

	zw := zip.NewWriter(w)
	defer func() {
		if err := zw.Close(); err != nil {
			s.log.Error("export zip schließen", "err", err)
		}
	}()
	out := &exportWriter{zw: zw, root: root}

	out.addText("LIESMICH.txt", exportReadme(p, chosen, chosen == nil))
	if chosen["stammdaten"] {
		out.addJSON("stammdaten.json", p)
	}
	if chosen["befunde"] {
		bs, err := s.st.Befunde(ctx, id)
		if err != nil {
			s.log.Error("export befunde", "err", err)
			return
		}
		out.addJSON("befunde.json", bs)
		if chosen["revisionen"] {
			var all []store.BefundRevision
			for _, b := range bs {
				rs, err := s.st.BefundRevisions(ctx, b.ID)
				if err != nil {
					s.log.Error("export revisionen", "err", err)
					continue
				}
				all = append(all, rs...)
			}
			out.addJSON("befund-revisionen.json", all)
		}
	}
	if chosen["verlauf"] {
		ss, err := s.st.Sessions(ctx, id)
		if err != nil {
			s.log.Error("export verlauf", "err", err)
			return
		}
		out.addJSON("behandlungsverlauf.json", ss)
	}
	if chosen["termine"] {
		as, err := s.st.AllPatientAppointments(ctx, id)
		if err != nil {
			s.log.Error("export termine", "err", err)
			return
		}
		out.addJSON("termine.json", as)
	}
	if chosen["verordnungen"] {
		rx, err := s.st.Prescriptions(ctx, id)
		if err != nil {
			s.log.Error("export verordnungen", "err", err)
			return
		}
		out.addJSON("verordnungen.json", rx)
	}
	if chosen["tests"] {
		out.addJSON("tests.json", s.exportTests(r, id))
	}
	if chosen["zusammenfassungen"] {
		sm, err := s.st.Summaries(ctx, id)
		if err != nil {
			s.log.Error("export zusammenfassungen", "err", err)
			return
		}
		out.addJSON("zusammenfassungen.json", sm)
	}
	if chosen["dokumente"] {
		docs, err := s.st.Docs(ctx, id)
		if err != nil {
			s.log.Error("export dokumente", "err", err)
			return
		}
		out.addJSON("dokumente.json", docs)
		for _, d := range docs {
			name := filepath.Base(d.Filename)
			if name == "" || strings.HasPrefix(name, ".") {
				continue
			}
			out.addFile("dokumente/"+name, filepath.Join(s.cfg.DocsDir, name))
		}
	}
	if chosen["protokoll"] {
		entries, err := s.st.AuditLog(ctx, id, 1000)
		if err != nil {
			s.log.Error("export protokoll", "err", err)
			return
		}
		out.addJSON("protokoll.json", entries)
	}

	if out.err != nil {
		s.log.Error("export zip", "err", out.err)
		return
	}

	s.audit(r, "export", "patient", id, id,
		auditDetail("Patientenexport erstellt (%s)", strings.Join(sortedKeys(chosen), ", ")))
}

// exportTests sammelt die dem Patienten zugeordneten Tests mit ihren Läufen.
func (s *Server) exportTests(r *http.Request, pid int64) []map[string]any {
	tests, err := s.st.PatientTests(r.Context(), pid)
	if err != nil {
		return nil
	}
	out := make([]map[string]any, 0, len(tests))
	for _, t := range tests {
		runs, err := s.st.TestRuns(r.Context(), pid, t.ID)
		if err != nil {
			continue
		}
		out = append(out, map[string]any{"test": t, "durchfuehrungen": runs})
	}
	return out
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for _, s := range exportSections {
		if m[s.Key] {
			out = append(out, s.Label)
		}
	}
	return out
}

// exportSlug macht aus dem Patientennamen einen dateisystemfreundlichen Teil.
func exportSlug(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == 'ä' || r == 'ö' || r == 'ü' || r == 'ß' || r == ' ' || r == '-' || r == '_':
			b.WriteRune('-')
		}
	}
	s := strings.Trim(b.String(), "-")
	for strings.Contains(s, "--") {
		s = strings.ReplaceAll(s, "--", "-")
	}
	if s == "" {
		s = "patient"
	}
	if len(s) > 40 {
		s = s[:40]
	}
	return s
}

// exportReadme erklärt den Empfängern, was in der Datei liegt.
func exportReadme(p store.Patient, chosen map[string]bool, _ bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "PhysioBase – Patientenexport\n")
	fmt.Fprintf(&b, "Erstellt am %s\n\n", time.Now().Format("02.01.2006 15:04"))
	fmt.Fprintf(&b, "Patient: %s (interne Nummer %d)\n", p.Name, p.ID)
	fmt.Fprintf(&b, "Geburtsdatum: %s\n\n", p.Dob)
	b.WriteString("Inhalt:\n")
	for _, s := range exportSections {
		if chosen[s.Key] {
			fmt.Fprintf(&b, "  - %s (%s)\n", s.Label, s.Hint)
		}
	}
	b.WriteString(`
Hinweise:
- Die JSON-Dateien enthalten die Rohdaten. Datumsangaben stehen im Format
  JJJJ-MM-TT, Beträge in Cent.
- Die Dateien unter "dokumente/" sind die Originalunterlagen.
- Frühere Befundfassungen belegen, wann eine Eintragung geändert wurde
  (§ 630f Abs. 2 BGB).
- Das Protokoll zeigt, wer wann auf die Akte zugegriffen oder sie geändert hat.

Dieser Export dient der Auskunft nach Art. 15 DSGVO und der Datenübertragbarkeit
nach Art. 20 DSGVO. Er ersetzt keine ärztliche oder therapeutische Stellungnahme.
`)
	return b.String()
}
