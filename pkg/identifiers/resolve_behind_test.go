package identifiers

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/config"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/tslib"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/utils"
)

// The far-behind warning fires only when a period range reaches more than one day of blocks
// past the end of the timestamp file.
func TestTimestampsBehind(t *testing.T) {
	chain := utils.GetTestChain()
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", dir)
	folder := filepath.Join(dir, "unchained", chain)
	if err := os.MkdirAll(folder, 0755); err != nil {
		t.Fatal(err)
	}
	const n = 1000
	records := make([]tslib.TimestampRecord, n)
	for i := range records {
		records[i] = tslib.TimestampRecord{Bn: uint32(i), Ts: uint32(1_600_000_000 + 12*i)}
	}
	fp, err := os.Create(filepath.Join(folder, "ts.bin"))
	if err != nil {
		t.Fatal(err)
	}
	_ = binary.Write(fp, binary.LittleEndian, records)
	fp.Close()
	tslib.ClearCache(chain)
	t.Cleanup(func() { tslib.ClearCache(chain) })

	oneDay := base.Blknum(86400 / config.GetBlockTime(chain))
	cases := []struct {
		end      base.Blknum
		wantWarn bool
	}{
		{500, false},           // inside the file
		{n, false},             // right at the end
		{n + 300, false},       // a few minutes behind
		{n + oneDay, false},    // exactly one day: not more than a day
		{n + oneDay + 1, true}, // more than a day
		{n + 1_345_720, true},  // months behind
	}
	for _, c := range cases {
		if _, warn := timestampsBehind(chain, c.end); warn != c.wantWarn {
			t.Errorf("timestampsBehind(end=%d) warns = %v; want %v", c.end, warn, c.wantWarn)
		}
	}
}
