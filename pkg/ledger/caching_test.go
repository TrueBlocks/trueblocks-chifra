package ledger

import (
	"fmt"
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// A transaction read from the cache must leave the running balance as working it out fresh
// would, so the next statement in the same block starts where the cached one ended (#4200).
func TestCachedStatementsSetRunningBalance(t *testing.T) {
	r := tbReconciler()

	// Transaction 1 comes from the cache: it began at 100 and took in 50.
	cached := *tbStatement(1, 50, 0)
	cached.BegBal = *base.NewWei(100)
	cached.EndBal = *base.NewWei(150)
	r.runningFromCache([]types.Statement{cached})

	running, found := r.Running[tbKey()]
	if !found {
		t.Fatal("cached statement left no running balance")
	}
	wantWei(t, "running", running.Amount(), 150)
	if running.Block() != tbBlock {
		t.Errorf("running block = %d, want %d", running.Block(), tbBlock)
	}

	// Transaction 2, last in the same block, is worked out fresh and sends out 30. The chain had
	// 100 before the block and 120 after it, so it must start at 150 and need no correction.
	stmt := tbStatement(2, 0, 30)
	reconciled, err := r.trialBalance("traces", stmt, tbNode(2), true, tbBalances(100, 120))
	if err != nil {
		t.Fatal(err)
	}
	if !reconciled {
		t.Errorf("transaction 2 did not reconcile")
	}
	wantWei(t, "begBal", &stmt.BegBal, 150)
	wantWei(t, "endBal", &stmt.EndBal, 120)
	if stmt.CorrectingReasons != "" {
		t.Errorf("unexpected corrections: %s", stmt.CorrectingReasons)
	}
}

// Reading a statement from the cache makes the same gap check as working it out fresh: if the
// asset's previous block ended at 90 and this block starts at 100, the gap is noted.
func TestCachedStatementsNoteGapBetweenBlocks(t *testing.T) {
	r := tbReconciler()
	earlier := *tbStatement(1, 0, 0)
	earlier.BlockNumber = tbBlock - 5
	earlier.BegBal = *base.NewWei(90)
	earlier.EndBal = *base.NewWei(90)
	r.runningFromCache([]types.Statement{earlier})
	if r.lastReconNote != "" {
		t.Fatalf("unexpected note for the first statement: %s", r.lastReconNote)
	}

	later := *tbStatement(1, 10, 0)
	later.BegBal = *base.NewWei(100)
	later.EndBal = *base.NewWei(110)
	r.runningFromCache([]types.Statement{later})
	want := fmt.Sprint("Discrepancy detected for", tbAsset, "at block", tbBlock, "running:", "90", "chain:", "100")
	if r.lastReconNote != want {
		t.Errorf("note = %q, want %q", r.lastReconNote, want)
	}

	// No gap: the next block starts where this one ended.
	r.lastReconNote = ""
	next := *tbStatement(1, 0, 0)
	next.BlockNumber = tbBlock + 5
	next.BegBal = *base.NewWei(110)
	next.EndBal = *base.NewWei(110)
	r.runningFromCache([]types.Statement{next})
	if r.lastReconNote != "" {
		t.Errorf("unexpected note: %s", r.lastReconNote)
	}
}
