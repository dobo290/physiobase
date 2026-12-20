// Package feed sammelt Meldungen aus RSS- und Atom-Quellen für das
// Benachrichtigungszentrum ein.
package feed

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"

	"forge.gpl-nas.de/physiobase/internal/store"
)

// MaxFeedBytes begrenzt eine Antwort; Feeds sind klein.
const MaxFeedBytes = 2 << 20

// Item ist eine einzelne Meldung aus einer Quelle.
type Item struct {
	Title, Link, Summary, GUID string
	Published                  time.Time
}

// Parse liest RSS 2.0 und Atom.
func Parse(data []byte) ([]Item, error) {
	var probe struct {
		XMLName xml.Name
	}
	if err := xml.Unmarshal(data, &probe); err != nil {
		return nil, fmt.Errorf("kein gültiges XML: %w", err)
	}
	switch strings.ToLower(probe.XMLName.Local) {
	case "rss":
		return parseRSS(data)
	case "feed":
		return parseAtom(data)
	default:
		return nil, fmt.Errorf("unbekanntes Feed-Format %q", probe.XMLName.Local)
	}
}

type rssDoc struct {
	Channel struct {
		Items []struct {
			Title       string `xml:"title"`
			Link        string `xml:"link"`
			GUID        string `xml:"guid"`
			Description string `xml:"description"`
			PubDate     string `xml:"pubDate"`
			Date        string `xml:"date"`
		} `xml:"item"`
	} `xml:"channel"`
}

func parseRSS(data []byte) ([]Item, error) {
	var d rssDoc
	if err := xml.Unmarshal(data, &d); err != nil {
		return nil, err
	}
	var out []Item
	for _, it := range d.Channel.Items {
		published, _ := parseTime(it.PubDate)
		if published.IsZero() {
			published, _ = parseTime(it.Date)
		}
		out = append(out, Item{
			Title: clean(it.Title), Link: SanitizeItemURL(it.Link),
			Summary: clean(it.Description), GUID: strings.TrimSpace(it.GUID), Published: published,
		})
	}
	return out, nil
}

type atomDoc struct {
	Entries []struct {
		Title   string `xml:"title"`
		ID      string `xml:"id"`
		Updated string `xml:"updated"`
		Summary string `xml:"summary"`
		Content string `xml:"content"`
		Links   []struct {
			Href string `xml:"href,attr"`
			Rel  string `xml:"rel,attr"`
		} `xml:"link"`
	} `xml:"entry"`
}

func parseAtom(data []byte) ([]Item, error) {
	var d atomDoc
	if err := xml.Unmarshal(data, &d); err != nil {
		return nil, err
	}
	var out []Item
	for _, e := range d.Entries {
		link := ""
		for _, l := range e.Links {
			if l.Rel == "" || l.Rel == "alternate" {
				link = strings.TrimSpace(l.Href)
				break
			}
		}
		published, _ := parseTime(e.Updated)
		summary := e.Summary
		if strings.TrimSpace(summary) == "" {
			summary = e.Content
		}
		out = append(out, Item{
			Title: clean(e.Title), Link: SanitizeItemURL(link), Summary: clean(summary),
			GUID: strings.TrimSpace(e.ID), Published: published,
		})
	}
	return out, nil
}

var (
	htmlTag  = regexp.MustCompile(`<[^>]*>`)
	spaceRun = regexp.MustCompile(`\s+`)
)

// clean macht aus HTML-Text eine kurze Klartextzeile.
func clean(s string) string {
	// Erst Entities auflösen, dann Tags entfernen: Feed-Texte sind meist
	// escaptes HTML.
	s = strings.NewReplacer("&nbsp;", " ", "&amp;", "&", "&lt;", "<", "&gt;", ">", "&quot;", `"`, "&#39;", "'").Replace(s)
	s = htmlTag.ReplaceAllString(s, " ")
	s = spaceRun.ReplaceAllString(s, " ")
	s = strings.TrimSpace(s)
	if len([]rune(s)) > 400 {
		s = string([]rune(s)[:400]) + "…"
	}
	return s
}

func parseTime(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	for _, layout := range []string{time.RFC1123Z, time.RFC1123, time.RFC3339, time.RFC822Z, time.RFC822, "2006-01-02T15:04:05Z07:00", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, errors.New("unbekanntes Datum")
}

// blockedPrefixes enthält zusätzlich zu den Go-Standardprüfungen (Loopback,
// Private, Link-Local, Multicast, Unspecified) weitere nicht-öffentliche Netze
// (u. a. CGNAT RFC 6598, Benchmark, Dokumentation, reservierte Bereiche).
var blockedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("100::/64"),
	netip.MustParsePrefix("2001:db8::/32"),
}

// IsPublicIP prüft, ob eine IP-Adresse eindeutig im öffentlichen Internet liegt.
// IPv4-gemappte IPv6-Adressen (::ffff:127.0.0.1) werden vorher entpackt.
func IsPublicIP(ip net.IP) bool {
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return false
	}
	addr = addr.Unmap()
	if !addr.IsValid() || !addr.IsGlobalUnicast() || addr.IsPrivate() {
		return false
	}
	for _, p := range blockedPrefixes {
		if p.Contains(addr) {
			return false
		}
	}
	return true
}

// SanitizeItemURL lässt für Links aus externen Feeds ausschließlich
// http(s)-Adressen ohne Zugangsdaten zu; alles andere wird verworfen.
func SanitizeItemURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, "\r\n") {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil {
		return ""
	}
	return u.String()
}

