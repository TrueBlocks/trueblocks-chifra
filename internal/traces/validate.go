// Copyright 2016, 2026 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.
/*
 * Parts of this file were auto generated. Edit only those parts of
 * the code inside of 'EXISTING_CODE' tags.
 */

package tracesPkg

// EXISTING_CODE
import (
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/config"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/validate"
)

// EXISTING_CODE

// validateTraces checks the options of the traces command. Returns an error.
func (opts *TracesOptions) validateTraces() error {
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
	if len(opts.Globals.File) > 0 {
		// Do nothing
	} else {
		if len(opts.Transactions) == 0 && len(opts.Filter) == 0 {
			return validate.Usage("Please supply one or more transaction identifiers or filters.")
		}

		err, ok := opts.Conn.IsNodeTracing()
		if !ok {
			return validate.Usage("{0} requires tracing, err: {1}", "chifra traces", err.Error())
		}

		if !validate.HasArticulationKey(opts.Articulate) {
			return validate.Usage("The {0} option requires an Etherscan API key.", "--articulate")
		}

		if len(opts.Filter) > 0 {
			// TODO: Check validity of the filter string
			if opts.Globals.TestMode {
				v := types.TraceFilter{}
				logger.Info(v.ParseBangString(chain, opts.Filter))
			}
		}
	}

	err := validate.ValidateIdentifiers(
		chain,
		opts.Transactions,
		validate.ValidTransId,
		-1,
		&opts.TransactionIds,
	)
	if err != nil {
		if invalidLiteral, ok := err.(*validate.InvalidIdentifierLiteralError); ok {
			return invalidLiteral
		}
		return err
	}
	// EXISTING_CODE

	return opts.Globals.Validate()
}

// EXISTING_CODE
// EXISTING_CODE

// checkRelations checks which options may be used together (generated from the relations
// column of the option definitions).
func (opts *TracesOptions) checkRelations() error {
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
