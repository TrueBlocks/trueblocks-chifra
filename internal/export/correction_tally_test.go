package exportPkg

import (
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

func TestCorrectionTally(t *testing.T) {
	addr := base.HexToAddress("0xf503017d7baf7fbc0fff7492b751025c6a78179b")

	var empty correctionTally
	if got, want := empty.summary(addr), "0xf503017d7baf7fbc0fff7492b751025c6a78179b: 0 statements, 0 with corrections"; got != want {
		t.Errorf("empty: got %q, want %q", got, want)
	}

	var tally correctionTally
	for _, reasons := range []string{
		"",
		"begBalIn,",
		"begBalOut,",
		"endBalOut,",
		"begBalIn,endBalIn,",
		"nullTransfer,",
		"",
	} {
		tally.add(&types.Statement{CorrectingReasons: reasons})
	}
	want := "0xf503017d7baf7fbc0fff7492b751025c6a78179b: 7 statements, 5 with corrections (begBal: 3, endBal: 2, nullTransfer: 1)"
	if got := tally.summary(addr); got != want {
		t.Errorf("got %q, want %q", got, want)
	}

	// two reasons of the same kind on one statement count that kind once
	var same correctionTally
	same.add(&types.Statement{CorrectingReasons: "begBalIn,begBalOut,"})
	want = "0xf503017d7baf7fbc0fff7492b751025c6a78179b: 1 statements, 1 with corrections (begBal: 1)"
	if got := same.summary(addr); got != want {
		t.Errorf("same kind: got %q, want %q", got, want)
	}
}
