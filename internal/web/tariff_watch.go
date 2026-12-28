package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"forge.gpl-nas.de/physiobase/internal/feed"
	"forge.gpl-nas.de/physiobase/internal/store"
)

const (
	tariffWatchKey  = "gkv_watch_enabled"
	tariffReportKey = "gkv_watch_report"
	tariffHost      = "https://www.gkv-spitzenverband.de"
)

type tariffSource struct{ Profession, Slug, Page string }

var tariffSources = []tariffSource{
	{"physiotherapy", "physiotherapie", "125-physiotherapie-36869.html"},
	{"occupational-therapy", "ergotherapie", "125-ergotherapie-36867.html"},
	{"speech-language-pathology", "sssst", "125-sssst-36871.html"},
}

type tariffCheck struct {
	Profession, Date, URL, Checked, Problem string
	Newer                                   bool
}

var (
	linkList   = regexp.MustCompile(`<(?:m130-linklist|m140-linklist-dynamic)\s+data-source="([^"]+)"`)
	tariffDate = regexp.MustCompile(`(?i)^\s*Anlage\s+2\b[^0-9]*Vergütung.*?gültig\s+ab\s+(\d{2}\.\d{2}\.\d{4})`)
)

// Only parse the association's current §125(1) link lists, not archives,
// amendment annexes or the separate §125a contract. Never fetch linked files.
func officialTariff(src tariffSource, body []byte) (string, string, error) {
	var latest, link string
	for _, match := range linkList.FindAllSubmatch(body, -1) {
		var list struct {
			Headline string
			Items    []struct{ Link struct{ Label, URL string } }
		}
		if json.Unmarshal([]byte(html.UnescapeString(string(match[1]))), &list) != nil || strings.Contains(strings.ToLower(list.Headline), "ältere") {
			continue
		}
		for _, item := range list.Items {
			m := tariffDate.FindStringSubmatch(item.Link.Label)
			if len(m) == 0 {
				continue
			}
			u, err := url.Parse(item.Link.URL)
			if err != nil || u.IsAbs() || u.Host != "" || u.RawQuery != "" || u.Fragment != "" || strings.Contains(u.Path, "..") || !strings.HasPrefix(u.Path, "/media/dokumente/krankenversicherung/ambulante-leistungen/heilmittel/vertraege-125abs1/"+src.Slug+"/") || !strings.HasSuffix(u.Path, ".pdf") {
				continue
			}
			date, err := time.Parse("02.01.2006", m[1])
			if err != nil {
				continue
			}
			if iso := date.Format(time.DateOnly); iso > latest {
				latest = iso
				link = tariffHost + u.EscapedPath()
			}
		}
	}
	if latest == "" {
		return "", "", errors.New("keine aktuelle Vergütungsvereinbarung erkannt")
	}
	return latest, link, nil
}

func fetchOfficialTariff(ctx context.Context, client *http.Client, src tariffSource) (string, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, tariffHost+"/krankenversicherung/"+src.Page, nil)
	if err != nil {
		return "", "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("GKV HTTP %d", resp.StatusCode)
	}
	const limit = 2 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(body) > limit {
		return "", "", errors.New("GKV-Quelle zu groß oder unlesbar")
	}
	return officialTariff(src, body)
}

func (s *Server) checkTariffs(ctx context.Context, client *http.Client) error {
	if !s.tariffMu.TryLock() {
		return errors.New("eine Tarifprüfung läuft bereits")
	}
	defer s.tariffMu.Unlock()
	versions, err := s.st.TariffVersions(ctx)
	if err != nil {
		return err
	}
	var results []tariffCheck
	for _, src := range tariffSources {
		current := catalogFor(src.Profession).ValidFrom
		for _, v := range versions {
			if v.Active && v.PayerKind == "gkv" && v.Profession == src.Profession && v.ValidFrom > current {
				current = v.ValidFrom
			}
		}
		check := tariffCheck{Profession: src.Profession, Checked: s.now().Format("02.01.2006 15:04")}
		date, link, err := fetchOfficialTariff(ctx, client, src)
		if err != nil {
			check.Problem = "Abruf oder Auswertung fehlgeschlagen – Quelle manuell prüfen."
			s.log.Warn("GKV-Tarifprüfung", "profession", src.Profession, "err", err)
		} else {
			check.Date = date
			check.URL = link
			check.Newer = date > current
			if check.Newer {
				d, _ := time.Parse(time.DateOnly, date)
				if err := s.st.NotifyTariff(ctx, src.Profession+":"+date, "Neue GKV-Vergütung: "+store.ProfessionLabel(src.Profession), "Gültig ab "+d.Format("02.01.2006")+". Bitte Anlage 2 prüfen und den Tarif manuell importieren. Bestehende Preise bleiben unverändert.", link); err != nil {
					return err
				}
			}
		}
		results = append(results, check)
	}
	raw, err := json.Marshal(results)
	if err != nil {
		return err
	}
	return s.st.SetSetting(ctx, tariffReportKey, string(raw))
}

func tariffClient() *http.Client {
	return feed.SafeHTTPClient(8*time.Second, func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse })
}

// RunTariffChecks is opt-in. The last check survives restarts; no patient or
// practice data is transmitted. A failed parse is never reported as up to date.
func (s *Server) RunTariffChecks(ctx context.Context) {
	if s.cfg.Demo {
		return
	}
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	client := tariffClient()
	defer client.CloseIdleConnections()
	for {
		if enabled, err := s.st.Setting(ctx, tariffWatchKey); err == nil && enabled == "1" {
			raw, err := s.st.Setting(ctx, tariffReportKey)
			var last []tariffCheck
			if err == nil && (json.Unmarshal([]byte(raw), &last) != nil || len(last) == 0 || !strings.HasPrefix(last[0].Checked, s.now().Format("02.01.2006"))) {
				if err := s.checkTariffs(ctx, client); err != nil {
					s.log.Warn("GKV-Tarifprüfung", "err", err)
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Server) adminCheckTariffs(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Demo {
		http.NotFound(w, r)
		return
	}
	if !limitForm(w, r) {
		return
	}
	switch r.PostFormValue("action") {
	case "check":
		client := tariffClient()
		defer client.CloseIdleConnections()
		if err := s.checkTariffs(r.Context(), client); err != nil {
			s.fail(w, r, err)
			return
		}
	case "save":
		enabled := "0"
		if r.PostFormValue("daily") == "1" {
			enabled = "1"
		}
		if err := s.st.SetSetting(r.Context(), tariffWatchKey, enabled); err != nil {
			s.fail(w, r, err)
			return
		}
		s.audit(r, "update", "tariff_watch", 0, 0, "Tägliche GKV-Prüfung: "+enabled)
	default:
		http.Error(w, "Unbekannte Aktion", http.StatusBadRequest)
		return
	}
	redirect(w, r, "/admin/tarife?gespeichert=1#aktualisierung")
}
