package decode

import "testing"

// SanitizeString cleans a decoded string parameter for output. ASCII punctuation that would break
// the output formats is replaced; every other character, in any language, is kept as it is.
func TestSanitizeString(t *testing.T) {
	cases := []struct{ in, want string }{
		{"plain text", "plain text"},
		{"a,b|c\"d", "a_b;c'd"},
		{"line\r\nnext\ttab", "line[n]next[t]tab"},
		{"café", "café"},
		{"ECHERRY 🍒", "ECHERRY 🍒"},
		{"Zō Baby 象の赤ちゃん", "Zō Baby 象の赤ちゃん"},
		{"the DAO’s curator", "the DAO’s curator"},
		{"", ""},
	}
	for _, c := range cases {
		if got := SanitizeString(c.in); got != c.want {
			t.Errorf("SanitizeString(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
