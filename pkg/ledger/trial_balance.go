package ledger

import (
	"fmt"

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
//   - for a token, if they differ, the transfers whose amounts add up exactly to the difference
//     are null transfers (findNullTransfers, #4193): their amounts move to nullTransfer, and the
//     claimed change is worked out again;
//   - the first statement starts where the asset's previous statement ended, with any gap
//     recorded as a beginning-balance correction (#4191), or at the chain's balance if the asset
//     has no earlier statement in this run;
//   - each later statement starts where the one before it ended;
//   - the last statement ends at the chain's balance; anything still unexplained is an
//     ending-balance correction on that statement.
//
// A token whose balance can't be read at the start or the end of the block (rpc.ErrNoBalance)
// gets no statements in it: see skipUnreadable.
//
// The group, not the transaction, is the unit, so every asset's first and last statements in the
// block are known for certain. This replaces the four one-statement-at-a-time cases, which judged
// first and last by the order of transfers within one transaction, whatever their asset.
func (r *Reconciler) settleGroup(key assetHolder, group []*pendingItem, balances map[balanceOptions]*base.Wei) error {
	bn := group[0].stmt.BlockNumber
	balOpts := balanceOptions{BlockNumber: bn, Asset: key.Asset, Holder: key.Holder}
	if unreadable(key, bn, balances) {
		skipUnreadable(key, group)
		return nil
	}
	chainStart, chainEnd, err := r.getReconBalances(&balOpts, balances)
	if err != nil {
		return err
	}

	realChange := new(base.Wei).Sub(chainEnd, chainStart)
	claimed := groupChange(group)
	logger.TestLog(true, "Group:", key.Asset.Hex(), "block:", bn, "statements:", len(group),
		"claimed:", claimed.Text(10), "real:", realChange.Text(10))

	if claimed.Cmp(realChange) != 0 && group[0].stmt.IsEth() {
		if rebuilt, err := r.rebuildFromTraces(group, realChange); err != nil {
			return err
		} else if rebuilt {
			claimed = groupChange(group)
			logger.TestLog(true, "Group:", key.Asset.Hex(), "block:", bn, "claimed after traces:", claimed.Text(10))
		}
	} else if claimed.Cmp(realChange) != 0 {
		difference := new(base.Wei).Sub(claimed, realChange)
		if found := findNullTransfers(group, difference); found > 0 {
			claimed = groupChange(group)
			logger.TestLog(true, "Group:", key.Asset.Hex(), "block:", bn, "claimed after null transfers:", claimed.Text(10))
		}
	}

	first := group[0].stmt
	if running, found := r.Running[key]; found && running.stmt != nil && running.stmt.BlockNumber != bn {
		if r.recordGap(first, bn, &running.amt, chainStart) {
			group[0].gapFrom = running.stmt.BlockNumber
		}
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
		last.CorrectEndBalance()
	}

	for _, it := range group {
		if it.ddos && it.stmt.CorrectingReasons != "" {
			// an attack transaction's traces were skipped (shanghai.csv), which is likely why
			// this needed correcting; TB_READ_DDOS traces it instead
			it.stmt.CorrectingReasons += "attackTracingOff,"
		}
		if it.probe {
			markUnreadEvent(it.stmt)
		}
	}

	r.Running[key] = runningBalance{
		amt:  *last.EndBalCalc(),
		stmt: last,
	}
	if last.IsEth() {
		r.ethEnd = &ethMark{block: bn, amt: *chainEnd}
	}
	return nil
}

// -----------------------------------------------------------------
// skipUnreadable drops a group whose token gave no balance at the start or the end of the block
// (balanceAt returned nil for rpc.ErrNoBalance: its balanceOf failed, as for the fake-transfer
// spam contracts that emit Transfer events but keep no balances). With no balance there is nothing
// to settle against, and any statement would have to make one up: starting at 0 turns a fake
// outgoing transfer into a negative balance. So the asset gets no statements in this block, and
// its running balance is left as it was: if it reads again in a later block, any difference shows
// there as a beginning-balance gap (#4240). The read was warned about on stderr when it failed.
//
// unreadable says whether a group is dropped this way: the balance gathered for the start (block
// bn-1) or the end (bn) of the block is there but nil. It is asked before the block is settled
// too, so that a dropped asset never keeps a block from the cache (hasFirstInRun).
func unreadable(key assetHolder, bn base.Blknum, balances map[balanceOptions]*base.Wei) bool {
	at := func(b base.Blknum) bool {
		bal, found := balances[balanceOptions{Asset: key.Asset, Holder: key.Holder, BlockNumber: b}]
		return found && bal == nil
	}
	return at(bn) || (bn > 0 && at(bn-1))
}

func skipUnreadable(key assetHolder, group []*pendingItem) {
	logger.TestLog(true, "Group:", key.Asset.Hex(), "block:", group[0].stmt.BlockNumber, "statements:", len(group),
		"skipped: the token gives no balance")
	for _, it := range group {
		it.skip = true
	}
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
// rebuildFromTraces rebuilds the group's ETH statements that came from the top level of their
// transactions from the transactions' traces, which also see ETH moved by internal calls (refunds,
// for example). It goes one statement at a time, in order, and stops as soon as the group's claimed
// change equals the real one. It reports whether anything was rebuilt. In a normal export
// settleEth has already done this for the whole block; this covers the cases settleEth skips.
func (r *Reconciler) rebuildFromTraces(group []*pendingItem, realChange *base.Wei) (bool, error) {
	rebuilt := false
	for _, it := range group {
		if it.traced {
			continue
		}
		stmt, _, ddos, err := r.traceStatement(it.node)
		if err != nil {
			return rebuilt, err
		}
		it.stmt, it.traced, it.ddos = stmt, true, ddos
		rebuilt = true
		trans := it.node.Data()
		logger.TestLog(true, "Rebuilt ETH statement from traces at", trans.BlockNumber, ".", trans.TransactionIndex)
		if groupChange(group).Cmp(realChange) == 0 {
			break
		}
	}
	return rebuilt, nil
}

// -----------------------------------------------------------------
// traceStatement works out a transaction's ETH statement from its traces. It also says whether
// any ETH moved for the account (material) and whether the traces were an attack transaction's
// placeholder (shanghai.csv).
func (r *Reconciler) traceStatement(node *types.AppNode[types.Transaction]) (*types.Statement, bool, bool, error) {
	trans := node.Data()
	if countReads() {
		logger.Info(fmt.Sprintf("ledger: trace fetch at %d.%d", trans.BlockNumber, trans.TransactionIndex))
	}
	traces, _, err := r.Connection.GetTraces(rpc.TxTracesOf(trans, rpc.HideAttack))
	if err != nil {
		logger.TestLog(true, "Error getting traces:", err)
		return nil, false, false, fmt.Errorf("reading traces: %w", err)
	}
	xfr, err := trans.TracesToTransfer(traces, r.Opts.AccountFor)
	if err != nil {
		logger.TestLog(true, "Error converting traces to transfer:", err)
		return nil, false, false, err
	}
	stmt := xfr.ToStatement(trans, r.Opts.AsEther)
	stmt.Decimals = 18
	ddos := len(traces) == 1 && types.IsDdosTrace(&traces[0])
	return stmt, xfr.IsMaterial(), ddos, nil
}

// -----------------------------------------------------------------
// recordGap starts the first statement of a block where the asset's previous statement ended
// (begBal = prevBal). Any difference from the chain's balance at the start of the block is money
// that moved between blocks with no statement to explain it. It is recorded on this statement as a
// beginning-balance correction (begBalIn if money arrived, begBalOut if it left) instead of
// jumping to the chain's balance and leaving no trace (#4191).
//
// It reports whether there was a gap.
func (r *Reconciler) recordGap(stmt *types.Statement, blockNumber base.Blknum, prevBal, chainStart *base.Wei) bool {
	stmt.BegBal = *prevBal
	if prevBal.Cmp(chainStart) == 0 {
		return false
	}
	// noted later, with the block's other notes, in the order the statements were made (noteGapMade)
	gap := new(base.Wei).Sub(chainStart, prevBal)
	if gap.GreaterThan(base.ZeroWei) {
		stmt.CorrectBegBalIn = *new(base.Wei).Add(&stmt.CorrectBegBalIn, gap)
		stmt.CorrectingReasons += "begBalIn,"
	} else {
		stmt.CorrectBegBalOut = *new(base.Wei).Add(&stmt.CorrectBegBalOut, gap.Abs())
		stmt.CorrectingReasons += "begBalOut,"
	}
	return true
}

// -----------------------------------------------------------------
// markUnreadEvent finishes a probe's statement (#4249). A probe claims nothing, so if the token's
// balance moved in the block, the move is its ending-balance correction: the event that fired the
// probe moved it, and chifra doesn't read that event. The statement says so (unreadEvent), and it
// is shown as coming from the token (money in) or going to it (money out). If nothing moved, the
// statement is not material and is dropped like any other.
func markUnreadEvent(stmt *types.Statement) {
	in, out := !stmt.CorrectEndBalIn.IsZero(), !stmt.CorrectEndBalOut.IsZero()
	if !in && !out {
		return
	}
	stmt.CorrectingReasons += "unreadEvent,"
	if in {
		stmt.Sender, stmt.Recipient = stmt.Asset, stmt.AccountedFor
	} else {
		stmt.Sender, stmt.Recipient = stmt.AccountedFor, stmt.Asset
	}
}
