// Package web enthält Routen, Handler und Templates-Rendering.
package web

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/yuin/goldmark"

	"forge.gpl-nas.de/physiobase/internal/version"
	"github.com/yuin/goldmark/extension"

	physiobase "forge.gpl-nas.de/physiobase"
	"forge.gpl-nas.de/physiobase/internal/befund"
	"forge.gpl-nas.de/physiobase/internal/config"
	"forge.gpl-nas.de/physiobase/internal/store"
)

type Server struct {
	cfg   *config.Config
	st    *store.Store
	log   *slog.Logger
	pages map[string]*template.Template

	sessionKey []byte
	loginSem   chan struct{}
	firstStart setupState
	tariffMu   sync.Mutex
	// pause ist die künstliche Verzögerung bei fehlgeschlagenen Versuchen
	// (Brute-Force-Bremse). In Tests über PHYSIOBASE_TEST_NO_DELAY abschaltbar.
	pause func(time.Duration)
	now   func() time.Time   // Uhrzeitquelle (in Tests überschreibbar)
	wa    *webauthn.WebAuthn // nil = Passkeys aus (keine HTTPS-Adresse)
	pk    passkeyState
	demo  *demoStats // nur im Demo-Modus genutzt

	textMu sync.RWMutex
	texts  map[string]string // eigene Texte (nur Abweichungen vom Standard)
	logo   string            // Dateiname des eigenen Logos (leer = mitgeliefertes)
}

func New(ctx context.Context, cfg *config.Config, st *store.Store, log *slog.Logger) (*Server, error) {
	s := &Server{
		cfg: cfg, st: st, log: log, pages: map[string]*template.Template{},
		loginSem: make(chan struct{}, maxConcurrentLogins),
		pause:    time.Sleep, // Standard: echte Pause
		now:      time.Now,
	}
	// Künstliche Verzögerungen (Brute-Force-Bremse) in Tests abschaltbar halten.
	if os.Getenv("PHYSIOBASE_TEST_NO_DELAY") == "1" {
		s.pause = func(time.Duration) {}
	}
	if err := s.loadSessionSecret(ctx); err != nil {
		return nil, err
	}
	if err := s.loadBranding(ctx); err != nil {
		return nil, err
	}
	if err := s.bootstrapAdmin(ctx); err != nil {
		return nil, err
	}
	s.pk.open = map[string]ceremony{}
	s.demo = newDemoStats(cfg.DemoStatsFile)
	if err := s.seedForms(ctx); err != nil {
		return nil, fmt.Errorf("befundbögen anlegen: %w", err)
	}
	wa, err := newWebAuthn(cfg.BaseURL, s.practice())
	if err != nil {
		return nil, fmt.Errorf("passkeys: %w", err)
	}
	s.wa = wa
	for _, p := range []string{
		"index", "entry", "edit", "handouts", "handout", "first_start", "login", "login_2fa", "patients", "patient", "befund", "compare", "summary", "appointments", "appointment", "settings",
		"admin", "admin_users", "admin_user", "admin_symbols", "admin_auth", "admin_patients", "admin_audit", "admin_forms", "admin_notifications", "notifications", "retention_block", "befund_revision", "patient_export", "account", "setup", "patient_test", "test_history", "assessment_search",
		"admin_website", "admin_website_push", "admin_website_stats", "admin_tariffs", "admin_team", "admin_therapist", "admin_backup", "billing", "dta", "recall", "calendar", "dashboard", "block", "note", "prescription",
	} {
		t, err := template.New("").Funcs(funcs).ParseFS(physiobase.TemplatesFS, "web/templates/layout.html", "web/templates/partials.html", "web/templates/"+p+".html")
		if err != nil {
			return nil, fmt.Errorf("template %s: %w", p, err)
		}
		s.pages[p] = t
	}
	for _, p := range []string{"print", "befund_print", "summary_print", "appointments_print", "calendar_print", "billing_print", "admin_therapist_print"} {
		t, err := template.New("").Funcs(funcs).ParseFS(physiobase.TemplatesFS, "web/templates/"+p+".html")
		if err != nil {
			return nil, fmt.Errorf("template %s: %w", p, err)
		}
		s.pages[p] = t
	}
	return s, nil
}

