package types

import (
	"strings"
	"testing"
)

func Test_FormatExtraBytes(t *testing.T) {
	padded := append([]byte("hello"), make([]byte, 27)...)
	long := make([]byte, 100)
	long[0], long[99] = 1, 2
	cases := []struct {
		name    string
		extra   []byte
		verbose bool
		want    string
	}{
		{"text padded with zeros", padded, false, "hello"},
		{"text with a newline and a comma", []byte("a\nb,c"), false, "a[n]b_c"},
		{"zero in the middle is not text", []byte("ab\x00cd"), false, "0x616200" + "6364"},
		{"only zeros", make([]byte, 4), false, "0x00000000"},
		{"short binary", []byte{1, 2, 3}, false, "0x010203"},
		{"long binary shortened", long, false, "0x0100000000000...000000000000002"},
		{"long binary in full when verbose", long, true, "0x01" + strings.Repeat("00", 98) + "02"},
	}
	for _, c := range cases {
		if got := formatExtraBytes(c.extra, c.verbose); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func Test_ExtraBytesPrinted(t *testing.T) {
	f := &Function{Name: "transfer"}
	f.SetExtraBytes([]byte("note"))
	f.SetExtraOutputBytes([]byte{0xff})
	model := map[string]any{}
	addExtraBytes(model, f, false)
	if model["extraBytes"] != "note" || model["extraOutputBytes"] != "0xff" {
		t.Errorf("got %v", model)
	}
	empty := map[string]any{}
	addExtraBytes(empty, &Function{}, false)
	if len(empty) != 0 {
		t.Errorf("a definition that fits exactly prints no extra bytes, got %v", empty)
	}
}
