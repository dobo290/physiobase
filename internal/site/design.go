package site

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"forge.gpl-nas.de/physiobase/internal/store"
)

var (
	hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	fonts    = map[string]string{
		"system":   "system-ui,-apple-system,'Segoe UI',sans-serif",
		"serif":    "Georgia,Cambria,'Times New Roman',serif",
		"classic":  "'Palatino Linotype','Book Antiqua',Palatino,serif",
		"humanist": "Verdana,Tahoma,sans-serif",
		"mono":     "ui-monospace,SFMono-Regular,Consolas,monospace",
	}
	widths        = map[string]string{"schmal": "44rem", "normal": "60rem", "breit": "78rem"}
	aligns        = map[string]string{"links": "flex-start", "mitte": "center", "rechts": "flex-end"}
	navStyles     = map[string]bool{"underline": true, "pills": true, "plain": true}
	heroStyles    = map[string]bool{"plain": true, "soft": true, "accent": true, "banner": true}
	headingStyles = map[string]bool{"clean": true, "editorial": true, "display": true, "calm": true, "italic": true}
	radii         = map[string]string{"none": "0", "small": ".25rem", "medium": ".65rem", "large": "1.25rem"}
	spaces        = map[string]string{"compact": "1.3", "normal": "1.6", "airy": "1.95"}
)

func ValidTheme(t store.WebsiteTheme) bool {
	t = store.NormalizeWebsiteTheme(t)
	return validCSS(t.CSS) &&
		hexColor.MatchString(t.Accent) && hexColor.MatchString(t.Secondary) &&
		hexColor.MatchString(t.Background) && hexColor.MatchString(t.Surface) &&
		hexColor.MatchString(t.Text) && hexColor.MatchString(t.Muted) &&
		fonts[t.Font] != "" && fonts[t.HeadingFont] != "" &&
		widths[t.Width] != "" && aligns[t.Nav] != "" && aligns[t.HeroAlign] != "" &&
		navStyles[t.NavStyle] && heroStyles[t.Hero] && headingStyles[t.HeadingStyle] &&
		radii[t.Radius] != "" && spaces[t.Spacing] != ""
}

func readableOn(hex string) string {
	var r, g, b int
	_, _ = fmt.Sscanf(hex[1:], "%02x%02x%02x", &r, &g, &b)
	lum := (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)) / 255
	if lum > 0.58 {
		return "#10201c"
	}
	return "#ffffff"
}

func ThemeCSS(load func(context.Context) (store.WebsiteTheme, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		t, err := load(r.Context())
		t = store.NormalizeWebsiteTheme(t)
		if err != nil || !ValidTheme(t) {
			http.Error(w, "Design nicht verfügbar", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		vars := fmt.Sprintf(":root{--accent:%s;--accent-2:%s;--bg:%s;--surface:%s;--text:%s;--muted:%s;--font-body:%s;--font-head:%s;--width:%s;--nav-align:%s;--on-accent:%s;--radius:%s;--space:%s}\n",
			t.Accent, t.Secondary, t.Background, t.Surface, t.Text, t.Muted,
			fonts[t.Font], fonts[t.HeadingFont], widths[t.Width], aligns[t.Nav],
			readableOn(t.Accent), radii[t.Radius], spaces[t.Spacing])
		_, _ = w.Write([]byte(vars))
		_, _ = w.Write([]byte(strings.TrimSpace(t.CSS) + "\n"))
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