// Handler: Auth gilt global, damit neue Routen automatisch geschützt sind.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	static, _ := fs.Sub(physiobase.StaticFS, "web/static")
	mux.Handle("GET /static/", http.StripPrefix("/static/", cacheForever(http.FileServerFS(static))))
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /setup", http.NotFound)
	mux.HandleFunc("POST /setup", s.firstAdmin)
	mux.HandleFunc("POST /sprache", s.setLanguage)
	mux.HandleFunc("GET /login", s.loginForm)
	mux.HandleFunc("POST /login", s.login)
	mux.HandleFunc("GET /login/2fa", s.loginTwoFactorForm)
	mux.HandleFunc("POST /login/2fa", s.loginTwoFactor)
	mux.HandleFunc("POST /login/2fa/abbrechen", s.loginTwoFactorCancel)
	mux.HandleFunc("POST /logout", s.logout)

	mux.HandleFunc("GET /{$}", s.dashboard)
	mux.HandleFunc("GET /wissen", s.index)
	mux.HandleFunc("POST /sidebar/umschalten", s.toggleSidebar)
	mux.HandleFunc("POST /theme/umschalten", s.toggleTheme)
	mux.HandleFunc("GET /eintrag/neu", s.newEntry)
	mux.HandleFunc("POST /eintrag/neu", s.saveEntry)
	mux.HandleFunc("GET /eintrag/{id}", s.showEntry)
	mux.HandleFunc("GET /eintrag/{id}/bearbeiten", s.editEntry)
	mux.HandleFunc("POST /eintrag/{id}/bearbeiten", s.saveEntry)
	mux.HandleFunc("POST /eintrag/{id}/loeschen", s.deleteEntry)
	mux.HandleFunc("POST /eintrag/{id}/verknuepfen", s.linkEntry)
	mux.HandleFunc("POST /eintrag/{id}/entknuepfen/{other}", s.unlinkEntry)
	mux.HandleFunc("POST /eintrag/{id}/quelle", s.addSource)
	mux.HandleFunc("POST /quelle/{id}/loeschen", s.deleteSource)
	mux.HandleFunc("POST /eintrag/{id}/medien", s.uploadMedia)
	mux.HandleFunc("POST /medium/{id}/loeschen", s.deleteMedia)
	mux.HandleFunc("GET /medien/{file}", s.serveMedia)

	mux.HandleFunc("GET /handouts", s.listHandouts)
	mux.HandleFunc("POST /handouts", s.createHandout)
	mux.HandleFunc("POST /handouts/uebung", s.addToHandout)
	mux.HandleFunc("GET /handout/{id}", s.showHandout)
	mux.HandleFunc("POST /handout/{id}", s.updateHandout)
	mux.HandleFunc("POST /handout/{id}/loeschen", s.deleteHandout)
	mux.HandleFunc("POST /handout/{id}/kopieren", s.copyHandout)
	mux.HandleFunc("POST /handout/{id}/uebung", s.addHandoutItem)
	mux.HandleFunc("POST /handout/{id}/uebung/{eid}", s.updateHandoutItem)
	mux.HandleFunc("POST /handout/{id}/uebung/{eid}/hoch", s.moveHandoutItem)
	mux.HandleFunc("POST /handout/{id}/uebung/{eid}/loeschen", s.removeHandoutItem)
	mux.HandleFunc("GET /handout/{id}/druck", s.printHandout)

	mux.HandleFunc("GET /api/tests", s.apiSearchTests)
	mux.HandleFunc("GET /api/quick", s.quickAPI) // Daten für den Schnell-Dialog („+ Neu“)
	mux.HandleFunc("GET /patienten", s.listPatients)
	mux.HandleFunc("GET /api/patienten", s.apiPatients)
	mux.HandleFunc("GET /befunde", s.searchAssessments)
	mux.HandleFunc("POST /patienten", s.createPatient)
	mux.HandleFunc("POST /patienten/import", s.importBefunde)
	mux.HandleFunc("GET /patient/{id}", s.showPatient)
	mux.HandleFunc("POST /patient/{id}", s.updatePatient)
	mux.HandleFunc("POST /patient/{id}/archiv", s.archivePatient)
	mux.HandleFunc("POST /patient/{id}/loeschen", s.deletePatient)
	mux.HandleFunc("POST /patient/{id}/zugriff", s.adminOnly(s.grantPatientAccess))
	mux.HandleFunc("POST /patient/{id}/zugriff/{uid}/loeschen", s.adminOnly(s.revokePatientAccess))
	mux.HandleFunc("GET /patient/{id}/rezept/neu", s.newPrescriptionForm)
	mux.HandleFunc("POST /patient/{id}/rezept", s.createPrescription)
	mux.HandleFunc("GET /rezept/{id}", s.showPrescription)
	mux.HandleFunc("POST /rezept/{id}", s.updatePrescription)
	mux.HandleFunc("POST /rezept/{id}/abschliessen", s.closePrescription)
	mux.HandleFunc("POST /rezept/{id}/rechnung", s.createPrescriptionInvoice)
	mux.HandleFunc("GET /rezept/{id}/abrechnung/druck", s.printPrescriptionBilling)
	mux.HandleFunc("GET /rezept/{id}/abrechnung/dta", s.adminOnly(s.dtaPage))
	mux.HandleFunc("POST /rezept/{id}/abrechnung/dta", s.adminOnly(s.dtaPage))
	mux.HandleFunc("GET /abrechnung", s.billingOverviewPage)
	mux.HandleFunc("GET /recall", s.recallPage)
	mux.HandleFunc("POST /rechnung/{id}/bezahlt", s.markInvoicePaid)
	mux.HandleFunc("POST /rechnung/{id}/storno", s.cancelInvoice)
	mux.HandleFunc("POST /patient/{id}/befund", s.newBefund)
	mux.HandleFunc("POST /patient/{id}/test", s.linkPatientTest)
	mux.HandleFunc("GET /patient/{id}/test/{eid}", s.runTestForm)
	mux.HandleFunc("GET /patient/{id}/test/{eid}/verlauf", s.testHistoryPage)
	mux.HandleFunc("POST /patient/{id}/test/{eid}", s.saveTestRun)
	mux.HandleFunc("POST /patient/{id}/test/{eid}/entfernen", s.removePatientTest)
	mux.HandleFunc("POST /patient/{id}/verlauf", s.addSession)
	mux.HandleFunc("POST /verlauf/{id}/loeschen", s.deleteSession)
	mux.HandleFunc("POST /patient/{id}/wissen", s.linkPatientEntry)
	mux.HandleFunc("POST /patient/{id}/wissen/{eid}/loeschen", s.unlinkPatientEntry)
	mux.HandleFunc("POST /patient/{id}/handout", s.createPatientHandout)
	mux.HandleFunc("GET /patient/{id}/vergleich", s.compareBefunde)
	mux.HandleFunc("POST /patient/{id}/dokumente", s.uploadDocs)
	mux.HandleFunc("POST /dokument/{id}/loeschen", s.deleteDoc)
	mux.HandleFunc("GET /dokumente/{file}", s.serveDoc)
	mux.HandleFunc("POST /patient/{id}/zusammenfassung", s.createGeneralSummary)
	mux.HandleFunc("POST /verlauf/{id}/zusammenfassung", s.createSessionSummary)
	mux.HandleFunc("GET /zusammenfassung/{id}", s.showSummary)
	mux.HandleFunc("POST /zusammenfassung/{id}", s.saveSummary)
	mux.HandleFunc("POST /zusammenfassung/{id}/loeschen", s.deleteSummary)
	mux.HandleFunc("GET /zusammenfassung/{id}/druck", s.printSummary)
	mux.HandleFunc("POST /zusammenfassung/{id}/senden", s.sendSummary)

	mux.HandleFunc("GET /kalender", s.calendarPage)
	mux.HandleFunc("POST /kalender/block", s.createBlock)
	mux.HandleFunc("POST /kalender/notiz", s.createNote)
	mux.HandleFunc("GET /notiz/{id}", s.noteEditor)
	mux.HandleFunc("POST /notiz/{id}", s.saveNote)
	mux.HandleFunc("POST /notiz/{id}/loeschen", s.deleteNote)
	mux.HandleFunc("POST /notiz/{id}/verschieben", s.moveNote)
	mux.HandleFunc("GET /block/{id}", s.blockEditor)
	mux.HandleFunc("POST /block/{id}", s.saveBlock)
	mux.HandleFunc("POST /block/{id}/loeschen", s.deleteBlock)
	mux.HandleFunc("POST /block/{id}/verschieben", s.moveBlock)
	mux.HandleFunc("GET /kalender/druck", s.printCalendar)
	mux.HandleFunc("POST /termin/{id}/verschieben", s.moveAppointment)
	mux.HandleFunc("GET /termine", s.listAppointments)
	mux.HandleFunc("POST /termine", s.createAppointment)
	mux.HandleFunc("GET /termin/{id}", s.showAppointment)
	mux.HandleFunc("POST /termin/{id}", s.saveAppointment)
	mux.HandleFunc("POST /termin/{id}/absagen", s.toggleCancel)
	mux.HandleFunc("POST /termin/{id}/durchgefuehrt", s.completeAppointment)
	mux.HandleFunc("POST /termin/{id}/loeschen", s.deleteAppointment)
	mux.HandleFunc("POST /behandler", s.createTherapist)
	mux.HandleFunc("POST /behandler/{id}", s.updateTherapist)
	mux.HandleFunc("GET /patient/{id}/kalender-qr.svg", s.calendarQR)
	mux.HandleFunc("POST /patient/{id}/kalender-link", s.rotateCalendar)
	mux.HandleFunc("GET /patient/{id}/termine/druck", s.printAppointments)
	mux.HandleFunc("GET /kalender/team/{file}", s.therapistCalendarFeed)
	mux.HandleFunc("GET /kalender/{file}", s.calendarFeed)

	// Verwaltung: Admins vollständig; 4. Rolle (editor) nur freigegebene Teilbereiche.
	mux.HandleFunc("GET /admin", s.adminOrEditor(s.adminHome))
	mux.HandleFunc("GET /admin/auth", s.adminAuthPage)
	mux.HandleFunc("POST /admin/auth/totp", s.adminAuthTOTP)
	mux.HandleFunc("POST /admin/auth/passkey/start", s.adminAuthPasskeyStart)
	mux.HandleFunc("POST /admin/auth/passkey/finish", s.adminAuthPasskeyFinish)
	mux.HandleFunc("GET /admin/patienten", s.adminOrEditor(s.adminAllPatients))
	mux.HandleFunc("GET /admin/protokoll", s.adminOnly(s.adminAuditLog))
	mux.HandleFunc("GET /admin/backup", s.adminOnly(s.adminBackupPage))
	mux.HandleFunc("POST /admin/backup", s.adminOnly(s.adminBackupCreate))
	mux.HandleFunc("POST /admin/backup/{file}/pruefen", s.adminOnly(s.adminBackupVerify))
	mux.HandleFunc("GET /admin/backup/{file}", s.adminOnly(s.adminBackupDownload))
	mux.HandleFunc("GET /api/version", s.adminOnly(s.apiVersion))
	mux.HandleFunc("GET /admin/patient/{id}/export", s.adminOnly(s.adminPatientExport))
	mux.HandleFunc("POST /admin/patient/{id}/export", s.adminOnly(s.downloadPatientExport))
	mux.HandleFunc("GET /admin/einstellungen", s.adminOnly(s.settingsPage))
	mux.HandleFunc("POST /admin/einstellungen", s.adminOnly(s.saveSettings))
	mux.HandleFunc("POST /admin/einstellungen/logo", s.adminOnly(s.uploadLogo))
	mux.HandleFunc("POST /admin/einstellungen/logo/loeschen", s.adminOnly(s.deleteLogo))
	mux.HandleFunc("GET /hinweise", s.notificationsPage)
	mux.HandleFunc("POST /hinweise/gelesen", s.notificationsReadAll)
	mux.HandleFunc("POST /hinweise/{id}/gelesen", s.notificationRead)
	mux.HandleFunc("GET /admin/website", s.adminOnly(s.websiteEditor))
	mux.HandleFunc("GET /admin/website/aktuelles", s.adminOrEditor(s.adminWebsitePushPage))
	mux.HandleFunc("POST /admin/website/aktuelles", s.adminOrEditor(s.adminWebsitePushNotice))
	mux.HandleFunc("POST /admin/website/aktuelles/oeffnungszeiten", s.adminOrEditor(s.adminWebsitePushHours))
	mux.HandleFunc("POST /admin/website/kontakt", s.adminOnly(s.saveWebsiteContact))
	mux.HandleFunc("GET /admin/website/statistics", s.adminOnly(s.websiteStatisticsPage))
	mux.HandleFunc("POST /admin/website", s.adminOnly(s.saveWebsite))
	mux.HandleFunc("POST /admin/website/bilder", s.adminOnly(s.uploadWebsiteImage))
	mux.HandleFunc("POST /admin/website/bilder/{id}/loeschen", s.adminOnly(s.deleteWebsiteImage))
	mux.HandleFunc("GET /admin/website/bilder/{id}", s.adminOnly(s.websiteImage))
	mux.HandleFunc("POST /admin/website/design", s.adminOnly(s.saveWebsiteTheme))
	mux.HandleFunc("GET /admin/website/design.css", s.adminOnly(s.previewWebsiteCSS))
	mux.HandleFunc("GET /admin/website/vorschau", s.adminOnly(s.previewWebsite))
	mux.HandleFunc("GET /admin/hinweise", s.adminOnly(s.adminNotificationsPage))
	mux.HandleFunc("POST /admin/hinweise", s.adminOnly(s.adminNotificationCreate))
	mux.HandleFunc("POST /admin/hinweise/{id}/loeschen", s.adminOnly(s.adminNotificationDelete))
	mux.HandleFunc("POST /admin/hinweise/feeds", s.adminOnly(s.adminFeedCreate))
	mux.HandleFunc("POST /admin/hinweise/feeds/{id}/loeschen", s.adminOnly(s.adminFeedDelete))
	mux.HandleFunc("POST /admin/hinweise/feeds/{id}/abrufen", s.adminOnly(s.adminFeedRefresh))
	mux.HandleFunc("GET /admin/formulare", s.adminOnly(s.formsPage))
	mux.HandleFunc("POST /admin/formulare", s.adminOnly(s.formAction))
	mux.HandleFunc("POST /admin/formulare/upload", s.adminOnly(s.formUpload))
	mux.HandleFunc("POST /admin/formulare/url", s.adminOnly(s.formFromURL))
	mux.HandleFunc("GET /admin/tarife", s.adminOnly(s.adminTariffsPage))
	mux.HandleFunc("POST /admin/tarife/pruefen", s.adminOnly(s.adminCheckTariffs))
	mux.HandleFunc("POST /admin/tarife", s.adminOnly(s.adminCreateTariff))
	mux.HandleFunc("POST /admin/tarife/{id}/aktiv", s.adminOnly(s.adminToggleTariff))
	mux.HandleFunc("POST /admin/tarife/{id}/position", s.adminOnly(s.adminAddTariffRate))
	mux.HandleFunc("POST /admin/tarife/position/{rid}/loeschen", s.adminOnly(s.adminDeleteTariffRate))
	mux.HandleFunc("POST /admin/tarife/{id}/loeschen", s.adminOnly(s.adminDeleteTariff))
	mux.HandleFunc("POST /admin/tarife/zuzahlung", s.adminOnly(s.adminSaveCopayRule))
	mux.HandleFunc("POST /admin/tarife/zuzahlung/{id}/loeschen", s.adminOnly(s.adminDeleteCopayRule))
	mux.HandleFunc("GET /admin/team", s.adminOnly(s.adminTeamPage))
	mux.HandleFunc("POST /admin/team", s.adminOnly(s.adminCreateTherapist))
	mux.HandleFunc("GET /admin/team/{id}", s.adminOnly(s.adminTherapistPage))
	mux.HandleFunc("POST /admin/team/{id}", s.adminOnly(s.adminUpdateTherapist))
	mux.HandleFunc("POST /admin/team/{id}/arbeitszeiten", s.adminOnly(s.adminSaveWorkSlots))
	mux.HandleFunc("GET /admin/team/{id}/arbeitsplan/druck", s.adminOnly(s.adminPrintWorkSchedule))
	mux.HandleFunc("GET /admin/team/{id}/kalender-qr.svg", s.adminOnly(s.adminTherapistCalendarQR))
	mux.HandleFunc("POST /admin/team/{id}/kalender/neu", s.adminOnly(s.adminRotateTherapistCalendar))
	mux.HandleFunc("POST /admin/team/{id}/abwesenheit", s.adminOnly(s.adminAddTherapistAbsence))
	mux.HandleFunc("POST /admin/team/{id}/zertifikat", s.adminOnly(s.adminAddTherapistLicence))
	mux.HandleFunc("POST /admin/abwesenheit/{aid}/loeschen", s.adminOnly(s.adminDeleteTherapistAbsence))
	mux.HandleFunc("GET /admin/zertifikat/{lid}", s.adminOnly(s.adminServeCertificate))
	mux.HandleFunc("POST /admin/zertifikat/{lid}/loeschen", s.adminOnly(s.adminDeleteTherapistLicence))
	mux.HandleFunc("POST /admin/behandlungsarten", s.adminOnly(s.adminCreateTreatmentType))
	mux.HandleFunc("POST /admin/behandlungsarten/{tid}", s.adminOnly(s.adminUpdateTreatmentType))
	mux.HandleFunc("POST /admin/behandlungsarten/{tid}/loeschen", s.adminOnly(s.adminDeleteTreatmentType))
	mux.HandleFunc("POST /admin/kostentraeger", s.adminOnly(s.adminSavePayerLicenceRules))
	mux.HandleFunc("GET /admin/symbole", s.adminOnly(s.symbolsPage))
	mux.HandleFunc("POST /admin/symbole", s.adminOnly(s.addSymbol))
	mux.HandleFunc("POST /admin/symbole/{key}", s.adminOnly(s.updateBuiltinSymbol))
	mux.HandleFunc("POST /admin/symbole/{key}/loeschen", s.adminOnly(s.deleteSymbol))
	mux.HandleFunc("GET /admin/benutzer", s.adminOnly(s.adminUsers))
	mux.HandleFunc("POST /admin/benutzer", s.adminOnly(s.adminCreateUser))
	mux.HandleFunc("GET /admin/benutzer/{id}", s.adminOnly(s.adminUser))
	mux.HandleFunc("POST /admin/benutzer/{id}", s.adminOnly(s.adminUpdateUser))
	mux.HandleFunc("POST /admin/benutzer/{id}/passwort", s.adminOnly(s.adminSetPassword))
	mux.HandleFunc("POST /admin/benutzer/{id}/link", s.adminOnly(s.adminSetupLink))
	mux.HandleFunc("POST /admin/benutzer/{id}/abmelden", s.adminOnly(s.adminEndSessions))
	mux.HandleFunc("POST /admin/benutzer/{id}/loeschen", s.adminOnly(s.adminDeleteUser))
	mux.HandleFunc("POST /admin/rezept/{id}/loeschen", s.adminOnly(s.adminDeletePrescription))
	mux.HandleFunc("POST /admin/passkey/{pid}/loeschen", s.adminOnly(s.adminDeletePasskey))
	mux.HandleFunc("POST /admin/benutzer/{id}/2fa", s.adminOnly(s.adminResetTOTP))
	mux.HandleFunc("POST /admin/vertretung", s.adminOnly(s.adminCreateSubstitution))
	mux.HandleFunc("POST /admin/vertretung/{id}/loeschen", s.adminOnly(s.adminDeleteSubstitution))

	mux.HandleFunc("GET /konto", s.account)
	mux.HandleFunc("POST /konto/passwort", s.accountPassword)
	mux.HandleFunc("POST /konto/passkey/{pid}/loeschen", s.accountDeletePasskey)
	mux.HandleFunc("GET /konto/2fa/qr.svg", s.totpQRCode)
	mux.HandleFunc("POST /konto/2fa/start", s.accountTOTPStart)
	mux.HandleFunc("POST /konto/2fa/bestaetigen", s.accountTOTPConfirm)
	mux.HandleFunc("POST /konto/2fa/abbrechen", s.accountTOTPCancel)
	mux.HandleFunc("POST /konto/2fa/loeschen", s.accountTOTPDisable)
	mux.HandleFunc("GET /einrichten/{token}", s.setupPage)
	mux.HandleFunc("POST /einrichten/{token}/passwort", s.setupPassword)
	mux.HandleFunc("POST /passkey/registrieren/start", s.passkeyRegisterBegin)
	mux.HandleFunc("POST /passkey/registrieren/fertig", s.passkeyRegisterFinish)
	mux.HandleFunc("POST /passkey/login/start", s.passkeyLoginBegin)
	mux.HandleFunc("POST /passkey/login/fertig", s.passkeyLoginFinish)
	if s.cfg.Demo {
		mux.HandleFunc("POST /demo/reset", s.demoResetHandler)
	}
	mux.HandleFunc("GET /branding/{file}", s.serveBranding)
	// PWA: Manifest und generierte Icons (Stage 1, ohne Service Worker)
	mux.HandleFunc("GET "+pwaManifestPath, s.handleManifest)
	mux.HandleFunc("GET /befund/{id}", s.showBefund)
	mux.HandleFunc("POST /befund/{id}", s.saveBefund)
	mux.HandleFunc("POST /befund/{id}/test", s.linkBefundTest)
	mux.HandleFunc("POST /befund/{id}/test/{eid}/entfernen", s.unlinkBefundTest)
	mux.HandleFunc("POST /befund/{id}/loeschen", s.deleteBefund)
	mux.HandleFunc("GET /befund/{id}/version/{rev}", s.showBefundRevision)
	mux.HandleFunc("GET /befund/{id}/druck", s.printBefund)
	mux.HandleFunc("GET /befund/{id}/export", s.exportBefund)

	// Demo: Consent-/Statistik-Spur nur auf Seiten-Render (kein Tracking vor Einwilligung)
	if s.cfg.Demo {
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet {
				s.trackDemo(r)
			}
			mux.ServeHTTP(w, r)
		})
		return s.securityHeaders(http.NewCrossOriginProtection().Handler(s.requireAuth(s.restrictReception(s.logRequests(handler)))))
	}

	// CrossOriginProtection (Go 1.25+) blockt fremde POSTs anhand von Sec-Fetch-Site/Origin – CSRF-Schutz ohne Tokens.
	return s.securityHeaders(http.NewCrossOriginProtection().Handler(s.requireAuth(s.restrictReception(s.logRequests(mux)))))
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.st.Ping(ctx); err != nil {
		http.Error(w, "false", http.StatusServiceUnavailable)
		return
	}
	w.Write([]byte("true"))
}

