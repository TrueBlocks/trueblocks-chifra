package decode

import (
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
)

// Text with control codes or UTF-8 in it, as found on chain. The DarkDAO note (transaction 0xa152016a…,
// tested as getTrans_message) was written by software that put each curly apostrophe (U+2019)
// into the otherwise one-byte text as two bytes, 0x20 0x19. Before the fix, the 0x19 came through
// as a raw control code (shown in JSON as \u0019).
func TestArticulateString_ControlCodes(t *testing.T) {
	tests := []struct {
		name        string
		text        string
		wantResult  string
		wantSuccess bool
	}{
		{"DarkDAO apostrophe", "the DAO \x19s curator", "the DAO\u2019s curator", true},
		{"curly double quotes and a dash", "he said \x1cyes \x1d \x14 twice", "he said\u201cyes\u201d\u2014 twice", true},
		{"control code with no space before it", "a\x1fb", "", false},
		{"low control code", "a\x05b", "", false},
		{"control code at the end, after a space", "ab \x05", "", false},
		{"a dash alone counts as printable", " \x15 ", "\u2015 ", true},
		{"only spaces", "    ", "", false},
		{"Windows line ending", "line1\r\nline2", "line1[n]line2", true},
		{"a four-byte code is not text", "\x12\x34\x56\x78", "", false},
		{"a zero is not text", "ab\x00cd", "", false},
		{"a lone byte above 0x7e (not UTF-8) is not text", "caf\xe9", "", false},
		{"UTF-8 accent", "café", "café", true},
		{"UTF-8 emoji", "ECHERRY 🍒", "ECHERRY 🍒", true},
		{"UTF-8 other scripts", "Zō Baby 象の赤ちゃん", "Zō Baby 象の赤ちゃん", true},
		{"emoji joined by an invisible joiner", "👨\u200d👩\u200d👧", "👨\u200d👩\u200d👧", true},
		{"an invisible joiner alone is not text", "\u200d", "", false},
		{"UTF-8 control code (U+0085) is not text", "a\u0085b", "", false},
		{"a cut-off UTF-8 character is not text", "ab\xe8\xb1", "", false},
		{"the UTF-8 replacement character is not text", "a\ufffdb", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotResult, gotSuccess := ArticulateString("0x" + base.Bytes2Hex([]byte(tt.text)))
			if gotResult != tt.wantResult || gotSuccess != tt.wantSuccess {
				t.Errorf("got %q, %v; want %q, %v", gotResult, gotSuccess, tt.wantResult, tt.wantSuccess)
			}
		})
	}
}
