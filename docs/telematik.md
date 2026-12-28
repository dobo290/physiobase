# Telematikinfrastruktur (TI), KIM und eVerordnung (Heilmittel)

**Stand:** 28.12.2026  
**Status:** Frühe Bestandsaufnahme und Architektur-Einordnung (keine produktive Anbindung).

Dieses Dokument fasst die fachlichen und technischen Rahmenbedingungen für eine
spätere Anbindung von PhysioBase an die Telematikinfrastruktur (TI) zusammen.

## Rechtlicher und zeitlicher Rahmen

- **§ 360 Abs. 7 SGB V:** Ab dem **01.01.2027** sind die in § 360 Abs. 2 Satz 1
  genannten Leistungserbringer sowie Psychotherapeuten verpflichtet,
  Verordnungen von Heilmitteln elektronisch auszustellen und dafür Dienste und
  Komponenten der TI zu nutzen.
- **Elektronische Abrechnung (GKV-DTA):** Die Technische Anlage 1 Version 22
  (Stand 18.12.2026) ist ab dem **01.02.2027** anzuwenden. Für Version 21 gilt
  eine Übergangsfrist von 3 Monaten bis zum **30.04.2027**.
- Die aktuelle lokale DTA-Vorprüfung in PhysioBase (`/rezept/{id}/abrechnung/dta`)
  orientiert sich an TA 21 und erzeugt ausschließlich eine Vorschau einzelner
  Segmente (`EHE`, `ZHE`, `DIA`, `BES`) ohne Versand oder Statusänderung.

## Relevante TI-Komponenten

| Komponente | Rolle | Bedeutung für PhysioBase |
|---|---|---|
| **TI-Zugang / TI-Gateway** | Geschützte Verbindung ins Gesundheitsnetz (löst perspektivisch klassische Konnektoren ab) | PhysioBase sollte die Anbindung über eine klare Adapter-Schnittstelle kapseln, nicht direkt an ein einzelnes Gerät binden. |
| **SMC-B / eHBA** | Institutions- bzw. Heilberufsausweis für Authentifizierung und Signatur | Schlüsselmaterial verbleibt in der zugelassenen TI-Umgebung, nicht in SQLite oder im Container. |
| **KIM** | Sicherer Mail-/Nachrichtenaustausch im Gesundheitswesen mit Eintrag im KIM-Adressverzeichnis (SMC-B/HBA-Berechtigte) | Erster realistischer Anwendungsfall: verschlüsselte Befund-/Berichtsübermittlung an Praxen ohne ungesicherte E-Mail. |
| **eVerordnung (eVO)** | Elektronischer Abruf von Heilmittelverordnungen über den TI-Fachdienst | Erfordert Identitätsprüfung, Abruf-/Sperrlogik, Signaturprüfung und vollständige Abbildung der Verordnungsdaten im bestehenden `prescriptions`-Modell. |

## Architektur-Leitlinien für PhysioBase

1. **Kern bleibt offline-fähig:** Die Grundprinzipien (eine Go-Binary, eine
   SQLite-Datei, kein Cloud-Zwang) bleiben unberührt. TI-Funktionen werden
   ausschließlich als optionale, separat konfigurierbare Integration ergänzt.
2. **Kein Schlüsselmaterial in der App-Datenbank:** SMC-B/eHBA-Zugänge, PINs und
   KIM-Zertifikate werden nicht in PhysioBase abgelegt.
3. **Schrittweise Umsetzung:**
   - Phase 1: Interne Datenmodell-Lücken für eVO und vollständigen DTA-Export
     (TA 22, IK-/Empfänger-Routing, Zertifikate, Annahmetests) schließen.
   - Phase 2: Optionaler KIM-Adapter gegen ein externes TI-Gateway / einen
     KIM-Client-Dienst (nur über lokales Netz oder mTLS).
   - Phase 3: eVO-Abruf und Rückmeldung nach Veröffentlichung und Abnahme der
     jeweiligen gematik-Spezifikationen.

## Quellen (lokal geprüft am 28.12.2026)

- § 360 SGB V (`gesetze-im-internet.de`)
- gematik: `heilmittelerbringende`, `kim`, `ti`, `e-rezept`
- GKV-Datenaustausch: Technische Anlage 1 Version 21 & Version 22 (Stand 18.12.2026) und TA 3 Version 21
