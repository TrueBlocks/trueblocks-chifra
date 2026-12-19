package types

import (
	"strings"
	"testing"
)

// A contract's creation code is shortened unless --verbose is given, whatever the command.
// chifra transactions --traces passes traces=true to the printer, and that used to skip the
// shortening, so the full code was printed without --verbose.
func Test_TraceAction_InitShortenedUnlessVerbose(t *testing.T) {
	init := "0x" + strings.Repeat("60", 200)
	action := TraceAction{Init: init}

	for _, traces := range []bool{false, true} {
		extra := map[string]any{"traces": traces}

		got := action.Model("mainnet", "json", false, extra).Data["init"]
		if s, _ := got.(string); s == init || !strings.Contains(s, "...") {
			t.Errorf("traces=%v, not verbose: want shortened init, got %d characters", traces, len(s))
		}

		got = action.Model("mainnet", "json", true, extra).Data["init"]
		if s, _ := got.(string); s != init {
			t.Errorf("traces=%v, verbose: want the full init, got %q", traces, s)
		}
	}
}
