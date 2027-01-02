package ledger

import (
	"errors"
	"fmt"
	"sort"
	"sync/atomic"
	"time"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/tokenfacts"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/topics"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// maxLocateReads caps the balance reads spent halving one gap. One change over millions of blocks
// takes about 22 reads, so 64 locates about three. A token whose balance moves every block is
// caught before the halving starts (driftsEveryBlock), or as soon as the halving finds it
// changing in two blocks in a row (search).
const maxLocateReads = 64

// maxSortReads caps the blocks whose logs are read to sort a change: each is a whole block's logs.
const maxSortReads = 8

// locateNoticeEvery is how long locating one gap may run before a warning says it is still
// working, and how often the warning repeats: an export whose progress bar stands still this long
// looks hung. Tests shorten it.
var locateNoticeEvery = 10 * time.Second

// The sorts of a located change (#4249): who is wrong about it.
const (
	sortScraperMissed = "scraper missed it"    // a token log names the account, but the block is not one of its appearances
	sortTokenDidIt    = "the token did it"     // no log names the account and it has no appearance: interest, rebasing, a fake balance
	sortUnreadEvent   = "unread event"         // an appearance, and a token log names the account, yet its statements missed the change
	sortWrongParties  = "wrong parties named"  // an appearance, but no token log names the account, or only an approval does
	sortEthUncounted  = "chifra did not count" // ETH, at an appearance: the statements missed a move (without --traces, an internal one)
)

// gapLocator finds the blocks where an asset's balance changed between two of its statements, by
// reading the chain's balance and halving the range. Balances read are kept, so no block is read
// twice.
type gapLocator struct {
	r      *Reconciler
	asset  base.Address
	holder base.Address
	bal    map[base.Blknum]*base.Wei
	reads  int
	shown  atomic.Int64 // reads, for the still-locating warning, which runs on its own goroutine
	full   bool         // the cap was reached: there may be changes not found
	found  []base.Blknum
	drift  base.Blknum // first of two blocks in a row that changed with no appearance, where the search stopped
}

// locateGap reports where the gap a statement at block to started with came from (#4249). The
// asset's previous statement was at block from, and its balance then matched the chain's. The
// balance at the start of block to (the chain's at to-1) doesn't match, so it changed in a block
// after from and up to to-1. The lines follow the gap's Discrepancy line, indented, and don't
// repeat it: one for each block found, saying what moved and why (see the sorts above), or one
// saying why it can't be found.
func (r *Reconciler) locateGap(asset base.Address, to, from base.Blknum) {
	if from == 0 || to == 0 {
		return
	}
	note := func(format string, a ...interface{}) {
		r.reconLog("  " + fmt.Sprintf(format, a...))
	}
	g := &gapLocator{r: r, asset: asset, holder: r.Opts.AccountFor, bal: make(map[base.Blknum]*base.Wei)}
	defer r.watchLocate(asset, to, g)()
	lo, hi := from, to-1
	if hi < lo {
		hi = lo
	}
	for _, bn := range []base.Blknum{lo, hi} {
		if err := g.read(bn); err != nil {
			note("not located: %v", err)
			return
		}
	}
	if g.bal[lo].Cmp(g.bal[hi]) == 0 {
		note("not located: the chain's balance is the same at %d and %d, so chifra's running balance is off", lo, hi)
		return
	}

	if asset != base.FAKE_ETH_ADDRESS {
		if r.facts().IsRebasing(asset) {
			note("%s: listed as a rebasing token (not searched)", sortTokenDidIt)
			return
		}
		if drifts, err := g.driftsEveryBlock(lo, hi); err != nil {
			note("not located: %v", err)
			return
		} else if drifts {
			note("%s: changes every block (at %d and %d, no appearance)%s", sortTokenDidIt, hi-1, hi, r.listRebasing(asset))
			return
		}
	}

	if err := g.search(lo, hi); err != nil {
		note("not located: %v", err)
		return
	}
	for i, b := range g.found {
		amount := new(base.Wei).Sub(g.bal[b], g.bal[b-1])
		if i >= maxSortReads {
			note("located at %d: %s, not sorted (more than %d changes)", b, amount.Text(10), maxSortReads)
			continue
		}
		sortName, txId, err := g.sortChange(b)
		if err != nil {
			note("located at %d: %s, not sorted: %v", b, amount.Text(10), err)
			continue
		}
		where := fmt.Sprintf("%d", b)
		if txId != base.NOPOSN {
			where = fmt.Sprintf("%d.%d", b, txId)
		}
		note("located at %s: %s, %s", where, amount.Text(10), sortName)
	}
	switch {
	case g.drift != 0:
		note("%s: changes every block from %d (at %d and %d, no appearance); search stopped%s", sortTokenDidIt, g.drift, g.drift, g.drift+1, r.listRebasing(asset))
	case g.full:
		note("not fully located: stopped after %d reads", maxLocateReads)
	}
}

// facts are the export's token facts, or empty ones if the export gave none (tests).
func (r *Reconciler) facts() *tokenfacts.Facts {
	if r.Opts.Facts == nil {
		r.Opts.Facts = tokenfacts.New()
	}
	return r.Opts.Facts
}

// listRebasing lists a token just shown to change balances on its own, so the export's later gaps
// for it aren't searched, and says so on the line that showed it.
func (r *Reconciler) listRebasing(asset base.Address) string {
	if r.facts().AddRebasing(asset) {
		return "; now listed as a rebasing token"
	}
	return ""
}

// read gets the asset's balance at block bn, once.
func (g *gapLocator) read(bn base.Blknum) error {
	if _, ok := g.bal[bn]; ok {
		return nil
	}
	bal, err := g.r.locateBalance(g.asset, g.holder, bn)
	if err != nil {
		return fmt.Errorf("reading the balance at block %d: %w", bn, err)
	}
	if bal == nil {
		return fmt.Errorf("the token gives no balance at block %d", bn)
	}
	g.bal[bn] = bal
	g.reads++
	g.shown.Store(int64(g.reads))
	return nil
}

// watchLocate warns, every locateNoticeEvery while a gap is being located, that the export is
// still working: the progress bar counts appearances fetched and stands still meanwhile. Nothing
// is said if locating ends sooner, and never under test (TEST_MODE), where a line that depends
// on the clock would make the output differ from run to run. It returns the function that stops
// it.
func (r *Reconciler) watchLocate(asset base.Address, to base.Blknum, g *gapLocator) func() {
	say := r.locateNotice
	if say == nil {
		if base.IsTestMode() {
			return func() {}
		}
		say = func(msg string) { logger.Warn(msg) }
	}
	start, every := time.Now(), locateNoticeEvery
	done := make(chan struct{})
	go func() {
		ticker := time.NewTicker(every)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				say(fmt.Sprintf("Still locating the gap for %s at block %d: %d s, %d balance reads so far (not hung)",
					asset.Hex(), to, int(time.Since(start).Seconds()), g.shown.Load()))
			}
		}
	}()
	return func() { close(done) }
}

