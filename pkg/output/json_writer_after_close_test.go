package output

import (
	"bytes"
	"testing"
)

// TestJsonWriter_AfterClose checks that a queued function runs after the closing bracket and its
// newline, in the order queued, and only once even if Close is called again.
func TestJsonWriter_AfterClose(t *testing.T) {
	buf := new(bytes.Buffer)
	w := NewDefaultJsonWriter(buf, true)
	w.DefaultField.Key = "data"
	_, _ = w.WriteCompoundItem("", map[string]string{"a": "1"})
	w.AfterClose(func() { buf.WriteString("first\n") })
	w.AfterClose(func() { buf.WriteString("second\n") })

	if got := buf.String(); bytes.Contains([]byte(got), []byte("first")) {
		t.Fatalf("ran before Close: %q", got)
	}
	_ = w.Close()
	got := buf.String()
	want := "}\nfirst\nsecond\n"
	if len(got) < len(want) || got[len(got)-len(want):] != want {
		t.Fatalf("queued lines not after the closing bracket: %q", got)
	}

	before := buf.Len()
	w.runAfterClose()
	if buf.Len() != before {
		t.Fatalf("ran twice: %q", buf.String())
	}
}
