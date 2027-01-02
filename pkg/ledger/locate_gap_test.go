package ledger

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/tokenfacts"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/topics"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// These tests locate gaps (#4249) over made-up balances: balanceAt gives the chain's balance at
// each block, logs the logs of each block, and every read is counted.

type chainStub struct {
	balanceAt func(bn base.Blknum) int64
	logs      map[base.Blknum][]types.Log
	reads     int
}

func lgReconciler(c *chainStub, appearances ...base.Blknum) *Reconciler {
	r := tbReconciler()
	r.Opts.AppearanceBlocks = appearances
	r.balanceReader = func(_, _ base.Address, bn base.Blknum) (*base.Wei, error) {
		c.reads++
		return base.NewWei(c.balanceAt(bn)), nil
	}
	r.logsReader = func(bn base.Blknum) ([]types.Log, error) { return c.logs[bn], nil }
	return r
}

// step is a balance that changes by each amount at each block, in order.
func step(start int64, at ...int64) func(bn base.Blknum) int64 {
	return func(bn base.Blknum) int64 {
		bal := start
		for i := 0; i+1 < len(at); i += 2 {
			if int64(bn) >= at[i] {
				bal += at[i+1]
			}
		}
		return bal
	}
}

func lgNamingLog(asset base.Address, txid base.Txnum, topic0 base.Hash) types.Log {
	return types.Log{Address: asset, TransactionIndex: txid, Topics: []base.Hash{topic0, base.HexToHash("0x000000000000000000000000" + strings.TrimPrefix(tbHolder.Hex(), "0x"))}}
}

func wantNotes(t *testing.T, r *Reconciler, want ...string) {
	t.Helper()
	got := *r.keptNotes
	if len(got) != len(want) {
		t.Fatalf("notes:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("note %d:\n got %s\nwant %s", i, got[i], want[i])
		}
	}
}

// gapLine is a located line: indented under the gap's Discrepancy line, which it doesn't repeat.
func gapLine(rest string) string {
	return "  " + rest
}

// One change, far from both ends, in a block where nothing names the account: the token did it.
// Finding it over a million blocks takes about log2(1,000,000) = 20 reads.
func TestLocateOneChange(t *testing.T) {
	c := &chainStub{balanceAt: step(100, 654321, 50)}
	r := lgReconciler(c)
	r.locateGap(tbAsset, 1000001, 1)
	wantNotes(t, r, gapLine("located at 654321: 50, the token did it"))
	if c.reads > 24 {
		t.Errorf("%d reads, want about 20", c.reads)
	}
}

// Two changes are both found, and each is sorted by what the block holds.
func TestLocateTwoChangesSorted(t *testing.T) {
	c := &chainStub{
		balanceAt: step(1000, 2000, -300, 7000, 80),
		logs: map[base.Blknum][]types.Log{
			2000: {lgNamingLog(tbAsset, 4, base.HexToHash("0x1234"))}, // an unread event, at an appearance
			7000: {lgNamingLog(tbAsset, 9, topics.ApprovalTopic)},     // only an approval names it
		},
	}
	r := lgReconciler(c, 2000, 7000)
	r.locateGap(tbAsset, 9000, 1000)
	wantNotes(t, r,
		gapLine("located at 2000.4: -300, unread event"),
		gapLine("located at 7000: 80, wrong parties named"),
	)
}

// A log names the account in a block that is not one of its appearances: the scraper missed it.
func TestLocateScraperMissed(t *testing.T) {
	c := &chainStub{
		balanceAt: step(0, 5000, 7),
		logs:      map[base.Blknum][]types.Log{5000: {lgNamingLog(tbAsset, 2, topics.TransferTopic)}},
	}
	r := lgReconciler(c)
	r.locateGap(tbAsset, 6000, 4000)
	wantNotes(t, r, gapLine("located at 5000.2: 7, scraper missed it"))
}

