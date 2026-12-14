package config

import "testing"

func TestOptionalSitePort(t *testing.T) {
	t.Setenv("PHYSIOBASE_PORT", "8888")
	for _, tc := range []struct {
		raw   string
		want  int
		valid bool
	}{
		{"", 0, true}, {"8081", 8081, true}, {"8888", 0, false}, {"0", 0, false}, {"65536", 0, false}, {"invalid", 0, false},
	} {
		t.Setenv("PHYSIOBASE_SITE_PORT", tc.raw)
		c, err := Load()
		if (err == nil) != tc.valid || (err == nil && c.SitePort != tc.want) {
			t.Errorf("site port %q: config=%v err=%v", tc.raw, c, err)
		}
	}
}

func TestSiteStatsOption(t *testing.T) {
	t.Setenv("PHYSIOBASE_PORT", "8888")
	for _, tc := range []struct {
		raw   string
		want  bool
		valid bool
	}{
		{"", false, true}, {"off", false, true}, {"on", true, true}, {"false", false, true}, {"invalid", false, false},
	} {
		t.Setenv("PHYSIOBASE_SITE_STATS", tc.raw)
		c, err := Load()
		if (err == nil) != tc.valid || (err == nil && c.SiteStats != tc.want) {
			t.Errorf("site stats %q: config=%v err=%v", tc.raw, c, err)
		}
	}
}
