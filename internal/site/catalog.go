package site

// Section is a public route, not a filesystem path or an application route.
type Section struct {
	Slug, Label, Path string
	Legal             bool
}

var Sections = []Section{
	{"start", "Startseite", "/", false},
	{"team", "Team", "/team", false},
	{"leistungen", "Leistungen", "/leistungen", false},
	{"praxis", "Praxis", "/praxis", false},
	{"aktuelles", "Aktuelles", "/aktuelles", false},
	{"faq", "Häufige Fragen", "/faq", false},
	{"kontakt", "Kontakt", "/kontakt", false},
	{"impressum", "Impressum", "/impressum", true},
	{"datenschutz", "Datenschutz", "/datenschutz", true},
}

func Find(slug string) (Section, bool) {
	if slug == "" {
		slug = "start"
	}
	for _, s := range Sections {
		if s.Slug == slug {
			return s, true
		}
	}
	return Section{}, false
}

// Blocks are editable Markdown starters. Adding one only changes the draft.
type Block struct{ Key, Label, Text string }

var Blocks = []Block{
	{"team", "Teamprofil", "## Unser Team\n\n**Name:** …\n\n**Qualifikationen und Schwerpunkte:** …"},
	{"leistung", "Leistungsbeschreibung", "## Unsere Leistung\n\n**Für wen:** …\n\n**Ablauf:** …"},
	{"zeiten", "Öffnungszeiten", "## Öffnungszeiten\n\n- Montag bis Freitag: …\n- Termine nach Vereinbarung: …"},
	{"anfahrt", "Anfahrt", "## So erreichen Sie uns\n\n**Öffentlicher Nahverkehr:** …\n\n**Parkmöglichkeiten:** …"},
	{"zugang", "Barrierefreiheit", "## Zugang zur Praxis\n\n**Eingang und Aufzug:** …\n\n**Unterstützung vor Ort:** …"},
	{"erstbesuch", "Checkliste zum Erstbesuch", "## Ihr erster Termin\n\nBitte bringen Sie mit:\n\n- …\n- …"},
	{"frage", "Frage und Antwort", "## Häufige Frage\n\n**Frage:** …\n\n**Antwort:** …"},
	{"meldung", "Praxismeldung", "## Aktuelles aus der Praxis\n\n**Datum:** …\n\n…"},
	{"kontakt", "Kontaktmöglichkeiten", "## Kontakt\n\n**Telefon:** …\n\n**E-Mail:** …"},
	{"kosten", "Kosten und Verordnung", "## Kosten und Verordnung\n\n**Verordnung:** …\n\n**Zuzahlung:** …\n\n**Privatleistungen:** …"},
	{"terminablauf", "Ablauf Ihrer Behandlung", "## So läuft Ihre Behandlung ab\n\n1. Anmeldung und Befunderhebung\n2. Gemeinsame Zielplanung\n3. Behandlungstermine\n4. Abschluss und Übungen für zu Hause"},
	{"absage", "Termin absagen", "## Termin absagen\n\nBitte sagen Sie Termine mindestens 24 Stunden vorher ab. So erreichen Sie uns: …"},
	{"notfall", "Wichtiger Hinweis", "## Wichtiger Hinweis\n\nBei akuten Notfällen wenden Sie sich bitte an den ärztlichen Bereitschaftsdienst oder den Notruf 112. Dieses Formular ist nicht für medizinische Notfälle geeignet."},
	{"ausstattung", "Praxis und Ausstattung", "## Unsere Praxis\n\n**Behandlungsräume:** …\n\n**Geräte und Hilfsmittel:** …\n\n**Barrierefreiheit:** …"},
	{"sprachen", "Sprachen und Unterstützung", "## Sprachen und Unterstützung\n\n**Beratungssprachen:** …\n\n**Unterstützung bei Verständigung oder Mobilität:** …"},
	{"teamweitere", "Weiteres Teammitglied", "## Weitere Kollegin oder weiterer Kollege\n\n**Name:** …\n\n**Qualifikationen und Schwerpunkte:** …"},
}

const Imprint = `## Anbieter nach § 5 DDG

{{Praxis und vollständiger Name des Anbieters}}
{{Ladungsfähige Anschrift}}
{{E-Mail und weiterer direkter Kontakt}}

## Berufsangaben

{{Gesetzliche Berufsbezeichnung und Staat der Verleihung}}
{{Zuständige Aufsichtsbehörde; Kammer und berufsrechtliche Regelungen mit Zugang, soweit einschlägig}}

## Weitere Pflichtangaben

{{Rechtsform, Vertretungsberechtigte, Register und Nummer sowie USt-IdNr., soweit vorhanden}}
{{Verantwortlicher für journalistisch-redaktionelle Inhalte nach § 18 Abs. 2 MStV mit Name und Anschrift, soweit einschlägig}}`

const Privacy = `## Verantwortlicher

{{Name, Anschrift und Kontakt des Verantwortlichen}}
{{Kontakt des Datenschutzbeauftragten, sofern bestellt}}

## Bereitstellung der Website

{{Hosting und Reverse Proxy: Anbieter, verarbeitete Verbindungs- und Protokolldaten, Zwecke, Rechtsgrundlage, Empfänger, Speicherfrist und etwaige Drittlandübermittlung}}

## Kontaktaufnahme

{{Kontaktwege, verarbeitete Daten, Zweck und Rechtsgrundlage, Empfänger und Löschfristen}}

## Ihre Rechte

Sie können nach Maßgabe der DSGVO Auskunft, Berichtigung, Löschung, Einschränkung der Verarbeitung und Datenübertragbarkeit verlangen. Sie können einer Verarbeitung unter den gesetzlichen Voraussetzungen widersprechen und erteilte Einwilligungen für die Zukunft widerrufen. Außerdem haben Sie das Recht, sich bei einer Datenschutzaufsichtsbehörde zu beschweren.

{{Kontakt der zuständigen Datenschutzaufsichtsbehörde}}`
