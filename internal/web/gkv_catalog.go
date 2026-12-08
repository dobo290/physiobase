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

	ergoTariffValidFrom = "2026-07-01"
	ergoTariffSource    = "GKV-Spitzenverband, Anlage 2 Ergotherapie (Lesefassung Stand 01.07.2026)"
	ergoTariffURL       = "https://www.gkv-spitzenverband.de/media/dokumente/krankenversicherung/ambulante-leistungen/heilmittel/vertraege-125abs1/ergotherapie/20260629-vertrag-125-ergotherapie-anlage-2.pdf"

	logoTariffValidFrom = "2026-07-01"
	logoTariffSource    = "GKV-Spitzenverband, Anlage 2 Stimm-, Sprech-, Sprach- und Schlucktherapie (Fassung 12.02.2026, gültig ab 01.07.2026)"
	logoTariffURL       = "https://www.gkv-spitzenverband.de/media/dokumente/krankenversicherung/ambulante-leistungen/heilmittel/vertraege-125abs1/sssst/anlagen/20260212-vertrag-125-sssst-anlage-2-verguetungsvereinbarung.pdf"
)

// Befundungs-/Diagnostik-Positionen für Blankoverordnung (Anlage 2 § 125 SGB V,
// ergänzende Vereinbarungen der GKV-Landesverbände). Die Preise sind regionale
// Beispiele und müssen ggf. korrigiert werden. Gültig ab 01.01.2026.
var gkvBefundRates2026 = []gkvRate{
	{"24001", "Physiotherapeutische Befundaufnahme (große Diagnostik)", 4620, 462},
	{"24002", "Verlaufs- / Abschlussbefund (Rebefundung)", 3240, 324},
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

// Ergotherapie: Anlage 2 zum Vertrag nach § 125 Abs. 1 SGB V, Lesefassung
// Stand 01.07.2026. Die Positionsnummern beginnen im Tarif mit X; für
// zugelassene Leistungserbringer (Praxen) wird X durch 5 ersetzt.
var gkvErgoRates2026 = []gkvRate{
	{"54002", "Analyse des ergotherapeutischen Bedarfs", 4316, 432},
	{"54102", "Motorisch-funktionelle Behandlung: Einzelbehandlung", 5927, 593},
	{"54122", "Motorisch-funktionelle Behandlung: Einzelbehandlung (telemedizinisch)", 5927, 593},
	{"54103", "Sensomotorisch-perzeptive Behandlung: Einzelbehandlung", 7903, 790},
	{"54123", "Sensomotorisch-perzeptive Behandlung: Einzelbehandlung (telemedizinisch)", 7903, 790},
	{"54104", "Ergotherapeutisches Hirnleistungstraining: Einzelbehandlung", 5927, 593},
	{"54124", "Ergotherapeutisches Hirnleistungstraining: Einzelbehandlung (telemedizinisch)", 5927, 593},
	{"54105", "Psychisch-funktionelle Behandlung: Einzelbehandlung", 9879, 988},
	{"54125", "Psychisch-funktionelle Behandlung: Einzelbehandlung (telemedizinisch)", 9879, 988},
	{"54107", "Motorisch-funktionelle Behandlung: Beratung zur Integration in das häusliche und soziale Umfeld", 15805, 1581},
	{"54127", "Motorisch-funktionelle Behandlung: Beratung zur Integration (telemedizinisch)", 15805, 1581},
	{"54108", "Sensomotorisch-perzeptive Behandlung: Beratung zur Integration in das häusliche und soziale Umfeld", 18251, 1825},
	{"54128", "Sensomotorisch-perzeptive Behandlung: Beratung zur Integration (telemedizinisch)", 18251, 1825},
	{"54109", "Psychisch-funktionelle Behandlung: Beratung zur Integration in das häusliche und soziale Umfeld", 15805, 1581},
	{"54129", "Psychisch-funktionelle Behandlung: Beratung zur Integration (telemedizinisch)", 15805, 1581},
	{"54112", "Ergotherapeutisches Hirnleistungstraining: Beratung zur Integration in das häusliche und soziale Umfeld", 15805, 1581},
	{"54132", "Ergotherapeutisches Hirnleistungstraining: Beratung zur Integration (telemedizinisch)", 15805, 1581},
	{"54205", "Motorisch-funktionelle Behandlung: Parallelbehandlung (2 Patienten)", 4742, 474},
	{"54225", "Motorisch-funktionelle Behandlung: Parallelbehandlung (telemedizinisch)", 4742, 474},
	{"54206", "Sensomotorisch-perzeptive Behandlung: Parallelbehandlung (2 Patienten)", 6323, 632},
	{"54226", "Sensomotorisch-perzeptive Behandlung: Parallelbehandlung (telemedizinisch)", 6323, 632},
	{"54207", "Ergotherapeutisches Hirnleistungstraining: Parallelbehandlung (2 Patienten)", 4742, 474},
	{"54227", "Ergotherapeutisches Hirnleistungstraining: Parallelbehandlung (telemedizinisch)", 4742, 474},
	{"54208", "Psychisch-funktionelle Behandlung: Parallelbehandlung (2 Patienten)", 7903, 790},
	{"54228", "Psychisch-funktionelle Behandlung: Parallelbehandlung (telemedizinisch)", 7903, 790},
	{"54209", "Motorisch-funktionelle Behandlung: Gruppenbehandlung (3–6 Patienten)", 2075, 208},
	{"54229", "Motorisch-funktionelle Behandlung: Gruppenbehandlung (telemedizinisch)", 2075, 208},
	{"54210", "Sensomotorisch-perzeptive Behandlung: Gruppenbehandlung (3–6 Patienten)", 2766, 277},
	{"54230", "Sensomotorisch-perzeptive Behandlung: Gruppenbehandlung (telemedizinisch)", 2766, 277},
	{"54211", "Ergotherapeutisches Hirnleistungstraining: Gruppenbehandlung (3–6 Patienten)", 2766, 277},
	{"54231", "Ergotherapeutisches Hirnleistungstraining: Gruppenbehandlung (telemedizinisch)", 2766, 277},
	{"54212", "Psychisch-funktionelle Behandlung: Gruppenbehandlung (3–6 Patienten)", 4841, 484},
	{"54232", "Psychisch-funktionelle Behandlung: Gruppenbehandlung (telemedizinisch)", 4841, 484},
	{"54301", "Thermische Anwendung (Wärme oder Kälte)", 886, 89},
	{"59702", "Übermittlungsgebühr für Mitteilung/Bericht an die verordnende Stelle", 125, 0},
	{"59932", "Mehraufwand für die Beratung zur Integration in das häusliche und soziale Umfeld", 2869, 287},
	{"59952", "Hausbesuch inklusive Wegegeld (Einsatzpauschale)", 2869, 287},
	{"59953", "Hausbesuch in einer sozialen Einrichtung inklusive Wegegeld", 1871, 187},
}

// Stimm-, Sprech-, Sprach- und Schlucktherapie (Logopädie): Anlage 2, Fassung
// vom 12.02.2026, gültig für Leistungen ab 01.07.2026. Die ZL-Positionsnummern
// gelten für zugelassene Leistungserbringer.
var gkvLogoRates2026 = []gkvRate{
	{"33010", "Erstdiagnostik (60 Minuten)", 12086, 1209},
	{"33011", "Bedarfsdiagnostik (30 Minuten)", 6043, 604},
	{"33102", "Einzel-Therapie, 30 Minuten", 5706, 571},
	{"33122", "Einzel-Therapie, 30 Minuten (telemedizinisch)", 5706, 571},
	{"33103", "Einzel-Therapie, 45 Minuten", 7606, 761},
	{"33123", "Einzel-Therapie, 45 Minuten (telemedizinisch)", 7606, 761},
	{"33104", "Einzel-Therapie, 60 Minuten", 9510, 951},
	{"33124", "Einzel-Therapie, 60 Minuten (telemedizinisch)", 9510, 951},
	{"33220", "Gruppen-Therapie 2 Patienten, 45 Minuten", 6845, 685},
	{"33240", "Gruppen-Therapie 2 Patienten, 45 Minuten (telemedizinisch)", 6845, 685},
	{"33223", "Gruppen-Therapie 2 Patienten, 90 Minuten", 11983, 1198},
	{"33243", "Gruppen-Therapie 2 Patienten, 90 Minuten (telemedizinisch)", 11983, 1198},
	{"33222", "Gruppen-Therapie 3–5 Patienten, 45 Minuten", 3424, 342},
	{"33242", "Gruppen-Therapie 3–5 Patienten, 45 Minuten (telemedizinisch)", 3424, 342},
	{"33224", "Gruppen-Therapie 3–5 Patienten, 90 Minuten", 5991, 599},
	{"33244", "Gruppen-Therapie 3–5 Patienten, 90 Minuten (telemedizinisch)", 5991, 599},
	{"39901", "Hausbesuch (Einsatzpauschale inklusive Wegegeld)", 2306, 231},
	{"33302", "Bericht an die verordnende Ärztin oder den verordnenden Arzt", 672, 0},
	{"33303", "Bericht auf besondere Anforderung", 12086, 0},
}

// gkvCatalog bündelt die Angaben einer Berufsgruppe für das Verordnungsformular.
type gkvCatalog struct {
	Rates       []gkvRate
	Diagnostics []gkvRate
	ValidFrom   string
	Source      string
	URL         string
}

// catalogFor liefert den Tarifkatalog der Berufsgruppe. Ohne Katalog (oder bei
// der freien Verordnung) bleiben die Maßnahmen manuell.
func catalogFor(profession string) gkvCatalog {
	switch profession {
	case "physiotherapy":
		return gkvCatalog{
			Rates: gkvRates2026, Diagnostics: gkvBefundRates2026,
			ValidFrom: gkvTariffValidFrom, Source: gkvTariffSource, URL: gkvTariffURL,
		}
	case "occupational-therapy":
		return gkvCatalog{
			Rates:     gkvErgoRates2026,
			ValidFrom: ergoTariffValidFrom, Source: ergoTariffSource, URL: ergoTariffURL,
		}
	case "speech-language-pathology":
		return gkvCatalog{
			Rates:     gkvLogoRates2026,
			ValidFrom: logoTariffValidFrom, Source: logoTariffSource, URL: logoTariffURL,
		}
	}
	return gkvCatalog{}
}
