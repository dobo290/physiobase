package site

import "testing"

func TestThemeCSSGrammar(t *testing.T) {
	for _, s := range []string{
		"",
		"h1 { font-size: 3rem; }",
		"main img { max-width: 70%; border-radius: 1rem; box-shadow: 0 8px 24px #17373233; }",
		"body { background: linear-gradient(135deg, #eef6f4, #fafcfb); }",
		"nav a { color: #334455; padding: .25rem .5rem; } main > h2::before { content: '— '; }",
		".page-head { text-transform: uppercase; letter-spacing: .08em; }",
	} {
		if !validCSS(s) {
			t.Errorf("valid CSS rejected: %q", s)
		}
	}
	for _, s := range []string{
		"@import 'https://example.org';",
		"@media print { body { color: #000000; } }",
		"body { background-image: url(/x); }",
		"body { background-image: image-set('https://example.org/x.png'); }",
		"h1 { color: \\75rl(foo); }",
		"body { color: red; } body { }",
		"body { font-size: 2rem; broken }",
		"body { color: <script>; }",
		"body { } ",
	} {
		if validCSS(s) {
			t.Errorf("unexpected CSS accepted: %q", s)
		}
	}
}