// driftsEveryBlock is true if the balance changed in each of the last two blocks before the gap
// (hi-1 and hi), and neither is an appearance of the account: nothing the account did moved it,
// so the token moves it on its own, block after block (interest, rebasing). Halving would only
// find the last block, so it isn't tried.
func (g *gapLocator) driftsEveryBlock(lo, hi base.Blknum) (bool, error) {
	if hi < lo+3 || g.r.isAppearance(hi) || g.r.isAppearance(hi-1) {
		return false, nil
	}
	for _, bn := range []base.Blknum{hi - 1, hi - 2} {
		if err := g.read(bn); err != nil {
			return false, err
		}
	}
	return g.bal[hi].Cmp(g.bal[hi-1]) != 0 && g.bal[hi-1].Cmp(g.bal[hi-2]) != 0, nil
}

// search finds, in order, every block after lo and up to hi where the balance changed, following
// each half of the range whose two ends differ. Both ends' balances are known. A change that is
// undone inside one half is not seen, as the half's ends agree.
//
// A token can change the balance every block over one stretch and not next to the gap, where
// driftsEveryBlock looks. So if a token's balance is found changing in two blocks in a row,
// neither an appearance, the search stops there (drift): halving on would only list the stretch
// block by block, each costing a read.
func (g *gapLocator) search(lo, hi base.Blknum) error {
	if g.drift != 0 || g.bal[lo].Cmp(g.bal[hi]) == 0 {
		return nil
	}
	if hi == lo+1 {
		if n := len(g.found); n > 0 && g.found[n-1] == lo && g.asset != base.FAKE_ETH_ADDRESS &&
			!g.r.isAppearance(lo) && !g.r.isAppearance(hi) {
			g.drift = lo
			g.found = g.found[:n-1]
			return nil
		}
		g.found = append(g.found, hi)
		return nil
	}
	if g.reads >= maxLocateReads {
		g.full = true
		return nil
	}
	mid := lo + (hi-lo)/2
	if err := g.read(mid); err != nil {
		return err
	}
	if err := g.search(lo, mid); err != nil {
		return err
	}
	return g.search(mid, hi)
}

