package names

import (
	"strings"
	"unicode"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// isSpaceLike reports whether r is whitespace in the broad sense: anything Unicode calls a space
// (tabs, line breaks, no-break, thin and hair spaces) and the zero-width characters that show
// nothing at all. Look-alike names use these to pass for real ones.
func isSpaceLike(r rune) bool {
	switch r {
	case '\u200B', '\u200C', '\u200D', '\u2060', '\uFEFF', '\u180E':
		return true
	}
	return unicode.IsSpace(r)
}

// TrimSpaceLike removes space-like characters from both ends of s.
func TrimSpaceLike(s string) string {
	return strings.TrimFunc(s, isSpaceLike)
}

// TrimFields trims every string field of a name and reports whether any of them changed (#4164).
func TrimFields(name *types.Name) (modified bool) {
	for _, field := range []*string{&name.Tags, &name.Name, &name.Symbol, &name.Source, &name.Notes} {
		if trimmed := TrimSpaceLike(*field); trimmed != *field {
			*field = trimmed
			modified = true
		}
	}
	return
}
