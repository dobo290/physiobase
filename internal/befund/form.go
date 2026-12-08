package befund

// Form ist ein geladenes Befundformular: Sektionen, Tabellen, Symbole und
// Ansichten. Bis 0.26 war das Schema fest einkompiliert; seit den modularen
// Befundbögen kommt es aus der Datenbank. DefaultForm() liefert weiterhin den
// eingebauten Bogen – er dient als Rückfall für alte Importe und als Grundlage
// beim ersten Start.
type Form struct {
	Sections []Section
	Symbols  []Symbol
	Views    []View

	fields map[string]Field
	tables []*Table
}

// NewForm baut ein Formular aus seinen Teilen und indiziert Felder und Tabellen.
func NewForm(sections []Section, symbols []Symbol, views []View) *Form {
	f := &Form{Sections: sections, Symbols: symbols, Views: views, fields: map[string]Field{}}
	for i := range f.Sections {
		for j := range f.Sections[i].Parts {
			part := &f.Sections[i].Parts[j]
			for _, field := range part.Fields {
				if _, dup := f.fields[field.Key]; !dup {
					f.fields[field.Key] = field
				}
			}
			if part.Table != nil {
				f.tables = append(f.tables, part.Table)
			}
		}
	}
	return f
}

var defaultForm = NewForm(Sections, Symbols, Views)

// DefaultForm ist der eingebaute Bogen (Physiotherapie, deutsch).
func DefaultForm() *Form { return defaultForm }

// FieldByKey liefert ein Feld des Formulars.
func (f *Form) FieldByKey(k string) (Field, bool) {
	field, ok := f.fields[k]
	return field, ok
}

// Tables liefert alle Tabellen des Formulars in der Reihenfolge der Sektionen.
func (f *Form) Tables() []*Table { return f.tables }

// Symbol liefert das Symbol zu einem Schlüssel; unbekannte Schlüssel fallen auf
// das erste Symbol zurück (wie bisher).
func (f *Form) Symbol(key string) Symbol {
	for _, s := range f.Symbols {
		if s.Key == key {
			return s
		}
	}
	if len(f.Symbols) > 0 {
		return f.Symbols[0]
	}
	return Symbol{Key: key, Char: "•", Name: key}
}
