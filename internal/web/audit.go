package web

import (
	"context"
	"fmt"
	"net/http"

	"forge.gpl-nas.de/physiobase/internal/store"
)

// audit protokolliert eine Änderung oder Löschung. Ein Fehler beim Schreiben
// wird geloggt, aber nie an den Benutzer weitergereicht: die Protokollierung
// darf eine fachliche Aktion nicht blockieren.
func (s *Server) audit(r *http.Request, action, entity string, entityID, patientID int64, detail string) {
	e := store.AuditEntry{
		Action: action, Entity: entity, EntityID: entityID,
		PatientID: patientID, Detail: detail,
	}
	if u, ok := currentUser(r); ok {
		e.UserID, e.Username = u.ID, u.Username
	} else {
		e.Username = contextUsername(r.Context())
	}
	if err := s.st.LogAudit(r.Context(), e); err != nil {
		s.log.Error("audit-log schreiben", "entity", entity, "action", action, "err", err)
	}
}

func contextUsername(ctx context.Context) string {
	if u, ok := ctx.Value(ctxKey{}).(store.User); ok {
		return u.Username
	}
	return ""
}

// adminAuditLog zeigt das Protokoll der letzten Änderungen und Löschungen.
func (s *Server) adminAuditLog(w http.ResponseWriter, r *http.Request) {
	entries, err := s.st.AuditLog(r.Context(), 0, 300)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, "admin_audit", http.StatusOK, map[string]any{
		"Title": "Protokoll", "Entries": entries,
	})
}

// auditDetail formatiert kurze Zusatzinformationen für das Protokoll.
func auditDetail(format string, args ...any) string {
	return fmt.Sprintf(format, args...)
}
