package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"forge.gpl-nas.de/physiobase/internal/befund"
	"forge.gpl-nas.de/physiobase/internal/feed"
	"forge.gpl-nas.de/physiobase/internal/form"
	"forge.gpl-nas.de/physiobase/internal/store"
)

// builtinFormID ist der mitgelieferte Bogen. Er wird beim ersten Start angelegt
// und kann in der Verwaltung nicht ersetzt oder gelöscht werden.
const builtinFormID = "physiotherapy-icf"

// storedForm macht aus Paket und Manifest einen Datenbankeintrag.
func storedForm(p form.Package, m form.Manifest, builtin bool) (store.Form, error) {
	schemaJSON, err := json.Marshal(p)
	if err != nil {
		return store.Form{}, err
	}
	manifestJSON, err := json.Marshal(m)
	if err != nil {
		return store.Form{}, err
	}
	return store.Form{
		ID: m.ID, Name: m.Name, Language: m.Language, Profession: m.Profession, Version: m.Version,
		Manifest: string(manifestJSON), Schema: string(schemaJSON), Builtin: builtin,
	}, nil
}

// seedForms bringt den eingebauten Bogen auf den Stand des Programms und legt im
// Demo zusätzlich die Beispielbögen aus dem Repository an. Installierte Bögen
// werden nur aktualisiert, wenn sich ihr Inhalt geändert hat.
func (s *Server) seedForms(ctx context.Context) error {
	p, m := form.Builtin()
	rec, err := storedForm(p, m, true)
	if err != nil {
		return err
	}
	if err := s.saveIfChanged(ctx, rec); err != nil {
		return err
	}

	if s.cfg.Demo {
		packages, manifests, err := form.Examples()
		if err != nil {
			return err
		}
		for i := range packages {
			rec, err := storedForm(packages[i], manifests[i], false)
			if err != nil {
				return err
			}
			if err := s.saveIfChanged(ctx, rec); err != nil {
				return err
			}
		}
		// Eine Begrüßung im Benachrichtigungszentrum, damit die Glocke nicht leer ist.
		if list, err := s.st.Notifications(ctx, 0, "", 1); err == nil && len(list) == 0 {
			if _, err := s.st.CreateNotification(ctx, store.Notification{
				Kind: "info", Title: "Willkommen in der Demo",
				Body:   "Dies ist das Benachrichtigungszentrum. Hinweise öffnen die zugehörige Seite und lassen sich als gelesen markieren.",
				Source: "Demo", Published: time.Now(),
			}); err != nil {
				return err
			}
		}
		// Im Demo alle Berufsgruppen für Verordnungen anbieten.
		ids := make([]string, 0, len(store.Professions))
		for _, prof := range store.Professions {
			ids = append(ids, prof.ID)
		}
		if err := s.st.SetSetting(ctx, prescriptionProfessionsKey, strings.Join(ids, ",")); err != nil {
			return err
		}
	}

	if def, err := s.st.FormDefaultID(ctx); err != nil {
		return err
	} else if def == "" {
		if err := s.st.SetFormDefaultID(ctx, builtinFormID); err != nil {
			return err
		}
	}
	if lang, err := s.st.FormLanguage(ctx); err != nil {
		return err
	} else if lang == "" {
		if err := s.st.SetFormLanguage(ctx, "de"); err != nil {
			return err
		}
	}
	return nil
}

// saveIfChanged speichert einen Bogen nur, wenn er neu ist oder sich Inhalt
// (Schema, Manifest, Name) geändert hat.
func (s *Server) saveIfChanged(ctx context.Context, rec store.Form) error {
	old, err := s.st.Form(ctx, rec.ID)
	if errors.Is(err, store.ErrNotFound) {
		if err := s.st.SaveForm(ctx, rec); err != nil {
			return err
		}
		s.log.Info("Befundbogen angelegt", "id", logValue(rec.ID))
		return nil
	}
	if err != nil {
		return err
	}
	if old.Schema == rec.Schema && old.Manifest == rec.Manifest && old.Name == rec.Name && old.Builtin == rec.Builtin {
		return nil
	}
	if err := s.st.SaveForm(ctx, rec); err != nil {
		return err
	}
	s.log.Info("Befundbogen aktualisiert", "id", logValue(rec.ID))
	return nil
}

