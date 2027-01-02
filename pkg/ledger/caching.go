package ledger

import (
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/walk"
)

// -----------------------------------------------------------------
// statementsFromCache reads the account's statements for one block (#4194). The block's file
// holds every asset's statements for every one of the account's transactions in the block, in
// the order they were made.
func (r *Reconciler) statementsFromCache(bn base.Blknum) ([]types.Statement, bool) {
	if r.Connection.Store == nil {
		// ReadFromCache reports success without a store; that is not a cached block
		return nil, false
	}
	sg := &types.StatementGroup{
		Holder:      r.Opts.AccountFor,
		BlockNumber: bn,
	}
	if err := r.Connection.ReadFromCache(sg); err != nil {
		return nil, false
	}
	return sg.Statements, true
}

// -----------------------------------------------------------------
// removeOldStatements removes the files that versions before #4194 cached for these transactions:
// one per transaction for every asset (asset 0x0), and one per transaction for each asset this run
// filters on. They are never read. Files for other assets are left to --decache.
func (r *Reconciler) removeOldStatements(bn base.Blknum, txids []base.Txnum) {
	assets := append([]base.Address{base.ZeroAddr}, r.Opts.AssetFilters...)
	for _, txid := range txids {
		for _, asset := range assets {
			r.Connection.RemoveFromCache(&types.LegacyStatementLocator{
				Holder:           r.Opts.AccountFor,
				Asset:            asset,
				BlockNumber:      bn,
				TransactionIndex: txid,
			})
		}
	}
}

// -----------------------------------------------------------------
// statementsToCache writes the account's statements for one block: every asset, every
// transaction, in the order they were made. A block with no statements is written too, so a later
// run finds it.
func (r *Reconciler) statementsToCache(bn base.Blknum, ts base.Timestamp, stmts []types.Statement) error {
	sg := &types.StatementGroup{
		Holder:      r.Opts.AccountFor,
		BlockNumber: bn,
		Statements:  stmts,
	}
	return r.Connection.WriteToCache(sg, walk.Cache_Statements, ts)
}

// -----------------------------------------------------------------
// mayWriteBlock says whether a block with this timestamp would be written to the statements
// cache: the run sees all of the account's transactions in it, and the cache would take it.
func (r *Reconciler) mayWriteBlock(ts base.Timestamp) bool {
	return !r.Opts.NoCacheWrite && r.Connection.WillWriteToCache(walk.Cache_Statements, ts)
}

// -----------------------------------------------------------------
// hasFirstInRun says whether any of these statements belongs to an asset with no statement yet in
// this run. In a run that starts partway through the account's history, such an asset's first
// block has no balance carried in, so it would come out differently in a run that started earlier;
// that block is neither read from nor written to the cache (#4194). A run from the start has no
// earlier statement to miss, so this never applies to it.
func (r *Reconciler) hasFirstInRun(keys []assetHolder) bool {
	if !r.Opts.StartsPartway {
		return false
	}
	for _, key := range keys {
		if running, found := r.Running[key]; !found || running.stmt == nil {
			return true
		}
	}
	return false
}

// -----------------------------------------------------------------
func (r *Reconciler) attachPointers(trans *types.Transaction, stmts []types.Statement) {
	for i := range stmts {
		stmts[i].Transaction = trans
		if !stmts[i].IsEth() && trans.Receipt != nil && len(trans.Receipt.Logs) > int(stmts[i].LogIndex) {
			stmts[i].Log = &trans.Receipt.Logs[stmts[i].LogIndex]
		}
	}
}

// -----------------------------------------------------------------
// runningFromCache leaves behind what working the statements out fresh would have: for each
// statement read from the cache, in order, its asset's running balance becomes the statement's
// calculated ending balance, and points at the statement so a later transaction knows whether it
// is still in the same block. Without this, the next fresh statement starts from a stale running
// balance or none (#4200).
func (r *Reconciler) runningFromCache(stmts []types.Statement) {
	for i := range stmts {
		stmt := &stmts[i]
		key := newAssetHolderKey(stmt.Asset, stmt.AccountedFor)
		// The same gap check a fresh statement makes on the first statement of a new block, against
		// the chain's balance at the start of the block (begBal plus any beginning-balance correction).
		if running, found := r.Running[key]; found && running.stmt != nil && running.stmt.BlockNumber != stmt.BlockNumber {
			chainStart := stmt.BegBalOnChain()
			if running.amt.Cmp(chainStart) != 0 {
				r.noteGap(stmt.Asset, stmt.BlockNumber, &running.amt, chainStart, running.stmt.BlockNumber)
			}
			// The statement began where the asset's running balance stood when it was worked
			// out. If that isn't where it stands now, it was worked out on a different history,
			// such as a run that lost earlier blocks to a node error (#4215).
			if running.amt.Cmp(&stmt.BegBal) != 0 {
				r.noteStaleCache(stmt, &running.amt)
			}
		}
		r.noteEndCorrection(stmt)
		r.Running[key] = runningBalance{
			amt:  *stmt.EndBalCalc(),
			stmt: stmt,
		}
		if stmt.IsEth() {
			// a cached ETH statement ends at the chain's balance at the end of its block
			r.ethEnd = &ethMark{block: stmt.BlockNumber, amt: stmt.EndBal}
		}
	}
}
