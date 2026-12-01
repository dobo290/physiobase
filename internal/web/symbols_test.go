package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestAdminCanEditBuiltinBodySymbolsWithoutChangingExistingStamps(t *testing.T) {
	t.Parallel()
	ts, c := newServer(t)
	login(t, c, ts.URL)

	if code, page := body(t, c, ts.URL+"/admin/symbole"); code != http.StatusOK || !strings.Contains(page, `name="char" value="(( ))"`) {
		t.Fatalf("eingebaute Symbole nicht editierbar: %d", code)
	}
	if r, err := post(c, ts.URL+"/admin/symbole/swelling", url.Values{"char": {"◎"}, "name": {"Ödem"}}); err != nil || r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Symbol ändern: %v / %v", err, r.StatusCode)
	}
	if code, page := body(t, c, ts.URL+"/admin/symbole"); code != http.StatusOK ||
		!strings.Contains(page, `value="◎"`) || !strings.Contains(page, `value="Ödem"`) {
		t.Fatalf("Override wurde nicht gespeichert: %d", code)
	}

	post(c, ts.URL+"/patienten", url.Values{"name": {"Erika Beispiel"}})
	post(c, ts.URL+"/patient/1/befund", url.Values{"title": {"Erstbefund"}})
	if r, err := post(c, ts.URL+"/befund/1", url.Values{
		"date": {"2026-12-01"}, "title": {"Erstbefund"},
		"stamps": {`[{"v":0,"x":0.4,"y":0.3,"s":"swelling","c":"#d32f2f","z":2,"ch":"(( ))"}]`},
	}); err != nil || r.StatusCode != http.StatusSeeOther {
		t.Fatalf("Befund mit altem Stempel speichern: %v / %v", err, r.StatusCode)
	}
	if code, page := body(t, c, ts.URL+"/befund/1"); code != http.StatusOK ||
		!strings.Contains(page, `data-sym="swelling" data-ch="◎" title="Ödem"`) {
		t.Errorf("Befundformular ohne geändertes Symbol: %d", code)
	}
	if code, page := body(t, c, ts.URL+"/befund/1/druck"); code != http.StatusOK ||
		!strings.Contains(page, "(( ))</b> Ödem") {
		t.Errorf("bestehender Befund verliert altes Zeichen oder neue Legende: %d", code)
	}
}