// loadedForm ist ein Bogen mit geparstem Schema und Laufzeitformular.
type loadedForm struct {
	Rec store.Form
	Pkg form.Package
	F   *befund.Form
}

// loadForm lädt einen Bogen; ein unbekannter Schlüssel fällt auf den eingebauten
// Bogen zurück, damit alte Befunde lesbar bleiben.
func (s *Server) loadForm(ctx context.Context, id string) (loadedForm, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		if def, err := s.st.FormDefaultID(ctx); err == nil && def != "" {
			id = def
		} else {
			id = builtinFormID
		}
	}
	rec, err := s.st.Form(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		s.log.Warn("unbekannter Befundbogen, nutze den eingebauten", "id", logValue(id))
		p, m := form.Builtin()
		rec, err = storedForm(p, m, true)
	}
	if err != nil {
		return loadedForm{}, err
	}
	var pkg form.Package
	if err := json.Unmarshal([]byte(rec.Schema), &pkg); err != nil {
		return loadedForm{}, fmt.Errorf("bogen %s: %w", rec.ID, err)
	}
	return loadedForm{Rec: rec, Pkg: pkg, F: pkg.ToForm()}, nil
}

// symbolsFor liefert die Symbolpalette des Bogens. Beim eingebauten Bogen
// gelten die in der Verwaltung gepflegten Anpassungen, bei installierten Bögen
// die Symbole aus dem Bogen selbst.
func (s *Server) symbolsFor(ctx context.Context, lf loadedForm) ([]befund.Symbol, error) {
	if lf.Rec.Builtin {
		return s.effectiveSymbols(ctx)
	}
	return lf.F.Symbols, nil
}

// formChoice ist ein Eintrag im Auswahlmenü der Patientenseite.
type formChoice struct {
	ID, Name, Language string
	Default            bool
}

