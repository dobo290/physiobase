# Vorgehen bei Datenschutzvorfällen (Art. 33 und 34 DSGVO – 72-Stunden-Prozess)

> **Vorlage – bitte an die eigene Praxis anpassen und ausgedruckt oder offline griffbereit ablegen.**  
> Ein Datenschutzvorfall kann auch dann eintreten, wenn Server oder Netz gerade nicht erreichbar sind. Diese Vorlage ist eine organisatorische Arbeitshilfe und ersetzt keine Rechtsberatung.

---

## 1. Wann liegt ein Datenschutzvorfall vor?

Eine „Verletzung des Schutzes personenbezogener Daten“ (Art. 4 Nr. 12 DSGVO) liegt vor, wenn personenbezogene Daten **unbeabsichtigt oder unrechtmäßig** betroffen sind durch:

- **Vertraulichkeitsverlust:** unbefugter Zugriff, Verlust/Diebstahl eines Laptops, Tablets, Smartphones oder USB-Sticks, fehlgeleitete E-Mail mit Patientendaten, kompromittiertes Passwort,
- **Integritätsverlust:** unbefugte oder fehlerhafte Veränderung von Befunden, Verordnungen oder Stammdaten,
- **Verfügbarkeitsverlust:** Ransomware, Hardware-Ausfall ohne sofortige Wiederherstellung, versehentliche Löschung von Daten.

---

## 2. Zuständigkeiten und Kontakte (vorab ausfüllen!)

| Rolle | Name | Telefon / Mobil | E-Mail |
|---|---|---|---|
| **Praxisleitung (Verantwortliche/r)** | {{Name}} | {{Telefon}} | {{E-Mail}} |
| **Vertretung** | {{Name}} | {{Telefon}} | {{E-Mail}} |
| **IT-Administration / Hosting** | {{Name / Firma}} | {{Telefon}} | {{E-Mail}} |
| **Datenschutzbeauftragte/r** *(falls vorhanden)* | {{Name}} | {{Telefon}} | {{E-Mail}} |
| **Zuständige Aufsichtsbehörde** | {{Landesbehörde}} | {{Telefon}} | {{Online-Meldeportal / E-Mail}} |

---

## 3. Sofortmaßnahmen (Stunde 0 bis 4)

1. **Ruhe bewahren und eindämmen** – nicht blind Daten löschen oder Systeme neu installieren, bevor Beweise gesichert sind:
   - Betroffene Konten in PhysioBase sofort deaktivieren oder unter `/admin/benutzer` **alle Sitzungen beenden** (erhöht `session_version`, sperrt alle Geräte sofort).
   - Bei gestohlenem/verlorenem Gerät: Passkeys/TOTP des betroffenen Kontos zurücksetzen, ggf. VPN-Zugang und E-Mail-Konto sperren.
   - Bei Verdacht auf Schadsoftware / fremden Zugriff: betroffenes Gerät vom Netzwerk trennen (LAN-Kabel ziehen / WLAN aus), **nicht** sofort ausschalten, wenn IT forensisch prüfen will.
2. **Protokolle und Zustand sichern:**
   - PhysioBase-Audit-Log (`/admin/protokoll`) und Server-/Proxy-Logs (Caddy, Systemd/Container-Logs) unverändert kopieren.
   - Datenbank-Snapshot über `/admin/backup` oder CLI sichern (nur wenn Integrität nicht selbst kompromittiert ist; sonst komplette Kopie auf separaten Datenträger ziehen).
3. **Zeitpunkt festhalten:** Ab dem **Bekanntwerden** des Vorfalls läuft die **72-Stunden-Frist** nach Art. 33 Abs. 1 DSGVO.

---

## 4. Bewertung und Meldepflichten (Stunde 4 bis 24)

Gemeinsam (Praxisleitung + IT + ggf. DSB) prüfen:

| Frage | Ergebnis |
|---|---|
| **Welche Daten** sind betroffen? (Stammdaten, Gesundheitsdaten nach Art. 9 DSGVO, Zugangsdaten?) | |
| **Wie viele Personen** sind ungefähr betroffen? | |
| **Waren die Daten geschützt?** (z. B. starke Festplattenverschlüsselung bei verlorenem Gerät, starkes Passwort, keine Entschlüsselung möglich?) | |
| **Welches Risiko** besteht für die Betroffenen? (*kein Risiko* / *normales Risiko* / *hohes Risiko*) | |

### Entscheidungsregel

- **Kein Risiko** (z. B. verlorenes Gerät nachweislich vollverschlüsselt, keine unbefugte Einsicht möglich): **keine Meldung**, aber **interne Dokumentation** nach Art. 33 Abs. 5 DSGVO (Abschnitt 6).
- **Voraussichtlich Risiko für Rechte und Freiheiten** (bei ungeschützten Gesundheitsdaten nach Art. 9 DSGVO im Regelfall anzunehmen): **Meldung an die Aufsichtsbehörde innerhalb von 72 Stunden** (Art. 33 DSGVO). Wenn noch nicht alle Details vorliegen, **Erstmeldung fristgerecht** abgeben und Details schrittweise nachreichen (Art. 33 Abs. 4 DSGVO).
- **Voraussichtlich hohes Risiko** (z. B. offene Gesundheitsdaten im Internet, Identitätsdiebstahl, Erpressung): zusätzlich **unverzügliche Benachrichtigung der betroffenen Patientinnen und Patienten** in klarer, einfacher Sprache (Art. 34 DSGVO).

---

## 5. Pflichtinhalte der Meldung (Art. 33 Abs. 3 DSGVO)

1. **Art der Verletzung**, Kategorien und ungefähre Zahl der betroffenen Personen sowie der betroffenen Datensätze.
2. **Name und Kontaktdaten** der/des Datenschutzbeauftragten oder einer anderen Anlaufstelle.
3. **Beschreibung der wahrscheinlichen Folgen** der Verletzung.
4. **Ergriffene oder vorgeschlagene Maßnahmen** zur Behebung und Abmilderung möglicher nachteiliger Auswirkungen.
5. **Falls > 72 Stunden vergangen sind:** Begründung für die Verzögerung.

---

## 6. Internes Vorfallsprotokoll (Pflicht nach Art. 33 Abs. 5 DSGVO)

Jeder Vorfall – auch nicht meldepflichtige – wird dokumentiert und aufbewahrt:

```text
Vorfalls-ID / Datum:         {{JJJJ-MM-TT-01}}
Bekannt geworden am / um:    {{Datum, Uhrzeit, durch wen}}
Fristende 72 Stunden:        {{Datum, Uhrzeit}}
Kurzbeschreibung:            {{Was ist passiert?}}
Betroffene Systeme / Daten:  {{PhysioBase / Gerät / E-Mail / Kategorien}}
Anzahl betroffener Personen: {{ca. Zahl}}
Sofortmaßnahmen:             {{Konten gesperrt, Passwörter rotiert, Logs gesichert ...}}
Risikobewertung:             {{kein / normal / hoch + Begründung}}
Meldung Aufsichtsbehörde:    {{ja/nein · Datum · Aktenzeichen}}
Benachrichtigung Betroffene: {{ja/nein · Datum · Weg}}
Ursache & Nachbesserung:     {{Technische/organisatorische Lehren, Umsetzung bis}}
Verantwortlich / Unterschrift:
```