// A balance that changes every block is caught in three reads past the ends, with no halving.
func TestLocateDriftsEveryBlock(t *testing.T) {
	c := &chainStub{balanceAt: func(bn base.Blknum) int64 { return int64(bn) * 3 }}
	r := lgReconciler(c)
	r.locateGap(tbAsset, 9000, 1000)
	wantNotes(t, r, gapLine("the token did it: changes every block (at 8998 and 8999, no appearance); now listed as a rebasing token"))
	if c.reads != 4 {
		t.Errorf("%d reads, want 4", c.reads)
	}
}

// A token shown to change every block is listed, so its next gap in the same export isn't searched:
// two reads (the ends, to be sure the chain's balance changed) and one line.
func TestLocateListedTokenNotSearched(t *testing.T) {
	c := &chainStub{balanceAt: func(bn base.Blknum) int64 { return int64(bn) * 3 }}
	r := lgReconciler(c)
	r.locateGap(tbAsset, 9000, 1000)
	if !r.facts().IsRebasing(tbAsset) {
		t.Fatal("the token was not listed")
	}
	c.reads = 0
	*r.keptNotes = nil
	r.locateGap(tbAsset, 20000, 9000)
	wantNotes(t, r, gapLine("the token did it: listed as a rebasing token (not searched)"))
	if c.reads != 2 {
		t.Errorf("%d reads, want 2", c.reads)
	}
}

// A token the export's list names from the start (the shipped list, or an earlier run's finds) is
// not searched either, even where a search would find a single change.
func TestLocateListedFromTheStart(t *testing.T) {
	c := &chainStub{balanceAt: step(100, 654321, 50)}
	r := lgReconciler(c)
	r.Opts.Facts = tokenfacts.New()
	r.Opts.Facts.AddRebasing(tbAsset)
	r.locateGap(tbAsset, 1000001, 1)
	wantNotes(t, r, gapLine("the token did it: listed as a rebasing token (not searched)"))
	if c.reads != 2 {
		t.Errorf("%d reads, want 2", c.reads)
	}
}

// ETH is never listed: it can't rebase, and a gap in it is always searched.
func TestLocateEthNeverListed(t *testing.T) {
	c := &chainStub{balanceAt: step(100, 654321, 50)}
	r := lgReconciler(c)
	r.Opts.Facts = tokenfacts.New()
	r.Opts.Facts.AddRebasing(base.FAKE_ETH_ADDRESS)
	r.locateGap(base.FAKE_ETH_ADDRESS, 1000001, 1)
	if len(*r.keptNotes) != 1 || strings.Contains((*r.keptNotes)[0], "listed") {
		t.Errorf("notes %q, want a located line", *r.keptNotes)
	}
}

// If the last blocks before the gap are appearances, the drift check isn't made, and halving runs.
func TestLocateNoDriftCheckAtAppearances(t *testing.T) {
	c := &chainStub{balanceAt: step(10, 8999, 1, 8998, 1)}
	r := lgReconciler(c, 8998, 8999)
	r.locateGap(tbAsset, 9000, 1000)
	wantNotes(t, r,
		gapLine("located at 8998: 1, wrong parties named"),
		gapLine("located at 8999: 1, wrong parties named"),
	)
}

// The chain's balance didn't change between the two statements: the gap is chifra's own.
func TestLocateNoChainChange(t *testing.T) {
	c := &chainStub{balanceAt: step(42)}
	r := lgReconciler(c)
	r.locateGap(tbAsset, 9000, 1000)
	wantNotes(t, r, gapLine("not located: the chain's balance is the same at 1000 and 8999, so chifra's running balance is off"))
}

// A token that adds to the balance every block over one stretch, but not in the blocks next to the
// gap (where driftsEveryBlock looks), is caught as soon as the halving finds it changing in two
// blocks in a row: one line, and the search stops, instead of a line for every block (#4249,
// first_in_run_b_span). A change before the stretch is still located.
func TestLocateDriftFoundBySearch(t *testing.T) {
	c := &chainStub{balanceAt: func(bn base.Blknum) int64 {
		switch {
		case bn < 100000:
			return 0
		case bn < 400000:
			return 5
		case bn < 400500:
			return 5 + int64(bn-400000+1)*3 // every block from 400000 to 400499
		default:
			return 5 + 500*3
		}
	}}
	r := lgReconciler(c)
	r.locateGap(tbAsset, 900000, 1)
	wantNotes(t, r,
		gapLine("located at 100000: 5, the token did it"),
		gapLine("the token did it: changes every block from 400000 (at 400000 and 400001, no appearance); search stopped; now listed as a rebasing token"),
	)
	if c.reads > maxLocateReads {
		t.Errorf("%d reads, cap is %d", c.reads, maxLocateReads)
	}
}