// formChoices listet die installierten Bögen für die Auswahl; die Sprache der
// Praxis steht oben.
func (s *Server) formChoices(ctx context.Context) ([]formChoice, error) {
	forms, err := s.st.Forms(ctx)
	if err != nil {
		return nil, err
	}
	def, err := s.st.FormDefaultID(ctx)
	if err != nil {
		return nil, err
	}
	lang, err := s.st.FormLanguage(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]formChoice, 0, len(forms))
	for _, f := range forms {
		out = append(out, formChoice{ID: f.ID, Name: f.Name, Language: f.Language, Default: f.ID == def})
	}
	// Standard zuerst, dann die Sprache der Praxis, dann der Name.
	rank := func(c formChoice) int {
		switch {
		case c.Default:
			return 0
		case c.Language == lang:
			return 1
		default:
			return 2
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if rank(out[i]) != rank(out[j]) {
			return rank(out[i]) < rank(out[j])
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

// ---------- Verwaltung ----------

func (s *Server) formsPage(w http.ResponseWriter, r *http.Request) {
	forms, err := s.st.Forms(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	def, err := s.st.FormDefaultID(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	lang, err := s.st.FormLanguage(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	q := r.URL.Query()
	s.render(w, r, "admin_forms", http.StatusOK, map[string]any{
		"Forms": forms, "Default": def, "Language": lang, "Hosts": s.cfg.FormHosts,
		"Saved": q.Get("gespeichert") == "1", "Error": q.Get("fehler"),
	})
}

func (s *Server) formAction(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	ctx := r.Context()
	switch formText(r, "action") {
	case "default":
		id := formText(r, "id")
		if _, err := s.st.Form(ctx, id); err != nil {
			redirect(w, r, "/admin/formulare?fehler=%s", url.QueryEscape("Diesen Bogen gibt es nicht."))
			return
		}
		if err := s.st.SetFormDefaultID(ctx, id); err != nil {
			s.fail(w, r, err)
			return
		}
		s.audit(r, "update", "form", 0, 0, auditDetail("Standardbogen: %s", id))
	case "language":
		lang := strings.ToLower(formText(r, "language"))
		if len(lang) < 2 || len(lang) > 12 {
			redirect(w, r, "/admin/formulare?fehler=%s", url.QueryEscape("Sprache als Kürzel angeben, z. B. de oder en."))
			return
		}
		if err := s.st.SetFormLanguage(ctx, lang); err != nil {
			s.fail(w, r, err)
			return
		}
	case "delete":
		id := formText(r, "id")
		rec, err := s.st.Form(ctx, id)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if rec.Builtin || id == builtinFormID {
			redirect(w, r, "/admin/formulare?fehler=%s", url.QueryEscape("Der eingebaute Bogen lässt sich nicht entfernen."))
			return
		}
		if def, _ := s.st.FormDefaultID(ctx); def == id {
			redirect(w, r, "/admin/formulare?fehler=%s", url.QueryEscape("Der Standardbogen lässt sich nicht entfernen. Erst einen anderen Standard wählen."))
			return
		}
		n, err := s.st.BefundeWithForm(ctx, id)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if n > 0 {
			redirect(w, r, "/admin/formulare?fehler=%s", url.QueryEscape(fmt.Sprintf("Der Bogen wird von %d Befunden verwendet und bleibt installiert.", n)))
			return
		}
		if err := s.st.DeleteForm(ctx, id); err != nil {
			s.fail(w, r, err)
			return
		}
		s.audit(r, "delete", "form", 0, 0, auditDetail("Befundbogen entfernt: %s", id))
	default:
		http.Error(w, "Unbekannte Aktion", http.StatusBadRequest)
		return
	}
	redirect(w, r, "/admin/formulare?gespeichert=1")
}

func (s *Server) formUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, form.MaxSchemaBytes+form.MaxManifestBytes+64<<10)
	if err := r.ParseMultipartForm(form.MaxSchemaBytes + form.MaxManifestBytes); err != nil {
		redirect(w, r, "/admin/formulare?fehler=%s", url.QueryEscape("Upload zu groß oder unvollständig."))
		return
	}
	schemaJSON, err := readUploaded(r, "schema", form.MaxSchemaBytes)
	if err != nil {
		redirect(w, r, "/admin/formulare?fehler=%s", url.QueryEscape("schema.json fehlt oder ist zu groß."))
		return
	}
	manifestJSON, err := readUploaded(r, "manifest", form.MaxManifestBytes)
	if err != nil {
		redirect(w, r, "/admin/formulare?fehler=%s", url.QueryEscape("manifest.json fehlt oder ist zu groß."))
		return
	}
	rec, err := s.installForm(w, r, schemaJSON, manifestJSON)
	if err != nil {
		redirect(w, r, "/admin/formulare?fehler=%s", url.QueryEscape(err.Error()))
		return
	}
	redirect(w, r, "/admin/formulare?gespeichert=1#%s", url.PathEscape(rec.ID))
}

func (s *Server) formFromURL(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	parsed, err := url.Parse(strings.TrimSpace(r.FormValue("url")))
	if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil ||
		parsed.RawQuery != "" || parsed.Fragment != "" {
		redirect(w, r, "/admin/formulare?fehler=%s", url.QueryEscape("Bitte eine https-Adresse eines erlaubten Hosts angeben ("+strings.Join(s.cfg.FormHosts, ", ")+")."))
		return
	}
	host, ok := s.formSourceHost(parsed.Hostname())
	if !ok || (parsed.Port() != "" && parsed.Port() != "443") {
		redirect(w, r, "/admin/formulare?fehler=%s", url.QueryEscape("Bitte eine https-Adresse eines erlaubten Hosts angeben ("+strings.Join(s.cfg.FormHosts, ", ")+")."))
		return
	}
	// Die Adresse wird aus dem freigegebenen Host und dem Pfad neu gebaut: der
	// Host stammt aus der Konfiguration, nicht aus der Anfrage. Auch Redirects
	// bleiben strikt auf freigegebene HTTPS-Hosts und öffentliche IPs begrenzt.
	base := &url.URL{Scheme: "https", Host: host, Path: strings.TrimRight(parsed.Path, "/")}
	client := s.formHTTPClient()
	fetch := func(name string, limit int64) ([]byte, error) {
		u := *base
		u.Path += "/" + name
		req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, u.String(), nil)
		if err != nil {
			return nil, err
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("%s: HTTP %d", name, resp.StatusCode)
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
		if err != nil {
			return nil, err
		}
		if int64(len(data)) > limit {
			return nil, fmt.Errorf("%s ist zu groß", name)
		}
		return data, nil
	}
	manifestJSON, err := fetch("manifest.json", form.MaxManifestBytes)
	if err != nil {
		redirect(w, r, "/admin/formulare?fehler=%s", url.QueryEscape("manifest.json: "+err.Error()))
		return
	}
	schemaJSON, err := fetch("schema.json", form.MaxSchemaBytes)
	if err != nil {
		redirect(w, r, "/admin/formulare?fehler=%s", url.QueryEscape("schema.json: "+err.Error()))
		return
	}
	rec, err := s.installForm(w, r, schemaJSON, manifestJSON)
	if err != nil {
		redirect(w, r, "/admin/formulare?fehler=%s", url.QueryEscape(err.Error()))
		return
	}
	redirect(w, r, "/admin/formulare?gespeichert=1#%s", url.PathEscape(rec.ID))
}

// formSourceHost liefert den freigegebenen Host in kanonischer Schreibweise.
// Nur Hosts aus der Konfiguration dürfen geladen werden; damit lässt sich der
// Server nicht auf interne Adressen wie einen Metadata-Endpunkt zeigen.
func (s *Server) formSourceHost(name string) (string, bool) {
	host := strings.ToLower(strings.TrimSuffix(name, "."))
	for _, allowed := range s.cfg.FormHosts {
		if candidate := strings.ToLower(strings.TrimSpace(allowed)); host == candidate {
			return candidate, true
		}
	}
	return "", false
}

// formHTTPClient lädt Formular-Dateien ausschließlich über HTTPS von erlaubten
// Hosts mit öffentlichen IP-Adressen – auch über Weiterleitungen hinweg.
func (s *Server) formHTTPClient() *http.Client {
	return feed.SafeHTTPClient(15*time.Second, func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return fmt.Errorf("zu viele Weiterleitungen")
		}
		if req.URL.Scheme != "https" || req.URL.User != nil {
			return fmt.Errorf("weiterleitung auf unsicheres Ziel blockiert")
		}
		if port := req.URL.Port(); port != "" && port != "443" {
			return fmt.Errorf("weiterleitung auf unzulässigen Port blockiert")
		}
		if _, ok := s.formSourceHost(req.URL.Hostname()); !ok {
			return fmt.Errorf("weiterleitung auf nicht freigegebenen Host blockiert")
		}
		_, err := feed.CheckURL(req.Context(), req.URL.String())
		return err
	})
}

func readUploaded(r *http.Request, field string, limit int64) ([]byte, error) {
	f, _, err := r.FormFile(field)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s ist zu groß", field)
	}
	return data, nil
}

// installForm prüft und speichert einen Bogen.
func (s *Server) installForm(w http.ResponseWriter, r *http.Request, schemaJSON, manifestJSON []byte) (store.Form, error) {
	p, m, err := form.Parse(schemaJSON, manifestJSON)
	if err != nil {
		return store.Form{}, err
	}
	if m.ID == builtinFormID {
		return store.Form{}, fmt.Errorf("der eingebaute Bogen lässt sich nicht ersetzen")
	}
	rec, err := storedForm(p, m, false)
	if err != nil {
		return store.Form{}, err
	}
	if err := s.st.SaveForm(r.Context(), rec); err != nil {
		return store.Form{}, err
	}
	s.audit(r, "install", "form", 0, 0, auditDetail("Befundbogen installiert: %s %s", m.ID, m.Version))
	if def, _ := s.st.FormDefaultID(r.Context()); def == "" {
		if err := s.st.SetFormDefaultID(r.Context(), m.ID); err != nil {
			return store.Form{}, err
		}
	}
	return rec, nil
}
