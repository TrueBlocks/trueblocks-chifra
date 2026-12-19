// Copyright 2016, 2026 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.
/*
 * Parts of this file were auto generated. Edit only those parts of
 * the code inside of 'EXISTING_CODE' tags.
 */

package transactionsPkg

// EXISTING_CODE
import (
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/config"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/validate"
)

// EXISTING_CODE

// validateTransactions checks the options of the transactions command. Returns an error.
func (opts *TransactionsOptions) validateTransactions() error {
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
	if len(opts.Flow) > 0 {
		if !opts.Uniq {
			return validate.Usage("The {0} option is only available with the {1} option", "--flow", "--uniq")
		}
		err := validate.ValidateEnum("flow", opts.Flow, "[from|to]")
		if err != nil {
			return err
		}
	}

	if len(opts.Globals.File) > 0 {
		// Do nothing
	} else {
		if !opts.Logs && (len(opts.Emitter) > 0 || len(opts.Topic) > 0) {
			return validate.Usage("The {0} option are only available with the {1} option.", "--emitter and --topic", "--log")
		} else if opts.Logs {
			for _, emitter := range opts.Emitter {
				valid, err := base.IsValidAddressE(emitter)
				if !valid {
					return err
				}
			}

			for _, topic := range opts.Topic {
				valid, err := validate.IsValidTopicE(topic)
				if !valid {
					return err
				}
			}
		}

		if len(opts.Transactions) == 0 {
			return validate.Usage("Please supply one or more transaction identifiers.")
		}

		if opts.Traces {
			err, ok := opts.Conn.IsNodeTracing()
			if !ok {
				return validate.Usage("{0} requires tracing, err: {1}", "chifra export --traces", err.Error())
			}
			if opts.Uniq {
				return validate.Usage("The {0} option is not available{1}.", "--uniq", " with the --traces option")
			}
		}

		if !validate.HasArticulationKey(opts.Articulate) {
			return validate.Usage("The {0} option requires an Etherscan API key.", "--articulate")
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
func (opts *TransactionsOptions) checkRelations() error {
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
