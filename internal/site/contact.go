package site

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"

	"forge.gpl-nas.de/physiobase/internal/mailer"
	"forge.gpl-nas.de/physiobase/internal/store"
)

const (
	consentCookie = "physiobase_site_consent"
	statsCookie   = "physiobase_site_stats"
	consentMaxAge = 365 * 24 * 3600
	statsMaxAge   = 30 * 24 * 3600
)

func validEmail(v string) bool { return mailer.ValidAddress(strings.TrimSpace(v)) }

func consentValue(r *http.Request) string {
	c, err := r.Cookie(consentCookie)
	if err != nil {
		return ""
	}
	if c.Value == "accepted" || c.Value == "declined" {
		return c.Value
	}
	return ""
}

func ensureStatsCookie(w http.ResponseWriter, r *http.Request, opts Options) {
	if _, err := r.Cookie(statsCookie); err == nil {
		return
	}
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: Secure follows configured HTTPS; local HTTP dev requires false.
		Name: statsCookie, Value: "1", Path: "/", MaxAge: statsMaxAge, HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: opts.SecureCookies})
}

func handleConsent(w http.ResponseWriter, r *http.Request, reader Reader, opts Options) {
	if !opts.StatsEnabled {
		http.NotFound(w, r)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Ungültige Anfrage", http.StatusBadRequest)
		return
	}
	action := r.PostForm.Get("aktion")
	if action != "accept" && action != "reject" {
		http.Error(w, "Ungültige Auswahl", http.StatusBadRequest)
		return
	}
	accepted := action == "accept"
	if accepted {
		http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: Secure follows configured HTTPS; local HTTP dev requires false.
			Name: consentCookie, Value: "accepted", Path: "/", MaxAge: consentMaxAge, HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: opts.SecureCookies})
		http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: Secure follows configured HTTPS; local HTTP dev requires false.
			Name: statsCookie, Value: "1", Path: "/", MaxAge: statsMaxAge, HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: opts.SecureCookies})
	} else {
		http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: Secure follows configured HTTPS; local HTTP dev requires false.
			Name: consentCookie, Value: "declined", Path: "/", MaxAge: consentMaxAge, HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: opts.SecureCookies})
		http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: Secure follows configured HTTPS; local HTTP dev requires false.
			Name: statsCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: opts.SecureCookies})
	}
	now := time.Now()
	day := now.Format("2006-01-02")
	visitor := visitorHash(day, clientIP(r))
	if err := reader.RecordWebsiteConsent(r.Context(), day, visitor, accepted, now); err != nil {
		http.Error(w, "Statistik nicht verfügbar", http.StatusInternalServerError)
		return
	}
	redirectInternal(w, r, safeBackPath(r.PostForm.Get("zurueck"), "/datenschutz"))
}

func safeBackPath(raw, fallback string) string {
	if len(raw) == 0 || raw[0] != '/' {
		return fallback
	}
	if len(raw) > 1 && (raw[1] == '/' || raw[1] == '\\') {
		return fallback
	}
	if strings.ContainsAny(raw, "\\\r\n") {
		return fallback
	}
	if u, err := url.Parse(raw); err != nil || u.Host != "" || u.Scheme != "" {
		return fallback
	}
	return raw
}

func cleanContactText(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || r == ' ' || r >= 0x20 && r != 0x7f {
			return r
		}
		return -1
	}, s)
}

func redirectInternal(w http.ResponseWriter, r *http.Request, target string) {
	http.Redirect(w, r, target, http.StatusSeeOther) //nolint:gosec // G710: target is checked by safeBackPath or fixed internal paths.
}

func remoteIPAddr(remoteAddr string) (netip.Addr, string) {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil || host == "" {
		host = remoteAddr
	}
	host = strings.Trim(host, "[]")
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}, host
	}
	return addr.Unmap(), addr.Unmap().String()
}

