package site

import "testing"

func TestThemeCSSGrammar(t *testing.T) {
	for _, s := range []string{"", "h1 { font-size: 3rem; }\nmain img { max-width: 70%; border-radius: 1rem; }", "nav a{color:#334455;padding:0 1em;text-align:center}"} {
		if !validCSS(s) {
			t.Errorf("valid CSS rejected: %q", s)
		}
	}
	for _, s := range []string{"@import 'https://example.org';", "body{color:#fff;background-image:url(/x)}", "body{color:#ffffff} body", `h1{color:\75rl(foo)}`, "main{padding:1rem} @media print{body{color:#000000}}", "body{font-size:2rem !important}", "p{font-size:2rem;broken}"} {
		if validCSS(s) {
			t.Errorf("unexpected CSS accepted: %q", s)
		}
	}
}
