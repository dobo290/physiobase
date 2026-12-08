package web

import "forge.gpl-nas.de/physiobase/internal/logsafe"

// logValue macht einen benutzergesteuerten Wert protokolltauglich: Steuerzeichen
// (Zeilenumbrüche, Tabs, ESC-Sequenzen) werden entfernt, die Länge wird begrenzt.
//
// Hintergrund: Werte wie der angefragte Pfad, ein Benutzername oder ein Symbolname
// kommen vom Client. Ohne Bereinigung lassen sich damit Log-Zeilen fälschen
// ("log injection"), etwa ein vorgetäuschter Anmeldeerfolg in der nächsten Zeile.
func logValue(s string) string { return logsafe.Value(s) }

// logValues bereinigt eine Liste, etwa die gesammelten Importfehler.
func logValues(list []string) []string { return logsafe.Values(list) }
