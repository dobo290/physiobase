package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"forge.gpl-nas.de/physiobase/internal/store"
)

type tariffVersionView struct {
	Version store.TariffVersion
	Rates   []store.TariffRate
}

type builtinTariffInfo struct {
	Profession string
	Label      string
	ValidFrom  string
	Source     string
	URL        string
	RateCount  int
}

func payerKindLabel(k string) string {
	switch k {
	case "gkv":
		return "GKV"
	case "private":
		return "Privat / Selbstzahler"
	case "bg":
		return "BG / Unfallversicherung"
	case "bundeswehr":
		return "Bundeswehr (Heilfürsorge)"
	}
	return k
}

func rateCategoryLabel(c string) string {
	switch c {
	case "treatment":
		return "Heilmittel"
	case "diagnostic":
		return "Diagnostik / Befundung"
	case "supplement":
		return "Zusatzposition"
	}
	return c
}

// parseTariffImportLines parst Zeilen der Form:
// Code;Bezeichnung;Preis[;Zuzahlung[;Kategorie[;Dauer]]]
// Akzeptiert Semikolon oder Tabulator als Trenner; Kommentarzeilen (#) und
// Kopfzeilen werden übersprungen.
func parseTariffImportLines(raw, defaultCategory string) ([]store.TariffRate, error) {
	if defaultCategory == "" {
		defaultCategory = "treatment"
	}
	var out []store.TariffRate
	for idx, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		sep := ";"
		if !strings.Contains(line, ";") && strings.Contains(line, "\t") {
			sep = "\t"
		}
		parts := strings.Split(line, sep)
		if len(parts) < 3 {
			return nil, errors.New("zeile " + strconv.Itoa(idx+1) + ": erwartet mindestens Code;Bezeichnung;Preis")
		}
		code := strings.TrimSpace(parts[0])
		name := strings.TrimSpace(parts[1])
		// Kopfzeile überspringen
		if idx == 0 && strings.EqualFold(code, "code") && strings.Contains(strings.ToLower(name), "bezeichnung") {
			continue
		}
		if name == "" {
			return nil, errors.New("zeile " + strconv.Itoa(idx+1) + ": Bezeichnung fehlt")
		}
		price, err := parseMoneyCents(parts[2])
		if err != nil {
			return nil, errors.New("zeile " + strconv.Itoa(idx+1) + ": Preis ungültig (" + err.Error() + ")")
		}
		var copay int64
		if len(parts) >= 4 && strings.TrimSpace(parts[3]) != "" {
			copay, err = parseMoneyCents(parts[3])
			if err != nil {
				return nil, errors.New("zeile " + strconv.Itoa(idx+1) + ": Zuzahlung ungültig (" + err.Error() + ")")
			}
		}
		cat := defaultCategory
		if len(parts) >= 5 && strings.TrimSpace(parts[4]) != "" {
			c := strings.ToLower(strings.TrimSpace(parts[4]))
			switch c {
			case "treatment", "heilmittel":
				cat = "treatment"
			case "diagnostic", "diagnostik", "befundung":
				cat = "diagnostic"
			case "supplement", "zusatz", "zusatzposition":
				cat = "supplement"
			default:
				return nil, errors.New("zeile " + strconv.Itoa(idx+1) + ": unbekannte Kategorie " + c)
			}
		}
		dur := 0
		if len(parts) >= 6 && strings.TrimSpace(parts[5]) != "" {
			n, err := strconv.Atoi(strings.TrimSpace(parts[5]))
			if err != nil || n < 0 || n > 480 {
				return nil, errors.New("zeile " + strconv.Itoa(idx+1) + ": Dauer muss zwischen 0 und 480 Minuten liegen")
			}
			dur = n
		}
		out = append(out, store.TariffRate{
			Code: code, Name: name, Category: cat,
			UnitPriceCents: price, CopayCents: copay, DurationMin: dur,
		})
	}
	return out, nil
}

