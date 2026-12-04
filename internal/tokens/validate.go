// Copyright 2016, 2026 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.
/*
 * Parts of this file were auto generated. Edit only those parts of
 * the code inside of 'EXISTING_CODE' tags.
 */

package tokensPkg

// EXISTING_CODE
import (
	"errors"
	"path/filepath"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/config"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/file"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/monitor"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/validate"
)

// EXISTING_CODE

// validateTokens checks the options of the tokens command. Returns an error.
func (opts *TokensOptions) validateTokens() error {
	opts.testLog()

	if opts.BadFlag != nil {
		return opts.BadFlag
	}

	chain := opts.Globals.Chain
	if !config.IsChainConfigured(chain) {
		return validate.Usage("chain {0} is not properly configured.", chain)
	}

	// EXISTING_CODE
	err := validate.ValidateEnumSlice("--parts", opts.Parts, "[name|symbol|decimals|totalSupply|version|some|all]")
	if err != nil {
		return err
	}

	if opts.Changes {
		return validate.Usage("The {0} option is not yet implemented.", "--changes")
	}

	if opts.Globals.Decache {
		if len(opts.Addrs) == 0 {
			return validate.Usage("You must specify at least one address")
		}
		// No token contract validation needed for decache - addresses are used for pattern matching
		// Multiple addresses are supported and treated as monitors for pattern matching
	} else {
		// Normal token validation for non-decache operations
		if opts.Approvals {
			if opts.ByAcct {
				return validate.Usage("The {0} option is not allowed with {1}.", "--by_acct", "--approvals")
			}

			if len(opts.Addrs) == 0 {
				return validate.Usage("You must specify at least one address")
			}

			for _, addr := range opts.Addrs {
				path := filepath.Join(config.PathToCache(opts.Globals.Chain), "monitors", addr+monitor.Ext)
				if !file.FileExists(path) {
					return validate.Usage("Run `chifra list {1}` before querying approvals.", addr, addr)
				}
			}

		} else {
			if len(opts.Addrs) == 0 {
				return validate.Usage("You must specify at least two address")

			} else {
				if opts.ByAcct {
					if len(opts.Addrs) < 2 {
						return validate.Usage("You must specify at least two addresses")
					}

					// all but the last is assumed to be a token
					for _, addr := range opts.Addrs[:len(opts.Addrs)-1] {
						if addr != base.FAKE_ETH_ADDRESS.Hex() {
							err := opts.Conn.IsContractAtLatest(base.HexToAddress(addr))
							if err != nil {
								if errors.Is(err, rpc.ErrNotAContract) {
									return validate.Usage("The value {0} is not a token contract.", addr)
								}
								return err
							}
						}
					}
				} else {
					addr := opts.Addrs[0]
					if addr != base.FAKE_ETH_ADDRESS.Hex() {
						err := opts.Conn.IsContractAtLatest(base.HexToAddress(addr))
						if err != nil {
							if errors.Is(err, rpc.ErrNotAContract) {
								return validate.Usage("The value {0} is not a token contract.", addr)
							}
							return err
						}
					}
				}
			}
		}
	}

	err = validate.ValidateAddresses(opts.Addrs)
	if err != nil {
		return err
	}

	// Block validation not needed for decache operations
	if !opts.Globals.Decache {
		// Blocks are optional, but if they are present, they must be valid
		if len(opts.Blocks) > 0 {
			bounds, err := validate.ValidateIdentifiersWithBounds(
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

			latest := opts.Conn.GetLatestBlockNumber()
			if bounds.First < (latest-250) && !opts.Conn.IsNodeArchive() {
				return validate.Usage("The {0} requires {1}.", "query for historical state", "an archive node")
			}
		}
	}
	// EXISTING_CODE

	return opts.Globals.Validate()
}

// EXISTING_CODE
// EXISTING_CODE
