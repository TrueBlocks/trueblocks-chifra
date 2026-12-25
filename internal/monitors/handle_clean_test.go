// Copyright 2021 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.

package monitorsPkg

import (
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/file"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/monitor"
)

// newEmptyMonitor writes an empty staged monitor, the kind a real clean deletes.
func newEmptyMonitor(t *testing.T, addr string) *monitor.Monitor {
	t.Helper()
	mon, _ := monitor.NewMonitorStaged("mainnet", addr)
	file.Remove(mon.Path())
	if err := mon.WriteMonHeader(false, 2002003, true /* force */); err != nil {
		t.Fatal(err)
	}
	if !file.FileExists(mon.Path()) {
		t.Fatal("test monitor was not written:", mon.Path())
	}
	return &mon
}

// A clean in test mode must leave the monitor alone, even an empty one (#4157).
func TestCleanOne_TestModeKeepsMonitor(t *testing.T) {
	mon := newEmptyMonitor(t, "0x4157000000000000000000000000000000000001")
	defer file.Remove(mon.Path())

	s, err := cleanOne(mon, true /* testMode */, true /* staged */)
	if err != nil {
		t.Fatal(err)
	}
	if !file.FileExists(mon.Path()) {
		t.Error("a test-mode clean removed the monitor")
	}
	if s.SizeThen != 10 || s.SizeNow != 8 || s.Dups != 2 || s.Removed {
		t.Errorf("got %d/%d/%d removed=%v, want the made-up 10/8/2 and not removed", s.SizeThen, s.SizeNow, s.Dups, s.Removed)
	}
}

// The same empty monitor is removed by a real clean, so the test above is not passing by accident.
func TestCleanOne_RealModeRemovesEmpty(t *testing.T) {
	mon := newEmptyMonitor(t, "0x4157000000000000000000000000000000000002")
	defer file.Remove(mon.Path())

	if _, err := cleanOne(mon, false /* testMode */, false /* staged */); err != nil {
		t.Fatal(err)
	}
	if file.FileExists(mon.Path()) {
		t.Error("a real clean kept an empty monitor")
	}
}

// With addresses, only those monitors are cleaned; with none, all of them.
func TestSelectToClean(t *testing.T) {
	a := &monitor.Monitor{Address: base.HexToAddress("0x1111111111111111111111111111111111111111")}
	b := &monitor.Monitor{Address: base.HexToAddress("0x2222222222222222222222222222222222222222")}
	all := []*monitor.Monitor{a, b}

	if got := selectToClean(all, nil); len(got) != 2 {
		t.Errorf("no addresses: got %d monitors, want 2", len(got))
	}
	got := selectToClean(all, []string{"0x2222222222222222222222222222222222222222", "0x3333333333333333333333333333333333333333"})
	if len(got) != 1 || got[0] != b {
		t.Errorf("named one existing and one missing: got %d monitors, want only the existing one", len(got))
	}
}
