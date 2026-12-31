package ledger

import (
	"fmt"
	"os"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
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

	if os.Getenv("TEST_MODE") == "true" {
		logger.TestLog(true, a...)
		return
	}
	logger.Warn(a...)
}

// noteGap reports a gap between blocks: the running balance carried over from the asset's
// previous block does not match the chain's balance at the start of this block. The same
// note is made whether the statement was worked out fresh or read from the cache.
func (r *Reconciler) noteGap(asset base.Address, blockNumber base.Blknum, running, chain *base.Wei) {
	r.reconLog("Discrepancy detected for", asset, "at block", blockNumber,
		"running:", running.Text(10), "chain:", chain.Text(10))
}
