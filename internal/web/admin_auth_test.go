package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"forge.gpl-nas.de/physiobase/internal/config"
)

func TestAdminStrongAuthRequiresRecentTOTP(t *testing.T) {
	t.Parallel()
	ts, c := newServerCfg(t, func(cfg *config.Config) { cfg.AdminStrongAuth = true })
	base := ts.URL
	login(t, c, base)

	if r, err := c.Get(base + "/"); err != nil || r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/admin/auth" {
		t.Fatalf("App ohne Step-up: %v / %v / %v", err, r.StatusCode, r.Header.Get("Location"))
	}
	if code, _ := body(t, c, base+"/konto"); code != http.StatusOK {
		t.Fatalf("Konto zur Faktoreinrichtung nicht erreichbar: %d", code)
	}
	if r, err := c.Get(base + "/admin"); err != nil || r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/admin/auth" {
		t.Fatalf("Admin ohne Step-up: %v / %v / %v", err, r.StatusCode, r.Header.Get("Location"))
	}
	if code, page := body(t, c, base+"/admin/auth"); code != http.StatusOK || !strings.Contains(page, "Zur Kontoseite") {
		t.Fatalf("Einrichtungshinweis ohne Faktor: %d", code)
	}

	// TOTP am Konto einrichten; die bestehende Anmeldung allein gibt Admin
	// weiterhin nicht frei.
	if r, err := post(c, base+"/konto/2fa/start", url.Values{}); err != nil || r.StatusCode != http.StatusSeeOther {
		t.Fatalf("TOTP starten: %v / %v", err, r.StatusCode)
	}
	_, account := body(t, c, base+"/konto")
	m := secretRE.FindStringSubmatch(account)
	if m == nil {
		t.Fatal("TOTP-Geheimnis fehlt")
	}
	secret := m[1]
	var activated *http.Response
	for _, step := range []int64{0, 1} {
		activated, _ = post(c, base+"/konto/2fa/bestaetigen", url.Values{"code": {codeAt(t, secret, step)}})
		if activated.StatusCode == http.StatusOK {
			activated.Body.Close()
			break
		}
		activated.Body.Close()
	}
	if activated == nil || activated.StatusCode != http.StatusOK {
		t.Fatal("TOTP konnte nicht aktiviert werden")
	}
	if r, err := c.Get(base + "/admin"); err != nil || r.StatusCode != http.StatusSeeOther {
		t.Errorf("Setup ersetzt nicht die Step-up-Prüfung: %v / %v", err, r.StatusCode)
	}

	var verified *http.Response
	for _, step := range []int64{0, 1} {
		verified, _ = post(c, base+"/admin/auth/totp", url.Values{"code": {codeAt(t, secret, step)}})
		if verified.StatusCode == http.StatusSeeOther && verified.Header.Get("Location") == "/admin" {
			break
		}
		verified.Body.Close()
	}
	if verified == nil || verified.StatusCode != http.StatusSeeOther || verified.Header.Get("Location") != "/admin" {
		t.Fatalf("TOTP-Step-up fehlgeschlagen: %+v", verified)
	}
	cookies := verified.Cookies()
	verified.Body.Close()
	var stepUp *http.Cookie
	for _, cookie := range cookies {
		if cookie.Name == adminAuthCookie {
			stepUp = cookie
			break
		}
	}
	if stepUp == nil || stepUp.Path != "/" || !stepUp.HttpOnly || stepUp.SameSite != http.SameSiteStrictMode || stepUp.MaxAge != int(adminAuthTTL.Seconds()) {
		t.Fatalf("Step-up-Cookie unsicher/ungültig: %+v", stepUp)
	}
	if code, _ := body(t, c, base+"/admin"); code != http.StatusOK {
		t.Fatalf("Admin nach Step-up: %d", code)
	}
}
