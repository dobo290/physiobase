package web

// GKV-Tarifkatalog aus Anlage 2 zum Vertrag nach § 125 Absatz 1 SGB V,
// Lesefassung gültig ab 01.01.2026. Die Positionsnummern im Tarif beginnen mit
// X; für PhysioBase-Praxen (Physiotherapeut:innen) wird X durch 2 ersetzt.
// Die im Rezept gespeicherten Werte sind Snapshots und werden bei künftigen
// Tarifänderungen nicht rückwirkend aktualisiert.

type gkvRate struct {
	Code, Name             string
	PriceCents, CopayCents int64
}

const (
	gkvTariffValidFrom = "2026-01-01"
	gkvTariffSource    = "GKV-Spitzenverband, Anlage 2 Physiotherapie (gültig ab 01.01.2026)"
	gkvTariffURL       = "https://www.gkv-spitzenverband.de/media/dokumente/krankenversicherung/ambulante-leistungen/heilmittel/vertraege-125abs1/physiotherapie/20251201-physiotherapie-vertrag-125-anlage-2-barrierefrei.pdf"
)

// Befundungs-/Diagnostik-Positionen für Blankoverordnung gemäß Anlage 2 § 125 SGB V
// (Stand 01.01.2026, Lesefassung). Im Rahmen einer Blankoverordnung kann die
// erste Behandlungssitzung der physiotherapeutischen Befundung / Diagnostik
// dienen – hierfür kommen die Standardpositionen in Frage.
var gkvBefundRates2026 = []gkvRate{
	{"20501", "KG-Einzelbehandlung – zur Befundung", 2963, 296},
	{"20507", "KG-Gerät – zur Befundung", 5581, 558},
	{"21201", "Manuelle Therapie – zur Befundung", 3559, 356},
	{"20201", "MLD 45 Min – zur Befundung", 5394, 539},
	{"20301", "Übungsbehandlung Einzel – zur Befundung", 1368, 137},
	{"20710", "KG-ZNS nach Bobath – zur Befundung", 4706, 471},
	{"20711", "KG-ZNS nach Vojta – zur Befundung", 4706, 471},
	{"20712", "KG-ZNS nach PNF – zur Befundung", 4706, 471},
}

var gkvRates2026 = []gkvRate{
	{"20102", "Unterwasserdruckstrahlmassage", 3375, 338},
	{"20106", "Klassische Massagetherapie (KMT)", 2163, 216},
	{"20107", "Bindegewebsmassage (BGM)", 2598, 260},
	{"20108", "Segment-, Periost- oder Colonmassage", 2163, 216},
	{"20201", "Manuelle Lymphdrainage (MLD), 45 Minuten", 5394, 539},
	{"20202", "Manuelle Lymphdrainage (MLD), 60 Minuten", 7194, 719},
	{"20204", "Kompressionsbandagierung einer Extremität", 2292, 229},
	{"20205", "Manuelle Lymphdrainage (MLD), 30 Minuten", 3597, 360},
	{"20301", "Übungsbehandlung, Einzelbehandlung", 1368, 137},
	{"20305", "Übungsbehandlung im Bewegungsbad, Einzelbehandlung", 3288, 329},
	{"20306", "Chirogymnastik / funktionelle Wirbelsäulengymnastik", 2043, 204},
	{"20401", "Übungsbehandlung, Gruppe mit 2–5 Personen", 843, 84},
	{"20402", "Übungsbehandlung im Bewegungsbad, Gruppe mit 2–3 Personen", 2400, 240},
	{"20405", "Übungsbehandlung im Bewegungsbad, Gruppe mit 4–5 Personen", 1628, 163},
	{"20501", "Allgemeine Krankengymnastik (KG), Einzelbehandlung", 2963, 296},
	{"20521", "Allgemeine Krankengymnastik (KG), telemedizinisch", 2963, 296},
	{"20507", "Gerätegestützte Krankengymnastik (KG-Gerät)", 5581, 558},
	{"20601", "Allgemeine Krankengymnastik (KG), Gruppenbehandlung", 1326, 133},
	{"20621", "Allgemeine Krankengymnastik (KG), Gruppe, telemedizinisch", 1326, 133},
	{"20702", "Krankengymnastik bei schweren Erkrankungen der Atmungsorgane (KG-Muko)", 8894, 889},
	{"20722", "Krankengymnastik KG-Muko, telemedizinisch", 8894, 889},
	{"20708", "KG-ZNS-Kinder nach Bobath, Einzelbehandlung", 5883, 0},
	{"20728", "KG-ZNS-Kinder nach Bobath, telemedizinisch", 5883, 0},
	{"20709", "KG-ZNS-Kinder nach Vojta, Einzelbehandlung", 5883, 0},
	{"20710", "KG-ZNS nach Bobath, Einzelbehandlung", 4706, 471},
	{"20720", "KG-ZNS nach Bobath, telemedizinisch", 4706, 471},
	{"20711", "KG-ZNS nach Vojta, Einzelbehandlung", 4706, 471},
	{"20712", "KG-ZNS nach PNF, Einzelbehandlung", 4706, 471},
	{"20805", "KG-Gruppe bei cerebral bedingten Schädigungen für Kinder", 1657, 0},
	{"20902", "Krankengymnastik im Bewegungsbad, Einzelbehandlung", 3387, 339},
	{"21004", "Krankengymnastik im Bewegungsbad, Gruppe mit 2–3 Personen", 2416, 242},
	{"21005", "Krankengymnastik im Bewegungsbad, Gruppe mit 4–5 Personen", 1597, 160},
	{"21104", "Traktionsbehandlung mit Gerät", 863, 86},
	{"21201", "Manuelle Therapie (MT), Einzelbehandlung", 3559, 356},
	{"21221", "Manuelle Therapie (MT), telemedizinisch", 3559, 356},
	{"21302", "Elektrotherapie, Einzelbehandlung", 843, 84},
	{"21303", "Elektrostimulation bei Paresen", 1870, 187},
	{"21310", "Hydroelektrisches Teilbad (Zwei-/Vierzellenbad)", 1448, 145},
	{"21312", "Hydroelektrisches Vollbad (z. B. Stangerbad)", 2761, 276},
	{"21501", "Wärmetherapie: Warmpackung", 1616, 162},
	{"21517", "Wärmetherapie mittels Heißluft", 743, 74},
	{"21530", "Wärmetherapie: Heiße Rolle", 1347, 135},
	{"21531", "Ultraschall-Wärmetherapie", 1466, 147},
	{"21532", "Peloidbad, Vollbad", 5539, 554},
	{"21533", "Peloidbad, Teilbad", 4284, 428},
	{"21534", "Kältetherapie", 1195, 120},
	{"21714", "Kohlensäurebad", 2772, 277},
	{"21732", "Kohlensäuregasbad (CO₂-Trockenbad), Voll-/Dreiviertel-/Halbbad", 2630, 263},
	{"21733", "Kohlensäuregasbad (CO₂-Trockenbad), Teilbad", 2630, 263},
	{"21801", "Inhalationstherapie", 1234, 123},
	{"22001", "Standardisierte Heilmittelkombination (D1)", 7045, 705},
}
