package namesPkg

import (
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

func TestNotes(t *testing.T) {
	tests := []struct {
		before string
		word   string
		after  string
	}{
		{"", "7702", "7702"},
		{"self-destructed", "7702", "self-destructed, 7702"},
		{"replaced by v2", "self-destructed", "replaced by v2, self-destructed"},
	}
	for _, tt := range tests {
		if got := addNote(tt.before, tt.word); got != tt.after {
			t.Errorf("addNote(%q, %q) = %q, want %q", tt.before, tt.word, got, tt.after)
		}
		if got := addNote(tt.after, tt.word); got != tt.after {
			t.Errorf("addNote(%q, %q) added the note twice: %q", tt.after, tt.word, got)
		}
		if got := removeNote(tt.after, tt.word); got != tt.before {
			t.Errorf("removeNote(%q, %q) = %q, want %q", tt.after, tt.word, got, tt.before)
		}
		if hasNote(tt.before, tt.word) || !hasNote(tt.after, tt.word) {
			t.Errorf("hasNote wrong for %q / %q", tt.before, tt.after)
		}
	}
	// A note is a whole comma-separated part, never part of a longer one
	if hasNote("not 7702 at all", "7702") {
		t.Error("hasNote matched part of a longer note")
	}
	if got := removeNote("not 7702 at all", "7702"); got != "not 7702 at all" {
		t.Errorf("removeNote changed notes without the word: %q", got)
	}
}

func TestClean7702RoundTrip(t *testing.T) {
	name := &types.Name{Name: "Alice (Gitcoin)", Tags: "90-Individuals:Other", Notes: "met at Devcon"}
	if !clean7702(name) || !name.IsContract || name.Notes != "met at Devcon, 7702" || name.Name != "Alice (Gitcoin)" || name.Tags != "90-Individuals:Other" {
		t.Fatalf("clean7702 gave %+v", name)
	}
	if clean7702(name) {
		t.Error("clean7702 changed an already marked row")
	}
	if !unmark7702(name) || name.IsContract || name.Notes != "met at Devcon" {
		t.Fatalf("unmark7702 gave %+v", name)
	}
	if unmark7702(name) {
		t.Error("unmark7702 changed a row without the note")
	}
}

func TestIsDelegationCode(t *testing.T) {
	pointer := append([]byte{0xef, 0x01, 0x00}, make([]byte, 20)...)
	if !rpc.IsDelegationCode(pointer) {
		t.Error("a 7702 pointer was not recognized")
	}
	if rpc.IsDelegationCode(pointer[:22]) || rpc.IsDelegationCode(nil) || rpc.IsDelegationCode(append(pointer, 0x00)) {
		t.Error("something other than a 7702 pointer was recognized")
	}
	contract := append([]byte{0x60, 0x80, 0x60}, make([]byte, 20)...)
	if rpc.IsDelegationCode(contract) {
		t.Error("ordinary contract code was recognized as a 7702 pointer")
	}
}
