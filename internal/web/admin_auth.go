package web

import (
	"net/http"
	"time"

	"forge.gpl-nas.de/physiobase/internal/otp"
	"forge.gpl-nas.de/physiobase/internal/store"
)

func (s *Server) adminAuthPage(w http.ResponseWriter, r *http.Request) {
	me, ok := currentUser(r)
	if !ok || !me.IsAdmin() {
		http.NotFound(w, r)
		return
	}
	if !s.cfg.AdminStrongAuth || s.hasRecentAdminAuth(r, me) {
		http.Redirect(w, r, "/admin", http.StatusSeeOther)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	passkeys, err := s.st.Passkeys(r.Context(), me.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, "admin_auth", http.StatusOK, map[string]any{
		"U": me, "HasTOTP": me.TOTPEnabled, "HasPasskey": len(passkeys) > 0 && s.wa != nil,
		"Error": r.URL.Query().Get("fehler"), "Area": "admin",
	})
}

func (s *Server) adminAuthTOTP(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	me, ok := currentUser(r)
	if !ok || !me.IsAdmin() {
		http.NotFound(w, r)
		return
	}
	if !s.cfg.AdminStrongAuth || !me.TOTPEnabled {
		http.NotFound(w, r)
		return
	}
	select {
	case s.loginSem <- struct{}{}:
	case <-time.After(loginWait):
		redirect(w, r, "/admin/auth?fehler=%s", urlPathEscape("Zu viele Versuche, bitte kurz warten."))
		return
	}
	secret, enabled, err := s.st.TOTPState(r.Context(), me.ID)
	if err != nil || !enabled {
		<-s.loginSem
		http.NotFound(w, r)
		return
	}
	valid := false
	if recovery := formText(r, "recovery"); recovery != "" {
		valid, err = s.st.UseRecoveryCode(r.Context(), me.ID, store.RecoveryCodeHash(recovery))
		<-s.loginSem
		if err != nil {
			s.fail(w, r, err)
			return
		}
	} else {
		valid = otp.Verify(secret, formText(r, "code"), time.Now())
		<-s.loginSem
	}
	if !valid {
		s.pause(time.Second)
		redirect(w, r, "/admin/auth?fehler=%s", urlPathEscape("Der Code ist ungültig oder abgelaufen."))
		return
	}
	s.setAdminAuthCookie(w, me)
	s.log.Info("admin-bereich durch 2fa freigegeben", "benutzer", me.Username)
	http.Redirect(w, r, "/admin", http.StatusSeeOther)
}
