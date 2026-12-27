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
)

// HandleDecache handles chifra export --decache, limited to --first_block/--last_block when given
func (opts *ExportOptions) HandleDecache(rCtx *output.RenderCtx, monitorArray []monitor.Monitor) error {
	br := ranges.BlockRange{First: opts.FirstBlock, Last: opts.LastBlock}
	fetchData := func(modelChan chan types.Modeler, errorChan chan error) {
		doIt := true
		for _, mon := range monitorArray {
			if doIt && !opts.Globals.IsApiMode() && !usage.QueryUser(mon.GetRemoveWarning(br), "Not decaching") {
				continue
			}
			doIt = false
			showProgress := opts.Globals.ShowProgressNotTesting()
			if result, err := mon.Decache(opts.Conn, br, showProgress); err != nil {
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