// CheckURL erlaubt nur öffentliche https-Adressen (kein SSRF auf interne Netze).
func CheckURL(ctx context.Context, raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, err
	}
	if u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return nil, errors.New("nur https-Adressen ohne Zugangsdaten")
	}
	if net.ParseIP(u.Hostname()) != nil {
		return nil, errors.New("IP-Adressen sind nicht erlaubt")
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, u.Hostname())
	if err != nil {
		return nil, fmt.Errorf("host nicht auflösbar: %w", err)
	}
	if len(ips) == 0 {
		return nil, errors.New("host nicht auflösbar")
	}
	for _, a := range ips {
		if !IsPublicIP(a.IP) {
			return nil, errors.New("adresse zeigt auf ein internes Netz")
		}
	}
	return u, nil
}

// SafeDialContext löst den Ziel-Host selbst auf, prüft alle IP-Adressen gegen
// IsPublicIP und wählt direkt die geprüfte IP-Adresse an (verhindert DNS-Rebinding).
func SafeDialContext(dialer *net.Dialer) func(ctx context.Context, network, addr string) (net.Conn, error) {
	if dialer == nil {
		dialer = &net.Dialer{Timeout: 10 * time.Second}
	}
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		if ip := net.ParseIP(host); ip != nil {
			if !IsPublicIP(ip) {
				return nil, errors.New("verbindung in internes Netz blockiert")
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		}
		ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			return nil, err
		}
		if len(ips) == 0 {
			return nil, errors.New("host nicht auflösbar")
		}
		for _, a := range ips {
			if !IsPublicIP(a.IP) {
				return nil, errors.New("verbindung in internes Netz blockiert")
			}
		}
		var lastErr error
		for _, a := range ips {
			conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(a.IP.String(), port))
			if dialErr == nil {
				return conn, nil
			}
			lastErr = dialErr
		}
		return nil, lastErr
	}
}

// SafeHTTPClient liefert einen HTTP-Client mit SSRF-sicherem Dialer, deaktiviertem
// Umgebungs-Proxy und verpflichtender Redirect-Prüfung.
func SafeHTTPClient(timeout time.Duration, checkRedirect func(req *http.Request, via []*http.Request) error) *http.Client {
	if checkRedirect == nil {
		checkRedirect = func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("zu viele Weiterleitungen")
			}
			_, err := CheckURL(req.Context(), req.URL.String())
			return err
		}
	}
	tr := &http.Transport{
		Proxy:                 nil,
		DialContext:           SafeDialContext(&net.Dialer{Timeout: 10 * time.Second}),
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: timeout,
		DisableKeepAlives:     true,
		ForceAttemptHTTP2:     true,
	}
	return &http.Client{
		Timeout:       timeout,
		Transport:     tr,
		CheckRedirect: checkRedirect,
	}
}

// Fetch lädt eine Quelle und liefert ihre Meldungen (neueste zuerst begrenzt).
func Fetch(ctx context.Context, raw string) ([]Item, error) {
	u, err := CheckURL(ctx, raw)
	if err != nil {
		return nil, err
	}
	client := SafeHTTPClient(20*time.Second, nil)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "PhysioBase notification feed")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxFeedBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxFeedBytes {
		return nil, errors.New("feed zu groß")
	}
	items, err := Parse(data)
	if err != nil {
		return nil, err
	}
	if len(items) > 30 {
		items = items[:30]
	}
	return items, nil
}

// ItemID bildet eine stabile Kennung, wenn die Quelle keine guid mitgibt.
func ItemID(it Item) string {
	id := it.GUID
	if id == "" {
		id = it.Link
	}
	if id == "" {
		id = it.Title
	}
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:8])
}

// Refresh holt alle aktiven Quellen ab und legt neue Meldungen als Hinweise an.
func Refresh(ctx context.Context, st *store.Store, log interface {
	Info(string, ...any)
	Warn(string, ...any)
},
) error {
	feeds, err := st.Feeds(ctx)
	if err != nil {
		return err
	}
	for _, f := range feeds {
		if !f.Active {
			continue
		}
		items, err := Fetch(ctx, f.URL)
		if err != nil {
			_ = st.SetFeedResult(ctx, f.ID, err.Error())
			log.Warn("feed nicht abrufbar", "feed", f.Name, "err", err.Error())
			continue
		}
		added := 0
		for _, it := range items {
			ext := ItemID(it)
			exists, err := st.FeedItemExists(ctx, f.ID, ext)
			if err != nil {
				return err
			}
			if exists {
				continue
			}
			link := SanitizeItemURL(it.Link)
			title := it.Title
			if title == "" {
				title = link
			}
			if title == "" {
				continue
			}
			_, err = st.CreateNotification(ctx, store.Notification{
				Kind: "feed", Title: title, Body: it.Summary, URL: link,
				Source: f.Name, ExternalID: ext, FeedID: f.ID, Published: it.Published,
			})
			if err != nil {
				return err
			}
			added++
		}
		_ = st.SetFeedResult(ctx, f.ID, "")
		log.Info("feed abgerufen", "feed", f.Name, "neu", added)
	}
	return nil
}

// Run ruft die Quellen im Hintergrund ab: nach zwei Minuten, danach alle sechs
// Stunden. Fehler werden protokolliert, brechen die Schleife aber nicht ab.
func Run(ctx context.Context, st *store.Store, log interface {
	Info(string, ...any)
	Warn(string, ...any)
},
) {
	select {
	case <-ctx.Done():
		return
	case <-time.After(2 * time.Minute):
	}
	if err := Refresh(ctx, st, log); err != nil {
		log.Warn("feed-aktualisierung", "err", err.Error())
	}
	t := time.NewTicker(6 * time.Hour)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := Refresh(ctx, st, log); err != nil {
				log.Warn("feed-aktualisierung", "err", err.Error())
			}
		}
	}
}
