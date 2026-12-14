// Package site serves only the public website, without application middleware.
package site

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"html/template"
	"net/http"

	"forge.gpl-nas.de/physiobase/internal/store"
	"github.com/yuin/goldmark"
)

//go:embed page.html
var layout string
var page = template.Must(template.New("site").Parse(layout))

func Render(w http.ResponseWriter, p store.WebsitePage) error {
	// Goldmark's safe defaults omit raw HTML and dangerous link destinations.
	var body, out bytes.Buffer
	if err := goldmark.Convert([]byte(p.Body), &body); err != nil {
		return err
	}
	if err := page.Execute(&out, struct {
		Title string
		Body  template.HTML
	}{p.Title, template.HTML(body.String())}); err != nil { //nolint:gosec // G203: Goldmark omits raw HTML and unsafe destinations.
		return err
	}
	w.Header().Set("Content-Security-Policy", "default-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, err := out.WriteTo(w)
	return err
}

type HomeReader interface {
	PublishedHome(context.Context) (store.WebsitePage, error)
}

func Handler(reader HomeReader) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		p, err := reader.PublishedHome(r.Context())
		if errors.Is(err, store.ErrNotFound) {
			w.Header().Set("Cache-Control", "no-store")
			http.NotFound(w, r)
			return
		}
		if err != nil {
			http.Error(w, "Startseite nicht verfügbar", http.StatusInternalServerError)
			return
		}
		if err := Render(w, p); err != nil {
			http.Error(w, "Startseite nicht verfügbar", http.StatusInternalServerError)
		}
	})
	return mux
}
