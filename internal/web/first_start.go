package web

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"
)

type setupState struct {
	mu    sync.Mutex
	token string
	next  time.Time
}

func (s *Server) beginSetup() error {
	token := strings.TrimSpace(s.cfg.SetupToken)
	s.cfg.SetupToken = ""
	if token == "" {
		token = randomHex(24)
		s.log.Warn("Ersteinrichtung: Einmalcode für /login", "code", token)
	} else if len(token) < 24 || len(token) > 256 {
		return errors.New("PHYSIOBASE_SETUP_TOKEN muss 24 bis 256 Byte lang sein")
	}
	s.firstStart.token = token
	return nil
}

func (s *Server) setupOpen(r *http.Request) bool {
	s.firstStart.mu.Lock()
	defer s.firstStart.mu.Unlock()
	if s.firstStart.token == "" {
		return false
	}
	n, err := s.st.CountUsers(r.Context())
	return err == nil && n == 0
}

func (s *Server) firstAdmin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if !s.setupOpen(r) {
		http.NotFound(w, r)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Ungültiges Formular", http.StatusBadRequest)
		return
	}
	state := &s.firstStart
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.token == "" {
		http.NotFound(w, r)
		return
	}
	if s.now().Before(state.next) {
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	state.next = s.now().Add(time.Second)
	if subtle.ConstantTimeCompare([]byte(state.token), []byte(r.PostForm.Get("token"))) != 1 {
		s.render(w, r, "first_start", 403, map[string]any{"Error": "Einrichtungscode ungültig."})
		return
	}
	name := strings.TrimSpace(r.PostForm.Get("username"))
	pw := r.PostForm.Get("password")
	if !validUsername(name) || len(pw) > 72 || checkPassword(pw) != nil {
		s.render(w, r, "first_start", 400, map[string]any{"Error": "Benutzername oder Passwort unzulässig."})
		return
	}
	hash, err := HashPassword(pw)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	created, err := s.st.CreateFirstAdmin(r.Context(), name, hash)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	state.token = ""
	if !created {
		http.NotFound(w, r)
		return
	}
	s.log.Info("Erster Admin über Ersteinrichtung angelegt")
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}
