package site

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"

	"forge.gpl-nas.de/physiobase/internal/store"
)

var (
	hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	fonts    = map[string]string{"system": "system-ui,sans-serif", "serif": "Georgia,serif", "humanist": "Verdana,sans-serif"}
	widths   = map[string]string{"schmal": "44rem", "normal": "60rem", "breit": "78rem"}
	aligns   = map[string]string{"links": "flex-start", "mitte": "center", "rechts": "flex-end"}
)

func ValidTheme(t store.WebsiteTheme) bool {
	return validCSS(t.CSS) && hexColor.MatchString(t.Accent) && hexColor.MatchString(t.Background) && hexColor.MatchString(t.Text) && fonts[t.Font] != "" && widths[t.Width] != "" && aligns[t.Nav] != ""
}

func ThemeCSS(load func(context.Context) (store.WebsiteTheme, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		t, err := load(r.Context())
		if err != nil || !ValidTheme(t) {
			http.Error(w, "Design nicht verfügbar", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = fmt.Fprintf(w, ":root{color:%s;background:%s;font-family:%s}body{max-width:%s}a{color:%s}h1{border-inline-start:.15em solid %s;padding-inline-start:.35em}nav{justify-content:%s}main{max-width:100%%}main img{max-width:100%%;height:auto}", t.Text, t.Background, fonts[t.Font], widths[t.Width], t.Accent, t.Accent, aligns[t.Nav])
		_, _ = w.Write([]byte(t.CSS))
	}
}

func Image(load func(context.Context, int64) (string, []byte, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id < 1 {
			http.NotFound(w, r)
			return
		}
		mime, b, err := load(r.Context(), id)
		if errors.Is(err, store.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		if err != nil || (mime != "image/jpeg" && mime != "image/png") {
			http.Error(w, "Bild nicht verfügbar", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", mime)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write(b)
	}
}
