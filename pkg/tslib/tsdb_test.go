package tslib

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/utils"
)

const fakeGenesisTs = 1_600_000_000
const fakeBlockTime = 12

// withFakeTimestamps writes a timestamp file of n records (block i at fakeGenesisTs + 12*i)
// into a temporary folder, points the index path at it with XDG_CACHE_HOME, and clears the
// in-memory copy before and after the test.
func withFakeTimestamps(t *testing.T, n int) string {
	t.Helper()
	chain := utils.GetTestChain()
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", dir)

	folder := filepath.Join(dir, "unchained", chain)
	if err := os.MkdirAll(folder, 0755); err != nil {
		t.Fatal(err)
	}
	records := make([]TimestampRecord, n)
	for i := range records {
		records[i] = TimestampRecord{Bn: uint32(i), Ts: uint32(fakeGenesisTs + fakeBlockTime*i)}
	}
	fp, err := os.Create(filepath.Join(folder, "ts.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(fp, binary.LittleEndian, records); err != nil {
		t.Fatal(err)
	}
	fp.Close()

	ClearCache(chain)
	t.Cleanup(func() { ClearCache(chain) })
	return chain
}

func TestTsdb_CountAndLookups(t *testing.T) {
	chain := withFakeTimestamps(t, 1000)

	if n, err := NTimestamps(chain); err != nil || n != 1000 {
		t.Fatalf("NTimestamps = %d, %v; want 1000", n, err)
	}

	rec, err := FromBn(chain, 10)
	if err != nil || rec.Ts != fakeGenesisTs+120 {
		t.Fatalf("FromBn(10) = %+v, %v", rec, err)
	}
	if _, err := FromBn(chain, 1000); err == nil {
		t.Fatal("FromBn past the end of the file should fail")
	}

	// The file's rule: the last block at or before the time.
	cases := []struct {
		ts   base.Timestamp
		want uint32
	}{
		{fakeGenesisTs, 0},
		{fakeGenesisTs + 11, 0},
		{fakeGenesisTs + 12, 1},
		{fakeGenesisTs + 13, 1},
		{fakeGenesisTs + 12*999, 999},
	}
	for _, c := range cases {
		rec, err := FromTs(chain, c.ts)
		if err != nil || rec.Bn != c.want {
			t.Errorf("FromTs(%d) = %+v, %v; want block %d", c.ts, rec, err, c.want)
		}
	}

	if _, err := FromTs(chain, fakeGenesisTs-1); err == nil {
		t.Error("FromTs before the first block should fail")
	}
	if _, err := FromTs(chain, fakeGenesisTs+12*2000); err != ErrInTheFuture {
		t.Errorf("FromTs past the end of the file: err = %v; want ErrInTheFuture", err)
	}
}

func TestTsdb_ClearCacheSeesGrowth(t *testing.T) {
	chain := withFakeTimestamps(t, 100)
	if n, _ := NTimestamps(chain); n != 100 {
		t.Fatalf("NTimestamps = %d; want 100", n)
	}

	// Append 50 records, as the scraper does, then clear.
	path := filepath.Join(os.Getenv("XDG_CACHE_HOME"), "unchained", chain, "ts.bin")
	fp, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		t.Fatal(err)
	}
	more := make([]TimestampRecord, 50)
	for i := range more {
		bn := 100 + i
		more[i] = TimestampRecord{Bn: uint32(bn), Ts: uint32(fakeGenesisTs + fakeBlockTime*bn)}
	}
	_ = binary.Write(fp, binary.LittleEndian, more)
	fp.Close()

	if n, _ := NTimestamps(chain); n != 100 {
		t.Fatalf("before ClearCache, NTimestamps = %d; want the saved 100", n)
	}
	ClearCache(chain)
	if n, _ := NTimestamps(chain); n != 150 {
		t.Fatalf("after ClearCache, NTimestamps = %d; want 150", n)
	}
	if rec, err := FromBn(chain, 149); err != nil || rec.Bn != 149 {
		t.Fatalf("FromBn(149) = %+v, %v", rec, err)
	}
}

// Run with -race: lookups, counts and clears at the same time must not race or panic.
func TestTsdb_ConcurrentLookupsAndClears(t *testing.T) {
	chain := withFakeTimestamps(t, 5000)

	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 2000; i++ {
				bn := base.Blknum((g*2000 + i) % 5000)
				if rec, err := FromBn(chain, bn); err != nil || base.Blknum(rec.Bn) != bn {
					t.Errorf("FromBn(%d) = %+v, %v", bn, rec, err)
					return
				}
				ts := base.Timestamp(fakeGenesisTs + fakeBlockTime*int(bn))
				if rec, err := FromTs(chain, ts); err != nil || base.Blknum(rec.Bn) != bn {
					t.Errorf("FromTs(%d) = %+v, %v", ts, rec, err)
					return
				}
				if n, err := NTimestamps(chain); err != nil || n != 5000 {
					t.Errorf("NTimestamps = %d, %v", n, err)
					return
				}
			}
		}(g)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			ClearCache(chain)
		}
	}()
	wg.Wait()
}
