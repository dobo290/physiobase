# Bedienung & Features – Handbuch für den Praxisalltag

**Stand:** 28.12.2026 · **Version:** 0.32.0 · *English: [Usage & Features](user-guide.md) / [Wiki (EN)](Usage-and-Features)*

Dieses Handbuch erklärt die tägliche Bedienung von **PhysioBase** – nach Arbeitsbereichen geordnet, zum schnellen Nachschlagen für Therapeut\*innen, Empfang/Assistenz, Redaktion und Admins.

---

## Sprache und Website-Vorschau

Bei der Anmeldung oder unten auf der Seite **Deutsch**, **English** oder
**Nederlands** auswählen. Die Auswahl gilt für diesen Browser. Nicht alle
Bereiche sind übersetzt; Patientenakten und Vorlagen bleiben unverändert.
Bei einer neuen Installation zuerst mit dem Einmalcode das erste Admin-Konto anlegen.

Unter **Admin → Praxiswebsite** erscheint die Beispielseite nur, wenn noch
kein Startseitenentwurf existiert. Titel, Beschreibung, Titelbild und Text
ändern: Nach einer halben Sekunde aktualisiert sich die private Vorschau.
**Handybreite** und **In neuem Tab öffnen** zeigen weitere Ansichten.
Auf kleinen Bildschirmen führen Sprunglinks zum Editor und zurück. Ohne
JavaScript **Vorschau aktualisieren** wählen. Vor Seitenwechsel oder Bildupload
**Entwurf speichern**. Erst nach Prüfung von Inhalt, Impressum und Datenschutz
**Diese Fassung veröffentlichen**. Der öffentliche Port muss dafür erreichbar sein.

## Inhaltsverzeichnis

