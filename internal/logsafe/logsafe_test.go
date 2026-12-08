package logsafe

import (
	"strings"
	"testing"
)

func TestValue(t *testing.T) {
	if got, want := Value("normaler Wert"), "normaler Wert"; got != want {
		t.Errorf("Value = %q", got)
	}
	// Steuerzeichen (Zeilenumbruch, Tab, ESC) verschwinden.
	if got, want := Value("a\nb\tc\x1bd\x7f"), "abcd"; got != want {
		t.Errorf("Value = %q, want %q", got, want)
	}
	long := strings.Repeat("ä", MaxValue+10)
	got := Value(long)
	if len([]rune(got)) != MaxValue+1 || !strings.HasSuffix(got, "…") {
		t.Errorf("Value kürzt nicht: %d Zeichen", len([]rune(got)))
	}
	vals := Values([]string{"a\nb", "c"})
	if vals[0] != "ab" || vals[1] != "c" {
		t.Errorf("Values = %q", vals)
	}
}
