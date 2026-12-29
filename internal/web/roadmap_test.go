package web

import (
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"forge.gpl-nas.de/physiobase/internal/store"
)

type testTariffTransport struct{}

func (testTariffTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	for _, src := range tariffSources {
		if req.URL.String() != tariffHost+"/krankenversicherung/"+src.Page {
			continue
		}
		date := catalogFor(src.Profession).ValidFrom
		if src.Profession == "physiotherapy" {
			date = "2027-01-01"
		}
		d, _ := time.Parse(time.DateOnly, date)
		pdf := "/media/dokumente/krankenversicherung/ambulante-leistungen/heilmittel/vertraege-125abs1/" + src.Slug + "/test.pdf"
		data := fmt.Sprintf(`{"items":[{"link":{"label":" Anlage 2 - Vergütungsvereinbarung (gültig ab %s)","url":%q}}]}`, d.Format("02.01.2006"), pdf)
		body := `<m130-linklist data-source="` + html.EscapeString(data) + `"></m130-linklist>`
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	}
	return nil, fmt.Errorf("unexpected source: %s", req.URL)
}

func TestTariffWatch(t *testing.T) {
	t.Parallel()
	ts, c, s := newServerPair(t, nil)
	login(t, c, ts.URL)
	ctx := t.Context()
	if value, _ := s.st.Setting(ctx, tariffWatchKey); value != "" {
		t.Fatal("not opt-in")
	}
	res, err := post(c, ts.URL+"/admin/tarife/pruefen", url.Values{"action": {"save"}, "daily": {"1"}})
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if value, _ := s.st.Setting(ctx, tariffWatchKey); value != "1" {
		t.Fatal("not enabled")
	}
	client := &http.Client{Transport: testTariffTransport{}}
	for range 2 {
		if err := s.checkTariffs(ctx, client); err != nil {
			t.Fatal(err)
		}
	}
	list, err := s.st.Notifications(ctx, 1, "GKV-Spitzenverband", 100)
	if err != nil || len(list) != 1 || !strings.Contains(list[0].Body, "01.01.2027") {
		t.Fatal(list, err)
	}
	if count, err := s.st.UnreadNotifications(ctx, 1); err != nil || count != 1 {
		t.Fatal(count, err)
	}
	if _, page := body(t, c, ts.URL+"/admin/tarife"); !strings.Contains(page, "Neuer Stand") || strings.Count(page, "Kein neueres Datum") != 2 {
		t.Fatal("missing report")
	}
	uid, err := s.st.CreateUser(ctx, store.User{Username: "nonadmin", Role: "user"})
	if err != nil {
		t.Fatal(err)
	}
	if list, err := s.st.Notifications(ctx, uid, "", 100); err != nil || len(list) != 0 {
		t.Fatal(list, err)
	}
	if count, err := s.st.UnreadNotifications(ctx, uid); err != nil || count != 0 {
		t.Fatal(count, err)
	}
	if rates, err := s.st.TariffVersions(ctx); err != nil || len(rates) != 0 {
		t.Fatal("unexpected automatic tariff import")
	}
	if _, _, err := officialTariff(tariffSources[0], []byte("changed markup")); err == nil {
		t.Fatal("unrecognised markup accepted")
	}
}

func TestOfficialTariffSources(t *testing.T) {
	if os.Getenv("PHYSIOBASE_TEST_GKV") != "1" {
		t.Skip("opt-in external integration")
	}
	client := tariffClient()
	defer client.CloseIdleConnections()
	for _, src := range tariffSources {
		date, link, err := fetchOfficialTariff(t.Context(), client, src)
		if err != nil || !strings.HasPrefix(link, tariffHost+"/media/") {
			t.Errorf("%s: %v %q", src.Profession, err, link)
		}
		t.Log(src.Profession, date)
	}
}

func TestRecordAudit(t *testing.T) {
	t.Parallel()
	ts, c, s := newServerPair(t, nil)
	login(t, c, ts.URL)
	post(c, ts.URL+"/patienten", url.Values{"name": {"Nicht im Protokoll"}})
	post(c, ts.URL+"/patient/1/befund", nil)
	for _, path := range []string{"/befund/1?debug=geheim", "/befund/1/druck", "/befund/99999"} {
		body(t, c, ts.URL+path)
	}
	entries, err := s.st.AuditLog(t.Context(), 1, 100)
	if err != nil {
		t.Fatal(err)
	}
	reads := 0
	for _, entry := range entries {
		if strings.Contains(entry.Detail, "geheim") || strings.Contains(entry.Detail, "Nicht im Protokoll") {
			t.Fatal("sensitive audit detail")
		}
		if entry.Action == "read" && entry.Entity == "befund" && entry.EntityID == 1 {
			reads++
		}
	}
	if reads != 2 {
		t.Fatalf("expected two successful reads: %+v", entries)
	}
	if code, page := body(t, c, ts.URL+"/admin/protokoll?patient=1"); code != 200 || !strings.Contains(page, "GET /befund/{id}") {
		t.Fatal("filtered audit missing")
	}
}

func TestDTAStandardPreview(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.Local)
	b := store.PrescriptionBilling{
		Prescription:          store.Prescription{ID: 1, PatientID: 2, Kind: "gkv", Profession: "physiotherapy", Status: "closed", Date: "2026-12-01", DoctorBSNR: "123456789", DoctorLANR: "987654321", InsuredNumber: "X123456789", InsurerName: "Test", InsuredStatus: "1", DiagnosisGroup: "EX", ICD10: "M25.5"},
		CompletedAppointments: []store.Appointment{{ID: 3, PatientID: 2, PrescriptionID: 1, Start: now, CompletedAt: now, ChargeCents: 6300, Measures: []store.AppointmentMeasure{{Code: "20501", Units: 2, UnitPriceCents: 3150, UnitCopayCents: 315}}}},
		ActualGrossCents:      6300, ActualCopayUnitsCents: 630, FixedFeeCents: 1000, TotalCopayCents: 1630,
	}
	p := dtaProfile{Group: "22", Tariff: "00000", Kind: "03", Symptoms: "1010", Frequency: "3"}
	result := prepareDTA(b, p, now)
	if len(result.Segments) != 12 || result.Segments[6] != "EHE+22:00000+20501+2,00+31,50+20261228+3,15'" || result.Segments[9] != "BES+63,00+16,30+6,30+10,00'" || result.Segments[10] != "UNT+10+00001'" {
		t.Fatal(result)
	}
	if got := prepareDTA(b, p, now.AddDate(0, 5, 0)); len(got.Segments) > 0 {
		t.Fatal("obsolete TA")
	}
	p.Tariff = "00+'1"
	if got := prepareDTA(b, p, now); len(got.Segments) > 0 {
		t.Fatal("invalid field")
	}
	p.Tariff = "00000"
	b.CompletedAppointments[0].ChargeCents++
	if got := prepareDTA(b, p, now); len(got.Segments) > 0 {
		t.Fatal("inconsistent amounts")
	}
}