// ---------- Middleware ----------

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; media-src 'self'; style-src 'self'; script-src 'self'; worker-src 'self'; manifest-src 'self'; object-src 'none'; frame-ancestors 'none'; form-action 'self'; base-uri 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		// Keine der Browser-Funktionen wird gebraucht; eine leere Erlaubnisliste
		// verhindert, dass eingebetteter Code sie anfragt.
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=(), interest-cohort=()")
		// Fremde Seiten sollen keinen Zugriff auf unser Fensterobjekt bekommen und
		// unsere Antworten nicht als eigene Ressourcen einbetten können.
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Cross-Origin-Embedder-Policy", "require-corp")
		if s.cfg.IsHTTPS() {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}

type statusWriter struct {
	http.ResponseWriter
	status                int
	patientID, documentID int64
}

func (w *statusWriter) WriteHeader(c int) { w.status = c; w.ResponseWriter.WriteHeader(c) }

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: 200}
		next.ServeHTTP(sw, r)
		s.auditRecordRoute(r, sw)
		if r.URL.Path != "/healthz" {
			s.log.Debug("request", "method", logValue(r.Method), "path", logValue(r.URL.Path),
				"status", sw.status, "dauer", time.Since(start))
		}
	})
}

func cacheForever(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=86400")
		next.ServeHTTP(w, r)
	})
}

