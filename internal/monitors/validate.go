// Copyright 2016, 2026 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.
/*
 * Parts of this file were auto generated. Edit only those parts of
 * the code inside of 'EXISTING_CODE' tags.
 */

package monitorsPkg

// EXISTING_CODE
import (
	"fmt"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/config"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/validate"
)

// EXISTING_CODE

// validateMonitors checks the options of the monitors command. Returns an error.
func (opts *MonitorsOptions) validateMonitors() error {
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
	if opts.Truncate != base.NOPOSN {
		// --truncate needs addresses or --all (the rules already refuse both together)
		if len(opts.Addrs) == 0 && !opts.All {
			return validate.Usage("Please provide one or more addresses or {0}.", "--all")
		}
		if opts.Truncate > opts.Conn.GetLatestBlockNumber() {
			return validate.Usage("The {0} block ({1}) is past the chain's latest block.", "--truncate", fmt.Sprintf("%d", opts.Truncate))
		}

	} else if !opts.List && !opts.Count {
		// We validate some of the simpler curd commands here and the rest in HandleCrud
		if !opts.Clean && len(opts.Addrs) == 0 {
			return validate.Usage("You must provide at least one Ethereum address for this command.")
		}

		if !opts.Clean && !opts.Delete && !opts.Undelete && !opts.Remove && !opts.Globals.Decache {
			return validate.Usage("Please provide either --clean or one of the CRUD commands.")
		}

		if !opts.Globals.IsApiMode() && !opts.Clean {
			if len(opts.Globals.File) > 0 {
				// Do nothing
			} else {
				err := validate.ValidateAtLeastOneNonSentinel(opts.Addrs)
				if err != nil {
					return err
				}
			}
		}
	}
	// EXISTING_CODE

	return opts.Globals.Validate()
}

// EXISTING_CODE
// EXISTING_CODE

// checkRelations checks which options may be used together (generated from the relations
// column of the option definitions).
func (opts *MonitorsOptions) checkRelations() error {
	given := map[string]bool{
		"addrs":    len(opts.Addrs) > 0,
		"all":      opts.All,
		"clean":    opts.Clean,
		"count":    opts.Count,
		"decache":  opts.Globals.Decache,
		"delete":   opts.Delete,
		"dry_run":  opts.DryRun,
		"list":     opts.List,
		"remove":   opts.Remove,
		"truncate": opts.Truncate != base.NOPOSN,
		"undelete": opts.Undelete,
	}
	display := map[string]string{
		"addrs":    "addrs",
		"all":      "--all",
		"clean":    "--clean",
		"count":    "--count",
		"decache":  "--decache",
		"delete":   "--delete",
		"dry_run":  "--dry_run",
		"list":     "--list",
		"remove":   "--remove",
		"truncate": "--truncate",
		"undelete": "--undelete",
	}
	cruds := []string{"delete", "undelete", "remove"}
	relations := []validate.Relation{
		{Rule: "one-of", Option: "", Group: "job", Others: []string{"decache"}},
		{Rule: "excludes", Option: "addrs", Group: "", Others: []string{"list", "count"}},
		{Rule: "one-of", Option: "delete", Group: "job", Others: []string{}},
		{Rule: "one-of", Option: "undelete", Group: "job", Others: []string{}},
		{Rule: "excludes", Option: "undelete", Group: "", Others: []string{"delete", "remove"}},
		{Rule: "one-of", Option: "remove", Group: "job", Others: []string{}},
		{Rule: "one-of", Option: "clean", Group: "job", Others: []string{}},
		{Rule: "one-of", Option: "list", Group: "job", Others: []string{}},
		{Rule: "one-of", Option: "count", Group: "job", Others: []string{}},
		{Rule: "one-of", Option: "truncate", Group: "job", Others: []string{}},
		{Rule: "requires", Option: "all", Group: "", Others: []string{"truncate"}},
		{Rule: "excludes", Option: "all", Group: "", Others: []string{"addrs"}},
		{Rule: "requires", Option: "dry_run", Group: "", Others: []string{"truncate"}},
	}
	return validate.CheckRelations(given, display, cruds, relations)
}
