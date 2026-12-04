package monitor

import (
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/file"
)

// readBack opens the monitor fresh and returns its last scanned block and appearance count.
func readBack(t *testing.T, mon *Monitor) (uint32, int64) {
	t.Helper()
	again := Monitor{Address: mon.Address, Chain: mon.Chain, Staged: mon.Staged}
	if err := again.ReadMonitorHeader(); err != nil {
		t.Fatal(err)
	}
	again.Close()
	return again.Header.LastScanned, again.Count()
}

func Test_TruncateTo_Empty(t *testing.T) {
	mon, _ := NewMonitorStaged("mainnet", "0x049029dd41661e58f99271a0112dfd34695f7000")
	file.Remove(mon.Path())
	defer file.Remove(mon.Path())
	if err := mon.WriteMonHeader(false, 2002003, true /* force */); err != nil {
		t.Fatal(err)
	}

	removed, err := mon.TruncateTo("mainnet", 1000)
	if err != nil {
		t.Fatal(err)
	}
	if removed {
		t.Error("an empty monitor reported removing appearances")
	}
	if last, cnt := readBack(t, &mon); last != 1000 || cnt != 0 {
		t.Errorf("got lastScanned %d and %d records, want 1000 and 0", last, cnt)
	}
}

func Test_TruncateTo_Appearances(t *testing.T) {
	mon := GetTestMonitor(t) // three appearances at 1001001-1001003, scanned to 2002003
	defer file.Remove(mon.Path())

	removed, err := mon.TruncateTo("mainnet", 1001001)
	if err != nil {
		t.Fatal(err)
	}
	if !removed {
		t.Error("expected appearances to be removed")
	}
	if last, cnt := readBack(t, &mon); last != 1001001 || cnt != 1 {
		t.Errorf("got lastScanned %d and %d records, want 1001001 and 1", last, cnt)
	}
}
