// Copyright 2016, 2026 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.
/*
 * Parts of this file were auto generated. Edit only those parts of
 * the code inside of 'EXISTING_CODE' tags.
 */

package slurpPkg

// EXISTING_CODE
import (
	"errors"
	"fmt"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/config"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/validate"
)

// EXISTING_CODE

// validateSlurp checks the options of the slurp command. Returns an error.
func (opts *SlurpOptions) validateSlurp() error {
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
	err := validate.ValidateAtLeastOneAddr(opts.Addrs)
	if err != nil {
		return err
	}

	err = validate.ValidateEnumSlice("--types", opts.Parts, "[ext|int|token|nfts|1155|miner|uncles|withdrawals|some|all]")
	if err != nil {
		return err
	}

	err = validate.ValidateEnum("--source", opts.Source, "[etherscan|covalent|alchemy]")
	if err != nil {
		return err
	}

	if chain != "mainnet" {
		return validate.Usage("The {0} command is currently available only on the {1} chain.", "slurp", "mainnet")
	}

	if opts.Sleep < .25 {
		return validate.Usage("The {0} option ({1}) must {2}.", "--sleep", fmt.Sprintf("%f", opts.Sleep), "be at least .25")
	}

	if opts.PerPage < 10 {
		return validate.Usage("The {0} option ({1}) must {2}.", "--per_page", fmt.Sprintf("%d", opts.PerPage), "be at least 10")
	} else if opts.PerPage > 10000 {
		return validate.Usage("The {0} option ({1}) must {2}.", "--per_page", fmt.Sprintf("%d", opts.PerPage), "be no more than 10,000")
	}

	err = validate.ValidateIdentifiers(
		chain,
		opts.Blocks,
		validate.ValidBlockIdWithRange,
		1,
		&opts.BlockIds,
	)
	if err != nil {
		if invalidLiteral, ok := err.(*validate.InvalidIdentifierLiteralError); ok {
			return invalidLiteral
		}
		if errors.Is(err, validate.ErrTooManyRanges) {
			return validate.Usage("Specify only a single block range at a time.")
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
func (opts *SlurpOptions) checkRelations() error {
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
