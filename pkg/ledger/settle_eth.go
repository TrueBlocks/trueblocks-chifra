package ledger

import (
	"fmt"
	"os"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// -----------------------------------------------------------------
// ethMark is the chain's ETH balance for the account at the end of the last block settled in this
// run: an ETH group's chain end, or a quiet block's balance read (#4192 Part B).
type ethMark struct {
	block base.Blknum
	amt   base.Wei
}

// -----------------------------------------------------------------
// settleEth makes the block's ETH statements explain the change in the account's ETH balance
// before the block is settled (#4192 Part B). Every block is checked, including one with no ETH
// statement at all: ETH moved by an internal call (in the account's own transaction, or in someone
// else's) shows in no top-level statement, and until now surfaced only later, as a gap.
//
// Claimed (what the block's ETH statements say moved) is compared with real (the chain's balance
// at the end of the block less at its start). If they differ, the block's transactions are traced
// one at a time, in order: each one's ETH statement is rebuilt from its traces, or made from them
// if it had none, and the comparison is made again; tracing stops as soon as the block adds up.
// If every transaction is traced and it still doesn't, the rest stays visible: an ending-balance
// correction, or with no statement at all, a gap on the next one.
//
// Two blind spots, both needing amounts that cancel to the wei: ETH in and out within the block
// (nothing looks wrong, so nothing is traced), and cancelling moves in transactions after the one
// where tracing stopped. --traces sees them; with --traces this check is skipped, as it is in
// reverse order and when ETH is filtered out.
func (r *Reconciler) settleEth(pb *pendingBlock) error {
	if r.Opts.UseTraces || r.Opts.Reversed || !types.IsAssetOfInterest(base.FAKE_ETH_ADDRESS, r.buildFilters(pb)) {
		return nil
	}

	bn := pb.blockNumber
	holder := r.Opts.AccountFor
	endBal, err := r.readQuietBalance(bn, "end")
	if err != nil {
		return err
	}
	begBal := base.ZeroWei
	if bn > 0 {
		if begBal, err = r.readQuietBalance(bn-1, "start"); err != nil {
			return err
		}
		pb.balances[balanceOptions{Asset: base.FAKE_ETH_ADDRESS, Holder: holder, BlockNumber: bn - 1}] = begBal
	}
	pb.balances[balanceOptions{Asset: base.FAKE_ETH_ADDRESS, Holder: holder, BlockNumber: bn}] = endBal

	prev := r.ethEnd
	r.ethEnd = &ethMark{block: bn, amt: *endBal}
	hasEth := false
	for _, it := range pb.items {
		hasEth = hasEth || it.stmt.IsEth()
	}
	if !hasEth && prev != nil && prev.block < bn && prev.amt.Cmp(begBal) != 0 {
		logger.TestLog(true, "ETH check, block", bn, ": changed between block", prev.block, "and this block by",
			new(base.Wei).Sub(begBal, &prev.amt).Text(10), "(a gap)")
	}

	realChange := new(base.Wei).Sub(endBal, begBal)
	claimed := ethClaimed(pb)
	if claimed.Cmp(realChange) == 0 {
		if !hasEth {
			logger.TestLog(true, "ETH check, block", bn, ": no ETH statement, balance unchanged")
		}
		return nil
	}

	logger.TestLog(true, "ETH check, block", bn, ": claimed", claimed.Text(10), "real", realChange.Text(10),
		"; tracing one transaction at a time")
	for _, n := range pb.nodes {
		existing := ethItemFor(pb, n)
		if existing != nil && existing.traced {
			continue
		}
		stmt, material, ddos, err := r.traceStatement(n)
		if err != nil {
			return err
		}
		switch {
		case existing != nil:
			existing.stmt, existing.traced, existing.ddos = stmt, true, ddos
			logger.TestLog(true, "Rebuilt ETH statement from traces at", bn, ".", n.CurTxId())
		case material:
			insertEthItem(pb, &pendingItem{stmt: stmt, node: n, traced: true, ddos: ddos})
			logger.TestLog(true, "Made ETH statement from traces at", bn, ".", n.CurTxId())
		default:
			logger.TestLog(true, "Traced", bn, ".", n.CurTxId(), ": no ETH moved for the account")
		}
		if claimed = ethClaimed(pb); claimed.Cmp(realChange) == 0 {
			logger.TestLog(true, "ETH check, block", bn, ": adds up after tracing transaction", n.CurTxId())
			return nil
		}
	}
	logger.TestLog(true, "ETH check, block", bn, ": still off by", new(base.Wei).Sub(realChange, claimed).Text(10),
		"after tracing every transaction")
	return nil
}

// -----------------------------------------------------------------
// ethClaimed is what the block's ETH statements claim moved: the sum of their net amounts.
func ethClaimed(pb *pendingBlock) *base.Wei {
	sum := base.NewWei(0)
	for _, it := range pb.items {
		if it.stmt.IsEth() {
			sum = new(base.Wei).Add(sum, it.stmt.AmountNet())
		}
	}
	return sum
}

// -----------------------------------------------------------------
// ethItemFor is the transaction's ETH statement in the block, or nil if it has none.
func ethItemFor(pb *pendingBlock, node *types.AppNode[types.Transaction]) *pendingItem {
	for _, it := range pb.items {
		if it.node == node && it.stmt.IsEth() {
			return it
		}
	}
	return nil
}

// -----------------------------------------------------------------
// insertEthItem puts a new ETH statement in its place: after the statements of earlier
// transactions and before the transaction's own token statements (ETH first, as always).
func insertEthItem(pb *pendingBlock, item *pendingItem) {
	txid := item.node.CurTxId()
	at := len(pb.items)
	for i, it := range pb.items {
		if it.node.CurTxId() >= txid {
			at = i
			break
		}
	}
	pb.items = append(pb.items, nil)
	copy(pb.items[at+1:], pb.items[at:])
	pb.items[at] = item
}

// -----------------------------------------------------------------
// readQuietBalance reads the account's ETH balance at a block for checkQuietEth, from the
// balances fetched for the batch if it is there. With TB_LEDGER_COUNTS=true each read that goes to
// the node one at a time is reported outside of test mode, so a timing run can count them.
func (r *Reconciler) readQuietBalance(bn base.Blknum, which string) (*base.Wei, error) {
	if bal, ok := r.ethBal[bn]; ok {
		return bal, nil
	}
	if countReads() {
		logger.Info(fmt.Sprintf("ledger: quiet-block balance read (%s) at %d", which, bn))
	}
	bal, err := r.Connection.GetBalanceAtToken(base.FAKE_ETH_ADDRESS, r.Opts.AccountFor, bn)
	if err != nil {
		return nil, fmt.Errorf("reading the ETH balance at block %d: %w", bn, err)
	}
	return bal, nil
}

// -----------------------------------------------------------------
// prefetchEth asks the node, in batch requests, for the account's ETH balance at the start and
// end of every block from this one to the end of the batch, so that neither the quiet-block check
// nor the ETH statements need a round trip per balance. It runs when a block is worked out fresh
// and its balances are not already fetched; cached blocks fetch nothing.
func (r *Reconciler) prefetchEth(node *types.AppNode[types.Transaction]) {
	if !types.IsAssetOfInterest(base.FAKE_ETH_ADDRESS, r.buildFilters(r.pending)) {
		return
	}
	if _, ok := r.ethBal[node.CurBlock()]; ok {
		return
	}
	seen := make(map[base.Blknum]bool)
	blocks := make([]base.Blknum, 0)
	for n := node; n != nil; n = n.Next() {
		bn := n.CurBlock()
		for _, b := range []base.Blknum{bn, bn - 1} {
			if bn == 0 && b != 0 {
				continue
			}
			if !seen[b] {
				seen[b] = true
				blocks = append(blocks, b)
			}
		}
	}
	bals, err := r.Connection.GetBalancesAt(r.Opts.AccountFor, blocks)
	if err != nil {
		// not fatal: whatever is missing is read one at a time
		logger.TestLog(true, "Batch balance read failed:", err)
	}
	if countReads() {
		logger.Info(fmt.Sprintf("ledger: batch balance read of %d blocks at %d", len(blocks), node.CurBlock()))
	}
	r.ethBal = bals
}

// -----------------------------------------------------------------
func countReads() bool {
	return os.Getenv("TB_LEDGER_COUNTS") == "true"
}
