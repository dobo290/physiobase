package web

import (
	"net/http"
	"time"

	"golang.org/x/text/language"
)

type uiLanguage string

var languageMatcher = language.NewMatcher([]language.Tag{language.German, language.English, language.Dutch})

func requestLanguage(r *http.Request) uiLanguage {
	if c, err := r.Cookie("pb_lang"); err == nil && validLanguage(c.Value) {
		return uiLanguage(c.Value)
	}
	_, index := language.MatchStrings(languageMatcher, r.Header.Get("Accept-Language"))
	return [...]uiLanguage{"de", "en", "nl"}[index]
}

func validLanguage(lang string) bool { return lang == "de" || lang == "en" || lang == "nl" }

func (s *Server) setLanguage(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1024)
	lang := r.PostFormValue("lang")
	if !validLanguage(lang) {
		http.Error(w, "Ungültige Sprache", http.StatusBadRequest)
		return
	}
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: Secure follows the configured HTTPS origin, as for the session cookie.
		Name: "pb_lang", Value: lang, Path: "/", MaxAge: 365 * 86400,
		HttpOnly: true, Secure: s.cfg.IsHTTPS(), SameSite: http.SameSiteLaxMode,
	})
	target := "/"
	switch r.PostFormValue("page") {
	case "login", "first_start":
		target = "/login"
	case "login_2fa":
		target = "/login/2fa"
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func (l uiLanguage) Day(t time.Time) string {
	switch l {
	case "en":
		return t.Format("Monday, 02.01.2006")
	case "nl":
		return [...]string{"zondag", "maandag", "dinsdag", "woensdag", "donderdag", "vrijdag", "zaterdag"}[t.Weekday()] + t.Format(", 02.01.2006")
	}
	return dayLabel(t)
}

// Only translate explicit UI labels, never patient records or practice content.
func (l uiLanguage) T(key string) string {
	if pair, ok := labels[key]; ok {
		switch l {
		case "en":
			return pair.en
		case "nl":
			return pair.nl
		}
	}
	return key
}

var labels = map[string]struct{ en, nl string }{
	"Praxiswebsite":             {"Practice website", "Praktijkwebsite"},
	"Startseite":                {"Home", "Startpagina"},
	"Team":                      {"Team", "Team"},
	"Leistungen":                {"Services", "Behandelingen"},
	"Praxis":                    {"Practice", "Praktijk"},
	"Aktuelles":                 {"News", "Nieuws"},
	"Häufige Fragen":            {"Frequently asked questions", "Veelgestelde vragen"},
	"Kontakt":                   {"Contact", "Contact"},
	"Impressum":                 {"Legal notice", "Colofon"},
	"Datenschutz":               {"Privacy", "Privacy"},
	"Seite bearbeiten":          {"Edit page", "Pagina bewerken"},
	"Hinweise & Öffnungszeiten": {"Notices & opening hours", "Mededelingen en openingstijden"},
	"Statistik":                 {"Statistics", "Statistieken"},
	"Beispielseite – direkt anpassen und als Entwurf speichern.":                     {"Sample page – customise it and save as a draft.", "Voorbeeldpagina – pas de tekst aan en sla deze op als concept."},
	"Eine Fassung ist veröffentlicht. Ein neuer Entwurf ändert diese Fassung nicht.": {"A version is live. A new draft will not change it.", "Er is een versie gepubliceerd. Een nieuw concept verandert die niet."},
	"Diese Seite ist nicht veröffentlicht.":                                          {"This page is not published.", "Deze pagina is niet gepubliceerd."},
	"Öffentlicher Website-Port aus.":                                                 {"Public website port disabled.", "Openbare websitepoort uitgeschakeld."},
	"Zur Vorschau ↓":                                                                 {"Go to preview ↓", "Naar voorbeeld ↓"},
	"Titel":                                                                          {"Title", "Titel"},
	"Beschreibung (optional, max. 300 Zeichen)":                                      {"Description (optional, max. 300 characters)", "Beschrijving (optioneel, max. 300 tekens)"},
	"Titelbild (optional)":                                                           {"Cover image (optional)", "Omslagfoto (optioneel)"},
	"Kein Titelbild":                                                                 {"No cover image", "Geen omslagfoto"},
	"Inhalt (Markdown)":                                                              {"Content (Markdown)", "Inhoud (Markdown)"},
	"Entwurf speichern":                                                              {"Save draft", "Concept opslaan"},
	"Vorschau aktualisieren":                                                         {"Refresh preview", "Voorbeeld vernieuwen"},
	"Diese Fassung veröffentlichen":                                                  {"Publish this version", "Deze versie publiceren"},
	"Inhaltsmodul hinzufügen":                                                        {"Add content block", "Inhoudsblok toevoegen"},
	"Modul":                                                                          {"Block", "Blok"},
	"An den Entwurf anhängen und speichern":                                          {"Append to draft and save", "Aan concept toevoegen en opslaan"},
	"Zurück zum Editor ↑":                                                            {"Back to editor ↑", "Terug naar editor ↑"},
	"Vorschau":                                                                       {"Preview", "Voorbeeld"},
	"Privat · nicht öffentlich":                                                      {"Private · not public", "Privé · niet openbaar"},
	"Handybreite":                                                                    {"Phone width", "Telefoonbreedte"},
	"In neuem Tab öffnen":                                                            {"Open in new tab", "Openen in nieuw tabblad"},
	"Website-Bilder und Platzierung":                                                 {"Website images and placement", "Websiteafbeeldingen en plaatsing"},
	"Design für die gesamte Website":                                                 {"Site-wide design", "Ontwerp voor de hele website"},
	"Kontaktformular":                                                                {"Contact form", "Contactformulier"},
	"Eigene Website aus einem Ordner":                                                {"Custom website from a folder", "Eigen website vanuit een map"},
	"Besucherstatistik":                                                              {"Visitor statistics", "Bezoekersstatistieken"},
	"Veröffentlichung zurückziehen":                                                  {"Unpublish", "Publicatie intrekken"},
	"Nicht gespeichert · Vorschau wird aktualisiert …":                               {"Unsaved · updating preview …", "Niet opgeslagen · voorbeeld wordt bijgewerkt …"},
	"Nicht gespeichert · Bitte Eingaben prüfen.":                                     {"Unsaved · check your entries.", "Niet opgeslagen · controleer de invoer."},
	"Private Vorschau · Änderungen nicht gespeichert":                                {"Private preview · changes not saved", "Privévoorbeeld · wijzigingen niet opgeslagen"},
	"Private Vorschau":                                                               {"Private preview", "Privévoorbeeld"},
	"Anmelden":                                                                       {"Sign in", "Inloggen"},
	"Benutzername":                                                                   {"Username", "Gebruikersnaam"},
	"Passwort":                                                                       {"Password", "Wachtwoord"},
	"oder":                                                                           {"or", "of"},
	"Mit Passkey anmelden":                                                           {"Sign in with a passkey", "Inloggen met een passkey"},
	"Als App nutzen: im Browser":                                                     {"To use as an app, choose", "Als app gebruiken: kies"},
	"Zum Home-Bildschirm":                                                            {"Add to Home Screen", "Zet op beginscherm"},
	"hinzufügen (iOS: Teilen-Symbol) – dann startet PhysioBase ohne Adressleiste.": {"in the browser (iOS: Share) to launch PhysioBase without an address bar.", "in de browser (iOS: Deel) om PhysioBase zonder adresbalk te starten."},
	"Zwei-Faktor-Anmeldung": {"Two-factor sign-in", "Inloggen in twee stappen"},
	"Angemeldet als":        {"Signing in as", "Inloggen als"},
	"Gib den sechsstelligen Code aus deiner Authenticator-App ein.": {"Enter the six-digit code from your authenticator app.", "Voer de zescijferige code van je authenticator-app in."},
	"Kein Gerät zur Hand?":                {"Device unavailable?", "Geen apparaat bij de hand?"},
	"Wiederherstellungscode":              {"Recovery code", "Herstelcode"},
	"Mit Wiederherstellungscode anmelden": {"Sign in with a recovery code", "Inloggen met een herstelcode"},
	"Jeder Code gilt einmal. Danach im Konto neue Codes erzeugen, indem die Zwei-Faktor-Anmeldung neu eingerichtet wird.": {"Each code works once. Set up two-factor authentication again in your account to generate new codes.", "Elke code werkt één keer. Stel tweestapsverificatie opnieuw in via je account om nieuwe codes te maken."},
	"Abbrechen": {"Cancel", "Annuleren"},
	"Zu viele Anmeldeversuche, bitte gleich nochmal.":                            {"Too many sign-in attempts. Try again shortly.", "Te veel inlogpogingen. Probeer het zo opnieuw."},
	"Dieser Wiederherstellungscode gilt nicht (oder wurde schon benutzt).":       {"Invalid or previously used recovery code.", "Ongeldige of al gebruikte herstelcode."},
	"Der Code stimmt nicht oder ist abgelaufen.":                                 {"Incorrect or expired code.", "De code is onjuist of verlopen."},
	"Benutzername oder Passwort falsch.":                                         {"Incorrect username or password.", "Onjuiste gebruikersnaam of onjuist wachtwoord."},
	"Für dieses Konto ist ein Passkey eingerichtet. Bitte mit Passkey anmelden.": {"Please sign in with the passkey registered for this account.", "Log in met de passkey voor dit account."},
	"Übersicht":            {"Overview", "Overzicht"},
	"Patienten":            {"Patients", "Patiënten"},
	"Befundsuche":          {"Search assessments", "Onderzoeken zoeken"},
	"Wissen":               {"Knowledge", "Kennis"},
	"Tests":                {"Tests", "Tests"},
	"Termine":              {"Appointments", "Afspraken"},
	"Handouts":             {"Handouts", "Hand-outs"},
	"Abrechnung":           {"Billing", "Facturatie"},
	"Recall":               {"Follow-up", "Nazorg"},
	"Neuigkeiten":          {"Updates", "Nieuws"},
	"Konto":                {"Account", "Account"},
	"Verwaltung":           {"Management", "Beheer"},
	"Bereiche":             {"Sections", "Onderdelen"},
	"Navigation":           {"Navigation", "Navigatie"},
	"Alle anzeigen":        {"Show all", "Alles tonen"},
	"Keine Hinweise.":      {"No notifications.", "Geen meldingen."},
	"Hell-/Dunkelmodus":    {"Light/dark mode", "Lichte/donkere modus"},
	"Abmelden":             {"Sign out", "Uitloggen"},
	"+ Neu":                {"+ New", "+ Nieuw"},
	"Patient":              {"Patient", "Patiënt"},
	"Termin":               {"Appointment", "Afspraak"},
	"Notiz":                {"Note", "Notitie"},
	"Sperrzeit / Urlaub":   {"Blocked time / leave", "Blokkade / verlof"},
	"Wissen durchsuchen …": {"Search knowledge …", "Kennis doorzoeken …"},
	"Wissen durchsuchen":   {"Search knowledge", "Kennis doorzoeken"},
	"+ Patient":            {"+ Patient", "+ Patiënt"},
	"+ Termin":             {"+ Appointment", "+ Afspraak"},
	"+ Eintrag":            {"+ Entry", "+ Bericht"},
	"Praxis-Kennzahlen":    {"Practice metrics", "Praktijkcijfers"},
	"Termine heute":        {"Appointments today", "Afspraken vandaag"},
	"Offene Verordnungen":  {"Open prescriptions", "Openstaande verwijzingen"},
	"Offene Abrechnung":    {"Outstanding billing", "Openstaande facturatie"},
	"Fällige Recalls":      {"Follow-ups due", "Geplande opvolging"},
	"Wissen durchsuchen: Knie, Sehne, Lachman …": {"Search knowledge: knee, tendon, Lachman …", "Kennis doorzoeken: knie, pees, Lachman …"},
	"Suche":                                 {"Search", "Zoeken"},
	"Suchen":                                {"Search", "Zoeken"},
	"Tagesplan":                             {"Today's schedule", "Dagplanning"},
	"Im Kalender öffnen →":                  {"Open calendar →", "Agenda openen →"},
	"Heute keine Termine.":                  {"No appointments today.", "Vandaag geen afspraken."},
	"Termin anlegen":                        {"Create appointment", "Afspraak maken"},
	"Zuletzt gesehen":                       {"Recently seen", "Recent gezien"},
	"Behandlungen der letzten sieben Tage.": {"Treatments in the last seven days.", "Behandelingen van de afgelopen zeven dagen."},
	"Noch keine Behandlungen dokumentiert.": {"No treatments recorded yet.", "Nog geen behandelingen vastgelegd."},
	"Nachkontrolle fällig":                  {"Follow-up due", "Controle nodig"},
	"Alle Recalls →":                        {"All follow-ups →", "Alle controles →"},
	"Letzte Messung älter als 14 Tage, kein Folgetermin vereinbart.": {"Last measurement over 14 days ago, no follow-up booked.", "Laatste meting meer dan 14 dagen geleden, geen vervolgafspraak."},
	"Tage":                    {"days", "dagen"},
	"Nichts offen.":           {"Nothing pending.", "Geen openstaande zaken."},
	"Wissen zuletzt geändert": {"Recently updated knowledge", "Recent bijgewerkte kennis"},
	"Einträge, die zuletzt bearbeitet wurden.": {"Recently edited entries.", "Laatst bewerkte berichten."},
	"Sprache":                      {"Language", "Taal"},
	"Ersteinrichtung":              {"Initial setup", "Eerste installatie"},
	"Einrichtungscode":             {"Setup token", "Installatiecode"},
	"Administratorkonto erstellen": {"Create administrator account", "Beheerdersaccount maken"},
	"Code aus dem Serverprotokoll oder aus PHYSIOBASE_SETUP_TOKEN.": {"Use the token from the server log or PHYSIOBASE_SETUP_TOKEN.", "Gebruik de code uit het serverlogboek of PHYSIOBASE_SETUP_TOKEN."},
	"Mindestens 10 Zeichen, höchstens 72 Byte.":                     {"At least 10 characters, up to 72 bytes.", "Minimaal 10 tekens, maximaal 72 bytes."},
	"Einrichtungscode ungültig.":                                    {"Invalid setup token.", "Ongeldige installatiecode."},
	"Benutzername oder Passwort unzulässig.":                        {"Invalid username or weak password.", "Ongeldige gebruikersnaam of zwak wachtwoord."},
}