// sortChange says who is wrong about a change at block bn (see the sorts above), and the
// transaction of the first token log naming the account, if there is one (base.NOPOSN if not).
func (g *gapLocator) sortChange(bn base.Blknum) (string, base.Txnum, error) {
	isApp := g.r.isAppearance(bn)
	if g.asset == base.FAKE_ETH_ADDRESS {
		if isApp {
			return sortEthUncounted, base.NOPOSN, nil
		}
		return sortScraperMissed, base.NOPOSN, nil
	}

	logs, err := g.r.locateLogs(bn)
	if err != nil {
		return "", base.NOPOSN, fmt.Errorf("reading the logs of block %d: %w", bn, err)
	}
	txId := base.Txnum(base.NOPOSN)
	for i := range logs {
		log := &logs[i]
		if log.Address != g.asset || !log.Names(g.holder) {
			continue
		}
		if len(log.Topics) > 0 && (log.Topics[0] == topics.ApprovalTopic || log.Topics[0] == topics.ApprovalForAllTopic) {
			continue
		}
		txId = log.TransactionIndex
		break
	}
	named := txId != base.NOPOSN
	switch {
	case !isApp && named:
		return sortScraperMissed, txId, nil
	case !isApp:
		return sortTokenDidIt, txId, nil
	case named:
		return sortUnreadEvent, txId, nil
	default:
		return sortWrongParties, txId, nil
	}
}

// isAppearance says whether the account appears in block bn (Opts.AppearanceBlocks, sorted).
func (r *Reconciler) isAppearance(bn base.Blknum) bool {
	blocks := r.Opts.AppearanceBlocks
	i := sort.Search(len(blocks), func(i int) bool { return blocks[i] >= bn })
	return i < len(blocks) && blocks[i] == bn
}

// locateBalance is a holder's balance of an asset (ETH included) at a block, read for locateGap.
// A token that gives no balance returns nil. Tests replace it (balanceReader).
func (r *Reconciler) locateBalance(asset, holder base.Address, bn base.Blknum) (*base.Wei, error) {
	if r.balanceReader != nil {
		return r.balanceReader(asset, holder, bn)
	}
	bal, err := r.Connection.GetBalanceAtToken(asset, holder, bn)
	if err != nil {
		if errors.Is(err, rpc.ErrNoBalance) {
			return nil, nil
		}
		return nil, err
	}
	return bal, nil
}

// locateLogs is the logs of block bn, read for locateGap. Tests replace it (logsReader).
func (r *Reconciler) locateLogs(bn base.Blknum) ([]types.Log, error) {
	if r.logsReader != nil {
		return r.logsReader(bn)
	}
	header, err := r.Connection.GetBlockHeaderByNumber(bn)
	if err != nil {
		return nil, err
	}
	return r.Connection.GetLogsByNumber(bn, header.Timestamp, rpc.HideAttackReceipts)
}
