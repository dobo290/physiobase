package web

import (
	"net/http"
	"strings"
)

// Die Rolle „reception“ (Empfang/Assistenz) darf Termine und Stammdaten
// bearbeiten. Klinische Inhalte – Befunde, Tests, Behandlungsverlauf, Dokumente,
// Zusammenfassungen, Wissensbasis – und die Verwaltung bleiben verschlossen.
//
// receptionAllowed entscheidet pfadbasiert; restrictReception sitzt hinter
// requireAuth, damit currentUser gesetzt ist. Abgelehnte Anfragen antworten mit
// 404, damit die Rolle nicht nach außen auffällt (wie bei adminOnly).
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
		if !ok || !u.IsReception() {
			next.ServeHTTP(w, r)
			return
		}
		if receptionAllowed(r) {
			next.ServeHTTP(w, r)
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/" {
			http.Redirect(w, r, "/kalender", http.StatusSeeOther)
			return
		}
		http.NotFound(w, r)
	})
}
