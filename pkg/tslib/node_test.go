package tslib

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/config"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/utils"
)

// fakeNode is a chain whose block times are given by ts. Its newest block is len(ts)-1.
type fakeNode struct {
	ts   []base.Timestamp
	fail bool
}

func (f *fakeNode) BlockTimestamp(bn base.Blknum) (base.Timestamp, error) {
	if f.fail {
		return 0, errors.New("node is down")
	}
	if bn >= base.Blknum(len(f.ts)) {
		return 0, errors.New("not found")
	}
	return f.ts[bn], nil
}

func (f *fakeNode) Newest() (base.Blknum, base.Timestamp, error) {
	if f.fail {
		return 0, 0, errors.New("node is down")
	}
	n := len(f.ts) - 1
	return base.Blknum(n), f.ts[n], nil
}

// withFakeChain writes the first inFile blocks of chainTs to a temporary timestamp file and
// makes the node answer from all of chainTs.
func withFakeChain(t *testing.T, chainTs []base.Timestamp, inFile int) (string, *fakeNode) {
	t.Helper()
	chain := utils.GetTestChain()
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", dir)
	folder := filepath.Join(dir, "unchained", chain)
	if err := os.MkdirAll(folder, 0755); err != nil {
		t.Fatal(err)
	}
	records := make([]TimestampRecord, inFile)
	for i := range records {
		records[i] = TimestampRecord{Bn: uint32(i), Ts: uint32(chainTs[i])}
	}
	fp, err := os.Create(filepath.Join(folder, "ts.bin"))
	if err != nil {
		t.Fatal(err)
	}
	_ = binary.Write(fp, binary.LittleEndian, records)
	fp.Close()

	node := &fakeNode{ts: chainTs}
	saved := newNodeReader
	newNodeReader = func(string) nodeReader { return node }
	perChainNode.Delete(chain)
	ClearCache(chain)
	t.Cleanup(func() {
		newNodeReader = saved
		perChainNode.Delete(chain)
		ClearCache(chain)
	})
	return chain, node
}

func nodeCalls(chain string) int {
	s := nodeFor(chain)
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.nodeCalls
}

// bruteAtOrBefore is the file's rule: the last block whose time is <= ts.
func bruteAtOrBefore(chainTs []base.Timestamp, ts base.Timestamp) base.Blknum {
	i := sort.Search(len(chainTs), func(i int) bool { return chainTs[i] > ts })
	return base.Blknum(i - 1)
}

func regularChain(n int) []base.Timestamp {
	out := make([]base.Timestamp, n)
	for i := range out {
		out[i] = base.Timestamp(fakeGenesisTs + 12*i)
	}
	return out
}

func missedSlotsChain(n int) []base.Timestamp {
	out := make([]base.Timestamp, n)
	ts := base.Timestamp(fakeGenesisTs)
	for i := range out {
		out[i] = ts
		ts += 12
		if i%7 == 3 || i%31 == 0 {
			ts += 12 // an empty slot
		}
	}
	return out
}

func sharedSecondsChain(n int) []base.Timestamp {
	out := make([]base.Timestamp, n)
	for i := range out {
		out[i] = base.Timestamp(fakeGenesisTs + i/4) // four blocks per second
	}
	return out
}

func TestNode_TsToBnMatchesFileRule(t *testing.T) {
	chains := map[string][]base.Timestamp{
		"regular":       regularChain(6000),
		"missed slots":  missedSlotsChain(6000),
		"shared second": sharedSecondsChain(6000),
	}
	for name, chainTs := range chains {
		t.Run(name, func(t *testing.T) {
			chain, _ := withFakeChain(t, chainTs, 4000)
			newestTs := chainTs[len(chainTs)-1]
			start := chainTs[3999] + 1 // first time past the end of the file
			for ts := start; ts < newestTs; ts += 5 {
				got, err := FromTsToBn(chain, ts)
				want := bruteAtOrBefore(chainTs, ts)
				if err != nil || got != want {
					t.Fatalf("FromTsToBn(%d) = %d, %v; want %d", ts, got, err, want)
				}
			}
			// The same rule inside the file, for comparison.
			for ts := chainTs[0]; ts < chainTs[3999]; ts += 97 {
				got, err := FromTsToBn(chain, ts)
				if want := bruteAtOrBefore(chainTs, ts); err != nil || got != want {
					t.Fatalf("inside the file FromTsToBn(%d) = %d, %v; want %d", ts, got, err, want)
				}
			}
		})
	}
}

