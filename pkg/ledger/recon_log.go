package ledger

import (
	"fmt"
	"os"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// reconLog reports something the reconciliation noticed, such as a gap between blocks. Under test
// (TEST_MODE) it goes to the test log; otherwise it is shown as a warning, one line per note (the
// export also ends with a count of the corrected statements, #4203). A note that repeats the one
// just before it is dropped: a failed first try and the try that follows it would otherwise report
// the same gap twice.
func (r *Reconciler) reconLog(a ...interface{}) {
	msg := fmt.Sprint(a...)
	if msg == r.lastReconNote {
		return
	}
	r.lastReconNote = msg
	if r.keptNotes != nil {
		*r.keptNotes = append(*r.keptNotes, msg)
	}

	if os.Getenv("TEST_MODE") == "true" {
		logger.TestLog(true, a...)
		return
	}
	logger.Warn(a...)
}

// noteGap reports a gap between blocks: the running balance carried over from the asset's
// previous block (from) does not match the chain's balance at the start of this block. The same
// note is made whether the statement was worked out fresh or read from the cache, and it is
// followed by where the balance changed and why (locateGap, #4249).
//
// A gap that repeats the last one noted is dropped, located lines and all: a failed first try and
// the try that follows it would otherwise report it twice.
func (r *Reconciler) noteGap(asset base.Address, blockNumber base.Blknum, running, chain *base.Wei, from base.Blknum) {
	msg := fmt.Sprint("Discrepancy detected for", asset, "at block", blockNumber,
		"running:", running.Text(10), "chain:", chain.Text(10))
	if msg == r.lastGapNote {
		return
	}
	r.lastGapNote = msg
	r.reconLog("Discrepancy detected for", asset, "at block", blockNumber,
		"running:", running.Text(10), "chain:", chain.Text(10))
	r.locateGap(asset, blockNumber, from)
}

// noteGapMade reports the gap recordGap recorded on a statement worked out fresh, from the
// finished statement: it began at the running balance (begBal) and the chain's balance at the
// start of the block is begBal plus the beginning-balance correction. It is noted here, in the
// order the statements were made, not as each asset is settled, so that a block's notes come out
// in the same order as for statements read from the cache (#4250). A statement read from the
// cache is checked against the running balance instead (runningFromCache). from is the block of
// the asset's previous statement (pendingItem.gapFrom).
func (r *Reconciler) noteGapMade(stmt *types.Statement, from base.Blknum) {
	if stmt.CorrectBegBalIn.IsZero() && stmt.CorrectBegBalOut.IsZero() {
		return
	}
	r.noteGap(stmt.Asset, stmt.BlockNumber, &stmt.BegBal, stmt.BegBalOnChain(), from)
}

// noteStaleCache reports a statement read from the cache that was worked out on a different
// history: it began at a running balance other than the one the asset has now (#4215). Its
// corrections may be wrong; the block is still read, as every cached block is, and decaching
// the account works it out again.
func (r *Reconciler) noteStaleCache(stmt *types.Statement, running *base.Wei) {
	r.reconLog("Cached statement for", stmt.Asset, "at block", stmt.BlockNumber,
		"was worked out from another balance; cached:", stmt.BegBal.Text(10), "running:", running.Text(10))
}

// noteEndCorrection reports an end-of-block correction (#4250): the block's events leave the
// balance at X, but the chain's balance at the end of the block is Y. Only the last statement of
// an asset's block carries one. It is worked out from the finished statement, whose calculated
// ending balance already includes the correction, so X is taken back out of it. The same note is
// made whether the statement was worked out fresh or read from the cache, and in the same order:
// the order the statements were made.
func (r *Reconciler) noteEndCorrection(stmt *types.Statement) {
	if stmt.CorrectEndBalIn.IsZero() && stmt.CorrectEndBalOut.IsZero() {
		return
	}
	events := new(base.Wei).Add(&stmt.EndBal, &stmt.CorrectEndBalOut)
	events = new(base.Wei).Sub(events, &stmt.CorrectEndBalIn)
	r.reconLog("End-of-block correction for", stmt.Asset, "at block", stmt.BlockNumber,
		"events:", events.Text(10), "chain:", stmt.EndBal.Text(10))
}
