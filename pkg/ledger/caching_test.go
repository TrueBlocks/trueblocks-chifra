package ledger

import (
	"fmt"
	"io"
	"slices"
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/cache"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/walk"
)

// A block read from the cache must leave the running balance as working it out fresh would, so
// the asset's next block, worked out fresh, starts where the cached one ended (#4200).
func TestCachedStatementsSetRunningBalance(t *testing.T) {
	r := tbReconciler()

	// An earlier block comes from the cache: it began at 100 and took in 50.
	cached := *tbStatement(1, 50, 0)
	cached.BlockNumber = tbBlock - 5
	cached.BegBal = *base.NewWei(100)
	cached.EndBal = *base.NewWei(150)
	r.runningFromCache([]types.Statement{cached})

	running, found := r.Running[tbKey()]
	if !found {
		t.Fatal("cached statement left no running balance")
	}
	wantWei(t, "running", running.Amount(), 150)
	if running.Block() != tbBlock-5 {
		t.Errorf("running block = %d, want %d", running.Block(), tbBlock-5)
	}

	// This block is worked out fresh and sends out 30. The chain had 150 before the block and 120
	// after it, so it must start at 150 and need no correction.
	stmt := tbStatement(2, 0, 30)
	if err := r.settleGroup(tbKey(), tbGroup(stmt), tbBalances(150, 120)); err != nil {
		t.Fatal(err)
	}
	if !stmt.Reconciled() {
		t.Errorf("transaction 2 did not reconcile")
	}
	wantWei(t, "begBal", &stmt.BegBal, 150)
	wantWei(t, "endBal", &stmt.EndBal, 120)
	if stmt.CorrectingReasons != "" {
		t.Errorf("unexpected corrections: %s", stmt.CorrectingReasons)
	}
}

// Reading a statement from the cache makes the same gap check as working it out fresh: if the
// asset's previous block ended at 90 and this block starts at 100, the gap is noted.
func TestCachedStatementsNoteGapBetweenBlocks(t *testing.T) {
	r := tbReconciler()
	earlier := *tbStatement(1, 0, 0)
	earlier.BlockNumber = tbBlock - 5
	earlier.BegBal = *base.NewWei(90)
	earlier.EndBal = *base.NewWei(90)
	r.runningFromCache([]types.Statement{earlier})
	if r.lastReconNote != "" {
		t.Fatalf("unexpected note for the first statement: %s", r.lastReconNote)
	}

	// as recordGap writes it: it began at the running balance, the gap in its correction
	later := *tbStatement(1, 10, 0)
	later.BegBal = *base.NewWei(90)
	later.CorrectBegBalIn = *base.NewWei(10)
	later.EndBal = *base.NewWei(110)
	r.runningFromCache([]types.Statement{later})
	want := fmt.Sprint("Discrepancy detected for", tbAsset, "at block", tbBlock, "running:", "90", "chain:", "100")
	if notes := *r.keptNotes; len(notes) == 0 || notes[0] != want {
		t.Errorf("notes = %q, want %q first", notes, want)
	}

	// No gap: the next block starts where this one ended.
	r.lastReconNote = ""
	next := *tbStatement(1, 0, 0)
	next.BlockNumber = tbBlock + 5
	next.BegBal = *base.NewWei(110)
	next.EndBal = *base.NewWei(110)
	r.runningFromCache([]types.Statement{next})
	if r.lastReconNote != "" {
		t.Errorf("unexpected note: %s", r.lastReconNote)
	}
}

// A cached statement that began at a running balance other than today's was worked out on a
// different history, such as a run that lost blocks to a node error: it is reported (#4215).
func TestCachedStatementsNoteStaleCache(t *testing.T) {
	r := tbReconciler()
	earlier := *tbStatement(1, 0, 0)
	earlier.BlockNumber = tbBlock - 5
	earlier.BegBal = *base.NewWei(90)
	earlier.EndBal = *base.NewWei(90)
	r.runningFromCache([]types.Statement{earlier})

	// worked out when the running balance was 100 (the run missed a block), the chain agreeing
	later := *tbStatement(1, 10, 0)
	later.BegBal = *base.NewWei(100)
	later.EndBal = *base.NewWei(110)
	r.runningFromCache([]types.Statement{later})
	want := fmt.Sprint("Cached statement for", tbAsset, "at block", tbBlock,
		"was worked out from another balance; cached:", "100", "running:", "90")
	if r.lastReconNote != want {
		t.Errorf("note = %q, want %q", r.lastReconNote, want)
	}

	// the asset's second statement in the block is not compared: it began where the first ended
	r.lastReconNote = ""
	second := *tbStatement(2, 0, 5)
	second.BegBal = *base.NewWei(110)
	second.EndBal = *base.NewWei(105)
	r.runningFromCache([]types.Statement{second})
	if r.lastReconNote != "" {
		t.Errorf("unexpected note: %s", r.lastReconNote)
	}
}

// -----------------------------------------------------------------
// The tests below exercise the statements cache of #4194 (one file per holder and block) in memory,
// without a node.

