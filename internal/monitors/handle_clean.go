// Copyright 2021 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.

package monitorsPkg

import (
	"sort"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/monitor"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/output"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// HandleClean handles the chifra monitors --clean command. With addresses, it cleans only
// those monitors; with none, it cleans every monitor. Test mode never changes a monitor (#4157).
func (opts *MonitorsOptions) HandleClean(rCtx *output.RenderCtx) error {
	chain := opts.Globals.Chain
	testMode := opts.Globals.TestMode

	fetchData := func(modelChan chan types.Modeler, errorChan chan error) {
		if testMode && len(opts.Addrs) == 0 {
			logger.Info("Cleaning every monitor is not tested in test mode.")
			return
		}

		_, monArray := GetMonitorMap(chain)
		for _, mon := range selectToClean(monArray, opts.Addrs) {
			unlockMonitors, err := monitor.LockMonitors(chain, []string{mon.Address.Hex()})
			if err != nil {
				errorChan <- err
				return
			}
			s, err := cleanOne(mon, testMode, opts.Staged)
			unlockMonitors()
			if err != nil {
				errorChan <- err
				return
			}
			if s.SizeThen > 0 {
				modelChan <- &s
			}
		}
	}

	extraOpts := map[string]any{
		"staged": opts.Staged,
	}
	return output.StreamMany(rCtx, fetchData, opts.Globals.OutputOptsWithExtra(extraOpts))
}

// selectToClean returns the monitors named in addrs, or every monitor if addrs is empty.
// A named address with no monitor is skipped.
func selectToClean(monArray []*monitor.Monitor, addrs []string) []*monitor.Monitor {
	if len(addrs) == 0 {
		return monArray
	}
	named := make(map[base.Address]bool, len(addrs))
	for _, addr := range addrs {
		named[base.HexToAddress(addr)] = true
	}
	ret := make([]*monitor.Monitor, 0, len(addrs))
	for _, mon := range monArray {
		if named[mon.Address] {
			ret = append(ret, mon)
		}
	}
	return ret
}

// cleanOne removes duplicate appearances from one monitor. It deletes and removes the monitor if
// it was empty, or if staged is set and the monitor is staged. In test mode it changes nothing and
// reports a made-up result, so the output does not depend on what the monitor holds.
func cleanOne(mon *monitor.Monitor, testMode, staged bool) (types.MonitorClean, error) {
	s := types.MonitorClean{
		Address: mon.Address,
		Staged:  mon.Staged,
	}

	if testMode {
		s.SizeThen = 10
		s.SizeNow = 8
		s.Dups = 10 - 8
		return s, nil
	}

	then, now, err := mon.RemoveDups()
	if err != nil {
		return s, err
	}
	s.SizeThen = int64(then)
	s.SizeNow = int64(now)
	s.Dups = s.SizeThen - s.SizeNow
	s.Removed = staged && mon.Staged
	if s.Removed || s.SizeNow == 0 {
		mon.Close()
		_ = mon.Delete()
		_, _ = mon.Remove()
	}
	return s, nil
}

func GetMonitorMap(chain string) (map[base.Address]*monitor.Monitor, []*monitor.Monitor) {
	monitorChan := make(chan monitor.Monitor)

	go monitor.ListExistingMonitors(chain, monitorChan)

	monMap := make(map[base.Address]*monitor.Monitor)
	monArray := []*monitor.Monitor{}
	for mon := range monitorChan {
		switch mon.Address {
		case base.NotAMonitor:
			close(monitorChan)
		default:
			monMap[mon.Address] = &mon
			monArray = append(monArray, &mon)
		}
	}

	sort.Slice(monArray, func(i, j int) bool {
		return monArray[i].Address.Hex() < monArray[j].Address.Hex()
	})

	return monMap, monArray
}
