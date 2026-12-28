package ledger

import (
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// -----------------------------------------------------------------
// settleGroup settles one asset's statements in one block in a single pass (#4192):
//   - claimed change (what the statements say moved) is compared with the real change (the
//     chain's balance at the end of the block less its balance at the start);
//   - for ETH, if they differ, each statement not yet worked out from traces is rebuilt from its
//     traces, and the claimed change is worked out again;
//   - the first statement starts where the asset's previous statement ended, with any gap
//     recorded as a beginning-balance correction (#4191), or at the chain's balance if the asset
//     has no earlier statement in this run;
//   - each later statement starts where the one before it ended;
//   - the last statement ends at the chain's balance; anything still unexplained is a null
//     transfer (today's check, unchanged) or an ending-balance correction on that statement.
//
// The group, not the transaction, is the unit, so every asset's first and last statements in the
// block are known for certain. This replaces the four one-statement-at-a-time cases, which judged
// first and last by the order of transfers within one transaction, whatever their asset.
func (r *Reconciler) settleGroup(key assetHolder, group []*pendingItem, balances map[balanceOptions]*base.Wei) error {
	bn := group[0].stmt.BlockNumber
	balOpts := balanceOptions{BlockNumber: bn, Asset: key.Asset, Holder: key.Holder}
	chainStart, chainEnd, err := r.getReconBalances(&balOpts, balances)
	if err != nil {
		return err
	}

	realChange := new(base.Wei).Sub(chainEnd, chainStart)
	claimed := groupChange(group)
	logger.TestLog(true, "Group:", key.Asset.Hex(), "block:", bn, "statements:", len(group),
		"claimed:", claimed.Text(10), "real:", realChange.Text(10))

	if claimed.Cmp(realChange) != 0 && group[0].stmt.IsEth() {
		if rebuilt, err := r.rebuildFromTraces(group); err != nil {
			return err
		} else if rebuilt {
			claimed = groupChange(group)
			logger.TestLog(true, "Group:", key.Asset.Hex(), "block:", bn, "claimed after traces:", claimed.Text(10))
		}
	}

	first := group[0].stmt
	if running, found := r.Running[key]; found && running.stmt != nil && running.stmt.BlockNumber != bn {
		r.recordGap(first, bn, &running.amt, chainStart)
	} else {
		first.BegBal = *chainStart
	}
	for i, it := range group {
		if i > 0 {
			it.stmt.BegBal = group[i-1].stmt.EndBal
		}
		it.stmt.EndBal = *it.stmt.EndBalCalc()
	}

	lastItem := group[len(group)-1]
	last := lastItem.stmt
	last.EndBal = *chainEnd
	if !last.Reconciled() {
		trans := lastItem.node.Data()
		if trans.Receipt != nil && last.IsNullTransfer(len(trans.Receipt.Logs), trans.To) {
			last.CorrectForNullTransfer()
		}
		if !last.Reconciled() {
			last.CorrectEndBalance()
		}
	}

	for _, it := range group {
		if it.ddos && it.stmt.CorrectingReasons != "" {
			// an attack transaction's traces were skipped (shanghai.csv), which is likely why
			// this needed correcting; TB_READ_DDOS traces it instead
			it.stmt.CorrectingReasons += "attackTracingOff,"
		}
	}

	r.Running[key] = runningBalance{
		amt:  *last.EndBalCalc(),
		stmt: last,
	}
	return nil
}

// -----------------------------------------------------------------
// groupChange is what the group's statements claim moved in the block: the sum of their net
// amounts, before any balance corrections are added.
func groupChange(group []*pendingItem) *base.Wei {
	sum := base.NewWei(0)
	for _, it := range group {
		sum = new(base.Wei).Add(sum, it.stmt.AmountNet())
	}
	return sum
}

// -----------------------------------------------------------------
// rebuildFromTraces replaces each ETH statement in the group that came from the top level of its
// transaction with one worked out from the transaction's traces, which also see ETH moved by
// internal calls (refunds, for example). It reports whether anything was rebuilt.
func (r *Reconciler) rebuildFromTraces(group []*pendingItem) (bool, error) {
	rebuilt := false
	for _, it := range group {
		if it.traced {
			continue
		}
		trans := it.node.Data()
		traces, _, err := r.Connection.GetTraces(rpc.TxTracesOf(trans, rpc.HideAttack))
		if err != nil {
			logger.TestLog(true, "Error getting traces:", err)
			return false, err
		}
		xfr, err := trans.TracesToTransfer(traces, r.Opts.AccountFor)
		if err != nil {
			logger.TestLog(true, "Error converting traces to transfer:", err)
			return false, err
		}
		stmt := xfr.ToStatement(trans, r.Opts.AsEther)
		stmt.Decimals = 18
		it.stmt = stmt
		it.traced = true
		it.ddos = len(traces) == 1 && types.IsDdosTrace(&traces[0])
		rebuilt = true
		logger.TestLog(true, "Rebuilt ETH statement from traces at", trans.BlockNumber, ".", trans.TransactionIndex)
	}
	return rebuilt, nil
}

// -----------------------------------------------------------------
// recordGap starts the first statement of a block where the asset's previous statement ended
// (begBal = prevBal). Any difference from the chain's balance at the start of the block is money
// that moved between blocks with no statement to explain it. It is recorded on this statement as a
// beginning-balance correction (begBalIn if money arrived, begBalOut if it left) instead of
// jumping to the chain's balance and leaving no trace (#4191).
func (r *Reconciler) recordGap(stmt *types.Statement, blockNumber base.Blknum, prevBal, chainStart *base.Wei) {
	stmt.BegBal = *prevBal
	if prevBal.Cmp(chainStart) == 0 {
		return
	}
	r.noteGap(stmt.Asset, blockNumber, prevBal, chainStart)
	gap := new(base.Wei).Sub(chainStart, prevBal)
	if gap.GreaterThan(base.ZeroWei) {
		stmt.CorrectBegBalIn = *new(base.Wei).Add(&stmt.CorrectBegBalIn, gap)
		stmt.CorrectingReasons += "begBalIn,"
	} else {
		stmt.CorrectBegBalOut = *new(base.Wei).Add(&stmt.CorrectBegBalOut, gap.Abs())
		stmt.CorrectingReasons += "begBalOut,"
	}
}