func isTrustedProxy(addr netip.Addr) bool {
	return addr.IsValid() && (addr.IsLoopback() || addr.IsPrivate())
}

// clientIP bestimmt die Aufrufer-IP. X-Forwarded-For wird nur ausgewertet, wenn
// die TCP-Verbindung von einem lokalen/privaten Reverse Proxy stammt, und dann
// von rechts nach links (der Proxy hängt den echten Peer rechts an – links
// gefälschte Werte eines Angreifers werden ignoriert).
func clientIP(r *http.Request) string {
	remote, fallback := remoteIPAddr(r.RemoteAddr)
	if isTrustedProxy(remote) {
		if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
			parts := strings.Split(fwd, ",")
			var lastValid string
			for i := len(parts) - 1; i >= 0; i-- {
				cand := strings.TrimSpace(parts[i])
				addr, err := netip.ParseAddr(cand)
				if err != nil {
					continue
				}
				addr = addr.Unmap()
				if lastValid == "" {
					lastValid = addr.String()
				}
				if !isTrustedProxy(addr) {
					return addr.String()
				}
			}
			if lastValid != "" {
				return lastValid
			}
		}
	}
	return fallback
}

// visitorHash rotates every day: no identifier survives to the next day.
func visitorHash(day, ip string) string {
	sum := sha256.Sum256([]byte("physiobase-site:" + day + ":" + ip))
	return hex.EncodeToString(sum[:])[:16]
}

func recordView(r *http.Request, reader Reader, opts Options, path string, status int) {
	if !opts.StatsEnabled || consentValue(r) != "accepted" {
		return
	}
	now := time.Now()
	day := now.Format("2006-01-02")
	if len(path) > 240 {
		path = path[:240]
	}
	if err := reader.RecordWebsiteView(r.Context(), day, visitorHash(day, clientIP(r)), path, referrerDomain(r), status, now); err != nil {
		// A statistics failure must never break the public page.
		return
	}
}