1. [Schnelleinstieg, Oberfläche & Kürzel](#1-schnelleinstieg-oberfläche--kürzel)
2. [Rollen & Zugriffsrechte – Wer darf was?](#2-rollen--zugriffsrechte--wer-darf-was)
3. [Patient\*innen & Patientenakte](#3-patientinnen--patientenakte)
4. [Befund, Körperschema, Tests & Vergleich](#4-befund-körperschema-tests--vergleich)
5. [Verordnungen, Tarife & Abrechnung](#5-verordnungen-tarife--abrechnung)
6. [Kalender, Termine, Sperrzeiten & Notizen](#6-kalender-termine-sperrzeiten--notizen)
7. [Heimprogramme (Handouts) & Zusammenfassungen](#7-heimprogramme-handouts--zusammenfassungen)
8. [Wissensdatenbank, Recall & Neuigkeiten](#8-wissensdatenbank-recall--neuigkeiten)
9. [Eigenes Konto, Passkeys & Zwei-Faktor-Anmeldung](#9-eigenes-konto-passkeys--zwei-faktor-anmeldung)
10. [Verwaltung (`/admin`) im Überblick](#10-verwaltung-admin-im-überblick)
11. [Kurz-FAQ: „Wie mache ich …?“](#11-kurz-faq-wie-mache-ich-)

---

## 1. Schnelleinstieg, Oberfläche & Kürzel

### Kopfleiste (oben)
- **Praxisname / Logo (links):** führt zurück zur Startseite (`/`).
- **Wissenssuche (Mitte):** durchsucht die Wissensdatenbank sofort per Volltextsuche (für Empfang ausgeblendet).
- **Glocke (Neuigkeiten):** zeigt ungelesene Praxismeldungen und RSS-Beiträge; Klick öffnet das Kurzmenü, *Alle anzeigen* führt nach `/hinweise`.
- **Sonne / Mond:** schaltet den Hell- oder Dunkelmodus pro Gerät um.
- **Menü-Symbol (`≡`):** klappt die linke Seitenleiste ein oder aus (Zustand wird pro Gerät gespeichert).

### Seitenleiste (links) & `+ Neu`-Schnelldialog
Je nach Rolle erscheinen nur die freigegebenen Bereiche (Übersicht, Patienten, Befundsuche, Wissen, Tests, Termine, Handouts, Abrechnung, Recall, Neuigkeiten, Konto, Verwaltung).
- **`+ Neu` (unten in der Seitenleiste):** legt von jeder Seite aus sofort einen **Termin**, eine **Sperrzeit** oder eine **Notiz** an, ohne die aktuelle Seite verlassen zu müssen.

### Startseite / Übersicht (`/`)
Für Therapeut\*innen und Admins zeigt die Startseite auf einen Blick:
- **KPI-Leiste:** *Termine heute*, *Offene Verordnungen*, *Offene Abrechnung* und *Fällige Recalls*.
- **Tagesplan**, **zuletzt behandelte Patient\*innen**, **fällige Nachkontrollen** und **zuletzt bearbeitete Wissenseinträge**.
- Empfang startet direkt im **Kalender** (`/kalender`), Redaktion direkt im **Wissen** (`/wissen`).

### Tastaturkürzel & schnelle Gesten
| Ort | Kürzel / Geste | Wirkung |
|---|---|---|
| Befund-Editor (`/befund/{id}`) | **`Strg + S`** / **`Cmd + S`** | Befund sofort speichern |
| Tagesplan im Kalender (`/kalender`) | **Rechtsklick** oder **Long-Press** auf freie Fläche | Schnell-Dialog (`+ Neu`) mit angeklickter Uhrzeit, Datum und Behandler\*in vorbefüllt |
| Tagesplan im Kalender (`/kalender`) | **Drag & Drop** eines Blocks | Termin, Sperrzeit oder Notiz auf eine andere Uhrzeit / Spalte verschieben |
| Geöffnete Menüs / Sidebar (mobil) | **`Esc`** | Schließt Kontextmenü oder mobile Seitenleiste |
| Beliebige Seite | **`+ Neu`** in der Seitenleiste | Termin, Sperrzeit oder Notiz direkt anlegen |

---

## 2. Rollen & Zugriffsrechte – Wer darf was?

PhysioBase kennt **vier fest geprüfte Rollen**. Gesperrte Bereiche werden nicht nur ausgeblendet, sondern serverseitig mit `404` abgewiesen.

| Bereich / Funktion | `admin` (Admin) | `user` (Therapeut\*in) | `reception` (Empfang/Assistenz) | `editor` (Redaktion / Orga) |
|---|:---:|:---:|:---:|:---:|
| Übersicht (Dashboard-KPIs) | ✓ | ✓ | — (→ Kalender) | — (→ Wissen) |
| Patient\*innen – Stammdaten & Archiv | ✓ | ✓\* | ✓ | ✓ (über `/admin/patienten`) |
| Patient\*innen – Klinische Akte (Befunde, Verlauf, Verordnungen, Dokumente, Notizen, Zusammenfassungen) | ✓ | ✓\* | **nein** | **nein** |
| Befundsuche (`/befunde`), Recall (`/recall`), Abrechnung (`/abrechnung`) | ✓ | ✓\* | **nein** | **nein** |
| Kalender, Termine, Sperrzeiten, Notizen | ✓ | ✓\* | ✓ | **nein** |
| Wissensdatenbank (`/wissen`) & Handouts | ✓ | ✓ | **nein** | ✓ (Wissen) |
| Website-Schnellmeldungen (Urlaub / Öffnungszeiten) | ✓ | **nein** | **nein** | ✓ |
| Vollständige Verwaltung (`/admin/*`, Benutzer, Backup, Export, Protokoll) | ✓ | **nein** | **nein** | **nein** |

*\*Bei aktivierten **patientenbezogenen Zugriffsrechten** (siehe unten) sehen `user`-Konten nur ihre zugewiesenen Akten und aktive Vertretungen.*

### Patientenbezogene Zugriffsrechte & Vertretungsmodus (Locum)
Ab Version `0.31.0` kann unter `/admin/einstellungen#zugriffsrechte` (oder fest per `PHYSIOBASE_PATIENT_ACCESS=assigned`) der strenge Modus aktiviert werden (§ 203 StGB):
- **Automatische Zuordnung:** Legt eine Therapeut\*in eine neue Akte an, wird sie automatisch als zuständig eingetragen.
- **Einzelzuweisung / befristete Vertretung pro Akte:** Admins vergeben auf der Patientenseite unter **Zugriffsrechte & Vertretung** (`/patient/{id}#zugriff`) dauerhafte Zuständigkeiten oder zeitlich befristete Vertretungen (`Gültig bis`).
- **Teamweite Vertretung (Urlaub / Krankheit):** Unter `/admin/benutzer#vertretungen` kann ein Admin festlegen, dass Person A im Zeitraum *Von–Bis* alle regulär zugewiesenen Akten von Person B einsehen darf. Nach Ablauf des Datums endet der Zugriff automatisch.
- **Schutz sensibler Felder:** Empfang und Redaktion sehen niemals die klinischen Fallnotizen (`Notizen`) oder klinische Zähler und können sie auch beim Speichern von Stammdaten nicht überschreiben.
- **Nachvollziehbarkeit:** Jeder abgewiesene Zugriff wird im unveränderlichen Audit-Protokoll (`/admin/protokoll`) dokumentiert.

---

## 3. Patient\*innen & Patientenakte

### Patientenliste (`/patienten`)
- **Live-Suche** nach Name oder Geburtsdatum, sortiert nach letzter Aktivität (8 Einträge pro Seite mit Vor/Zurück).
- Umschalter zwischen **Aktiven** und **Archivierten** Patient\*innen (Behandlung abgeschlossen).
- **Import:** Über *Befunde importieren* lassen sich `Befund_*.json`-Exporte (aus PhysioBase oder der früheren Standalone-Befundseite) einlesen.

### Auf der Patientenseite (`/patient/{id}`)
Alle klinischen Daten eines Falls liegen übersichtlich auf einer Seite:
- **Befunde** (inkl. *Verlauf der Kernwerte* ab 2 Befunden: NRS, PSFS, Schmerzquellen)
- **Verordnungen** (offen / abgeschlossen, Resteinheiten, Bruttowert, direkter Link *Termine planen*)
- **Termine** (anstehende & vergangene Termine, Sammel-Anlage, Kalender-Abo mit QR-Code)
- **Tests & Fragebögen** (Ergebnisse, Verlaufs-Sparklines & Trend)
- **Behandlungsverlauf** (Datum, Ziel/Maßnahme, Notiz/Re-Test; direkt daraus *📝 Für Patient* erstellen)
- **Zusammenfassungen** (Gesamt- oder Behandlungszusammenfassung zum Drucken oder Mailen)
- **Dokumente** (PDFs, Scans, Fotos – mehrere Dateien gleichzeitig; auf Handy/Tablet direkt fotografierbar)
- **Wissen zum Fall** (verknüpfte Krankheitsbilder/Protokolle) & **Heimprogramme**
- **Zugriffsrechte & Vertretung** (für Admins / bei aktivem Zugriffsmodus)
- **Stammdaten bearbeiten** (Name, Geburtsdatum oder Alter wie `1975` / `03.04.1975`, Adresse, Beruf, Kasse, Ärzte, Kostenträger, E-Mail & ausdrückliche E-Mail-Einwilligung nach Art. 9 DSGVO, Fallnotizen)

### Gleichzeitige Bearbeitung (Bearbeitungskonflikt / Optimistic Locking)
Wenn zwei Personen denselben Patienten, Befund, dieselbe Verordnung oder Zusammenfassung gleichzeitig öffnen und speichern, verhindert PhysioBase stilles Überschreiben:
- Der erste Speicher-Vorgang wird übernommen.
- Der zweite erhält einen deutlichen **Bearbeitungskonflikt-Hinweis** (HTTP `409`) mit dem aktuellen Stand – nichts geht verloren.

### Aufbewahrungspflicht & Löschen (§ 630f Abs. 3 BGB)
- Klinische Daten (Patienten, Befunde, Verlauf, Verordnungen, Dokumente, Zusammenfassungen, Tests, patientengebundene Handouts) sind standardmäßig **10 Jahre ab dem letzten dokumentierten Behandlungseintrag** gegen Löschen gesperrt.
- Die berechnete Frist steht direkt im Löschbereich. Für abgeschlossene Behandlungen stattdessen **Archivieren** verwenden.
- Nur Admins können in begründeten Ausnahmen (z. B. Fehlanlage) vorzeitig mit **Pflichtbegründung** löschen; der Grund landet fälschungssicher im Audit-Protokoll.

---

## 4. Befund, Körperschema, Tests & Vergleich

### Neuen Befund starten
- **`+ Erstbefund`:** legt einen leeren Befund mit dem Praxis-Standardbogen an.
- **`+ Anderer Bogen`:** durchsuchbare Auswahl aller installierten Befundbögen (z. B. Physiotherapie ICF, Ergotherapie, Logopädie).
- **`Re-Befund` / `+ Wiederbefund`:** kopiert einen bestehenden Befund als neue Vorlage – alle Angaben bleiben erhalten, nur Veränderungen werden aktualisiert.

### Im Befund-Editor (`/befund/{id}`)
- **Inhaltsverzeichnis oben:** springt direkt zu jedem Abschnitt; bereits ausgefüllte Abschnitte sind farblich hervorgehoben.
- **Fachbereiche** (Orthopädie, Neurologie, Innere, Gynäkologie, Urologie, Pädiatrie) sind eingeklappt und öffnen sich automatisch, sobald Daten darin stehen.
- **Körperschema:**
  - Drei Modi: **Stempel** (z. B. Schmerz, Parästhesie, Narbe – anpassbar unter `/admin/symbole`), **Schmerzquelle** (`P1`, `P2`… – automatische Nummerierung) und **✏️ Zeichnen** (Freihand).
  - Farbe, Stempelgröße sowie **Rückgängig / Wiederholen** stehen direkt über den Ansichten bereit.
- **Tests im Befund verknüpfen:** über das Suchfeld *Test suchen und verknüpfen* einen Assessment-Fragebogen hinzufügen; Punktsummen und Vollständigkeit werden automatisch berechnet, Vorwerte aus früheren Messungen eingeblendet.
- **Speichern:** per Button oder **`Strg + S` / `Cmd + S`**. Optional ein kurzer *Änderungsgrund* eintragen.

### Revisionssicherheit (§ 630f Abs. 2 BGB), Vergleich, Druck & Export
- **Frühere Fassungen:** Bei jeder inhaltlichen Änderung speichert PhysioBase den vorherigen Stand unveränderlich als Revision (mit Autor\*in, Zeitstempel und Grund). Frühere Fassungen lassen sich schreibgeschützt öffnen.
- **Befunde vergleichen (`/patient/{id}/vergleich`):** vergleicht zwei beliebige Befunde (Standard: ältester gegen neuesten). Tabellenzeilen (z. B. Gelenk/Bewegung) werden zugeordnet und numerische Differenzen als `Δ` angezeigt – auch in **Neutral-Null-Notation** (`0-5-100` → `0-0-125` ergibt `-5 / +25`).
- **Druckansicht:** zeigt ausschließlich ausgefüllte Felder, das Körperschema mit Legende, optional den Behandlungsverlauf und Unterschriftszeilen.
- **Export:** speichert den Befund als JSON-Datei (`Befund_<Name>_<Datum>.json`), die sich bei Bedarf wieder importieren lässt.

### Tests ohne Befund & Verlauf
- Auf der Patientenseite unter **Tests** lassen sich Tests zuordnen, einzeln durchführen (`/patient/{id}/test/{eid}`) und ab 2 Messungen als **Verlaufsdiagramm** (`/patient/{id}/test/{eid}/verlauf`) mit Trend- und Relevanzanzeige ansehen.

---

## 5. Verordnungen, Tarife & Abrechnung

### Verordnungen anlegen & führen (`/rezept/{id}`)
Auf der Patientenseite unter **Verordnungen** lassen sich Verordnungen je aktivierter Berufsgruppe (Physio, Ergo, Logo) oder als **Freie Verordnung** anlegen:
- **Arten:** `GKV`, `Privatverordnung` oder `frei` (ohne Rezeptgebühr/Frist).
- **Blankoverordnung** (Physiotherapie): Einheiten offen lassen; diagnostische Maßnahmen werden gesondert erfasst.
- **GKV-Fristen:** Behandlungsbeginn wird automatisch aus Ausstellungsdatum + Dringlichkeit berechnet (**28 Tage** regulär, **14 Tage** bei dringlichem Behandlungsbedarf).
- **Maßnahmen & Preise:** Auswahl aus dem gültigen GKV- oder Privatkatalog; Preise werden als Momentaufnahme gespeichert, spätere Tarifupdates verändern alte Verordnungen nicht.
- **Termine planen:** Klick auf *Termine planen* öffnet die Terminanlage auf der Patientenseite mit vorbelegter Behandlungsart, abgeleiteter Dauer, Kostenträger, Maßnahmen und letzter Behandler\*in.
- **Einheiten & Abschluss:** Durchgeführte Termine zählen automatisch gegen die verordneten Einheiten. Ein vorzeitiger Abschluss verlangt einen Abschlussgrund; geplante offene Termine müssen dabei explizit bestätigt werden.

### Abrechnung (`/abrechnung`)
- Filterbare Übersicht aller Verordnungen nach Status (**alle**, **offen**, **abgerechnet**, **bezahlt**) mit Brutto-Summen.
- Pro Verordnung lassen sich Rechnungsreferenzen (Rechnungsnummer, Datum, Kostenträger, Brutto, Zuzahlung, Status) erfassen, als **bezahlt** markieren oder **stornieren**.
- **Abrechnung drucken (`/rezept/{id}/abrechnung/druck`):** druckfertige Leistungsübersicht der durchgeführten Termine.

---

## 6. Kalender, Termine, Sperrzeiten & Notizen

### Ansichten (`/kalender` & `/termine`)
- **Tagesansicht:** Spalten pro Behandler\*in, 20-Minuten-Zeitraster, Hover hebt die Zeitspanne hervor. Direktlinks am Terminblock führen zur Patientenakte, zum neuesten Befund (nicht für Empfang) und zur Verordnung.
- **Wochenansicht:** 7-Tage-Überblick inkl. ganztägiger Karten.
- **Filter:** nach Behandler\*in (*Nur meine Spalte*, wenn dem Benutzerkonto unter `/admin/benutzer` ein Teammitglied zugeordnet ist) und Ort.
- **Druckansicht (`/kalender/druck`):** sauberer Tages-/Wochenplan für die Praxis.

### Termine anlegen, verschieben & abschließen
- **Schnell-Anlage:** über `+ Neu`, `+ Termin` oder **Rechtsklick / Long-Press** auf freie Fläche im Tagesplan.
- **Sammel- und Serientermine:** mehrere Termine in einem Rutsch (z. B. `6×` alle `7` Tage für eine Verordnung) auf der Patientenseite oder unter `/termine`.
- **Maßnahmen & Einheiten:** Bei verknüpfter Verordnung kann jede ausgewählte Maßnahme eine eigene Einheitenzahl tragen (z. B. `2× KG + 1× Wärme`).
- **Qualifikations- & Konfliktprüfung:** Bei zertifikatspflichtigen Kostenträgern (GKV/BG/Bundeswehr) zeigt die Buchung nur qualifizierte Behandler\*innen (oder warnt deutlich, wenn niemand ein gültiges Zertifikat hat). Überschneidungen mit anderen Terminen oder Sperrzeiten werden vor dem Speichern gemeldet.
- **Status:** Termine können **abgesagt / wieder zugesagt** oder (nach Ende des Termins) als **durchgeführt** markiert werden. Durchgeführte Termine sind abrechnungsrelevant und lassen sich nicht mehr löschen.

### Ganztägige Einträge, Sperrzeiten & Notizen
- **Sperrzeiten** (z. B. Urlaub, Fortbildung, Praxis-Besprechung): ein- oder mehrtägig (`ganztägig` mit Bis-Datum); erscheinen als Band oben im Tagesplan und warnen bei Terminüberschneidungen.
- **Kalendernotizen:** Erinnerungen ohne Patient\*in und ohne Blockierwirkung (z. B. *„Rezept anfordern“*), optional einer Behandler\*in zugeordnet.

### Patienten-Kalenderabo (`.ics` & QR-Code)
- Auf der Patientenseite unter **Termine** gibt es pro Patient\*in einen geheimen Abo-Link (`webcal://` / `.ics`) samt **QR-Code** zum Scannen mit dem Smartphone.
- Neue Termine, Änderungen und Absagen synchronisieren sich automatisch.
- **Datenschutz:** Der Kalender-Feed enthält ausschließlich Zeiten, Behandlungsart, Behandler\*in, Ort und Terminhinweis – **keine Diagnosen und keinen Patientennamen**. Über *Link erneuern* wird ein alter Link sofort ungültig.

---

## 7. Heimprogramme (Handouts) & Zusammenfassungen

### Heimprogramme / Handouts (`/handouts` & `/handout/{id}`)
- Übungen aus der Wissensdatenbank auswählen, **Dosierung** und persönliche Hinweise ergänzen, Reihenfolge verschieben und als **A4-Druckansicht / PDF** ausgeben.
- **Vorlagen (1-Klick):** Handouts ohne Patientenbindung dienen automatisch als wiederverwendbare **Vorlagen**. Auf jeder Patientenseite lassen sie sich unter *Heimprogramme* per *Aus Vorlage übernehmen* in einem Klick samt Übungen und Dosierungen auf die Patient\*in kopieren.

### Zusammenfassungen für Patient\*innen (`/zusammenfassung/{id}`)
- Zwei Varianten: **Gesamtzusammenfassung** (auf der Patientenseite) und **Behandlungszusammenfassung** (*📝 Für Patient* im Behandlungsverlauf).
- PhysioBase erstellt jeweils einen **bearbeitbaren Markdown-Entwurf** aus Befund, Zielen, Übungen, Fortschritt und nächstem Termin.
- **Interne Hinweise mit `✎`:** Jede Zeile, die mit `✎` beginnt, ist eine Notiz für die Therapeut\*in und wird **weder gedruckt noch per E-Mail versendet** (ebenso leere Abschnitte).
- **E-Mail-Versand:** möglich, sobald SMTP konfiguriert ist, eine gültige E-Mail-Adresse hinterlegt ist und die **E-Mail-Einwilligung** in den Stammdaten angehakt wurde. Jeder Versandversuch erscheint im Versandprotokoll unter der Zusammenfassung.

---

## 8. Wissensdatenbank, Recall & Neuigkeiten

### Wissensdatenbank (`/wissen`)
- Fünf Eintragsarten: **Krankheitsbild**, **Test / Assessment**, **Übung**, **Behandlungsprotokoll** und **Notiz**.
- **Volltextsuche (FTS5):** findet auch Wortanfänge und ist umlauttolerant (`knie` findet *Kniegelenk*, `ubung` findet *Übung*). Filterbar nach Art und Körperregion.
- Einträge unterstützen Markdown, Medien (Bilder, Videos, PDFs), Quellenangaben, Querverknüpfungen untereinander sowie Fragebogen-Definitionen bei Tests.
- **Mitgelieferte Assessments:** 13 freie, evidenzbasierte Assessments (u. a. Berg Balance Scale, Mini-BESTest, TUG, 10-m-Gehtest, 6-Min-Gehtest, 30-s Chair Stand, 5×STS, SPPB, PSFS) mit Anleitung, Cut-offs und Quelle.

### Befundsuche (`/befunde`)
- Durchsucht alle Befunde aktiver (und zugänglicher) Patient\*innen nach Stichworten in Diagnosen, Freitextfeldern, Befundtiteln und Namen.

### Recall-Liste (`/recall`)
- Zeigt auf einer Seite:
  1. **Fällige Nachkontrollen** (Messungen, die länger als die eingestellte Tageszahl zurückliegen und keinen Folgetermin haben),
  2. **Verordnungen mit Handlungsbedarf** (ablaufende/überschrittene Startfrist oder ≤ 2 Resteinheiten),
  3. **Auslaufende Team-Zertifikate** (nur für Admins sichtbar, 60-Tage-Vorschau).

### Neuigkeiten (`/hinweise`)
- Sammelt Praxis-Ankündigungen und abonnierte RSS-/Atom-Feeds gruppiert nach Datum und filterbar nach Quelle.
- Der Lesezustand wird pro Benutzerkonto gespeichert (*Alle als gelesen markieren* oder einzeln per Klick).

---

## 9. Eigenes Konto, Passkeys & Zwei-Faktor-Anmeldung

Unter **Konto (`/konto`)** verwaltet jede Person selbst ihren Zugang:
- **Passkeys:** Anmeldung per Fingerabdruck, Gesichtserkennung oder Geräte-PIN (ohne Benutzername und Passwort; setzt HTTPS via `PHYSIOBASE_BASE_URL` voraus). Ein Passkey zählt gleichzeitig als starker zweiter Faktor.
- **Zwei-Faktor-Anmeldung (TOTP):** Einrichtung per QR-Code mit beliebiger Authenticator-App (Aegis, Bitwarden/Vaultwarden, 1Password, Google Authenticator …). Bei Aktivierung werden **8 Einmal-Wiederherstellungscodes** genau einmal angezeigt – sicher aufbewahren! Bei Geräteverlust kann ein Admin die 2FA unter `/admin/benutzer/{id}` zurücksetzen.
- **Pflicht-MFA:** Wenn die Praxis `PHYSIOBASE_REQUIRE_MFA=1` aktiviert hat, werden neue Konten beim ersten Login automatisch auf `/konto` geleitet, bis TOTP oder ein Passkey eingerichtet ist.
- **Passwort ändern:** mindestens 10 Zeichen; triviale/häufige Passwörter werden abgelehnt. Ein Passwortwechsel oder Klick auf **Abmelden** beendet die Sitzung sofort auf **allen** Geräten.

---

## 10. Verwaltung (`/admin`) im Überblick

| Bereich | Pfad | Wofür? |
|---|---|---|
| **Alle Patienten** | `/admin/patienten` | Vollständige Liste inkl. Archiv (auch für `editor`). Für Admins: **DSGVO-Patientenexport als ZIP** (`/admin/patient/{id}/export`, Art. 15/20 DSGVO). |
| **Protokoll** | `/admin/protokoll` | Unveränderliches Append-only-Audit-Log (Lesezugriffe, Änderungen, Löschungen/Ausnahmen, Exporte, Zugriffsänderungen, verweigerte Zugriffe, Backups/Restore-Drills). |
| **Benutzer & Passkeys** | `/admin/benutzer` | Konten anlegen (empfohlen: ohne Startpasswort → **24-h-Einmal-Einrichtungslink**), Rollen, Behandler-Zuordnung, Passkeys/2FA-Status, Sitzungen beenden, **Team-Vertretungen (Locum)**. |
| **Team & Qualifikationen** | `/admin/team` | Team-Profile (Grundberuf, akad. Titel, Wochenstunden, Urlaubsanspruch), Urlaubs-/Abwesenheitsübersicht (mit optionalen Kalender-Sperrzeiten), Zertifikats-Uploads, **GKV-Anlage-7-Matrix**, Behandlungsarten & Kostenträger-Regeln. |
| **Einstellungen** | `/admin/einstellungen` | Praxisname, Logo (SVG/PNG/WebP/JPG), Berufsgruppen für Verordnungen, **patientenbezogener Zugriffsmodus**, sämtliche Druck-/E-Mail-/Termin-Texte mit Platzhaltern (`{praxis}`, `{name}`, `{datum}`, `{adresse}`). |
| **Praxiswebsite** | `/admin/website` | Optionaler öffentlicher Webauftritt (`PHYSIOBASE_SITE_PORT`): 9 Seiten, 16 Bausteine, Entwurf/Vorschau/Veröffentlichen, Bildbibliothek, Hero-Bilder, Design/CSS, Kontaktformular, optionale Einwilligungs-Statistik. |
| **Website-Schnellmeldungen** | `/admin/website/aktuelles` | Betriebsurlaub, geänderte Öffnungszeiten oder Hinweise sofort live schalten (für Admins & `editor`). |
| **Hinweise** | `/admin/hinweise` | Praxis-Meldungen veröffentlichen und externe HTTPS-RSS/Atom-Feeds abonnieren (automatischer Abruf alle 6 h). |
| **Befundbögen** | `/admin/formulare` | Standard-Befundbogen wählen, weitere Bögen als JSON oder per HTTPS-URL installieren, ungenutzte Bögen entfernen. |
| **Tarife & Preise** | `/admin/tarife` | Versionierte GKV-Tarifupdates, Zusatzpositionen, Privatpreislisten und getrennt versionierte Zuzahlungsregeln pflegen. |
| **Datensicherung** | `/admin/backup` | Sofort-Sicherung (`VACUUM INTO` + `integrity_check`), **„Restore testen“** (isolierter Restore-Drill inkl. Fremdschlüssel-Prüfung & SHA-256), Download, Anleitung für Offline-Restore (`physiobase restore`). |
| **Symbole** | `/admin/symbole` | Mitgelieferte Körperschema-Symbole anpassen und eigene Stempel-Symbole hinzufügen. |

---

## 11. Kurz-FAQ: „Wie mache ich …?“

- **Wie lege ich eine neue Mitarbeiter\*in sicher an?**
  Unter `/admin/benutzer` Name + Rolle eintragen und das **Passwortfeld leer lassen**. Den erzeugten **Einrichtungs-Link** (24 h, einmalig) weitergeben – die Person legt Passwort/Passkey selbst auf ihrem eigenen Gerät an. Danach ggf. unter `/admin/team` das Teamprofil anlegen und im Benutzerkonto verknüpfen (für *Nur meine Spalte*).
- **Wie übernehme ich eine Übungs-Vorlage für eine Patient\*in?**
  Unter `/handouts` ein allgemeines Handout anlegen (ohne Patientenbezug). Auf der Patientenseite im Block *Heimprogramme* im Dropdown **Aus Vorlage übernehmen …** wählen und auf *Übernehmen* klicken.
- **Warum kann ich eine Patient\*in oder einen Befund nicht löschen?**
  Die 10-jährige Aufbewahrungsfrist nach § 630f Abs. 3 BGB schützt die Akte automatisch. Wenn die Behandlung abgeschlossen ist, **Archivieren** verwenden. Bei einer echten Fehlanlage kann ein Admin im Löschdialog mit Pflichtbegründung eine dokumentierte Ausnahme ausführen.
- **Warum erscheint beim Speichern „Bearbeitungskonflikt“?**
  Jemand anders (oder ein zweiter Browser-Tab) hat denselben Datensatz zwischendurch gespeichert. Seite mit dem angezeigten aktuellen Stand prüfen und die eigene Änderung erneut speichern.
- **Wie vertrete ich eine Kolleg\*in bei aktiven patientenbezogenen Zugriffsrechten?**
  Ein Admin trägt unter `/admin/benutzer#vertretungen` den Zeitraum (Von–Bis) ein, in dem die Vertreter\*in die Akten der Kolleg\*in einsehen darf – oder gibt einzelne Akten auf der Patientenseite unter `#zugriff` befristet frei.
- **Wie prüfe ich, ob meine Backups im Notfall wirklich funktionieren?**
  Unter `/admin/backup` bei einer beliebigen Sicherung auf **Restore testen** klicken. PhysioBase spielt die Datei in einem isolierten Temp-Verzeichnis ein, prüft Integrität, Fremdschlüssel, Schema und Datensätze – die laufende Datenbank wird dabei nicht verändert.
- **Warum werden meine `✎`-Zeilen in der Zusammenfassung nicht gedruckt?**
  Das ist Absicht: Zeilen mit `✎` am Anfang sind interne Merkhilfen für die Therapeut\*in und erscheinen nie im Ausdruck oder in E-Mails an Patient\*innen.
