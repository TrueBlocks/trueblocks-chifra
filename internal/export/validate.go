// Copyright 2016, 2026 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.
/*
 * Parts of this file were auto generated. Edit only those parts of
 * the code inside of 'EXISTING_CODE' tags.
 */

package exportPkg

// EXISTING_CODE
import (
	"errors"
	"fmt"
	"strings"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/config"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/index"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/validate"
)

// EXISTING_CODE

// validateExport checks the options of the export command. Returns an error.
func (opts *ExportOptions) validateExport() error {
	opts.testLog()

	if opts.BadFlag != nil {
		return opts.BadFlag
	}

	chain := opts.Globals.Chain
	if !config.IsChainConfigured(chain) {
		return validate.Usage("chain {0} is not properly configured.", chain)
	}

	if err := opts.checkRelations(); err != nil {
		return err
	}

	// EXISTING_CODE
	if opts.LastBlock == 0 {
		opts.LastBlock = base.NOPOSN
	}

	if opts.MaxRecords == 0 {
		opts.MaxRecords = 250
	}

	// --summary summarizes the neighbors, so it implies --neighbors (and needs the same license)
	if opts.Summary {
		opts.Neighbors = true
	}

	// --decache with a data option removes only the kind of item that option caches; these five
	// cache nothing of their own (withdrawals are kept in their block's cache file).
	if opts.Globals.Decache {
		if opts.Withdrawals {
			return validate.Usage("{0} caches nothing of its own, so there is nothing to decache.", "--withdrawals")
		}
		if opts.Neighbors {
			return validate.Usage("{0} caches nothing of its own. Use {1} to remove the traces it reads.", "--neighbors", "--decache --traces")
		}
		if opts.Transfers {
			return validate.Usage("{0} caches nothing of its own, so there is nothing to decache.", "--transfers")
		}
		if opts.Assets {
			return validate.Usage("{0} caches nothing of its own, so there is nothing to decache.", "--assets")
		}
		if opts.Appearances {
			return validate.Usage("The appearances are the monitor. Use {0} with no data option to remove it.", "--decache")
		}
	}

	key := config.GetKey("trueblocks").License
	if opts.Neighbors && !strings.Contains(key, "+neighbors") {
		return validate.Usage("The {0} option requires a license key. Please contact us in our discord.", "--neighbors")
	}

	if which, tooMany := opts.tooMany(); tooMany {
		return validate.Usage("Please choose only a single mode ({0}, etc.)", strings.Join(which, ", "))
	}

	if opts.Traces {
		err, ok := opts.Conn.IsNodeTracing()
		if !ok {
			return validate.Usage("{0} requires tracing, err: {1}", "chifra export --traces", err.Error())
		}
	}

	if opts.Count {
		if opts.Logs || opts.Traces {
			return validate.Usage("The {0} option is not available{1}.", "--count", " with --logs or --traces")
		}
	}

	if err := validate.ValidateAtLeastOneAddr(opts.Addrs); err != nil {
		for _, a := range opts.Addrs {
			if !base.IsValidAddress(a) {
				logger.Error("Invalid address: {0}", a)
			}
		}
		return err
	}

	for _, a := range opts.Addrs {
		if !base.IsValidAddress(a) {
			if len(a) < 10 {
				return validate.Usage("Invalid fourbyte: {0}", a)
			} else if len(a) > 60 {
				return validate.Usage("Invalid hash: {0}", a)
			} else {
				return validate.Usage("Invalid address: {0}", a)
			}
		}
	}

	if opts.Globals.TestMode && opts.Unripe {
		return validate.Usage("--unripe is disabled for testing.")
	}

	if opts.LastBlock == 0 {
		opts.LastBlock = base.NOPOSN
	}

	if opts.FirstBlock >= opts.LastBlock {
		msg := fmt.Sprintf("first_block (%d) must be strictly earlier than last_block (%d).", opts.FirstBlock, opts.LastBlock)
		return validate.Usage(msg)
	}

	if opts.LastBlock != base.NOPOSN {
		latest := opts.Conn.GetLatestBlockNumber()
		if opts.LastBlock > latest {
			msg := fmt.Sprintf("latest block (%d) must be before the chain's latest block (%d).", opts.LastBlock, latest)
			return validate.Usage(msg)
		}
	}

	if opts.Approvals && (len(opts.Fourbytes) > 0 || len(opts.Topic) > 0) {
		return validate.Usage("The {0} option is not permitted with {1}.", "--approvals", "four bytes or topics")
	}

	if opts.Logs || opts.Approvals {
		for _, e := range opts.Emitter {
			if !base.IsValidAddress(e) {
				return validate.Usage("Invalid emitter: {0}", e)
			}
		}

	} else {
		if opts.Nfts {
			return validate.Usage("The {0} option is only available with the {1} option.", "--nfts", "--logs")
		}
		if len(opts.Emitter) > 0 {
			return validate.Usage("The {0} option is only available with the {1} options.", "--emitter", "--logs or --approvals")
		}
		if !opts.Receipts && len(opts.Topic) > 0 {
			return validate.Usage("Topics are only available with the {0} or {1} options.", "--logs", "--receipts")
		}
	}

	for _, t := range opts.Topic {
		if !validate.IsValidHash(t) {
			return validate.Usage("Invalid topic: {0}", t)
		}
	}

	if !opts.Traces {
		if opts.Factory {
			return validate.Usage("The {0} option is only available with the {1} option.", "--factory", "--traces")
		}
	}

	if len(opts.Fourbytes) > 0 {
		if opts.Logs || opts.Receipts || opts.Appearances {
			return validate.Usage("The {0} option is not available {1} options.", "--fourbyte", "with the --logs, --receipts, or --appearances")
		}
		for _, t := range opts.Fourbytes {
			if !validate.IsValidFourByte(t) {
				return validate.Usage("Invalid four byte: {0}", t)
			}
		}
	}

	if opts.IsAccounting() {
		if len(opts.Addrs) != 1 {
			return validate.Usage("Accounting reconciles one address at a time. Run once per address.")
		}

		if !opts.Conn.IsNodeArchive() {
			return validate.Usage("The {0} options requires {1}.", "accounting", "an archive node")
		}

		if opts.Globals.Chain != "mainnet" {
			logger.Warn("The accounting options report a spotPrice of 1.00 (one) for all assets on non-mainnet chains.")
		}

		if opts.Statements && opts.Transfers ||
			opts.Statements && opts.Assets ||
			opts.Transfers && opts.Assets {
			return validate.Usage("Choose only one of {0}, {1}, or {2}.", "--statements", "--transfers", "--assets")
		}

		if opts.FirstRecord != 0 {
			return validate.Usage("The {0} option is not available with the {1} options.", "--first-record", "accounting")
		}

		if opts.Reversed {
			return validate.Usage("The {0} option is not available with the {1} options.", "--reversed", "accounting")
		}
	}

	if len(opts.Asset) > 0 && (!opts.Statements && !opts.Transfers && !opts.Balances) {
		return validate.Usage("The {0} option is only available with the {1} option.", "--asset", "--transfers, --balances, or --statements")
	} else if opts.Balances && len(opts.Asset) == 0 {
		opts.Asset = []string{base.FAKE_ETH_ADDRESS.Hex()}
	}

	if err := index.IsInitialized(chain, config.ExpectedVersion()); err != nil {
		if (errors.Is(err, index.ErrNotInitialized) || errors.Is(err, index.ErrIncorrectHash)) && !opts.Globals.IsApiMode() {
			logger.Panic(err)
		}
		return err
	}
	// EXISTING_CODE

	return opts.Globals.Validate()
}