// effectiveCatalog verbindet den eingebauten GKV-Tarifkatalog einer Berufsgruppe
// mit einer ggf. vom Admin aktivierten neueren GKV-Tarifversion aus der Datenbank.
func (s *Server) effectiveCatalog(ctx context.Context, profession, onDate string) gkvCatalog {
	base := catalogFor(profession)
	tv, dbRates, ok, err := s.st.ActiveTariffOn(ctx, profession, "gkv", onDate)
	if err != nil || !ok || len(dbRates) == 0 {
		return base
	}
	// Kopien anlegen, damit globale Built-in-Slices nie verändert werden.
	rates := append([]gkvRate(nil), base.Rates...)
	diags := append([]gkvRate(nil), base.Diagnostics...)
	byCode := make(map[string]int, len(rates))
	for i, r := range rates {
		if r.Code != "" {
			byCode[r.Code] = i
		}
	}
	diagByCode := make(map[string]int, len(diags))
	for i, r := range diags {
		if r.Code != "" {
			diagByCode[r.Code] = i
		}
	}
	for _, r := range dbRates {
		gr := gkvRate{Code: r.Code, Name: r.Name, PriceCents: r.UnitPriceCents, CopayCents: r.CopayCents}
		if r.Category == "diagnostic" {
			if r.Code != "" {
				if idx, exists := diagByCode[r.Code]; exists {
					diags[idx] = gr
					continue
				}
				diagByCode[r.Code] = len(diags)
			}
			diags = append(diags, gr)
			continue
		}
		if r.Code != "" {
			if idx, exists := byCode[r.Code]; exists {
				rates[idx] = gr
				continue
			}
			byCode[r.Code] = len(rates)
		}
		rates = append(rates, gr)
	}
	base.Rates = rates
	base.Diagnostics = diags
	if tv.ValidFrom >= base.ValidFrom || base.ValidFrom == "" {
		base.ValidFrom = tv.ValidFrom
		base.Source = tv.Version
		if tv.SourceURL != "" {
			base.URL = tv.SourceURL
		}
	}
	return base
}

// effectivePrivateRates liefert die am Stichtag gültige Privatpreisliste der Berufsgruppe.
func (s *Server) effectivePrivateRates(ctx context.Context, profession, onDate string) (store.TariffVersion, []store.TariffRate) {
	tv, rates, ok, err := s.st.ActiveTariffOn(ctx, profession, "private", onDate)
	if err != nil || !ok {
		return store.TariffVersion{}, nil
	}
	return tv, rates
}

func (s *Server) adminTariffsPage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	versions, err := s.st.TariffVersions(ctx)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	views := make([]tariffVersionView, 0, len(versions))
	for _, v := range versions {
		rates, err := s.st.TariffRates(ctx, v.ID)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		views = append(views, tariffVersionView{Version: v, Rates: rates})
	}
	rules, err := s.st.CopayRules(ctx)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var builtins []builtinTariffInfo
	for _, prof := range store.Professions {
		c := catalogFor(prof.ID)
		builtins = append(builtins, builtinTariffInfo{
			Profession: prof.ID, Label: prof.Label,
			ValidFrom: c.ValidFrom, Source: c.Source, URL: c.URL,
			RateCount: len(c.Rates) + len(c.Diagnostics),
		})
	}
	daily, err := s.st.Setting(ctx, tariffWatchKey)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	raw, err := s.st.Setting(ctx, tariffReportKey)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var report []tariffCheck
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &report); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	s.render(w, r, "admin_tariffs", http.StatusOK, map[string]any{
		"DailyCheck": daily == "1", "TariffChecks": report,
		"Builtins":    builtins,
		"Versions":    views,
		"CopayRules":  rules,
		"Professions": store.Professions,
		"Today":       time.Now().Format("2006-01-02"),
		"Error":       r.URL.Query().Get("fehler"),
		"Saved":       r.URL.Query().Get("gespeichert") == "1",
	})
}

func (s *Server) adminCreateTariff(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	v := store.TariffVersion{
		Profession: formText(r, "profession"),
		PayerKind:  formText(r, "payer_kind"),
		Version:    formText(r, "version"),
		ValidFrom:  formText(r, "valid_from"),
		SourceURL:  formText(r, "source_url"),
		Notes:      formText(r, "notes"),
		Active:     r.FormValue("active") == "1",
	}
	if v.SourceURL != "" && !strings.HasPrefix(v.SourceURL, "https://") && !strings.HasPrefix(v.SourceURL, "http://") {
		redirect(w, r, "/admin/tarife?fehler=%s", urlPathEscape("Quell-URL muss mit https:// oder http:// beginnen."))
		return
	}
	defaultCat := formText(r, "default_category")
	rates, err := parseTariffImportLines(r.FormValue("rates_csv"), defaultCat)
	if err != nil {
		redirect(w, r, "/admin/tarife?fehler=%s", urlPathEscape(err.Error()))
		return
	}
	id, err := s.st.CreateTariffVersion(r.Context(), v, rates)
	if err != nil {
		redirect(w, r, "/admin/tarife?fehler=%s", urlPathEscape(err.Error()))
		return
	}
	s.audit(r, "create", "tariff", id, 0, auditDetail("Tarifversion angelegt: %s (%s, %s, ab %s, %d Positionen)",
		v.Version, v.Profession, v.PayerKind, v.ValidFrom, len(rates)))
	redirect(w, r, "/admin/tarife?gespeichert=1")
}