// ---------- Rendering ----------

var md = goldmark.New(goldmark.WithExtensions(extension.GFM)) // ohne WithUnsafe: kein rohes HTML

var funcs = template.FuncMap{
	"kindLabel":          store.KindLabel,
	"profLabel":          store.ProfessionLabel,
	"payerKindLabel":     payerKindLabel,
	"rateCatLabel":       rateCategoryLabel,
	"billingStatusLabel": billingStatusLabel,
	"absenceKindLabel":   absenceKindLabel,
	"rxTitle":            prescriptionAppointmentTitle,
	"rxDuration":         func(rx store.Prescription, fallback int) int { return inferMeasureDuration(rx.Measures, fallback) },
	"rxPayer":            prescriptionPayerLabel,
	"md": func(src string) template.HTML {
		var b bytes.Buffer
		if err := md.Convert([]byte(src), &b); err != nil {
			return template.HTML(template.HTMLEscapeString(src)) //nolint:gosec // G203: bereits escaped
		}
		// goldmark ohne WithUnsafe: rohes HTML im Markdown wird verworfen.
		return template.HTML(b.String()) //nolint:gosec // G203
	},
	"date":      func(t time.Time) string { return t.Local().Format("02.01.2006") },
	"isPast":    func(t time.Time) bool { return t.Before(time.Now()) },
	"add1":      func(i int) int { return i + 1 },
	"day":       dayLabel,
	"hasPrefix": strings.HasPrefix,
	"hm":        func(t time.Time) string { return t.Local().Format("15:04") },
	"ymd":       func(t time.Time) string { return t.Local().Format("2006-01-02") },
	// Spanne ganztägiger Einträge („bis 26.12.2026“), leer bei einem Tag.
	"allDayspan": allDaySpanLabel,
	// Diagnose eines Befunds für Listen
	"diag":       func(raw string) string { d, _ := befund.Parse(raw); return d.Get("diag") },
	"cell":       func(t, c string, i int) string { return fmt.Sprintf("t.%s.%d.%s", t, i, c) },
	"fmtNum":     func(f float64) string { return strconv.FormatFloat(f, 'f', 1, 64) },
	"money":      func(c int64) string { return fmt.Sprintf("%d,%02d €", c/100, c%100) },
	"moneyInput": func(c int64) string { return fmt.Sprintf("%d,%02d", c/100, c%100) },
	"isoDate":    func(t time.Time) string { return t.Local().Format("2006-01-02") },
	// Geburtsdatum oder Alter menschengerecht beschriften (siehe dobLabel).
	"dobLabel": dobLabel,
	"de": func(iso string) string { // 2025-03-01 → 01.03.2025
		if t, err := time.Parse("2006-01-02", iso); err == nil {
			return t.Format("02.01.2006")
		}
		return iso
	},
	"isImage": isImage,
	"isVideo": isVideo,
	// Testverlauf (SVG, serverseitig gerendert)
	"chart":       chartSVG,
	"trendLabel":  trendLabel,
	"trendClass":  trendClass,
	"deltaOf":     deltaOf,
	"calendarSVG": calendarSVG,
	"isPDF":       func(f string) bool { return strings.EqualFold(extOf(f), ".pdf") },
	// Punkt-Fragebögen
	"qval": func(f befund.QFill, q befund.Questionnaire, i int) string {
		if i < len(f.Values) {
			return f.Values[i]
		}
		return ""
	},
	"qcomplete": func(f befund.QFill, q befund.Questionnaire) bool { return f.Complete(q) },
	"maxTotal":  func(q befund.Questionnaire) int { return q.MaxTotal() },
	"dirLbl":    func(q befund.Questionnaire) string { return q.DirectionLabel() },
	// Freihandzeichnungen
	"drawPath":  func(dr befund.Drawing, v befund.View) string { return dr.Path(v) },
	"drawWidth": func(dr befund.Drawing, v befund.View) float64 { return dr.StrokeWidth(v) },
	"size": func(n int64) string {
		switch {
		case n >= 1<<20:
			return strings.ReplaceAll(strconv.FormatFloat(float64(n)/(1<<20), 'f', 1, 64), ".", ",") + " MB"
		case n >= 1<<10:
			return strconv.FormatInt(n>>10, 10) + " KB"
		}
		return strconv.FormatInt(n, 10) + " B"
	},
	"tags": func(s string) []string {
		var out []string
		for _, p := range strings.Split(s, ",") {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
		return out
	},
	// Für Handouts: höchstens zwei Bilder pro Übung
	"images": func(m []store.Media) []store.Media {
		var out []store.Media
		for _, x := range m {
			if isImage(x.Filename) {
				if out = append(out, x); len(out) == 2 {
					break
				}
			}
		}
		return out
	},
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, page string, status int, data map[string]any) {
	if data == nil {
		data = map[string]any{}
	}
	lang := requestLanguage(r)
	data["Lang"] = lang
	data["Languages"] = map[string]string{"de": "Deutsch", "en": "English", "nl": "Nederlands"}
	data["PageName"] = page
	if !strings.HasSuffix(page, "print") {
		w.Header().Set("Content-Language", string(lang))
	}
	data["Practice"] = s.practice()
	if u, ok := currentUser(r); ok {
		data["Me"] = u
		if list, err := s.st.Notifications(r.Context(), u.ID, "", 8); err == nil {
			data["Notifications"] = list
		}
		if n, err := s.st.UnreadNotifications(r.Context(), u.ID); err == nil {
			data["UnreadNotifications"] = n
		}
	}
	data["Version"] = version.Version
	assetVer := version.Version
	if version.Commit != "" && version.Commit != "unknown" {
		assetVer = version.Version + "-" + version.Commit
	}
	data["AssetVersion"] = assetVer
	data["PasskeyLogin"] = s.wa != nil
	if s.cfg.Demo {
		today, week, total := s.demoInfo()
		data["Demo"] = true
		data["DemoHome"] = s.cfg.DemoHome
		data["DemoInfo"] = map[string]int{"Today": today, "Week": week, "Total": total}
	}
	data["Logo"] = s.logoURL()
	data["Contact"] = s.text("practice_contact")
	data["T"] = s.textMap()
	data["Kinds"] = store.Kinds
	data["Path"] = r.URL.Path
	data["Area"] = areaFor(r)
	data["SidebarCollapsed"] = sidebarCollapsed(r)
	data["Theme"] = themeName(r)
	data["Mine"] = false
	if u, ok := currentUser(r); ok {
		data["Mine"] = u.TherapistID > 0
	}
	name := "layout"
	if strings.HasSuffix(page, "print") {
		name = page
	}
	var buf bytes.Buffer
	if err := s.pages[page].ExecuteTemplate(&buf, name, data); err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Pragma", "no-cache")
	w.WriteHeader(status)
	buf.WriteTo(w)
}

func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, store.ErrNotFound) {
		http.Error(w, "Nicht gefunden", http.StatusNotFound)
		return
	}
	s.log.Error("anfrage fehlgeschlagen", "method", logValue(r.Method), "path", logValue(r.URL.Path), "err", err)
	http.Error(w, "Interner Fehler", http.StatusInternalServerError)
}