func referrerDomain(r *http.Request) string {
	ref := r.Referer()
	if ref == "" {
		return ""
	}
	u, err := url.Parse(ref)
	if err != nil || u.Hostname() == "" {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	if reqHost := strings.ToLower(r.Host); reqHost != "" {
		reqURL, _ := url.Parse("//" + reqHost)
		if reqURL != nil && strings.EqualFold(reqURL.Hostname(), host) {
			return ""
		}
	}
	return strings.TrimPrefix(host, "www.")
}

const maxContactLimiterEntries = 4096

type contactLimiter struct {
	mu    sync.Mutex
	times map[string][]time.Time
}

func newContactLimiter() *contactLimiter {
	return &contactLimiter{times: map[string][]time.Time{}}
}

func (c *contactLimiter) allow(ip string, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	cutoff := now.Add(-15 * time.Minute)
	if len(c.times) >= maxContactLimiterEntries {
		for k, ts := range c.times {
			var live []time.Time
			for _, t := range ts {
				if t.After(cutoff) {
					live = append(live, t)
				}
			}
			if len(live) == 0 {
				delete(c.times, k)
			} else {
				c.times[k] = live
			}
		}
		if _, exists := c.times[ip]; !exists && len(c.times) >= maxContactLimiterEntries {
			return false
		}
	}
	var kept []time.Time
	for _, t := range c.times[ip] {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= 3 {
		c.times[ip] = kept
		return false
	}
	c.times[ip] = append(kept, now)
	return true
}

func handleContact(w http.ResponseWriter, r *http.Request, reader Reader, opts Options, limiter *contactLimiter) {
	contactTo, err := reader.WebsiteSetting(r.Context(), store.WebsiteContactSetting)
	if err != nil {
		http.Error(w, "Kontakt nicht verfügbar", http.StatusInternalServerError)
		return
	}
	if !opts.SMTP.Enabled() || opts.Demo || !validEmail(contactTo) {
		redirectInternal(w, r, "/kontakt?fehler=aus#kontaktformular")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Ungültige Anfrage", http.StatusBadRequest)
		return
	}
	// Honeypot: bots filling the hidden field get the same visible result, no mail.
	if strings.TrimSpace(r.PostForm.Get("website")) != "" {
		redirectInternal(w, r, "/kontakt?gesendet=1#kontaktformular")
		return
	}
	name := cleanContactText(strings.TrimSpace(r.PostForm.Get("name")))
	email := strings.TrimSpace(r.PostForm.Get("email"))
	message := strings.TrimSpace(cleanContactText(r.PostForm.Get("nachricht")))
	if name == "" || len([]rune(name)) > 120 || strings.ContainsAny(name, "\r\n") ||
		!mailer.ValidAddress(email) || message == "" || len([]rune(message)) > 5000 {
		redirectInternal(w, r, "/kontakt?fehler=felder#kontaktformular")
		return
	}
	now := time.Now()
	if !limiter.allow(clientIP(r), now) {
		redirectInternal(w, r, "/kontakt?fehler=limit#kontaktformular")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	subject := "Kontaktanfrage über die Praxiswebsite"
	text := fmt.Sprintf("Name: %s\nE-Mail: %s\n\nNachricht:\n%s\n", name, email, message)
	err = mailer.Send(ctx, opts.SMTP, mailer.Message{To: strings.TrimSpace(contactTo), Subject: subject, Text: text, FromName: opts.SiteName})
	if err != nil {
		redirectInternal(w, r, "/kontakt?fehler=versand#kontaktformular")
		return
	}
	redirectInternal(w, r, "/kontakt?gesendet=1#kontaktformular")
}

// validHostHeader prüft, ob ein Host-Header nur aus einem gültigen Hostnamen
// (oder einer IP-Adresse) mit optionalem Port besteht (Schutz vor Host-Header-Injection).
func validHostHeader(h string) bool {
	if h == "" || len(h) > 255 || strings.ContainsAny(h, " \t\r\n/@\\?#<>\"'") {
		return false
	}
	host := h
	if strings.Contains(h, ":") {
		var port string
		var err error
		if host, port, err = net.SplitHostPort(h); err != nil {
			// Reines IPv6 ohne Port ist im Host-Header ungültig (muss in [] stehen).
			return false
		}
		if port == "" {
			return false
		}
		for _, r := range port {
			if r < '0' || r > '9' {
				return false
			}
		}
	}
	if host == "" {
		return false
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return true
	}
	for _, r := range host {
		isAlphaNum := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
		if !isAlphaNum && r != '.' && r != '-' {
			return false
		}
	}
	return !strings.HasPrefix(host, ".") && !strings.HasPrefix(host, "-")
}

func baseURL(r *http.Request, configured string) string {
	if configured != "" {
		return strings.TrimRight(configured, "/")
	}
	if !validHostHeader(r.Host) {
		return ""
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

func canonicalURL(r *http.Request, configured, path string) string {
	if path == "" {
		path = "/"
	}
	return baseURL(r, configured) + path
}

func writeSitemap(w http.ResponseWriter, r *http.Request, reader Reader, opts Options) {
	live, err := reader.LiveSlugs(r.Context())
	if err != nil {
		http.Error(w, "Sitemap nicht verfügbar", http.StatusInternalServerError)
		return
	}
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<urlset xmlns=\"http://www.sitemaps.org/schemas/sitemap/0.9\">\n")
	base := baseURL(r, opts.SiteURL)
	for _, s := range Sections {
		if !live[s.Slug] {
			continue
		}
		loc := base + s.Path
		b.WriteString("  <url><loc>")
		b.WriteString(xmlEscape(loc))
		b.WriteString("</loc></url>\n")
	}
	b.WriteString("</urlset>\n")
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	_, _ = w.Write([]byte(b.String()))
}

func xmlEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '"':
			b.WriteString("&quot;")
		case '\'':
			b.WriteString("&apos;")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
