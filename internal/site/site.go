// Package site serves only the public website, without application middleware.
package site

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"strings"
	"time"

	physiobase "forge.gpl-nas.de/physiobase"
	"forge.gpl-nas.de/physiobase/internal/config"
	"forge.gpl-nas.de/physiobase/internal/store"
	"github.com/yuin/goldmark"
)

//go:embed page.html
var layout string
var page = template.Must(template.New("site").Parse(layout))

// Options belong to the public listener, not to the application session.
type Options struct {
	SiteURL       string
	SiteName      string
	StatsEnabled  bool
	SMTP          config.SMTP
	Demo          bool
	SecureCookies bool
}

// Notice ist ein kurzfristiges Hinweisbanner für die öffentliche Praxiswebsite
// (z. B. Betriebsurlaub oder geänderte Öffnungszeiten).
type Notice struct {
	Active     bool   `json:"active"`
	Kind       string `json:"kind"` // vacation, hours, info
	Title      string `json:"title"`
	Body       string `json:"body"`
	ValidFrom  string `json:"valid_from"`
	ValidUntil string `json:"valid_until"`
}

// VisibleOn meldet, ob der Hinweis am Tag today (YYYY-MM-DD) angezeigt werden soll.
func (n Notice) VisibleOn(today string) bool {
	if !n.Active || strings.TrimSpace(n.Title) == "" {
		return false
	}
	if n.ValidFrom != "" && today < n.ValidFrom {
		return false
	}
	if n.ValidUntil != "" && today > n.ValidUntil {
		return false
	}
	return true
}

// View is the render state for one public page or the admin preview.
type View struct {
	Preview        bool
	StatsEnabled   bool
	StatsConsent   string // "", "accepted", "declined"
	ContactEnabled bool
	ContactMessage string // "", "gesendet", "felder", "versand", "limit", "aus"
	Description    string
	Canonical      string
	CurrentPath    string
	SiteName       string
	HeroImageURL   string
	Theme          store.WebsiteTheme
	Notice         *Notice
	OpeningHours   string
}

func Render(w http.ResponseWriter, p store.WebsitePage, section Section, live map[string]bool, view View) error {
	// Goldmark's safe defaults omit raw HTML and dangerous link destinations.
	view.Theme = store.NormalizeWebsiteTheme(view.Theme)
	var body, out bytes.Buffer
	bodyText := p.Body
	if view.Preview {
		bodyText = strings.ReplaceAll(bodyText, "](/praxisbilder/", "](/admin/website/bilder/")
	}
	if err := goldmark.Convert([]byte(bodyText), &body); err != nil {
		return err
	}
	var menu, footer []Section
	for _, s := range Sections {
		if !live[s.Slug] {
			continue
		}
		if view.Preview {
			s.Path = "/admin/website/vorschau?seite=" + s.Slug
		}
		if s.Legal {
			footer = append(footer, s)
		} else {
			menu = append(menu, s)
		}
	}
	if err := page.Execute(&out, struct {
		Menu, Footer []Section
		Section      Section
		View         View
		Title        string
		Description  string
		Body         template.HTML
	}{menu, footer, section, view, p.Title, view.Description, template.HTML(body.String())}); err != nil { //nolint:gosec // G203: Goldmark omits raw HTML and unsafe destinations.
		return err
	}
	ancestors := "'none'"
	if view.Preview {
		ancestors = "'self'"
	}
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; img-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors "+ancestors)
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, err := out.WriteTo(w)
	return err
}

type Reader interface {
	PublicImage(context.Context, int64) (string, []byte, error)
	LiveTheme(context.Context) (store.WebsiteTheme, error)
	LiveSlugs(context.Context) (map[string]bool, error)
	PublishedPage(context.Context, string) (store.WebsitePage, error)
	WebsiteSetting(context.Context, string) (string, error)
	RecordWebsiteView(context.Context, string, string, string, string, int, time.Time) error
	RecordWebsiteConsent(context.Context, string, string, bool, time.Time) error
}

