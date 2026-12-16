// Copyright 2021 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.

package monitor

import (
	"os"
	"path/filepath"
	"sort"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/config"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/file"
)

// LockMonitors keeps other processes from changing these addresses' monitors until the returned
// function is called (#4093). The in-process mutex (lockForAddress) does not reach other processes,
// such as a monitor service running beside a manual chifra export. It waits while another process
// holds a lock.
//
// Each address gets its own lock file (monitors/locks/<address>.lock), never the monitor file
// itself: an fcntl lock belongs to the process and is dropped when any of its handles to the file
// is closed, and the monitor file is opened and closed many times while it is written. The kernel
// releases the locks if the process dies, so none can be left behind. Addresses are locked in
// sorted order so two processes locking overlapping lists cannot wait on each other forever.
func LockMonitors(chain string, addrs []string) (func(), error) {
	sorted := make([]string, 0, len(addrs))
	seen := make(map[base.Address]bool, len(addrs))
	for _, addr := range addrs {
		a := base.HexToAddress(addr)
		if !seen[a] {
			seen[a] = true
			sorted = append(sorted, a.Hex())
		}
	}
	sort.Strings(sorted)

	folder := filepath.Join(config.PathToCache(chain), "monitors", "locks")
	if err := os.MkdirAll(folder, 0755); err != nil {
		return func() {}, err
	}

	held := make([]*os.File, 0, len(sorted))
	unlock := func() {
		for i := len(held) - 1; i >= 0; i-- {
			_ = file.Unlock(held[i])
			held[i].Close()
		}
	}

	for _, addr := range sorted {
		f, err := os.OpenFile(filepath.Join(folder, addr+".lock"), os.O_RDWR|os.O_CREATE, 0666)
		if err != nil {
			unlock()
			return func() {}, err
		}
		if err := file.LockWait(f); err != nil {
			f.Close()
			unlock()
			return func() {}, err
		}
		held = append(held, f)
	}

	return unlock, nil
}
