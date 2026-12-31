// Copyright 2021 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.

package exportPkg

import (
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/monitor"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/output"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/ranges"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/usage"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/walk"
)

// HandleDecache handles chifra export --decache, limited to --first_block/--last_block when given
// and to the kinds of cached item the data options name (all of them when none is given).
func (opts *ExportOptions) HandleDecache(rCtx *output.RenderCtx, monitorArray []monitor.Monitor) error {
	br := ranges.BlockRange{First: opts.FirstBlock, Last: opts.LastBlock}
	kinds, note := opts.decacheKinds()
	fetchData := func(modelChan chan types.Modeler, errorChan chan error) {
		doIt := true
		for _, mon := range monitorArray {
			if doIt && !opts.Globals.IsApiMode() && !usage.QueryUser(mon.GetRemoveWarning(br, kinds, note), "Not decaching") {
				continue
			}
			doIt = false
			showProgress := opts.Globals.ShowProgressNotTesting()
			if result, err := mon.Decache(opts.Conn, br, kinds, showProgress); err != nil {
				errorChan <- err
				continue
			} else {
				modelChan <- &types.Message{
					Msg: result,
				}
			}
		}
	}
	opts.Globals.NoHeader = true
	return output.StreamMany(rCtx, fetchData, opts.Globals.OutputOpts())
}

// decacheKinds turns the data options into the kinds of cached item to remove: each option the kind
// it caches. None means every kind. Receipts and logs are cached inside their transactions, so
// --receipts and --logs remove the transactions; note says so for the question asked first.
// Withdrawals are kept in their block's payouts, so --withdrawals removes the payouts of the
// blocks that paid the address. (--neighbors, --transfers, --assets and --appearances are
// refused in validateExport.)
func (opts *ExportOptions) decacheKinds() ([]walk.CacheType, string) {
	kinds := make([]walk.CacheType, 0)
	note := ""
	if opts.Receipts || opts.Logs {
		kinds = append(kinds, walk.Cache_Transactions)
		note = "removes transactions, which hold receipts and logs"
	}
	if opts.Traces {
		kinds = append(kinds, walk.Cache_Traces)
	}
	if opts.Statements {
		kinds = append(kinds, walk.Cache_Statements)
	}
	if opts.Withdrawals {
		kinds = append(kinds, walk.Cache_Payouts)
	}
	if opts.Approvals {
		kinds = append(kinds, walk.Cache_Approvals)
	}
	if opts.Balances {
		kinds = append(kinds, walk.Cache_State)
	}
	return kinds, note
}
