package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"forge.gpl-nas.de/physiobase/internal/config"
)

func TestRedirectRejectsUnsafeTargets(t *testing.T) {
	for _, tc := range []struct {
		input, want string
	}{
		{"/patient/4?tab=termine#termine", "/patient/4?tab=termine#termine"},
		{"", "/"},
		{"relative/path", "/"},
		{"https://attacker.example/path", "/"},
		{"//attacker.example/path", "/"},
		{"/\\attacker.example/path", "/"},
		{"/path\r\nLocation: https://attacker.example", "/"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			w := httptest.NewRecorder()
			redirect(w, r, "%s", tc.input)
			if got := w.Header().Get("Location"); got != tc.want {
				t.Fatalf("redirect(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestPreferenceHandlersUseSecureCookiesAndLocalRedirects(t *testing.T) {
	s := &Server{cfg: &config.Config{BaseURL: "https://physio.example"}}
	tests := []struct {
		name       string
		handler    http.HandlerFunc
		cookieName string
	}{
		{"theme", s.toggleTheme, themeCookie},
		{"sidebar", s.toggleSidebar, sidebarCookie},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			form := url.Values{"zurueck": {"//attacker.example/path"}}
			r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(form.Encode()))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			w := httptest.NewRecorder()
			tc.handler(w, r)
			if got := w.Header().Get("Location"); got != "/" {
				t.Fatalf("redirect target = %q, want /", got)
			}
			for _, cookie := range w.Result().Cookies() {
				if cookie.Name == tc.cookieName {
					if !cookie.Secure {
						t.Fatal("preference cookie lacks Secure on an HTTPS-configured instance")
					}
					return
				}
			}
			t.Fatalf("cookie %q was not set", tc.cookieName)
		})
	}
}

func TestRedirectRejectsExternalTarget(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	redirect(w, r, "%s", "//attacker.example/path")
	if got := w.Header().Get("Location"); got != "/" {
		t.Fatalf("redirect target = %q, want /", got)
	}
}

// TestSafeRedirectReconstructsTarget belegt, dass das Ziel neu aufgebaut und die
// Eingabe nicht durchgereicht wird: kodierte Schrägstriche und Backslashes dürfen
// keine Autorität erzeugen, gültige Ziele bleiben aber erhalten.
func TestSafeRedirectReconstructsTarget(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"/patient/4?tab=termine#termine", "/patient/4?tab=termine#termine"},
		{"/rezept/1?fehler=Es%20gibt%20noch%20Termine", "/rezept/1?fehler=Es%20gibt%20noch%20Termine"},
		{"/%2f%2fattacker.example/x", "/"}, // kodiert = Autorität -> verworfen
		{"/%5c%5cattacker.example/x", "/"},
		{"//attacker.example/x", "/"},
		{"/\\attacker.example/x", "/"},
		{"https://attacker.example/x", "/"},
	} {
		if got := safeRedirectURL(tc.in); got != tc.want {
			t.Errorf("safeRedirectURL(%q) = %q, erwartet %q", tc.in, got, tc.want)
		}
	}
}
