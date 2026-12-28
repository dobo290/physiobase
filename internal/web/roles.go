package web

import (
	"net/http"
	"strings"
)

// Die Rolle „reception“ (Empfang/Assistenz) darf Termine und Stammdaten
// bearbeiten. Klinische Inhalte – Befunde, Tests, Behandlungsverlauf, Dokumente,
// Zusammenfassungen, Wissensbasis – und die Verwaltung bleiben verschlossen.
//
// Die 4. Rolle „editor“ (Redaktion / Praxis-Organisation) pflegt die Wissensbasis
// und erhält gezielten Teilzugriff im Verwaltungsbereich: vollständige
// Patientenliste (Stammdaten/Archiv, ohne klinischen Export) sowie die
// Website-Schnellmeldungen (Betriebsurlaub, Öffnungszeiten). Klinische Befunde,
// Verordnungen, Abrechnung, Benutzerverwaltung, Einstellungen, Tarife, Team und
// Protokoll bleiben serverseitig gesperrt (404).
//
// Abgelehnte Anfragen antworten mit 404, damit die Rolle nicht nach außen auffällt.
func receptionAllowed(r *http.Request) bool {
	path := r.URL.Path
	if strings.HasPrefix(path, "/static/") || strings.HasPrefix(path, "/branding/") || path == pwaManifestPath {
		return true
	}
	switch path {
	case "/patienten", "/api/patienten", "/api/quick", "/konto", "/logout", "/hinweise":
		return true
	}
	for _, prefix := range []string{"/konto/", "/theme/", "/sidebar/"} {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	// Kalender, Termine, Sperrzeiten und Notizen: der Kern der Rolle.
	if strings.HasPrefix(path, "/kalender") || strings.HasPrefix(path, "/termine") ||
		strings.HasPrefix(path, "/termin/") || strings.HasPrefix(path, "/notiz/") ||
		strings.HasPrefix(path, "/block/") {
		return true
	}
	if strings.HasPrefix(path, "/hinweise/") {
		return r.Method == http.MethodPost
	}
	if strings.HasPrefix(path, "/patient/") {
		return receptionPatientPath(r.Method, strings.TrimPrefix(path, "/patient/"))
	}
	return false
}

// editorAllowed prüft die erlaubten Routen der Rolle „editor“.
func editorAllowed(r *http.Request) bool {
	path := r.URL.Path
	if strings.HasPrefix(path, "/static/") || strings.HasPrefix(path, "/branding/") || path == pwaManifestPath {
		return true
	}
	switch path {
	case "/wissen", "/konto", "/logout", "/hinweise",
		"/admin", "/admin/patienten", "/admin/website/aktuelles":
		return true
	}
	for _, prefix := range []string{
		"/konto/", "/theme/", "/sidebar/",
		"/eintrag/", "/quelle/", "/medium/", "/medien/",
		"/admin/website/aktuelles/",
	} {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	if strings.HasPrefix(path, "/hinweise/") {
		return r.Method == http.MethodPost
	}
	// Patientenstammdaten & Archiv (ohne Befunde, Verlauf, Dokumente, Export).
	if strings.HasPrefix(path, "/patient/") {
		rest := strings.TrimPrefix(path, "/patient/")
		parts := strings.Split(rest, "/")
		switch {
		case len(parts) == 1 && parts[0] != "":
			return r.Method == http.MethodGet || r.Method == http.MethodPost
		case len(parts) == 2 && parts[1] == "archiv":
			return r.Method == http.MethodPost
		}
	}
	return false
}

// receptionPatientPath erlaubt die Patientenseite, das Speichern der Stammdaten,
// Archivieren und den Kalenderabruf – mehr nicht.
func receptionPatientPath(method, rest string) bool {
	parts := strings.Split(rest, "/")
	switch {
	case len(parts) == 1 && parts[0] != "":
		return method == http.MethodGet || method == http.MethodPost
	case len(parts) == 2 && parts[1] == "archiv":
		return method == http.MethodPost
	case len(parts) == 2 && parts[1] == "kalender-link":
		return method == http.MethodPost
	case len(parts) == 2 && parts[1] == "kalender-qr.svg":
		return method == http.MethodGet
	case len(parts) == 3 && parts[1] == "termine" && parts[2] == "druck":
		return method == http.MethodGet
	default:
		return false
	}
}

func (s *Server) restrictReception(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, ok := currentUser(r)
		if !ok || r.URL.Path == "/sprache" {
			next.ServeHTTP(w, r)
			return
		}
		if u.IsReception() {
			if receptionAllowed(r) {
				next.ServeHTTP(w, r)
				return
			}
			if r.Method == http.MethodGet && r.URL.Path == "/" {
				http.Redirect(w, r, "/kalender", http.StatusSeeOther)
				return
			}
			http.NotFound(w, r)
			return
		}
		if u.IsEditor() {
			if editorAllowed(r) {
				next.ServeHTTP(w, r)
				return
			}
			if r.Method == http.MethodGet && r.URL.Path == "/" {
				http.Redirect(w, r, "/wissen", http.StatusSeeOther)
				return
			}
			http.NotFound(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// adminOrEditor erlaubt Admin und Redaktion (4. Rolle) für freigegebene
// Teilbereiche der Verwaltung (z. B. Alle Patienten, Website-Schnellmeldungen).
func (s *Server) adminOrEditor(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := currentUser(r)
		if !ok || (!u.IsAdmin() && !u.IsEditor()) {
			http.NotFound(w, r)
			return
		}
		if u.IsAdmin() && s.cfg.AdminStrongAuth && !s.hasRecentAdminAuth(r, u) {
			http.Redirect(w, r, "/admin/auth", http.StatusSeeOther)
			return
		}
		h(w, r)
	}
}
