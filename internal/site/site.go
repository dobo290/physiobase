// Package site serves only the public website, without application middleware.
package site

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"html/template"
	"net/http"
	"strings"

	physiobase "forge.gpl-nas.de/physiobase"
	"forge.gpl-nas.de/physiobase/internal/store"
	"github.com/yuin/goldmark"
)

//go:embed page.html
var layout string
var page = template.Must(template.New("site").Parse(layout))

func Render(w http.ResponseWriter, p store.WebsitePage, section Section, live map[string]bool, preview bool) error {
	// Goldmark's safe defaults omit raw HTML and dangerous link destinations.
	var body, out bytes.Buffer
	if preview {
		p.Body = strings.ReplaceAll(p.Body, "](/praxisbilder/", "](/admin/website/bilder/")
	}
	if err := goldmark.Convert([]byte(p.Body), &body); err != nil {
		return err
	}
	var menu, footer []Section
	for _, s := range Sections {
		if !live[s.Slug] {
			continue
		}
		if preview {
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
		Preview      bool
		Title        string
		Body         template.HTML
	}{menu, footer, section, preview, p.Title, template.HTML(body.String())}); err != nil { //nolint:gosec // G203: Goldmark omits raw HTML and unsafe destinations.
		return err
	}
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; img-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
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
}

func Handler(reader Reader) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /praxisbilder/{id}", Image(reader.PublicImage))
	mux.HandleFunc("GET /design.css", ThemeCSS(reader.LiveTheme))
	mux.HandleFunc("GET /static/website.css", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, physiobase.StaticFS, "web/static/website.css")
	})
	for _, section := range Sections {
		path := section.Path
		if path == "/" {
			path = "/{$}"
		}
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			p, err := reader.PublishedPage(r.Context(), section.Slug)
			if errors.Is(err, store.ErrNotFound) {
				w.Header().Set("Cache-Control", "no-store")
				http.NotFound(w, r)
				return
			}
			if err != nil {
				http.Error(w, "Startseite nicht verfügbar", http.StatusInternalServerError)
				return
			}
			live, err := reader.LiveSlugs(r.Context())
			if err != nil {
				http.Error(w, "Navigation nicht verfügbar", http.StatusInternalServerError)
				return
			}
			if err := Render(w, p, section, live, false); err != nil {
				http.Error(w, "Startseite nicht verfügbar", http.StatusInternalServerError)
			}
		})
	}
	return mux
}