// Changes spread over many blocks (not in the last ones) stop the search at the cap.
func TestLocateStopsAtCap(t *testing.T) {
	c := &chainStub{balanceAt: func(bn base.Blknum) int64 {
		if bn > 900000 {
			return 900000 / 1000
		}
		return int64(bn) / 1000 // a step every 1,000 blocks: never two in a row
	}}
	r := lgReconciler(c)
	r.locateGap(tbAsset, 1000000, 1)
	notes := *r.keptNotes
	if len(notes) == 0 || notes[len(notes)-1] != gapLine(fmt.Sprintf("not fully located: stopped after %d reads", maxLocateReads)) {
		t.Fatalf("last note: %q", notes)
	}
	if c.reads > maxLocateReads+4 {
		t.Errorf("%d reads, cap is %d", c.reads, maxLocateReads)
	}
}

// ETH is sorted by appearance only: no logs are read.
func TestLocateEth(t *testing.T) {
	c := &chainStub{balanceAt: step(5, 300, 1, 600, 2)}
	r := lgReconciler(c, 600)
	r.logsReader = func(base.Blknum) ([]types.Log, error) {
		t.Fatal("logs read for ETH")
		return nil, nil
	}
	r.locateGap(base.FAKE_ETH_ADDRESS, 900, 100)
	wantNotes(t, r,
		gapLine("located at 300: 1, scraper missed it"),
		gapLine("located at 600: 2, chifra did not count"),
	)
}

// A gap that repeats the last one noted is dropped whole, located lines included.
func TestRepeatedGapDroppedWhole(t *testing.T) {
	c := &chainStub{balanceAt: step(0, 5000, 7)}
	r := lgReconciler(c)
	r.noteGap(tbAsset, 6000, base.NewWei(0), base.NewWei(7), 4000)
	r.noteGap(tbAsset, 6000, base.NewWei(0), base.NewWei(7), 4000)
	if n := len(*r.keptNotes); n != 2 {
		t.Errorf("%d notes, want 2 (the gap and where it happened): %q", n, *r.keptNotes)
	}
}

// A search that runs longer than locateNoticeEvery says, while it runs, that it is still working;
// one that ends sooner says nothing.
func TestLocateSaysStillWorking(t *testing.T) {
	saved := locateNoticeEvery
	locateNoticeEvery = 20 * time.Millisecond
	defer func() { locateNoticeEvery = saved }()

	var mu sync.Mutex
	var said []string
	slow := &chainStub{balanceAt: step(100, 654321, 50)}
	r := lgReconciler(slow)
	read := r.balanceReader
	r.balanceReader = func(a, h base.Address, bn base.Blknum) (*base.Wei, error) {
		time.Sleep(5 * time.Millisecond) // about 22 reads: over 100 ms
		return read(a, h, bn)
	}
	r.locateNotice = func(msg string) {
		mu.Lock()
		said = append(said, msg)
		mu.Unlock()
	}
	r.locateGap(tbAsset, 1000001, 1)
	mu.Lock()
	n := len(said)
	first := ""
	if n > 0 {
		first = said[0]
	}
	mu.Unlock()
	if n == 0 || !strings.HasPrefix(first, "Still locating the gap for "+tbAsset.Hex()+" at block 1000001: ") {
		t.Fatalf("got %d warnings, first %q", n, first)
	}

	quick := lgReconciler(&chainStub{balanceAt: step(100, 654321, 50)})
	quick.locateNotice = func(msg string) { t.Errorf("warned on a quick search: %s", msg) }
	quick.locateGap(tbAsset, 1000001, 1)
}
