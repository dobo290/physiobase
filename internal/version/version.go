package version

// Version ist die Versionskennung der Anwendung.
const Version = "0.31.0"

// Commit wird beim Release-Build per -ldflags gesetzt, damit laufende Instanzen
// und Prüfberichte eindeutig einem Git-Commit zugeordnet werden können.
var Commit = "unknown"

// BuildID kombiniert Version und Commit (falls bekannt).
func BuildInfo() string {
	if Commit == "" || Commit == "unknown" {
		return Version
	}
	return Version + "+" + Commit
}
