// Package logsafe macht benutzergesteuerte Werte protokolltauglich.
package logsafe

import "strings"

// MaxValue begrenzt, wie viel von einer Benutzereingabe im Log landet.
const MaxValue = 200

// Value entfernt Steuerzeichen (Zeilenumbrüche, Tabs, ESC-Sequenzen) und begrenzt
// die Länge. Damit lassen sich keine Log-Zeilen fälschen ("log injection"), etwa
// ein vorgetäuschter Anmeldeerfolg in der nächsten Zeile.
func Value(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r", ""), "\n", "")
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s)
	if len([]rune(s)) > MaxValue {
		runes := []rune(s)
		return string(runes[:MaxValue]) + "…"
	}
	return s
}

// Values bereinigt eine Liste, etwa die gesammelten Importfehler.
func Values(list []string) []string {
	out := make([]string, len(list))
	for i, s := range list {
		out[i] = Value(s)
	}
	return out
}
