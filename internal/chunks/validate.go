// Copyright 2016, 2026 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.
/*
 * Parts of this file were auto generated. Edit only those parts of
 * the code inside of 'EXISTING_CODE' tags.
 */

package chunksPkg

// EXISTING_CODE
import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/config"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/file"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/index"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/pinning"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/validate"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/version"
)

// EXISTING_CODE

// validateChunks checks the options of the chunks command. Returns an error.
func (opts *ChunksOptions) validateChunks() error {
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
	if opts.Globals.IsApiMode() {
		if len(opts.Tag) > 0 {
			return validate.Usage("The {0} option is not available{1}.", "--tag", " in api mode")
		}
		if opts.Truncate != base.NOPOSN {
			return validate.Usage("The {0} option is not available{1}.", "--truncate", " in api mode")
		}
		if opts.Mode == "pins" {
			return validate.Usage("The {0} mode is not available{1}.", "pins", " in api mode")
		}
	} else if len(opts.Tag) > 0 {
		if !version.IsValidVersion(opts.Tag) {
			return validate.Usage("The {0} ({1}) must be a valid version string.", "--tag", opts.Tag)
		}
		if !config.KnownVersionTag(opts.Tag) {
			return validate.Usage("The only valid value for {0} is {1}.", "--tag", "trueblocks-core@v2.0.0-release")
		}
	}

	if opts.Mode == "pins" {
		if !opts.List && !opts.Unpin && !opts.Count {
			return validate.Usage("{0} mode requires {1}.", "pins", "either --list, --count, or --unpin")
		}

		if opts.Unpin {
			if !file.FileExists(filepath.Join(".", "unpins")) {
				return validate.Usage("The file {0} was not found in the local folder.", "./unpins")
			}

			hasOne := false
			lines := file.AsciiFileToLines(filepath.Join(".", "unpins"))
			for _, line := range lines {
				if pinning.IsValid(line) {
					hasOne = true
					break
				}
			}
			if !hasOne {
				return validate.Usage("The {0} file does not contain any valid CIDs.", "./unpins")
			}
		}

	} else {
		if opts.List {
			return validate.Usage("The {0} option is only available in {1} mode.", "--list", "pins")
		} else if opts.Unpin {
			return validate.Usage("The {0} option is only available in {1} mode.", "--unpin", "pins")
		}
	}

	if opts.Count {
		// TODO: Shouldn't this use validate.Enums?
		if !strings.Contains("manifest|index|blooms|pins|stats", opts.Mode) {
			return validate.Usage("The {0} option is only available in {1}.", "--count", "these modes: manifest|index|blooms|pins|stats")
		}
	}

	err := validate.ValidateEnumRequired("mode", opts.Mode, "[manifest|index|blooms|pins|addresses|appearances|stats]")
	if err != nil {
		return err
	}

	if opts.Diff {
		if opts.Mode != "index" {
			return validate.Usage("The {0} option is only available in {1} mode.", "--diff", "index")
		}
		path := os.Getenv("TB_CHUNKS_DIFFPATH")
		if path == "" {
			return validate.Usage("The {0} option requires {1}.", "--diff", "TB_CHUNKS_DIFFPATH to be set")
		}
		if !file.FolderExists(path) {
			return fmt.Errorf("the path TB_CHUNKS_DIFFPATH=%s does not exist", path)
		}
	}

	isIndexOrManifest := opts.Mode == "index" || opts.Mode == "manifest"
	if !isIndexOrManifest {
		if err = opts.isDisallowed(!isIndexOrManifest /* i.e., true */, opts.Mode); err != nil {
			return err
		}

		if opts.Check {
			return validate.Usage("The {0} option is not available{1}.", "--check", " in "+opts.Mode+" mode")
		}
	}

	isPin := opts.Pin
	isCheck := opts.Check
	isPublish := opts.Publish
	isRemote := opts.Remote
	isDeep := opts.Deep

	if !isIndexOrManifest && (isPin || isPublish || isRemote || isDeep || isCheck) {
		return validate.Usage("The {0} options is only available in {1} or {2} mode.", "--pin, --publish, --remote, --check, and --deep", "manifest", "index")
	}

	// The rules already require --pin or --check with --deep. --remote needs one of them too,
	// except in manifest mode, where it shows the published manifest.
	if opts.Mode != "manifest" && isRemote && !isCheck && !isPin {
		return validate.Usage("The {0} option requires {1}.", "--remote", "--pin or --check")
	}

	if isPin {
		if isRemote {
			apiKey, secret, jwt := config.GetKey("pinata").ApiKey, config.GetKey("pinata").Secret, config.GetKey("pinata").Jwt
			if secret == "" && jwt == "" {
				return validate.Usage("Either the {0} key or the {1} is required.", "secret", "jwt")
			}
			if secret != "" && apiKey == "" {
				return validate.Usage("If the {0} key is present, so must be the {1}.", "secret", "apiKey")
			}
			if config.GetPinning().RemotePinUrl == "" {
				return validate.Usage("The {0} option requires {1}.", "--pin --remote", "a remotePinUrl")
			}
		} else {
			if !config.IpfsRunning() {
				return validate.Usage("The {0} option requires {1}.", "--pin", "a locally running IPFS daemon")
			}
			if config.GetPinning().LocalPinUrl == "" {
				return validate.Usage("The {0} option requires {1}.", "--pin", "a localPinUrl")
			}
		}
	}

	if opts.Publish {
		return validate.Usage("The {0} option is currently unavailable.", "--publish")
	}

	// The rules already require --deep with --sample; here we check the value.
	if opts.Sample != 0 && (opts.Sample < 0 || opts.Sample > 100) {
		return validate.Usage("The {0} option must be a percentage greater than 0 and at most 100.", "--sample")
	}

	if opts.Mode != "index" {
		if len(opts.Tag) > 0 {
			return validate.Usage("The {0} option is only available {1}.", "--tag", "in index mode")
		}
		if opts.Truncate != base.NOPOSN {
			return validate.Usage("The {0} option is only available {1}.", "--truncate", "in index mode")
		}
		if len(opts.Belongs) > 0 {
			return validate.Usage("The {0} option requires {1}.", "--belongs", "the index mode")
		}

	} else {
		if len(opts.Belongs) > 0 {
			err := validate.ValidateAtLeastOneAddr(opts.Belongs)
			if err != nil {
				return err
			}
			if opts.Globals.Format != "json" {
				return validate.Usage("The {0} option only works with {1}", "--belongs", "--fmt json")
			}
		}
	}

	if err = opts.isDisallowed(opts.Globals.IsApiMode(), "API"); err != nil {
		return err
	}

	if err = opts.isDisallowed(opts.Globals.TestMode, "test"); err != nil {
		return err
	}

	if len(opts.Publisher) > 0 {
		err := validate.ValidateExactlyOneAddr([]string{opts.Publisher})
		if err != nil {
			return err
		}
	}

	err = validate.ValidateIdentifiers(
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

	if opts.Diff && len(opts.BlockIds) != 1 {
		return validate.Usage("The {0} option requires exactly one block identifier.", "--diff")
	}

	if opts.FirstBlock != 0 || opts.LastBlock != base.NOPOSN || opts.MaxAddrs != base.NOPOS {
		if opts.FirstBlock >= opts.LastBlock {
			msg := fmt.Sprintf("first_block (%d) must be strictly earlier than last_block (%d).", opts.FirstBlock, opts.LastBlock)
			return validate.Usage(msg)
		}
		if len(opts.Belongs) == 0 && opts.Mode != "addresses" && opts.Mode != "appearances" {
			return validate.Usage("some options are only available with {0}.", "the addresses, the appearances, or the index --belongs modes")
		}
		// TODO: We should check that the first and last blocks are inside the ranges implied by the block ids
		// if len(opts.BlockIds) > 0 {
		// }
	}

	if err := index.IsInitialized(chain, config.ExpectedVersion()); err != nil {
		isTag := len(opts.Tag) != 0
		isRemoteMan := opts.Mode == "manifest" && opts.Remote
		if !isTag && !isRemoteMan {
			if (errors.Is(err, index.ErrNotInitialized) || errors.Is(err, index.ErrIncorrectHash)) &&
				!opts.Globals.IsApiMode() {
				logger.Panic(err)
			} else {
				return err
			}
		}
		// It's okay to mismatch versions if we're tagging or downloading a new manifest
	}
	// EXISTING_CODE

	return opts.Globals.Validate()
}

// EXISTING_CODE
func (opts *ChunksOptions) isDisallowed(test bool, mode string) error {
	if test {
		if opts.Pin {
			return validate.Usage("The {0} option is not available{1}.", "--pin", " in "+mode+" mode")
		}
		if opts.Publish {
			return validate.Usage("The {0} option is not available{1}.", "--publish", " in "+mode+" mode")
		}
		if opts.Remote {
			return validate.Usage("The {0} option is not available{1}.", "--remote", " in "+mode+" mode")
		}
		if opts.Truncate != base.NOPOSN {
			return validate.Usage("The {0} option is not available{1}.", "--truncate", " in "+mode+" mode")
		}
	}
	return nil
}

// EXISTING_CODE

// checkRelations checks which options may be used together (generated from the relations
// column of the option definitions).
func (opts *ChunksOptions) checkRelations() error {
	given := map[string]bool{
		"belongs":  len(opts.Belongs) > 0,
		"blocks":   len(opts.Blocks) > 0,
		"check":    opts.Check,
		"deep":     opts.Deep,
		"dry_run":  opts.DryRun,
		"metadata": opts.Metadata,
		"pin":      opts.Pin,
		"remote":   opts.Remote,
		"rewrite":  opts.Rewrite,
		"sample":   opts.Sample != 0,
		"tag":      opts.Tag != "",
		"truncate": opts.Truncate != base.NOPOSN,
		"unpin":    opts.Unpin,
		"verbose":  opts.Globals.Verbose,
	}
	display := map[string]string{
		"belongs":  "--belongs",
		"blocks":   "blocks",
		"check":    "--check",
		"deep":     "--deep",
		"dry_run":  "--dry_run",
		"metadata": "--metadata",
		"pin":      "--pin",
		"remote":   "--remote",
		"rewrite":  "--rewrite",
		"sample":   "--sample",
		"tag":      "--tag",
		"truncate": "--truncate",
		"unpin":    "--unpin",
		"verbose":  "--verbose",
	}
	cruds := []string{}
	relations := []validate.Relation{
		{Rule: "requires", Option: "belongs", Group: "", Others: []string{"blocks"}},
		{Rule: "excludes", Option: "belongs", Group: "", Others: []string{"verbose"}},
		{Rule: "requires-any", Option: "deep", Group: "", Others: []string{"pin", "check"}},
		{Rule: "requires", Option: "sample", Group: "", Others: []string{"deep"}},
		{Rule: "requires-any", Option: "rewrite", Group: "", Others: []string{"pin", "remote"}},
		{Rule: "requires-any", Option: "dry_run", Group: "", Others: []string{"tag", "truncate", "pin", "unpin"}},
		{Rule: "requires", Option: "metadata", Group: "", Others: []string{"pin"}},
	}
	return validate.CheckRelations(given, display, cruds, relations)
}
