package namesPkg

import (
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

func TestMarker7702(t *testing.T) {
	tests := []struct {
		plain  string
		marked string
	}{
		{"", "(7702)"},
		{"Alice", "Alice (7702)"},
		{"Alice (Gitcoin)", "Alice (Gitcoin, 7702)"},
	}
	for _, tt := range tests {
		if got := addMarker7702(tt.plain); got != tt.marked {
			t.Errorf("addMarker7702(%q) = %q, want %q", tt.plain, got, tt.marked)
		}
		if got := addMarker7702(tt.marked); got != tt.marked {
			t.Errorf("addMarker7702(%q) added the marker twice: %q", tt.marked, got)
		}
		if got := removeMarker7702(tt.marked); got != tt.plain {
			t.Errorf("removeMarker7702(%q) = %q, want %q", tt.marked, got, tt.plain)
		}
		if hasMarker7702(tt.plain) || !hasMarker7702(tt.marked) {
			t.Errorf("hasMarker7702 wrong for %q / %q", tt.plain, tt.marked)
		}
	}
}

func TestClean7702RoundTrip(t *testing.T) {
	name := &types.Name{Name: "Alice (Gitcoin)", Tags: "90-Individuals:Other"}
	if !clean7702(name) || !name.IsContract || name.Name != "Alice (Gitcoin, 7702)" || name.Tags != "90-Individuals:Other" {
		t.Fatalf("clean7702 gave %+v", name)
	}
	if clean7702(name) {
		t.Error("clean7702 changed an already marked row")
	}
	if !unmark7702(name) || name.IsContract || name.Name != "Alice (Gitcoin)" {
		t.Fatalf("unmark7702 gave %+v", name)
	}
	if unmark7702(name) {
		t.Error("unmark7702 changed a row without the marker")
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
