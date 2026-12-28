package web

import (
	"net/http"
	"strconv"
	"strings"
)

// Only record route templates and internal IDs. Never retain URLs, form
// contents, filenames, tokens or clinical notes in access events.
func (s *Server) auditRecordRoute(r *http.Request, sw *statusWriter) {
	if _, ok := currentUser(r); !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	action := "read"
	entity := ""
	switch r.Pattern {
	case "GET /admin/patient/{id}/export":
		entity = "patient"
		sw.patientID = id
	case "GET /notiz/{id}", "POST /notiz/{id}", "POST /notiz/{id}/verschieben", "POST /notiz/{id}/loeschen":
		entity = "note"
	case "GET /block/{id}", "POST /block/{id}", "POST /block/{id}/verschieben", "POST /block/{id}/loeschen":
		entity = "block"
	case "POST /admin/benutzer/{id}", "POST /admin/benutzer/{id}/passwort", "POST /admin/benutzer/{id}/link", "POST /admin/benutzer/{id}/abmelden", "POST /admin/benutzer/{id}/loeschen", "POST /admin/benutzer/{id}/2fa":
		entity = "user"
	case "POST /eintrag/{id}/bearbeiten", "POST /eintrag/{id}/loeschen", "POST /eintrag/{id}/verknuepfen", "POST /eintrag/{id}/entknuepfen/{other}", "POST /eintrag/{id}/quelle", "POST /eintrag/{id}/medien":
		entity = "entry"
	case "POST /admin/tarife/position/{rid}/loeschen":
		entity = "tariff_rate"
		id, _ = strconv.ParseInt(r.PathValue("rid"), 10, 64)
	case "POST /admin/tarife/zuzahlung/{id}/loeschen":
		entity = "copay_rule"
	case "POST /admin/website/bilder/{id}/loeschen":
		entity = "website_image"
	case "POST /admin/website", "POST /admin/website/design", "POST /admin/website/kontakt", "POST /admin/website/bilder":
		entity = "website"
	case "POST /admin/einstellungen", "POST /admin/einstellungen/logo", "POST /admin/einstellungen/logo/loeschen":
		entity = "settings"
	case "GET /rezept/{id}":
		entity = "prescription"
	case "GET /rezept/{id}/abrechnung/druck":
		entity = "billing"
	case "GET /befund/{id}", "GET /befund/{id}/druck":
		entity = "befund"
	case "GET /befund/{id}/export":
		entity = "befund"
		action = "export"
	case "GET /termin/{id}":
		entity = "appointment"
	case "GET /zusammenfassung/{id}", "GET /zusammenfassung/{id}/druck":
		entity = "summary"
	case "GET /handout/{id}", "GET /handout/{id}/druck":
		entity = "handout"
	case "GET /dokumente/{file}":
		entity = "document"
		id = sw.documentID
	case "GET /patient/{id}/test/{eid}", "GET /patient/{id}/test/{eid}/verlauf":
		entity = "patient_test"
		id, _ = strconv.ParseInt(r.PathValue("eid"), 10, 64)
	case "GET /patient/{id}/vergleich", "GET /patient/{id}/termine/druck", "GET /patient/{id}/kalender-qr.svg", "GET /patient/{id}/rezept/neu":
		entity = "patient"
	case "POST /patient/{id}", "POST /patient/{id}/archiv", "POST /patient/{id}/kalender-link", "POST /patient/{id}/wissen", "POST /patient/{id}/wissen/{eid}/loeschen":
		entity = "patient"
		action = "update"
	case "POST /patient/{id}/test", "POST /patient/{id}/test/{eid}", "POST /patient/{id}/dokumente", "POST /patient/{id}/verlauf":
		entity = "patient"
		action = "update"
	case "POST /termin/{id}", "POST /termin/{id}/absagen", "POST /termin/{id}/durchgefuehrt", "POST /termin/{id}/verschieben":
		entity = "appointment"
		action = "update"
	case "POST /zusammenfassung/{id}":
		entity = "summary"
		action = "update"
	case "POST /handout/{id}", "POST /handout/{id}/uebung", "POST /handout/{id}/uebung/{eid}", "POST /handout/{id}/uebung/{eid}/hoch", "POST /handout/{id}/uebung/{eid}/loeschen":
		entity = "handout"
		action = "update"
	default:
		return
	}
	if r.Method == http.MethodPost {
		action = "update"
		if strings.HasSuffix(r.Pattern, "/loeschen") && entity != "handout" && entity != "patient" {
			action = "delete"
		}
		if sw.status != http.StatusSeeOther || strings.Contains(sw.Header().Get("Location"), "fehler=") {
			return
		}
	} else if r.Method != http.MethodGet || sw.status != http.StatusOK && sw.status != http.StatusPartialContent {
		return
	}
	if id > 0 || entity == "website" || entity == "settings" {
		s.audit(r, action, entity, id, sw.patientID, r.Pattern)
	}
}