func TestNode_TsToBnFewCalls(t *testing.T) {
	chainTs := missedSlotsChain(200_000)
	chain, _ := withFakeChain(t, chainTs, 1000)
	ts := chainTs[150_000] + 5
	before := nodeCalls(chain)
	got, err := FromTsToBn(chain, ts)
	if want := bruteAtOrBefore(chainTs, ts); err != nil || got != want {
		t.Fatalf("FromTsToBn = %d, %v; want %d", got, err, want)
	}
	if calls := nodeCalls(chain) - before; calls > 12 {
		t.Errorf("one lookup took %d node calls; want a handful", calls)
	} else {
		t.Logf("one lookup across a 199,000-block gap took %d node calls", calls)
	}
}

func TestNode_BnToTs(t *testing.T) {
	chainTs := regularChain(6000)
	chain, _ := withFakeChain(t, chainTs, 4000)

	if ts, err := FromBnToTs(chain, 10); err != nil || ts != chainTs[10] {
		t.Fatalf("inside the file: %d, %v", ts, err)
	}
	if calls := nodeCalls(chain); calls != 0 {
		t.Fatalf("a lookup inside the file made %d node calls; want 0", calls)
	}
	for _, bn := range []base.Blknum{4000, 4001, 5000, 5999} {
		if ts, err := FromBnToTs(chain, bn); err != nil || ts != chainTs[bn] {
			t.Errorf("FromBnToTs(%d) = %d, %v; want %d", bn, ts, err, chainTs[bn])
		}
	}
	if _, err := FromBnToTs(chain, 6000); err == nil {
		t.Error("a block after the newest block must be an error")
	}
	// The file-only lookup still refuses blocks past the end of the file.
	if _, err := FromBn(chain, 4000); err == nil {
		t.Error("FromBn must stay a file-only read")
	}
}

func TestNode_FutureEstimateFromNewest(t *testing.T) {
	chainTs := regularChain(6000)
	chain, _ := withFakeChain(t, chainTs, 4000)
	newest := chainTs[5999]
	// Counted forward from the newest block, using the chain's configured block time.
	secs := 1300
	want := base.Blknum(5999) + base.Blknum(float64(secs)/config.GetBlockTime(chain))
	got, err := FromTsToBn(chain, newest+base.Timestamp(secs))
	if err != nil || got != want {
		t.Fatalf("future estimate = %d, %v; want %d", got, err, want)
	}
	if got, err := FromTsToBn(chain, newest); err != nil || got != 5999 {
		t.Fatalf("at the newest time = %d, %v; want 5999", got, err)
	}
}

func TestNode_StaleNewestIsRefreshed(t *testing.T) {
	chainTs := regularChain(8000)
	chain, node := withFakeChain(t, chainTs, 4000)
	node.ts = chainTs[:6000] // the node first reports 5999 as its newest block

	if _, err := FromBnToTs(chain, 5000); err != nil {
		t.Fatal(err)
	}
	node.ts = chainTs // the chain moves on within one block time

	if ts, err := FromBnToTs(chain, 7000); err != nil || ts != chainTs[7000] {
		t.Fatalf("FromBnToTs(7000) after the chain moved = %d, %v; want %d", ts, err, chainTs[7000])
	}
	if bn, err := FromTsToBn(chain, chainTs[7500]); err != nil || bn != 7500 {
		t.Fatalf("FromTsToBn after the chain moved = %d, %v; want 7500", bn, err)
	}
	if _, err := FromBnToTs(chain, 8000); err == nil {
		t.Error("a block after the refreshed newest block must still be an error")
	}
}

func TestNode_DateToBnUsesTheFix(t *testing.T) {
	chainTs := regularChain(6000)
	chain, _ := withFakeChain(t, chainTs, 4000)
	// fakeGenesisTs is 2020-09-13 12:26:40 UTC; block 4500 is 15 hours later.
	got, err := FromDateToBn(chain, "2020-09-14T03:26:40")
	if want := bruteAtOrBefore(chainTs, chainTs[4500]); err != nil || got != want {
		t.Fatalf("FromDateToBn = %d, %v; want %d", got, err, want)
	}
}

func TestNode_FailureIsAnError(t *testing.T) {
	chainTs := regularChain(6000)
	chain, node := withFakeChain(t, chainTs, 4000)
	node.fail = true
	if ts, err := FromBnToTs(chain, 4500); err == nil {
		t.Errorf("FromBnToTs with the node down = %d, nil; want an error", ts)
	}
	if bn, err := FromTsToBn(chain, chainTs[4500]); err == nil {
		t.Errorf("FromTsToBn with the node down = %d, nil; want an error", bn)
	}
	// Inside the file the node is not needed.
	if ts, err := FromBnToTs(chain, 10); err != nil || ts != chainTs[10] {
		t.Errorf("inside the file with the node down: %d, %v", ts, err)
	}
}
