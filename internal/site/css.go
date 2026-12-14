package site

import (
	"regexp"
	"strings"
)

// A deliberately small CSS grammar, shared by draft, publish and serving.
// No URLs, imports, escapes, nested rules or selectors targeting the app.
var (
	selector = regexp.MustCompile(`^(body|main|nav|nav a|footer|h[1-3]|p|a|main img|ul|li|blockquote|section)$`)
	lengths  = regexp.MustCompile(`^(auto|0|[0-9]{1,4}(\.[0-9]{1,3})?(px|rem|em|%))( (auto|0|[0-9]{1,4}(\.[0-9]{1,3})?(px|rem|em|%))){0,3}$`)
)

func validCSS(css string) bool {
	if len(css) > 4000 {
		return false
	}
	css = strings.TrimSpace(css)
	for css != "" {
		sel, rest, ok := strings.Cut(css, "{")
		if !ok || !selector.MatchString(strings.TrimSpace(sel)) {
			return false
		}
		decl, rest, ok := strings.Cut(rest, "}")
		if !ok || strings.TrimSpace(decl) == "" {
			return false
		}
		for _, d := range strings.Split(decl, ";") {
			d = strings.TrimSpace(d)
			if d == "" {
				continue
			}
			key, value, ok := strings.Cut(d, ":")
			if !ok {
				return false
			}
			value = strings.TrimSpace(value)
			switch strings.TrimSpace(key) {
			case "color", "background-color", "border-color":
				if !hexColor.MatchString(value) {
					return false
				}
			case "font-size", "max-width", "width", "padding", "margin", "border-radius", "gap", "letter-spacing":
				if !lengths.MatchString(value) {
					return false
				}
			case "text-align":
				if value != "left" && value != "center" && value != "right" && value != "start" {
					return false
				}
			case "font-weight":
				if value != "normal" && value != "bold" && value != "600" && value != "700" {
					return false
				}
			default:
				return false
			}
		}
		css = strings.TrimSpace(rest)
	}
	return true
}