func Handler(reader Reader, opts Options) http.Handler {
	mux := http.NewServeMux()
	limiter := newContactLimiter()
	mux.HandleFunc("GET /praxisbilder/{id}", Image(reader.PublicImage))
	mux.HandleFunc("GET /design.css", ThemeCSS(reader.LiveTheme))
	mux.HandleFunc("GET /static/website.css", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, physiobase.StaticFS, "web/static/website.css")
	})
	mux.HandleFunc("GET /robots.txt", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		out := "User-agent: *\nAllow: /\n"
		if base := baseURL(r, opts.SiteURL); base != "" {
			out += "Sitemap: " + base + "/sitemap.xml\n"
		}
		_, _ = w.Write([]byte(out)) //nolint:gosec // G705: plain text, validated configured URL or sanitized host
	})
	mux.HandleFunc("GET /sitemap.xml", func(w http.ResponseWriter, r *http.Request) {
		writeSitemap(w, r, reader, opts)
	})
	mux.HandleFunc("POST /kontakt", func(w http.ResponseWriter, r *http.Request) {
		handleContact(w, r, reader, opts, limiter)
	})
	mux.HandleFunc("POST /statistik/einwilligung", func(w http.ResponseWriter, r *http.Request) {
		handleConsent(w, r, reader, opts)
	})
	for _, section := range Sections {
		path := section.Path
		if path == "/" {
			path = "/{$}"
		}
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			renderSection(w, r, reader, opts, section)
		})
	}
	// Anything not explicitly registered is a public 404; count only pages.
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			recordView(r, reader, opts, r.URL.Path, 404)
		}
		w.Header().Set("Cache-Control", "no-store")
		http.NotFound(w, r)
	})
	// Cross-Origin-Schutz (Fetch-Metadata / Origin) auch für öffentliche POST-Formulare.
	return http.NewCrossOriginProtection().Handler(mux)
}

func renderSection(w http.ResponseWriter, r *http.Request, reader Reader, opts Options, section Section) {
	ctx := r.Context()
	p, err := reader.PublishedPage(ctx, section.Slug)
	if errors.Is(err, store.ErrNotFound) {
		recordView(r, reader, opts, section.Path, 404)
		w.Header().Set("Cache-Control", "no-store")
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "Seite nicht verfügbar", http.StatusInternalServerError)
		return
	}
	live, err := reader.LiveSlugs(ctx)
	if err != nil {
		http.Error(w, "Navigation nicht verfügbar", http.StatusInternalServerError)
		return
	}
	consent := consentValue(r)
	msg := r.URL.Query().Get("fehler")
	if r.URL.Query().Get("gesendet") == "1" {
		msg = "gesendet"
	}
	contactTo, err := reader.WebsiteSetting(ctx, store.WebsiteContactSetting)
	if err != nil {
		http.Error(w, "Kontakt nicht verfügbar", http.StatusInternalServerError)
		return
	}
	theme, err := reader.LiveTheme(ctx)
	if err != nil {
		http.Error(w, "Design nicht verfügbar", http.StatusInternalServerError)
		return
	}
	heroURL := ""
	if p.HeroImage > 0 {
		heroURL = fmt.Sprintf("/praxisbilder/%d", p.HeroImage)
	}
	var liveNotice *Notice
	if rawNotice, err := reader.WebsiteSetting(ctx, "live_notice"); err == nil && rawNotice != "" {
		var n Notice
		if json.Unmarshal([]byte(rawNotice), &n) == nil && n.VisibleOn(time.Now().Format("2006-01-02")) {
			liveNotice = &n
		}
	}
	openingHours, _ := reader.WebsiteSetting(ctx, "opening_hours")
	contactEnabled := opts.SMTP.Enabled() && !opts.Demo && validEmail(contactTo)
	view := View{
		StatsEnabled:   opts.StatsEnabled,
		StatsConsent:   consent,
		ContactEnabled: contactEnabled,
		ContactMessage: msg,
		Description:    p.Description,
		Canonical:      canonicalURL(r, opts.SiteURL, section.Path),
		CurrentPath:    section.Path,
		SiteName:       opts.SiteName,
		HeroImageURL:   heroURL,
		Theme:          theme,
		Notice:         liveNotice,
		OpeningHours:   openingHours,
	}
	if opts.StatsEnabled && consent == "accepted" {
		ensureStatsCookie(w, r, opts)
	}
	if err := Render(w, p, section, live, view); err != nil {
		http.Error(w, "Seite nicht verfügbar", http.StatusInternalServerError)
		return
	}
	recordView(r, reader, opts, section.Path, 200)
}
