package store

// Profession ist eine Berufsgruppe, für die Verordnungen angelegt werden können.
// Die Liste ist fest; welche davon eine Praxis anbietet, steht in den
// Einstellungen (Standard: Physiotherapie).
type Profession struct {
	ID, Label string
}

// Professions: die unterstützten Berufsgruppen in der Reihenfolge der Buttons.
var Professions = []Profession{
	{"physiotherapy", "Physio"},
	{"occupational-therapy", "Ergo"},
	{"speech-language-pathology", "Logo"},
}

// ProfessionLabel liefert die kurze Bezeichnung, sonst die Kennung.
func ProfessionLabel(id string) string {
	for _, p := range Professions {
		if p.ID == id {
			return p.Label
		}
	}
	return id
}

// KnownProfession meldet, ob die Kennung zu einer Berufsgruppe gehört.
func KnownProfession(id string) bool {
	for _, p := range Professions {
		if p.ID == id {
			return true
		}
	}
	return false
}
