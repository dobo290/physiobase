package web

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"forge.gpl-nas.de/physiobase/internal/store"
)

const patientAccessModeKey = "patient_access_mode"

// patientAccessMode liefert den effektiven Modus ("all" oder "assigned") und
// ob er per Umgebungsvariable PHYSIOBASE_PATIENT_ACCESS fest vorgegeben ist.
func (s *Server) patientAccessMode(ctx context.Context) (string, bool) {
	if s.cfg != nil && s.cfg.PatientAccess != "" {
		return s.cfg.PatientAccess, true
	}
	if v, err := s.st.Setting(ctx, patientAccessModeKey); err == nil && v == "assigned" {
		return "assigned", false
	}
	return "all", false
}

// patientAccessScoped meldet, ob patientenbezogene Zugriffsrechte (ASVS V8.2.2)
// für Therapeut*innen aktiv sind.
func (s *Server) patientAccessScoped(ctx context.Context) bool {
	mode, _ := s.patientAccessMode(ctx)
	return mode == "assigned"
}

// isPatientScopedUser meldet, ob für das aktuelle Benutzerkonto patientenbezogene
// Filterung greift (nur Rolle "user" bei aktivem "assigned"-Modus).
func (s *Server) isPatientScopedUser(r *http.Request) (store.User, bool) {
	u, ok := currentUser(r)
	if !ok || u.Role != "user" {
		return u, false
	}
	return u, s.patientAccessScoped(r.Context())
}

// requirePatientAccess prüft den patientenbezogenen Zugriff serverseitig.
// Bei Ablehnung wird ein Eintrag im append-only Audit-Log geschrieben (ASVS V16.3.2)
// und 404 geliefert, damit die Existenz der Patienten-ID nicht verraten wird.
func (s *Server) requirePatientAccess(w http.ResponseWriter, r *http.Request, patientID int64) bool {
	// Only successful responses to explicitly listed routes are recorded as reads.
	if sw, ok := w.(*statusWriter); ok {
		sw.patientID = patientID
	}
	u, scoped := s.isPatientScopedUser(r)
	if !scoped {
		return true
	}
	today := s.currentTime().Format("2006-01-02")
	ok, err := s.st.CanAccessPatient(r.Context(), u.ID, u.Role, patientID, true, today)
	if err != nil {
		s.fail(w, r, err)
		return false
	}
	if !ok {
		s.audit(r, "denied", "patient", patientID, patientID,
			auditDetail("Zugriff verweigert (%s %s): keine Fallzuordnung für %s", r.Method, logValue(r.URL.Path), u.Username))
		s.log.Warn("patientenzugriff verweigert", "benutzer", u.Username, "patient_id", patientID)
		http.NotFound(w, r)
		return false
	}
	return true
}

// accessiblePatientSet liefert die freigegebenen Patienten-IDs für die aktuelle
// Anfrage, falls patientenbezogene Zugriffsrechte für diese Benutzer*in gelten.
func (s *Server) accessiblePatientSet(r *http.Request) (map[int64]bool, bool, error) {
	u, scoped := s.isPatientScopedUser(r)
	if !scoped {
		return nil, false, nil
	}
	ids, err := s.st.AccessiblePatientIDs(r.Context(), u.ID, s.currentTime().Format("2006-01-02"))
	return ids, true, err
}

// grantPatientAccess weist einer Benutzer*in Zugriff (regulär oder befristete
// Vertretung) auf eine Patientenakte zu (nur Admin).
func (s *Server) grantPatientAccess(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	pid, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	if _, err := s.st.Patient(r.Context(), pid); err != nil {
		s.fail(w, r, err)
		return
	}
	uid, err := strconv.ParseInt(strings.TrimSpace(r.FormValue("user_id")), 10, 64)
	if err != nil || uid <= 0 {
		redirect(w, r, "/patient/%d?fehler=%s#zugriff", pid, urlPathEscape("Bitte eine Benutzer*in auswählen."))
		return
	}
	target, err := s.st.User(r.Context(), uid)
	if err != nil {
		redirect(w, r, "/patient/%d?fehler=%s#zugriff", pid, urlPathEscape("Benutzerkonto nicht gefunden."))
		return
	}
	me, _ := currentUser(r)
	entry := store.PatientAccess{
		PatientID:  pid,
		UserID:     uid,
		Kind:       formText(r, "kind"),
		ValidUntil: formText(r, "valid_until"),
		GrantedBy:  me.ID,
		Note:       formText(r, "note"),
	}
	if err := s.st.GrantPatientAccess(r.Context(), entry); err != nil {
		redirect(w, r, "/patient/%d?fehler=%s#zugriff", pid, urlPathEscape(err.Error()))
		return
	}
	detail := auditDetail("Aktenzugriff erteilt: %s (%s)", target.Username, entry.Kind)
	if entry.ValidUntil != "" {
		detail = auditDetail("Aktenzugriff erteilt: %s (%s bis %s)", target.Username, entry.Kind, entry.ValidUntil)
	}
	s.audit(r, "grant", "patient_access", uid, pid, detail)
	redirect(w, r, "/patient/%d#zugriff", pid)
}

// revokePatientAccess entzieht den expliziten Zugriff auf eine Patientenakte (nur Admin).
func (s *Server) revokePatientAccess(w http.ResponseWriter, r *http.Request) {
	pid, ok1 := pathID(r, "id")
	uid, ok2 := pathID(r, "uid")
	if !ok1 || !ok2 {
		http.NotFound(w, r)
		return
	}
	targetName := strconv.FormatInt(uid, 10)
	if u, err := s.st.User(r.Context(), uid); err == nil {
		targetName = u.Username
	}
	if err := s.st.RevokePatientAccess(r.Context(), pid, uid); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r, "revoke", "patient_access", uid, pid, auditDetail("Aktenzugriff entzogen: %s", targetName))
	redirect(w, r, "/patient/%d#zugriff", pid)
}

// adminCreateSubstitution legt eine zeitlich begrenzte Vertretung an.
func (s *Server) adminCreateSubstitution(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	subID, _ := strconv.ParseInt(strings.TrimSpace(r.FormValue("substitute_user_id")), 10, 64)
	priID, _ := strconv.ParseInt(strings.TrimSpace(r.FormValue("principal_user_id")), 10, 64)
	me, _ := currentUser(r)
	sub := store.UserSubstitution{
		SubstituteUserID: subID,
		PrincipalUserID:  priID,
		DateFrom:         formText(r, "date_from"),
		DateTo:           formText(r, "date_to"),
		Note:             formText(r, "note"),
		CreatedBy:        me.ID,
	}
	id, err := s.st.CreateUserSubstitution(r.Context(), sub)
	if err != nil {
		redirect(w, r, "/admin/benutzer?fehler=%s#vertretungen", urlPathEscape(err.Error()))
		return
	}
	s.audit(r, "grant", "substitution", id, 0,
		auditDetail("Vertretung angelegt: Benutzer #%d vertritt #%d (%s bis %s)", subID, priID, sub.DateFrom, sub.DateTo))
	redirect(w, r, "/admin/benutzer?gespeichert=1#vertretungen")
}

// adminDeleteSubstitution entfernt eine Vertretungsregel.
func (s *Server) adminDeleteSubstitution(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	if err := s.st.DeleteUserSubstitution(r.Context(), id); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r, "revoke", "substitution", id, 0, auditDetail("Vertretung #%d beendet", id))
	redirect(w, r, "/admin/benutzer?gespeichert=1#vertretungen")
}