// memConnection is a connection to the in-memory cache. With on, statements are written for any
// block older than the latest block's timestamp less five minutes.
//
// Three things about the in-memory cache shape these tests: the store is always on (NewStore), so
// "cache off" means the statements kind is not enabled; there is one memory for every store, so
// each test keeps to its own blocks; and reading an item drains it, so a second read needs a
// second write.
func memConnection(t *testing.T, on bool) *rpc.Connection {
	t.Helper()
	store, err := cache.NewStore(&cache.StoreOptions{
		Location:   cache.MemoryCache,
		Chain:      "mainnet",
		Enabled:    true,
		EnabledMap: map[walk.CacheType]bool{walk.Cache_Statements: on},
	})
	if err != nil {
		t.Fatal(err)
	}
	store.SetLatest(tbTimestamp + 3600)
	return &rpc.Connection{Chain: "mainnet", Store: store}
}

const tbTimestamp = base.Timestamp(1_600_000_000)

var tbOther = base.HexToAddress("0xa0b86991c6218b36c1d19d4a2e9eb0ce3606eb48") // USDC

// legacyFile is a statement file under its name before #4194, so a test can put one in the cache.
type legacyFile struct {
	types.LegacyStatementLocator
}

func (l *legacyFile) MarshalCache(writer io.Writer) error {
	return base.WriteValue(writer, []types.Statement{})
}

// A block's statements, every asset and transaction, go into one file and come back in order.
func TestBlockOfStatementsRoundTrip(t *testing.T) {
	r := tbReconciler()
	r.Connection = memConnection(t, true)

	stmts := []types.Statement{*tbStatement(3, 50, 0), *tbStatement(7, 0, 20)}
	stmts[1].Asset = tbOther
	const bn = base.Blknum(2000)
	if err := r.statementsToCache(bn, tbTimestamp, stmts); err != nil {
		t.Fatal(err)
	}

	got, found := r.statementsFromCache(bn)
	if !found {
		t.Fatal("block not found in the cache")
	}
	if len(got) != 2 {
		t.Fatalf("got %d statements, want 2", len(got))
	}
	for i := range got {
		if got[i].Asset != stmts[i].Asset || got[i].TransactionIndex != stmts[i].TransactionIndex ||
			got[i].AmountIn.Cmp(&stmts[i].AmountIn) != 0 || got[i].AmountOut.Cmp(&stmts[i].AmountOut) != 0 {
			t.Errorf("statement %d: got %s %d, want %s %d", i, got[i].Asset.Hex(), got[i].TransactionIndex, stmts[i].Asset.Hex(), stmts[i].TransactionIndex)
		}
	}

	if _, found := r.statementsFromCache(bn + 1); found {
		t.Error("found a block that was never written")
	}

	// a block with no statements is written too, so a later run finds it
	if err := r.statementsToCache(bn+2, tbTimestamp, []types.Statement{}); err != nil {
		t.Fatal(err)
	}
	if got, found := r.statementsFromCache(bn + 2); !found || len(got) != 0 {
		t.Errorf("empty block: found %v with %d statements, want found with none", found, len(got))
	}
}

// On a miss, the files of older versions for the block's transactions go: the all-assets one
// (asset 0x0) and those of the assets asked for. Others stay for --decache.
func TestMissRemovesOldStatementFiles(t *testing.T) {
	r := tbReconciler()
	r.Opts.AssetFilters = []base.Address{tbAsset}
	r.Connection = memConnection(t, true)

	old := func(asset base.Address, txid base.Txnum) *legacyFile {
		return &legacyFile{types.LegacyStatementLocator{Holder: tbHolder, Asset: asset, BlockNumber: tbBlock, TransactionIndex: txid}}
	}
	files := []struct {
		file *legacyFile
		gone bool
	}{
		{old(base.ZeroAddr, 3), true},
		{old(tbAsset, 3), true},
		{old(tbOther, 3), false}, // not asked for
		{old(base.ZeroAddr, 4), false}, // not one of the block's transactions in this run
	}
	for _, f := range files {
		if err := r.Connection.Store.Write(f.file); err != nil {
			t.Fatal(err)
		}
	}
	if dir, name, _ := files[0].file.CacheLocations(); name != tbHolder.Hex()[2:]+"-0-000001000-00003" || dir != "statements/00/00/00" {
		t.Errorf("old name = %s/%s, want statements/00/00/00/%s-0-000001000-00003", dir, name, tbHolder.Hex()[2:])
	}

	r.removeOldStatements(tbBlock, []base.Txnum{3})

	for _, f := range files {
		// the in-memory cache reports a missing item as size zero, not as an error
		info, err := r.Connection.Store.Stat(f.file)
		if gone := err != nil || info.Size() == 0; gone != f.gone {
			t.Errorf("%s tx %d: gone = %v, want %v", f.file.Asset.Hex(), f.file.TransactionIndex, gone, f.gone)
		}
	}
}

