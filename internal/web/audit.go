package web

import (
	"context"
	"fmt"
	"net/http"
	"strconv"

	"forge.gpl-nas.de/physiobase/internal/store"
)

// auditEntry baut den Protokolleintrag zu einer Aktion, ohne ihn zu schreiben.
// Zusammen mit den *Audited-Store-Methoden landet er in derselben Transaktion wie
// die Änderung selbst.
func (s *Server) auditEntry(r *http.Request, action, entity string, entityID, patientID int64, detail string) store.AuditEntry {
	e := store.AuditEntry{
		Action: action, Entity: entity, EntityID: entityID,
		PatientID: patientID, Detail: detail,
	}
	if u, ok := currentUser(r); ok {
		e.UserID, e.Username = u.ID, u.Username
	} else {
		e.Username = contextUsername(r.Context())
	}
	return e
}

// audit protokolliert eine Änderung oder Löschung. Ein Fehler beim Schreiben
// wird geloggt, aber nie an den Benutzer weitergereicht: die Protokollierung
// darf eine fachliche Aktion nicht blockieren. Für Löschungen sind die
// *Audited-Store-Methoden vorzuziehen – dort sind Löschung und Protokoll atomar.
func (s *Server) audit(r *http.Request, action, entity string, entityID, patientID int64, detail string) {
	e := s.auditEntry(r, action, entity, entityID, patientID, detail)
	if err := s.st.LogAudit(r.Context(), e); err != nil {
		s.log.Error("audit-log schreiben", "entity", entity, "action", action, "err", err)
	}
}

// sessionOwner, docOwner und summaryOwner liefern den Patienten eines Datensatzes.
// Ein Fehler wird zurückgegeben, nicht als "kein Patient" gewertet: sonst würde
// eine fehlgeschlagene Zuordnung die Aufbewahrungsprüfung stillschweigend
// überspringen.
func (s *Server) sessionOwner(r *http.Request, sessionID int64) (int64, error) {
	return s.st.SessionOwner(r.Context(), sessionID)
}

func (s *Server) docOwner(r *http.Request, id int64) (int64, error) {
	return s.st.DocOwner(r.Context(), id)
}

func (s *Server) summaryOwner(r *http.Request, id int64) (int64, error) {
	return s.st.SummaryOwner(r.Context(), id)
}

func contextUsername(ctx context.Context) string {
	if u, ok := ctx.Value(ctxKey{}).(store.User); ok {
		return u.Username
	}
	return ""
}

// auditDetail formatiert kurze Zusatzinformationen für das Protokoll.
func auditDetail(format string, args ...any) string {
	return fmt.Sprintf(format, args...)
}

// retentionBlocked prüft die Aufbewahrungsfrist und liefert eine deutsche
// Fehlermeldung, wenn eine Löschung vor Ablauf unzulässig ist.
//
// Rechtsgrundlage: § 630f Abs. 3 BGB verlangt die Aufbewahrung der
// Patientenakte für zehn Jahre nach Abschluss der Behandlung. Art. 17 Abs. 3
// lit. b und e DSGVO schließen ein Recht auf Löschung aus, solange eine
// gesetzliche Aufbewahrungspflicht besteht oder die Daten zur Verteidigung
// von Rechtsansprüchen benötigt werden.
//
// Diese Prüfung ist die freundliche Meldung. Verbindlich ist die Prüfung
// innerhalb der Löschtransaktion (store.ensureDeletableInTx), damit zwischen
// Prüfung und Löschung keine Lücke entsteht.
func (s *Server) retentionBlocked(w http.ResponseWriter, r *http.Request, patientID int64, what string) bool {
	if patientID <= 0 {
		return false
	}
	until, blocked, err := s.st.RetentionState(r.Context(), patientID, s.cfg.RetentionYears)
	if err != nil {
		s.fail(w, r, err)
		return true
	}
	if !blocked {
		return false
	}
	http.Error(w, fmt.Sprintf(
		"%s kann nicht gelöscht werden: Die Aufbewahrungsfrist nach § 630f Abs. 3 BGB läuft bis %s. "+
			"Eine vorzeitige Löschung ist nur als dokumentierte Ausnahme möglich (Art. 17 Abs. 3 DSGVO).",
		what, deDate(until),
	), http.StatusConflict)
	return true
}

// retentionNotice erklärt dem Benutzer, warum eine Löschung gesperrt ist, und
// bietet die dokumentierte Ausnahme an (nur für Admins).
func (s *Server) retentionNotice(w http.ResponseWriter, r *http.Request, patientID int64, name, until string) {
	u, _ := currentUser(r)
	s.render(w, r, "retention_block", http.StatusConflict, map[string]any{
		"ID": patientID, "Name": name, "Until": until, "UntilDE": deDate(until),
		"IsAdmin": u.Role == "admin", "Years": s.cfg.RetentionYears,
	})
}

// retentionInfo liefert die Aufbewahrungsangaben für die Patientenansicht.
func (s *Server) retentionInfo(r *http.Request, patientID int64) map[string]any {
	until, blocked, err := s.st.RetentionState(r.Context(), patientID, s.cfg.RetentionYears)
	if err != nil {
		return nil
	}
	if until == "" && s.cfg.RetentionYears <= 0 {
		return map[string]any{"Until": "", "Blocked": false, "Years": 0}
	}
	return map[string]any{
		"Until": until, "UntilDE": deDate(until), "Blocked": blocked,
		"Years": s.cfg.RetentionYears,
	}
}

// adminAuditLog zeigt das Protokoll der letzten Änderungen und Löschungen.
func (s *Server) adminAuditLog(w http.ResponseWriter, r *http.Request) {
	var pid int64
	if raw := r.URL.Query().Get("patient"); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n <= 0 {
			http.Error(w, "Ungültige Patientennummer", http.StatusBadRequest)
			return
		}
		pid = n
	}
	until, err := s.st.AuditRetentionUntil(r.Context(), pid, s.cfg.RetentionYears)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	entries, err := s.st.AuditLog(r.Context(), pid, 300)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, "admin_audit", http.StatusOK, map[string]any{
		"Title": "Protokoll", "Entries": entries, "Years": s.cfg.RetentionYears,
		"PatientID": pid, "Until": until, "Today": s.now().Format("2006-01-02"),
	})
}
