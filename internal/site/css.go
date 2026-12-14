package site

import (
	"regexp"
	"strings"
)

// Admin-authored CSS is served as its own stylesheet. It may style the public
// website freely, but cannot load remote resources, at-rules or escapes.
var property = regexp.MustCompile(`^-{0,2}[a-zA-Z][a-zA-Z0-9-]*$`)

func validCSS(css string) bool {
	if len(css) > 6000 {
		return false
	}
	lower := strings.ToLower(css)
	for _, forbidden := range []string{"@", "url(", "expression(", "javascript:", "behavior:", "-moz-binding", "\\", "<", "http:", "https:", "data:"} {
		if strings.Contains(lower, forbidden) {
			return false
		}
	}
	for _, r := range css {
		if r < 0x20 && r != '\n' && r != '\r' && r != '\t' {
			return false
		}
	}
	css = strings.TrimSpace(css)
	for css != "" {
		open := strings.IndexByte(css, '{')
		if open < 0 {
			return false
		}
		selector := strings.TrimSpace(css[:open])
		if selector == "" || strings.ContainsAny(selector, "{}") {
			return false
		}
		rest := css[open+1:]
		close := strings.IndexByte(rest, '}')
		if close < 0 {
			return false
		}
		decl := strings.TrimSpace(rest[:close])
		if decl == "" || strings.ContainsAny(decl, "{}") {
			return false
		}
		for _, d := range strings.Split(decl, ";") {
			d = strings.TrimSpace(d)
			if d == "" {
				continue
			}
			key, value, ok := strings.Cut(d, ":")
			key, value = strings.TrimSpace(key), strings.TrimSpace(value)
			if !ok || value == "" || !property.MatchString(key) {
				return false
			}
		}
		css = strings.TrimSpace(rest[close+1:])
	}
	return true
}