// The first-in-run rule applies only to a run that starts partway, and only to an asset with no
// statement yet in the run.
func TestFirstInRunRule(t *testing.T) {
	r := tbReconciler()
	keys := []assetHolder{tbKey()}

	if r.hasFirstInRun(keys) {
		t.Error("a run from the start has no first-in-run blocks")
	}

	r.Opts.StartsPartway = true
	if !r.hasFirstInRun(keys) {
		t.Error("an asset with no running balance in a partway run is first in the run")
	}

	earlier := *tbStatement(1, 10, 0)
	earlier.BlockNumber = tbBlock - 5
	r.runningFromCache([]types.Statement{earlier})
	if r.hasFirstInRun(keys) {
		t.Error("an asset with a running balance is not first in the run")
	}
	if !r.hasFirstInRun([]assetHolder{tbKey(), newAssetHolderKey(tbOther, tbHolder)}) {
		t.Error("one new asset in the block is enough")
	}
}

// In a partway run, a cached block holding an asset's first block in the run is not read.
func TestFirstInRunBlockNotReadFromCache(t *testing.T) {
	r := tbReconciler()
	r.Opts.StartsPartway = true
	r.Connection = memConnection(t, true)
	const bn = base.Blknum(3000)
	if err := r.statementsToCache(bn, tbTimestamp, []types.Statement{*tbStatement(0, 50, 0)}); err != nil {
		t.Fatal(err)
	}

	if pb := r.newPendingBlock(tbTimedNode(bn, 0)); pb.fromCache {
		t.Error("read the asset's first block in a partway run from the cache")
	}

	earlier := *tbStatement(1, 10, 0)
	earlier.BlockNumber = tbBlock - 5
	r.runningFromCache([]types.Statement{earlier})
	// the read above drained the in-memory item, so write it again
	if err := r.statementsToCache(bn, tbTimestamp, []types.Statement{*tbStatement(0, 50, 0)}); err != nil {
		t.Fatal(err)
	}
	if pb := r.newPendingBlock(tbTimedNode(bn, 0)); !pb.fromCache {
		t.Error("did not read a later block from the cache")
	}
}

// Which assets a block is worked out for, for the three runs of #4194 (decision 2, design C):
// --asset without the cache works out only that asset; --asset with the cache works out every
// asset, so the cache holds whole blocks; a normal run works out every asset either way.
func TestWhichAssetsAreBuilt(t *testing.T) {
	tests := []struct {
		name     string
		filters  []base.Address
		cacheOn  bool
		buildAll bool
		want     []base.Address
	}{
		{"--asset, cache off", []base.Address{tbAsset}, false, false, []base.Address{tbAsset}},
		{"--asset, cache on", []base.Address{tbAsset}, true, true, nil},
		{"normal, cache on", nil, true, false, nil},
	}
	for _, tt := range tests {
		r := tbReconciler()
		r.Opts.AssetFilters = tt.filters
		r.Connection = memConnection(t, tt.cacheOn)
		pb := r.newPendingBlock(tbTimedNode(4000, 0))
		if pb.buildAll != tt.buildAll {
			t.Errorf("%s: buildAll = %v, want %v", tt.name, pb.buildAll, tt.buildAll)
		}
		if got := r.buildFilters(pb); !slices.Equal(got, tt.want) {
			t.Errorf("%s: buildFilters = %v, want %v", tt.name, got, tt.want)
		}
	}

	// Outside of statements there is no block: only the assets asked for.
	r := tbReconciler()
	r.Opts.AssetFilters = []base.Address{tbAsset}
	if got := r.buildFilters(nil); !slices.Equal(got, []base.Address{tbAsset}) {
		t.Errorf("no block: buildFilters = %v, want only the asset asked for", got)
	}

	// --fourbytes and --reverted leave transactions out, so nothing is worked out to be cached.
	r.Connection = memConnection(t, true)
	r.Opts.NoCacheWrite = true
	if pb := r.newPendingBlock(tbTimedNode(4000, 0)); pb.buildAll {
		t.Error("buildAll in a run that may leave transactions out")
	}
}

// Only the assets asked for come back; all of them when none were.
func TestAskedFor(t *testing.T) {
	stmts := []types.Statement{*tbStatement(1, 1, 0), *tbStatement(2, 2, 0)}
	stmts[1].Asset = tbOther

	r := tbReconciler()
	if got := r.askedFor(stmts); len(got) != 2 {
		t.Errorf("no filter: got %d statements, want 2", len(got))
	}
	r.Opts.AssetFilters = []base.Address{tbOther}
	if got := r.askedFor(stmts); len(got) != 1 || got[0].Asset != tbOther {
		t.Errorf("filter: got %v, want only the asset asked for", got)
	}
}

// tbTimedNode is a transaction alone in its list, in block bn, with a timestamp old enough to be
// final.
func tbTimedNode(bn base.Blknum, txid base.Txnum) *types.AppNode[types.Transaction] {
	trans := &types.Transaction{BlockNumber: bn, TransactionIndex: txid, Timestamp: tbTimestamp}
	app := &types.NodeAppearance{BlockNumber: bn, TransactionIndex: txid}
	return types.NewAppNode(app, trans)
}