func (s *Server) adminToggleTariff(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	active := r.FormValue("active") == "1"
	if err := s.st.SetTariffVersionActive(r.Context(), id, active); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r, "update", "tariff", id, 0, auditDetail("Tarifversion #%d aktiv=%v", id, active))
	redirect(w, r, "/admin/tarife?gespeichert=1")
}

func (s *Server) adminAddTariffRate(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	price, err := parseMoneyCents(formText(r, "price"))
	if err != nil {
		redirect(w, r, "/admin/tarife?fehler=%s", urlPathEscape(err.Error()))
		return
	}
	copay, err := parseMoneyCents(formText(r, "copay"))
	if err != nil {
		redirect(w, r, "/admin/tarife?fehler=%s", urlPathEscape(err.Error()))
		return
	}
	dur := 0
	if raw := formText(r, "duration"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 || n > 480 {
			redirect(w, r, "/admin/tarife?fehler=%s", urlPathEscape("Dauer muss zwischen 0 und 480 Minuten liegen."))
			return
		}
		dur = n
	}
	rate := store.TariffRate{
		Code: formText(r, "code"), Name: formText(r, "name"),
		Category: formText(r, "category"), UnitPriceCents: price, CopayCents: copay, DurationMin: dur,
	}
	if _, err := s.st.AddTariffRate(r.Context(), id, rate); err != nil {
		redirect(w, r, "/admin/tarife?fehler=%s", urlPathEscape(err.Error()))
		return
	}
	s.audit(r, "update", "tariff", id, 0, auditDetail("Tarifposition ergänzt: %s %s", rate.Code, rate.Name))
	redirect(w, r, "/admin/tarife?gespeichert=1")
}

func (s *Server) adminDeleteTariffRate(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	rid, ok := pathID(r, "rid")
	if !ok {
		http.NotFound(w, r)
		return
	}
	if err := s.st.DeleteTariffRate(r.Context(), rid); err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, "/admin/tarife?gespeichert=1")
}

func (s *Server) adminDeleteTariff(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	if err := s.st.DeleteTariffVersion(r.Context(), id); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r, "delete", "tariff", id, 0, auditDetail("Tarifversion #%d gelöscht", id))
	redirect(w, r, "/admin/tarife?gespeichert=1")
}

func (s *Server) adminSaveCopayRule(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	fee, err := parseMoneyCents(formText(r, "prescription_fee"))
	if err != nil {
		redirect(w, r, "/admin/tarife?fehler=%s", urlPathEscape(err.Error()))
		return
	}
	pct := 10
	if raw := formText(r, "percent"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 || n > 100 {
			redirect(w, r, "/admin/tarife?fehler=%s", urlPathEscape("Prozentsatz muss zwischen 0 und 100 liegen."))
			return
		}
		pct = n
	}
	rule := store.CopayRule{
		ValidFrom:            formText(r, "valid_from"),
		PrescriptionFeeCents: fee,
		Percent:              pct,
		Source:               formText(r, "source"),
	}
	if err := s.st.UpsertCopayRule(r.Context(), rule); err != nil {
		redirect(w, r, "/admin/tarife?fehler=%s", urlPathEscape(err.Error()))
		return
	}
	s.audit(r, "update", "copay_rule", 0, 0, auditDetail("Zuzahlungsregel gespeichert ab %s (%d ct, %d%%)",
		rule.ValidFrom, rule.PrescriptionFeeCents, rule.Percent))
	redirect(w, r, "/admin/tarife?gespeichert=1#zuzahlung")
}

func (s *Server) adminDeleteCopayRule(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	if err := s.st.DeleteCopayRule(r.Context(), id); err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, "/admin/tarife?gespeichert=1#zuzahlung")
}