func redirect(w http.ResponseWriter, r *http.Request, format string, args ...any) {
	target := safeRedirectURL(fmt.Sprintf(format, args...))
	http.Redirect(w, r, target, http.StatusSeeOther) //nolint:gosec // G710: Ziel ist auf internen Pfad beschränkt, s. safeRedirectURL
}

// safeRedirectURL liefert ein Ziel, das garantiert ein relativer Pfad innerhalb
// dieser Anwendung ist. Es wird aus den geprüften Bestandteilen NEU zusammengesetzt
// – die Eingabe wird nie unverändert durchgereicht. Damit kann das Ergebnis keine
// Autorität (Host) enthalten, auch nicht über // oder /\.
func safeRedirectURL(target string) string {
	if target == "" || len(target) > 8192 || strings.ContainsAny(target, "\r\n") {
		return "/"
	}
	u, err := url.Parse(target)
	if err != nil || u.IsAbs() || u.Host != "" || u.Opaque != "" || u.User != nil {
		return "/"
	}
	p := u.Path
	if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.ContainsAny(p, "\\") {
		return "/"
	}
	out := &url.URL{Path: p}
	if u.RawQuery != "" {
		out.RawQuery = u.RawQuery
	}
	if u.Fragment != "" {
		out.Fragment = u.Fragment
	}
	return out.String()
}

// urlPathEscape für Dateinamen in Content-Disposition (RFC 5987).
func urlPathEscape(s string) string { return url.PathEscape(s) }

func pathID(r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	return id, err == nil && id > 0
}

func formID(r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(r.FormValue(name), 10, 64)
	return id, err == nil && id > 0
}

// formText: getrimmt, Zeilenenden vereinheitlicht.
func formText(r *http.Request, name string) string {
	return strings.TrimSpace(strings.ReplaceAll(r.FormValue(name), "\r\n", "\n"))
}

// limitForm begrenzt normale Formulare (nicht Uploads) auf 2 MB.
func limitForm(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formular ungültig oder zu groß", http.StatusBadRequest)
		return false
	}
	return true
}
