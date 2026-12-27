package ledger

import (
	"fmt"
	"os"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
)

// reconLog reports something the reconciliation noticed, such as a gap between blocks.
// Under test (TEST_MODE) it goes to the test log, as before. Otherwise it is shown as a
// warning only when TB_RECON_LOG=true, so these notes can be seen, and kept, in normal runs.
// A note that repeats the one just before it is dropped: a failed first try and the try that
// follows it would otherwise report the same gap twice. (TB_RECON_LOG is removed in #4202.)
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
	if os.Getenv("TB_RECON_LOG") == "true" {
		logger.Warn(a...)
	}
}

// noteGap reports a gap between blocks: the running balance carried over from the asset's
// previous block does not match the chain's balance at the start of this block. The same
// note is made whether the statement was worked out fresh or read from the cache.
func (r *Reconciler) noteGap(asset base.Address, blockNumber base.Blknum, running, chain *base.Wei) {
	r.reconLog("Discrepancy detected for", asset, "at block", blockNumber,
		"running:", running.Text(10), "chain:", chain.Text(10))
}
