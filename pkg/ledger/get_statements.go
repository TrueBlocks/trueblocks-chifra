package ledger

import (
	"fmt"
	"strings"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/pricing"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc/query"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/tokenfacts"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// -----------------------------------------------------------------
// pendingItem is one statement held back until its block is settled, with the transaction it
// came from.
type pendingItem struct {
	stmt    *types.Statement
	node    *types.AppNode[types.Transaction]
	traced  bool        // an ETH statement worked out from the transaction's traces
	ddos    bool        // its traces were an attack transaction's placeholder (shanghai.csv)
	skip    bool        // its token gave no balance in this block, so it is not kept (skipUnreadable)
	spam    bool        // a token transfer that looks like spam; breaks ties between null-transfer matches (spamSigns)
	probe   bool        // an empty statement that checks a token's balance after an unread event (#4249)
	gapFrom base.Blknum // if it starts with a gap (recordGap): the asset's previous statement's block
}

// -----------------------------------------------------------------
// pendingBlock holds the account's transactions in one block until the block's last one has been
// read. The block is cached as one file (#4194), so it comes either wholly from the cache or is
// wholly worked out fresh, never half and half.
type pendingBlock struct {
	blockNumber base.Blknum
	fromCache   bool
	cached      map[base.Txnum][]types.Statement // every asset's statements, by transaction
	buildAll    bool                             // work out every asset, not only --asset (see newPendingBlock)
	nodes       []*types.AppNode[types.Transaction]
	items       []*pendingItem
	balances    map[balanceOptions]*base.Wei
}

// -----------------------------------------------------------------
// buildFilters are the assets a block is worked out for: every asset when it is to be cached, so
// the cache only ever holds whole blocks, otherwise the ones asked for (--asset). pb is nil outside
// of statements (--transfers, --assets), which work out only the ones asked for.
func (r *Reconciler) buildFilters(pb *pendingBlock) []base.Address {
	if pb != nil && pb.buildAll {
		return nil
	}
	return r.Opts.AssetFilters
}

// -----------------------------------------------------------------
// askedFor keeps the statements for the assets asked for (--asset); all of them if none were.
func (r *Reconciler) askedFor(stmts []types.Statement) []types.Statement {
	if !r.HasFilters() {
		return stmts
	}
	ret := make([]types.Statement, 0, len(stmts))
	for _, stmt := range stmts {
		if types.IsAssetOfInterest(stmt.Asset, r.Opts.AssetFilters) {
			ret = append(ret, stmt)
		}
	}
	return ret
}

// -----------------------------------------------------------------
// GetStatements returns the statements for one transaction. Statements are settled a block at a
// time (#4192): a transaction's statements are held back, and returned for the whole block, all
// at once, with the block's last transaction. Earlier transactions in the block return none.
// Batches end only between blocks (#4201), so the block's last transaction is always reached.
func (r *Reconciler) GetStatements(node *types.AppNode[types.Transaction]) ([]types.Statement, error) {
	trans := node.Data()
	if r.pending == nil || r.pending.blockNumber != trans.BlockNumber {
		r.pending = r.newPendingBlock(node)
	}
	pb := r.pending

	if pb.fromCache {
		all := pb.cached[trans.TransactionIndex]
		// every asset's running balance moves on, as if the block had been worked out fresh
		r.runningFromCache(all)
		stmts := r.askedFor(all)
		logger.TestLog(true, fmt.Sprintf("Found %d statements in cache for %s", len(stmts), trans.Hash.Hex()))
		if node.IsLastInBlock() {
			r.pending = nil
		}
		return stmts, nil
	}

	if node.IsFirstInBlock() || node.IsHead() {
		r.prefetchEth(node)
	}
	logger.TestLog(true, "")
	logger.TestLog(true, "------------------------------------")
	logger.TestLog(true, fmt.Sprintf("~~~ Entering: %d.%d ~~~", trans.BlockNumber, trans.TransactionIndex))
	if err := r.holdStatements(node, pb); err != nil {
		r.pending = nil
		return nil, fmt.Errorf("block %d tx %d: %w", trans.BlockNumber, trans.TransactionIndex, err)
	}
	logger.TestLog(true, fmt.Sprintf("~~~ Leaving: %d.%d ~~~", node.CurBlock(), node.CurTxId()))

	if !node.IsLastInBlock() {
		return nil, nil
	}

	r.pending = nil
	results, err := r.settleBlock(pb)
	if err != nil {
		return nil, fmt.Errorf("block %d: %w", pb.blockNumber, err)
	}
	logger.TestLog(true, "------------------------------------", len(results), "statements generated.")
	logger.TestLog(true, "")
	return results, nil
}

// -----------------------------------------------------------------
// newPendingBlock starts a block at its first transaction. The block comes from the cache if its
// file is there, unless it holds an asset's first block in a run that starts partway (see
// hasFirstInRun). Otherwise it is worked out fresh: for every asset if it will be cached, else
// only for the assets asked for. On a miss, the files older versions kept for the block's
// transactions are removed.
func (r *Reconciler) newPendingBlock(node *types.AppNode[types.Transaction]) *pendingBlock {
	pb := &pendingBlock{
		blockNumber: node.Data().BlockNumber,
		cached:      make(map[base.Txnum][]types.Statement),
		balances:    make(map[balanceOptions]*base.Wei),
	}

	nodes := make([]*types.AppNode[types.Transaction], 0, 4)
	for n := node; n != nil && n.CurBlock() == node.CurBlock(); n = n.Next() {
		nodes = append(nodes, n)
	}

	if stmts, found := r.statementsFromCache(pb.blockNumber); !found {
		txids := make([]base.Txnum, 0, len(nodes))
		for _, n := range nodes {
			txids = append(txids, n.Data().TransactionIndex)
		}
		r.removeOldStatements(pb.blockNumber, txids)

	} else if keys := statementKeys(stmts); r.hasFirstInRun(keys) {
		// a block holding an asset's first block in a run that starts partway is built fresh

	} else {
		byTx := make(map[base.Txnum][]types.Statement)
		for _, stmt := range stmts {
			byTx[stmt.TransactionIndex] = append(byTx[stmt.TransactionIndex], stmt)
		}
		for _, n := range nodes {
			trans := n.Data()
			txStmts := byTx[trans.TransactionIndex]
			r.attachPointers(trans, txStmts)
			pb.cached[trans.TransactionIndex] = txStmts
		}
		pb.fromCache = true
		return pb
	}

	pb.buildAll = r.HasFilters() && r.mayWriteBlock(node.Data().Timestamp)
	return pb
}

// -----------------------------------------------------------------
// statementKeys lists the asset and holder of each statement, once each, in order.
func statementKeys(stmts []types.Statement) []assetHolder {
	seen := make(map[assetHolder]bool)
	keys := make([]assetHolder, 0, len(stmts))
	for _, stmt := range stmts {
		key := newAssetHolderKey(stmt.Asset, stmt.AccountedFor)
		if !seen[key] {
			seen[key] = true
			keys = append(keys, key)
		}
	}
	return keys
}

// -----------------------------------------------------------------
// holdStatements makes one transaction's statements, without balances, and holds them in the
// block. The ETH statement comes from the top level of the transaction (or from its traces with
// --traces); token statements come from its logs. The chain balances the block will be settled
// against are gathered at the same time.
func (r *Reconciler) holdStatements(node *types.AppNode[types.Transaction], pb *pendingBlock) error {
	trans := node.Data()
	logger.TestLog(true, "First pass: Fetching unreconciled transfers")
	ethTransfers, tokenTransfers, probes, balances, err := r.getTransfersInternal([]*types.Transaction{trans}, true)
	if err != nil {
		logger.TestLog(true, "Error getting unreconciled transfers:", err)
		return err
	}
	logger.TestLog(true, "Fetched", len(ethTransfers)+len(tokenTransfers), "unreconciled transfers")
	for k, v := range balances {
		pb.balances[k] = v
	}
	pb.nodes = append(pb.nodes, node)

	if len(ethTransfers) > 0 && ethTransfers[0] != nil {
		stmt := ethTransfers[0].ToStatement(trans, r.Opts.AsEther)
		stmt.Decimals = 18
		pb.items = append(pb.items, &pendingItem{stmt: stmt, node: node, traced: r.Opts.UseTraces})
		if r.Opts.UseTraces {
			logger.TestLog(true, "Holding ETH statement from traces")
		} else {
			logger.TestLog(true, "Holding ETH statement from the top level")
		}
	}

	for _, xfr := range tokenTransfers {
		if stmt := r.tokenStatement(xfr, trans); stmt != nil {
			pb.items = append(pb.items, &pendingItem{stmt: stmt, node: node, spam: r.spamSigns(trans, stmt)})
			logger.TestLog(true, "Holding token statement for asset:", stmt.Asset.Hex())
		}
	}

	for _, xfr := range probes {
		if stmt := r.tokenStatement(xfr, trans); stmt != nil {
			pb.items = append(pb.items, &pendingItem{stmt: stmt, node: node, probe: true})
			logger.TestLog(true, "Probe for", stmt.Asset.Hex(), "(unread event)")
		}
	}

	return nil
}

// -----------------------------------------------------------------
// tokenStatement makes a token transfer's statement, with the token's symbol and decimals from
// the names database. It returns nil for a token named as an airdrop when airdrops are removed.
func (r *Reconciler) tokenStatement(xfr *types.Transfer, trans *types.Transaction) *types.Statement {
	stmt := xfr.ToStatement(trans, r.Opts.AsEther)
	stmt.Symbol = stmt.Asset.DefaultSymbol()
	stmt.Decimals = base.Value(18)
	if name, found := r.Names[stmt.Asset]; found {
		if r.RemoveAirdrops && name.IsAirdrop() {
			logger.TestLog(true, "Removing airdrop for", stmt.Asset, "at block", stmt.BlockNumber, ".", stmt.TransactionIndex)
			return nil
		}
		if name.Symbol != "" {
			stmt.Symbol = name.Symbol
		}
		// a row that states its decimals is taken as it is, even 0 (#4254); unknown stays 18
		if name.Decimals != 0 || name.DecimalsSet {
			stmt.Decimals = base.Value(name.Decimals)
		}
	}
	// an old NFT whose amounts count items has 0 decimals, whatever its name says (#4254)
	if r.facts().Kind(stmt.Asset) == tokenfacts.KindNftCount {
		stmt.Decimals = 0
	}
	return stmt
}

// -----------------------------------------------------------------
// settleBlock settles each asset's group of statements in the block, then decides which
// statements are kept (material), and only then caches the block's kept statements, every asset,
// in one file (#4194). It returns the kept statements for the assets asked for (--asset), in the
// order they were made: transaction by transaction, ETH first.
func (r *Reconciler) settleBlock(pb *pendingBlock) ([]types.Statement, error) {
	dropCoveredProbes(pb)
	logger.TestLog(true, "")
	logger.TestLog(true, fmt.Sprintf("~~~ Settling block %d: %d statements in %d transactions ~~~", pb.blockNumber, len(pb.items), len(pb.nodes)))
	if err := r.settleEth(pb); err != nil {
		return nil, err
	}

	groups := make(map[assetHolder][]*pendingItem)
	order := make([]assetHolder, 0)
	for _, it := range pb.items {
		key := newAssetHolderKey(it.stmt.Asset, it.stmt.AccountedFor)
		if _, ok := groups[key]; !ok {
			order = append(order, key)
		}
		groups[key] = append(groups[key], it)
	}
	// asked before settling, which moves every group's running balance on; an asset whose token
	// gives no balance here is dropped wherever the run starts, so it doesn't count (#4240)
	readable := make([]assetHolder, 0, len(order))
	for _, key := range order {
		if !unreadable(key, pb.blockNumber, pb.balances) {
			readable = append(readable, key)
		}
	}
	firstInRun := r.hasFirstInRun(readable)
	for _, key := range order {
		if err := r.settleGroup(key, groups[key], pb.balances); err != nil {
			return nil, err
		}
	}

	kept := make([]types.Statement, 0, len(pb.items))
	results := make([]types.Statement, 0, len(pb.items))
	for _, it := range pb.items {
		if it.skip {
			continue
		}
		stmt := it.stmt
		// here, in the order the statements were made, not as each asset is settled, so the notes
		// come out in the same order as for statements read from the cache (runningFromCache)
		r.noteGapMade(stmt, it.gapFrom)
		r.noteEndCorrection(stmt)
		if it.probe && !stmt.IsMaterial() {
			// nothing moved: the probe found nothing, and is dropped without pricing or printing it
			continue
		}
		asked := types.IsAssetOfInterest(stmt.Asset, r.Opts.AssetFilters)
		var priceErr error
		stmt.SpotPrice, stmt.PriceSource, priceErr = pricing.PriceUsd(r.Connection, stmt)
		if query.NodeFailed(priceErr) {
			// a price of 0 would be cached with the statement for good (#4215)
			return nil, fmt.Errorf("reading the price of %s: %w", stmt.Asset.Hex(), priceErr)
		}
		if r.ShowDebugging && asked {
			stmt.DebugStatement(it.node)
		}
		if !stmt.IsMaterial() {
			if asked {
				logger.TestLog(true, "Statement was not material:", stmt.Asset.Hex(), fmt.Sprintf("%d.%d", stmt.BlockNumber, stmt.TransactionIndex))
			}
			continue
		}
		kept = append(kept, *stmt)
		if asked {
			reportProgress(stmt, true)
			results = append(results, *stmt)
		}
	}

	// Only a block worked out for every asset is whole enough to cache, and a block holding an
	// asset's first block in a run that starts partway is never cached.
	whole := !r.HasFilters() || pb.buildAll
	if len(pb.nodes) > 0 && whole && !firstInRun && r.mayWriteBlock(pb.nodes[0].Data().Timestamp) {
		if err := r.statementsToCache(pb.blockNumber, pb.nodes[0].Data().Timestamp, kept); err != nil {
			return results, err
		}
	}

	return results, nil
}

// -----------------------------------------------------------------
// dropCoveredProbes drops each probe (#4249) whose token has a statement from a transfer in the
// same block. That statement's group reads the token's balance before and after the block
// anyway, so anything an unread event moved is already settled there.
func dropCoveredProbes(pb *pendingBlock) {
	covered := make(map[base.Address]bool)
	for _, it := range pb.items {
		if !it.probe {
			covered[it.stmt.Asset] = true
		}
	}
	kept := pb.items[:0]
	for _, it := range pb.items {
		if it.probe && covered[it.stmt.Asset] {
			logger.TestLog(true, "Probe for", it.stmt.Asset.Hex(), "dropped: the block has a statement for it")
			continue
		}
		kept = append(kept, it)
	}
	pb.items = kept
}

// -----------------------------------------------------------------
func reportProgress(stmt *types.Statement, warn bool) {
	msg := fmt.Sprintf("Ether statement at % 9d.%d.%d %s %s", stmt.BlockNumber, stmt.TransactionIndex, stmt.LogIndex, stmt.Asset.Hex(), stmt.Holder.Hex())
	if !stmt.IsEth() {
		msg = fmt.Sprintf("Token statement at % 9d.%d.%d %s %s", stmt.BlockNumber, stmt.TransactionIndex, stmt.LogIndex, stmt.Asset.Hex(), stmt.Holder.Hex())
	}
	spacer := strings.Repeat(" ", 100-min(100, len(msg)))
	if !stmt.Reconciled() && warn {
		logger.Warn(msg+" did not reconcile.", spacer)
	}
}
