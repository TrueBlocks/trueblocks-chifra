// Copyright 2016, 2026 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.
/*
 * Parts of this file were auto generated. Edit only those parts of
 * the code inside of 'EXISTING_CODE' tags.
 */

package configPkg

// EXISTING_CODE
import (
	"os"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/config"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/validate"
)

// EXISTING_CODE

// validateConfig checks the options of the config command. Returns an error.
func (opts *ConfigOptions) validateConfig() error {
	opts.testLog()

	if opts.BadFlag != nil {
		return opts.BadFlag
	}

	chain := opts.Globals.Chain
	if !config.IsChainConfigured(chain) {
		return validate.Usage("chain {0} is not properly configured.", chain)
	}

	// EXISTING_CODE
	if opts.Paths {
		if len(opts.Mode) > 0 && opts.Mode != "<empty>" {
			return validate.Usage("You must supply either {0} or {1}.", "a mode", "--paths")
		}
	} else {
		if err := validate.ValidateEnum("modes", opts.Mode, "[show|edit]"); err != nil {
			return err
		}
	}

	if !opts.Globals.TestMode && opts.Mode == "edit" && os.Getenv("EDITOR") == "" {
		return validate.Usage("You must set the EDITOR environment variable to use the 'edit' mode.")
	}

	// if len(opts.Mode) == 0 || !opts.Paths {
	// 	return validate.Usage("You must supply either {0} or {1}.", "a mode", "--paths")
	// }
	// EXISTING_CODE

	return opts.Globals.Validate()
}

// EXISTING_CODE
// EXISTING_CODE
