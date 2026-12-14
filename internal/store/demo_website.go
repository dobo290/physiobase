package store

import (
	"context"
	"fmt"
	"time"
)

// seedWebsiteDemo fills the public website and its statistics for the demo.
// Called from SeedDemo (after ResetDemo has removed the previous demo content).
func (s *Store) seedWebsiteDemo(ctx context.Context) error {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM website_pages`).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	pages := []struct{ slug, title, desc, body string }{
		{"start", "Physiotherapie Sonnenschein", "Praxis für Physiotherapie mit persönlicher Betreuung in Musterstadt.", "Willkommen in unserer Praxis. Wir behandeln Rücken-, Gelenk- und Bewegungsbeschwerden – mit einem Plan, der zu Ihrem Alltag passt.\n\n[Unsere Leistungen](/leistungen) · [Kontakt und Anfahrt](/kontakt)"},
		{"team", "Unser Team", "Lernen Sie das Team der Praxis Sonnenschein kennen.", "## Wir sind für Sie da\n\n**Anna Berger** – Physiotherapeutin, Schwerpunkt Orthopädie und Gangschulung.\n\n**Tobias Kern** – Physiotherapeut, Schwerpunkt Rückenschmerz und Manuelle Therapie."},
		{"leistungen", "Leistungen", "Physiotherapie, Manuelle Therapie und mehr in der Praxis Sonnenschein.", "## Individuelle Physiotherapie\n\nNach einer gründlichen Befunderhebung planen wir Ihre Therapie gemeinsam mit Ihnen.\n\n## Termine\n\nSie erreichen uns telefonisch oder über [Kontakt](/kontakt)."},
		{"praxis", "Die Praxis", "Barrierefreie Räume und persönliche Betreuung in der Praxis Sonnenschein.", "## Helle Räume, kurze Wege\n\nUnsere Praxis liegt zentral und ist mit öffentlichen Verkehrsmitteln gut erreichbar."},
		{"aktuelles", "Aktuelles", "Neuigkeiten und Hinweise aus der Praxis Sonnenschein.", "## Hinweis zur Terminvergabe\n\nNeue Termine vergeben wir derzeit innerhalb von zwei Wochen."},
		{"faq", "Häufige Fragen", "Antworten auf häufige Fragen zu Terminen und Behandlungen.", "## Was muss ich zum ersten Termin mitbringen?\n\nIhre Verordnung und bequeme Kleidung."},
		{"kontakt", "Kontakt", "So erreichen Sie die Praxis Sonnenschein.", "## Kontakt\n\nTelefon: 01234 56789\n\nE-Mail: praxis@example.org\n\n**Anschrift**\nMusterstraße 12, 12345 Musterstadt"},
		{"impressum", "Impressum", "Impressum der Praxis Sonnenschein.", "## Anbieter nach § 5 DDG\n\nPraxis Sonnenschein, Musterstraße 12, 12345 Musterstadt\n\nE-Mail: praxis@example.org\n\n## Berufsangaben\n\nPhysiotherapeutin, Bundesrepublik Deutschland. Zuständige Aufsichtsbehörde und Kammer: Demo-Angaben."},
		{"datenschutz", "Datenschutz", "Datenschutzerklärung der Praxis Sonnenschein.", "## Verantwortlicher\n\nPraxis Sonnenschein, Musterstraße 12, 12345 Musterstadt, praxis@example.org\n\n## Ihre Rechte\n\nSie haben nach Maßgabe der DSGVO Rechte auf Auskunft, Berichtigung, Löschung und Beschwerde bei einer Datenschutzaufsichtsbehörde."},
	}
	for _, p := range pages {
		if err := s.SaveWebsitePage(ctx, p.slug, WebsitePage{Title: p.title, Body: p.body, Description: p.desc}, true); err != nil {
			return err
		}
	}
	now := time.Now()
	paths := []struct {
		path string
		n    int
	}{{"/", 5}, {"/team", 3}, {"/leistungen", 4}, {"/kontakt", 2}}
	refs := []string{"", "", "google.de", "praxis.example.org"}
	for i := 14; i >= 1; i-- {
		day := websiteDay(now.AddDate(0, 0, -i))
		accepted, total := 3+(14-i)%3, 4+(14-i)%2
		for j := 0; j < accepted; j++ {
			if err := s.RecordWebsiteConsent(ctx, day, fmt.Sprintf("demo-%s-%d", day, j), true, now); err != nil {
				return err
			}
		}
		for j := accepted; j < total; j++ {
			if err := s.RecordWebsiteConsent(ctx, day, fmt.Sprintf("demo-%s-%d", day, j), false, now); err != nil {
				return err
			}
		}
		for j, pp := range paths {
			count := pp.n - (i % 2)
			if count < 1 {
				count = 1
			}
			for k := 1; k < count; k++ {
				visitor := fmt.Sprintf("demo-%s-%d", day, (j+k)%accepted)
				if err := s.RecordWebsiteView(ctx, day, visitor, pp.path, refs[(j+i+k)%len(refs)], 200, now); err != nil {
					return err
				}
			}
		}
		if i%4 == 0 {
			if err := s.RecordWebsiteView(ctx, day, fmt.Sprintf("demo-%s-0", day), "/alte-seite", "google.de", 404, now); err != nil {
				return err
			}
		}
	}
	return nil
}
