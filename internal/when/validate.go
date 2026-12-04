// Copyright 2016, 2026 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.
/*
 * Parts of this file were auto generated. Edit only those parts of
 * the code inside of 'EXISTING_CODE' tags.
 */

package whenPkg

// EXISTING_CODE
import (
	"errors"
	"fmt"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/config"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/identifiers"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/tslib"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/validate"
)

// EXISTING_CODE

// validateWhen checks the options of the when command. Returns an error.
func (opts *WhenOptions) validateWhen() error {
	opts.testLog()

	if opts.BadFlag != nil {
		return opts.BadFlag
	}

	chain := opts.Globals.Chain
	if !config.IsChainConfigured(chain) {
		return validate.Usage("chain {0} is not properly configured.", chain)
	}

	// EXISTING_CODE
	if opts.Count {
		opts.Timestamps = true
	}

	isDeep := opts.Deep > 0
	if opts.Timestamps {
		if opts.List {
			return validate.Usage("Please choose only one of {0}.", "--timestamps or --list")
		}

		if isDeep && !opts.Check {
			return validate.Usage("The {0} option is only available with the {1} option.", "--deep", "--timestamps --check")
		}

		if opts.Repair && len(opts.Blocks) == 0 {
			return validate.Usage("The {0} option requires at least one block identifier.", "--repair")
		}

		if opts.Truncate != base.NOPOSN {
			if opts.Globals.IsApiMode() {
				return validate.Usage("The {0} option is not available in API mode.", "--truncate")
			}
			if cnt, err := tslib.NTimestamps(chain); err == nil && opts.Truncate+1 >= cnt {
				if opts.Globals.TestMode {
					cnt = 5000000 // same fixed count as --count reports in test mode, so gold stays stable
				}
				return validate.Usage("The {0} block ({1}) is at or beyond the end of the timestamps file ({2} blocks). Nothing to truncate.", "--truncate", fmt.Sprintf("%d", opts.Truncate), fmt.Sprintf("%d", cnt))
			}
		}

	} else {
		if opts.Check {
			return validate.Usage("The {0} option is only available with the {1} option.", "--check", "--timestamps")

		}

		if isDeep {
			return validate.Usage("The {0} option is only available with the {1} option.", "--deep", "--timestamps --check")
		}

		if opts.Update {
			return validate.Usage("The {0} option is only available with the {1} option.", "--update", "--timestamps")
		}

		if opts.Truncate != base.NOPOSN {
			return validate.Usage("The {0} option is only available with the {1} option.", "--truncate", "--timestamps")
		}

		if opts.Repair {
			return validate.Usage("The {0} option is only available with the {1} option.", "--repair", "--timestamps")
		}
	}

	if len(opts.Blocks) == 0 {
		if !opts.Timestamps {
			if opts.Diff {
				return validate.Usage("The {0} option requires at least one block range.", "--diff")
			}
			opts.List = true
		}

	} else {
		if opts.List && opts.Timestamps {
			// Cannot have both --list and --timestamps
			return validate.Usage("Please use either {0} or {1}.", "--list", "--timestamps")

		} else if opts.List {
			// Cannot have both block identifiers and --list
			return validate.Usage("Please supply either {0} or the {1} option.", "block identifiers", "--list")

		}
	}

	if opts.Diff {
		if opts.List {
			return validate.Usage("Please choose only one of {0}.", "--diff or --list")
		}
		if opts.Timestamps {
			return validate.Usage("Please choose only one of {0}.", "--diff or --timestamps")
		}
	}

	if opts.Globals.TestMode && opts.Timestamps && !opts.Check && !opts.Count {
		return validate.Usage("--timestamp option not tested in testMode")
	}

	err := validate.ValidateIdentifiers(
		chain,
		opts.Blocks,
		validate.ValidBlockIdWithRangeAndDate,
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

	if opts.Diff {
		for _, id := range opts.BlockIds {
			if id.ModifierType != identifiers.Period {
				return validate.Usage("The {0} option requires a period modifier (e.g., :weekly, :monthly) on the block range.", "--diff")
			}
		}
	}
	// EXISTING_CODE

	return opts.Globals.Validate()
}

// EXISTING_CODE
// EXISTING_CODE
