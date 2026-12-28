package ledger

import (
	"fmt"
	"strings"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/pricing"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// -----------------------------------------------------------------
// pendingItem is one statement held back until its block is settled, with the transaction it
// came from.
type pendingItem struct {
	stmt   *types.Statement
	node   *types.AppNode[types.Transaction]
	traced bool // an ETH statement worked out from the transaction's traces
	ddos   bool // its traces were an attack transaction's placeholder (shanghai.csv)
}

// -----------------------------------------------------------------
// pendingBlock holds the account's transactions in one block until the block's last one has been
// read. A block is read from the cache only if every one of its transactions is there; otherwise
// the whole block is worked out fresh, so a block is never half cached and half fresh.
type pendingBlock struct {
	blockNumber base.Blknum
	fromCache   bool
	cached      map[base.Txnum][]types.Statement
	nodes       []*types.AppNode[types.Transaction]
	items       []*pendingItem
	balances    map[balanceOptions]*base.Wei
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
		stmts := pb.cached[trans.TransactionIndex]
		logger.TestLog(true, fmt.Sprintf("Found %d statements in cache for %s", len(stmts), trans.Hash.Hex()))
		r.runningFromCache(stmts)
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
		return nil, err
	}
	logger.TestLog(true, fmt.Sprintf("~~~ Leaving: %d.%d ~~~", node.CurBlock(), node.CurTxId()))

	if !node.IsLastInBlock() {
		return nil, nil
	}

	r.pending = nil
	results, err := r.settleBlock(pb)
	logger.TestLog(true, "------------------------------------", len(results), "statements generated.")
	logger.TestLog(true, "")
	return results, err
}

// -----------------------------------------------------------------
// newPendingBlock starts a block at its first transaction. It reads every transaction of the
// block that is in this batch from the cache; the block comes from the cache only if all of them
// are there.
func (r *Reconciler) newPendingBlock(node *types.AppNode[types.Transaction]) *pendingBlock {
	pb := &pendingBlock{
		blockNumber: node.Data().BlockNumber,
		cached:      make(map[base.Txnum][]types.Statement),
		balances:    make(map[balanceOptions]*base.Wei),
	}
	for n := node; n != nil && n.CurBlock() == node.CurBlock(); n = n.Next() {
		stmts, found := r.statementsFromCache(n.Data())
		if !found {
			pb.cached = make(map[base.Txnum][]types.Statement)
			return pb
		}
		pb.cached[n.Data().TransactionIndex] = stmts
	}
	pb.fromCache = true
	return pb
}

// -----------------------------------------------------------------
// holdStatements makes one transaction's statements, without balances, and holds them in the
// block. The ETH statement comes from the top level of the transaction (or from its traces with
// --traces); token statements come from its logs. The chain balances the block will be settled
// against are gathered at the same time.
func (r *Reconciler) holdStatements(node *types.AppNode[types.Transaction], pb *pendingBlock) error {
	trans := node.Data()
	logger.TestLog(true, "First pass: Fetching unreconciled transfers")
	ethTransfers, tokenTransfers, balances, err := r.getTransfersInternal([]*types.Transaction{trans}, true)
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
		stmt := xfr.ToStatement(trans, r.Opts.AsEther)
		stmt.Symbol = stmt.Asset.DefaultSymbol()
		stmt.Decimals = base.Value(18)
		if name, found := r.Names[stmt.Asset]; found {
			if r.RemoveAirdrops && name.IsAirdrop() {
				logger.TestLog(true, "Removing airdrop for", stmt.Asset, "at block", stmt.BlockNumber, ".", stmt.TransactionIndex)
				continue
			}
			if name.Symbol != "" {
				stmt.Symbol = name.Symbol
			}
			if name.Decimals != 0 {
				stmt.Decimals = base.Value(name.Decimals)
			}
		}
		pb.items = append(pb.items, &pendingItem{stmt: stmt, node: node})
		logger.TestLog(true, "Holding token statement for asset:", stmt.Asset.Hex())
	}

	return nil
}

// -----------------------------------------------------------------
// settleBlock settles each asset's group of statements in the block, then decides which
// statements are kept (material), and only then caches each transaction's kept statements. The
// statements come back in the order they were made: transaction by transaction, ETH first.
func (r *Reconciler) settleBlock(pb *pendingBlock) ([]types.Statement, error) {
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
	for _, key := range order {
		if err := r.settleGroup(key, groups[key], pb.balances); err != nil {
			return nil, err
		}
	}

	results := make([]types.Statement, 0, len(pb.items))
	byTx := make(map[base.Txnum][]types.Statement)
	for _, it := range pb.items {
		stmt := it.stmt
		stmt.SpotPrice, stmt.PriceSource, _ = pricing.PriceUsd(r.Connection, stmt)
		if r.ShowDebugging {
			stmt.DebugStatement(it.node)
		}
		if !stmt.IsMaterial() {
			logger.TestLog(true, "Statement was not material:", stmt.Asset.Hex(), fmt.Sprintf("%d.%d", stmt.BlockNumber, stmt.TransactionIndex))
			continue
		}
		reportProgress(stmt, true)
		byTx[stmt.TransactionIndex] = append(byTx[stmt.TransactionIndex], *stmt)
		results = append(results, *stmt)
	}

	for _, n := range pb.nodes {
		trans := n.Data()
		stmts := byTx[trans.TransactionIndex]
		if stmts == nil {
			stmts = make([]types.Statement, 0)
		}
		if err := r.statementsToCache(trans, stmts); err != nil {
			return results, err
		}
	}

	return results, nil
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
