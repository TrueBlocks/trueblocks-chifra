// Copyright 2016, 2026 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.

package monitorsPkg

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/config"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/file"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/monitor"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/output"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// HandleTruncate removes the appearances after opts.Truncate from the given monitors (or from every
// monitor with --all) and marks each as scanned only to that block, so the next export rebuilds the
// rest from the index. With --dry_run it reports what would be removed and changes nothing. An
// address with no monitor is reported in the log and skipped; a monitor already scanned no further
// than the block is left alone. Deleted (but not removed) monitors are truncated like any other.
func (opts *MonitorsOptions) HandleTruncate(rCtx *output.RenderCtx) error {
	chain := opts.Globals.Chain
	block := uint32(opts.Truncate)

	fetchData := func(modelChan chan types.Modeler, errorChan chan error) {
		for _, addr := range opts.truncateAddresses() {
			if rCtx.WasCanceled() {
				return
			}

			mon, _ := monitor.NewMonitor(chain, addr, false /* create */)
			if !file.FileExists(mon.Path()) {
				logger.Warn("No monitor was found for address", addr.Hex()+". Skipped.")
				continue
			}

			msg, err := truncateMonitor(chain, &mon, block, opts.DryRun)
			if err != nil {
				errorChan <- fmt.Errorf("monitor %s: %w", addr.Hex(), err)
				continue
			}
			modelChan <- msg
		}
	}

	opts.Globals.NoHeader = true
	return output.StreamMany(rCtx, fetchData, opts.Globals.OutputOpts())
}

// truncateAddresses returns the addresses to truncate: those given, or every existing (not staged)
// monitor with --all.
func (opts *MonitorsOptions) truncateAddresses() []base.Address {
	ret := []base.Address{}
	if !opts.All {
		for _, addr := range opts.Addrs {
			ret = append(ret, base.HexToAddress(addr))
		}
		return ret
	}

	walkFunc := func(path string, info fs.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() && info.Name() == "staging" {
			return filepath.SkipDir
		}
		if !info.IsDir() && strings.HasSuffix(path, monitor.Ext) {
			if addr, err := base.AddressFromPath(path, monitor.Ext); err == nil && !addr.IsZero() {
				ret = append(ret, addr)
			}
		}
		return nil
	}
	_ = filepath.Walk(filepath.Join(config.PathToCache(opts.Globals.Chain), "monitors"), walkFunc)
	return ret
}

// truncateMonitor truncates one monitor (or, for a dry run, only counts) and returns a message saying
// what was done.
func truncateMonitor(chain string, mon *monitor.Monitor, block uint32, dryRun bool) (*types.Message, error) {
	addr := mon.Address.Hex()

	if err := mon.ReadMonitorHeader(); err != nil {
		mon.Close()
		return nil, err
	}
	lastScanned := mon.Header.LastScanned
	apps, _, err := mon.ReadAndFilterAppearances(types.NewEmptyFilter(), true /* withCount */)
	mon.Close()
	if err != nil {
		return nil, err
	}

	if block >= lastScanned {
		return &types.Message{
			Msg: fmt.Sprintf("Monitor %s is scanned only to block %d. Nothing to do.", addr, lastScanned),
		}, nil
	}

	nRemoved := 0
	for _, app := range apps {
		if app.BlockNumber > block {
			nRemoved++
		}
	}

	if dryRun {
		return &types.Message{
			Msg: fmt.Sprintf("Monitor %s: would remove %d appearances and set its last scanned block from %d to %d.", addr, nRemoved, lastScanned, block),
			Num: int64(nRemoved),
		}, nil
	}

	if _, err := mon.TruncateTo(chain, block); err != nil {
		return nil, err
	}
	return &types.Message{
		Msg: fmt.Sprintf("Monitor %s: removed %d appearances and set its last scanned block from %d to %d.", addr, nRemoved, lastScanned, block),
		Num: int64(nRemoved),
	}, nil
}