// EXISTING_CODE
func (opts *ExportOptions) tooMany() ([]string, bool) {
	cnt := 0
	which := []string{}
	if opts.Appearances {
		which = append(which, "--appearances")
		cnt++
	}
	if opts.Receipts {
		which = append(which, "--receipts")
		cnt++
	}
	if opts.Logs {
		which = append(which, "--logs")
		cnt++
	}
	if opts.Approvals {
		which = append(which, "--approvals")
		cnt++
	}
	if opts.Traces {
		which = append(which, "--traces")
		cnt++
	}
	if opts.Neighbors {
		which = append(which, "--neighbors")
		cnt++
	}
	if opts.Statements {
		which = append(which, "--statements")
		cnt++
	}
	if opts.Transfers {
		which = append(which, "--transfers")
		cnt++
	}
	if opts.Assets {
		which = append(which, "--assets")
		cnt++
	}
	if opts.Withdrawals {
		which = append(which, "--withdrawals")
		cnt++
	}

	if len(which) > 2 {
		which = which[:2]
	}

	m := map[string]bool{}
	for _, w := range which {
		m[w] = true
	}

	if len(which) == 2 && (m["--transfers"] || m["--statements"] || m["--assets"]) && m["--traces"] {
		return []string{}, false
	}

	if len(which) == 2 && m["--logs"] && m["--approvals"] {
		return []string{}, false
	}

	return which, cnt > 1
}

func (opts *ExportOptions) IsAccounting() bool {
	return opts.Statements || opts.Transfers || opts.Assets
}

// EXISTING_CODE

// checkRelations checks which options may be used together (generated from the relations
// column of the option definitions).
func (opts *ExportOptions) checkRelations() error {
	given := map[string]bool{
		"articulate": opts.Articulate,
		"strict":     opts.Strict,
	}
	display := map[string]string{
		"articulate": "--articulate",
		"strict":     "--strict",
	}
	cruds := []string{}
	relations := []validate.Relation{
		{Rule: "requires", Option: "strict", Group: "", Others: []string{"articulate"}},
	}
	return validate.CheckRelations(given, display, cruds, relations)
}
