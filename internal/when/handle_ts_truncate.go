// Copyright 2021 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.

package whenPkg

import (
	"fmt"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/output"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/tslib"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/usage"
)

// HandleTimestampsTruncate handles chifra when --timestamps --truncate <bn>
func (opts *WhenOptions) HandleTimestampsTruncate(rCtx *output.RenderCtx) error {
	_ = rCtx
	chain := opts.Globals.Chain

	if opts.Globals.TestMode {
		logger.Warn("Truncate option not tested.")
		return nil
	}

	cnt, err := tslib.NTimestamps(chain)
	if err != nil {
		return err
	}
	last := cnt - 1
	nRemoved := last - opts.Truncate

	warning := fmt.Sprintf("This will remove %d timestamps (blocks %d to %d) from the timestamps file.\n", nRemoved, opts.Truncate+1, last)
	if meta, err := opts.Conn.GetMetaData(false); err == nil && opts.Truncate < meta.Finalized {
		warning += fmt.Sprintf("The Unchained Index covers blocks up to %d. Those blocks will be missing timestamps\n", meta.Finalized)
		warning += "until you run `chifra when --timestamps --update`.\n"
	}
	warning += "Are you sure you want to truncate the timestamps file (Yn)? "

	if !usage.QueryUser(warning, "Not truncated") {
		return nil
	}

	if err := tslib.Truncate(chain, opts.Truncate+1); err != nil {
		return err
	}

	logger.Info(fmt.Sprintf("The timestamps file was truncated to block %d (%d timestamps removed).", opts.Truncate, nRemoved))
	return nil
}
