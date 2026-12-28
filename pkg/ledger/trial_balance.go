package ledger

import (
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/pricing"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// -----------------------------------------------------------------
func (r *Reconciler) trialBalance(reason string, stmt *types.Statement, node *types.AppNode[types.Transaction], correct bool, balances map[balanceOptions]*base.Wei) (bool, error) {
	trans := node.Data()
	key := newAssetHolderKey(stmt.Asset, stmt.AccountedFor)
	running, found := r.Running[key]
	isFirstInBlock := !found || running.stmt == nil || running.stmt.BlockNumber != trans.BlockNumber
	isLastInBlock := node.IsLastInBlock()

	if reason == "token" {
		if !stmt.BegSentinel {
			isFirstInBlock = false
		}
		if !stmt.EndSentinel {
			isLastInBlock = false
		}
	}

	switch {
	case isFirstInBlock && isLastInBlock:
		return r.case1FirstLast(key, reason, stmt, node, correct, balances)

	case !isFirstInBlock && !isLastInBlock:
		return r.case2MidMid(key, reason, stmt, node, balances)

	case isFirstInBlock && !isLastInBlock:
		return r.case3FirstMid(key, reason, stmt, node, correct, balances)

	case !isFirstInBlock && isLastInBlock:
		return r.case4MidLast(key, reason, stmt, node, correct, balances)

	default:
		logger.ShouldNotHappen("unhandled case")
	}
	return false, nil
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

// -----------------------------------------------------------------
func (r *Reconciler) case1FirstLast(key assetHolder, reason string, stmt *types.Statement, node *types.AppNode[types.Transaction], correct bool, balances map[balanceOptions]*base.Wei) (bool, error) {
	trans := node.Data()
	logger.TestLog(true, "XXX =============[ "+reason+" ]======================")
	logger.TestLog(true, "XXX Case 1: Only statement in block")
	logger.TestLog(true, "XXX Block:", trans.BlockNumber, "Tx:", trans.TransactionIndex, "Asset:", stmt.Asset.Hex())
	logger.TestLog(true, "XXX FirstInBlock: true, LastInBlock: true")
	logger.TestLog(true, "XXX ================================================")

	balOpts := balanceOptions{
		BlockNumber: trans.BlockNumber,
		Asset:       stmt.Asset,
		Holder:      stmt.AccountedFor,
	}
	if b, e, err := r.getReconBalances(&balOpts, balances); err != nil {
		return false, err
	} else {
		stmt.BegBal = *b
		stmt.EndBal = *e
	}

	running, found := r.Running[key]
	if found && running.stmt.BlockNumber != trans.BlockNumber {
		chainStart := stmt.BegBal
		r.recordGap(stmt, trans.BlockNumber, &running.amt, &chainStart)
	}

	stmt.PrevBal = stmt.BegBal
	newEndBal := stmt.EndBalCalc()

	reconciled := newEndBal.Cmp(&stmt.EndBal) == 0
	if !reconciled && correct {
		if trans.Receipt != nil && stmt.IsNullTransfer(len(trans.Receipt.Logs), trans.To) {
			stmt.CorrectForNullTransfer()
		}
		if !stmt.Reconciled() {
			stmt.CorrectBeginBalance()
			stmt.CorrectEndBalance()
		}
		reconciled = stmt.EndBalCalc().Cmp(&stmt.EndBal) == 0
	}

	// Recorded after any correction, as the other cases do, so it is what a later read of this
	// statement from the cache restores (runningFromCache), and a gap reported at the asset's next
	// block is a gap between blocks, not a leftover from inside this one.
	r.Running[key] = runningBalance{
		amt:  *stmt.EndBalCalc(),
		stmt: stmt,
	}

	stmt.SpotPrice, stmt.PriceSource, _ = pricing.PriceUsd(r.Connection, stmt)
	if r.ShowDebugging {
		stmt.DebugStatement(node)
	}
	return reconciled, nil
}

// -----------------------------------------------------------------
func (r *Reconciler) case2MidMid(key assetHolder, reason string, stmt *types.Statement, node *types.AppNode[types.Transaction], balances map[balanceOptions]*base.Wei) (bool, error) {
	_ = balances
	trans := node.Data()
	logger.TestLog(true, "XXX =============[ "+reason+" ]======================")
	logger.TestLog(true, "XXX Case 2: Middle statement in block")
	logger.TestLog(true, "XXX Block:", trans.BlockNumber, "Tx:", trans.TransactionIndex, "Asset:", stmt.Asset.Hex())
	logger.TestLog(true, "XXX FirstInBlock: false, LastInBlock: false")
	logger.TestLog(true, "XXX ================================================")

	running := r.Running[key]
	stmt.BegBal = running.amt
	stmt.PrevBal = stmt.BegBal
	newEndBal := stmt.EndBalCalc()
	stmt.EndBal = *newEndBal
	r.Running[key] = runningBalance{
		amt:  *newEndBal,
		stmt: stmt,
	}

	stmt.SpotPrice, stmt.PriceSource, _ = pricing.PriceUsd(r.Connection, stmt)
	if r.ShowDebugging {
		stmt.DebugStatement(node)
	}

	return true, nil
}

// -----------------------------------------------------------------
func (r *Reconciler) case3FirstMid(key assetHolder, reason string, stmt *types.Statement, node *types.AppNode[types.Transaction], correct bool, balances map[balanceOptions]*base.Wei) (bool, error) {
	_ = correct
	trans := node.Data()
	logger.TestLog(true, "XXX =============[ "+reason+" ]======================")
	logger.TestLog(true, "XXX Case 3: First statement in block with more")
	logger.TestLog(true, "XXX Block:", trans.BlockNumber, "Tx:", trans.TransactionIndex, "Asset:", stmt.Asset.Hex())
	logger.TestLog(true, "XXX FirstInBlock: true, LastInBlock: false")
	logger.TestLog(true, "XXX ================================================")

	running, found := r.Running[key]
	if found && running.stmt.BlockNumber == trans.BlockNumber {
		stmt.BegBal = running.amt
	} else {
		balOpts := balanceOptions{
			BlockNumber: trans.BlockNumber,
			Asset:       stmt.Asset,
			Holder:      stmt.AccountedFor,
		}
		if b, _, err := r.getReconBalances(&balOpts, balances); err != nil {
			return false, err
		} else {
			stmt.BegBal = *b
		}
		if found {
			chainStart := stmt.BegBal
			r.recordGap(stmt, trans.BlockNumber, &running.amt, &chainStart)
		}
	}

	stmt.PrevBal = stmt.BegBal
	newEndBal := stmt.EndBalCalc()
	stmt.EndBal = *newEndBal
	r.Running[key] = runningBalance{
		amt:  *newEndBal,
		stmt: stmt,
	}

	stmt.SpotPrice, stmt.PriceSource, _ = pricing.PriceUsd(r.Connection, stmt)
	if r.ShowDebugging {
		stmt.DebugStatement(node)
	}

	return true, nil
}

// -----------------------------------------------------------------
func (r *Reconciler) case4MidLast(key assetHolder, reason string, stmt *types.Statement, node *types.AppNode[types.Transaction], correct bool, balances map[balanceOptions]*base.Wei) (bool, error) {
	_ = reason
	trans := node.Data()
	logger.TestLog(true, "XXX =============[ "+reason+" ]======================")
	logger.TestLog(true, "XXX Case 4: Last statement in block with prior")
	logger.TestLog(true, "XXX Block:", trans.BlockNumber, "Tx:", trans.TransactionIndex, "Asset:", stmt.Asset.Hex())
	logger.TestLog(true, "XXX FirstInBlock: false, LastInBlock: true")
	logger.TestLog(true, "XXX ================================================")

	running := r.Running[key]
	stmt.BegBal = running.amt
	stmt.PrevBal = stmt.BegBal
	newEndBal := stmt.EndBalCalc()

	var blockchainEndBal base.Wei
	balOpts := balanceOptions{
		BlockNumber: trans.BlockNumber,
		Asset:       stmt.Asset,
		Holder:      stmt.AccountedFor,
	}
	if _, e, err := r.getReconBalances(&balOpts, balances); err != nil {
		return false, err
	} else {
		blockchainEndBal = *e
	}

	// This is the last statement in the block, so its ending balance is the chain's balance at the
	// end of the block. Using the calculated balance instead would make the statement agree with
	// itself, so a gap would be reported as reconciled and never corrected (see #4045).
	stmt.EndBal = blockchainEndBal

	reconciled := newEndBal.Cmp(&blockchainEndBal) == 0
	if !reconciled && correct {
		if trans.Receipt != nil && stmt.IsNullTransfer(len(trans.Receipt.Logs), trans.To) {
			stmt.CorrectForNullTransfer()
		}
		if !stmt.Reconciled() {
			stmt.CorrectBeginBalance()
			stmt.CorrectEndBalance()
		}
		reconciled = stmt.EndBalCalc().Cmp(&blockchainEndBal) == 0
	}

	r.Running[key] = runningBalance{
		amt:  *stmt.EndBalCalc(),
		stmt: stmt,
	}

	stmt.SpotPrice, stmt.PriceSource, _ = pricing.PriceUsd(r.Connection, stmt)
	if r.ShowDebugging {
		stmt.DebugStatement(node)
	}

	return reconciled, nil
}
