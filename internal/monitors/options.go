// Copyright 2016, 2024 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.
/*
 * Parts of this file were auto generated. Edit only those parts of
 * the code inside of 'EXISTING_CODE' tags.
 */

package monitorsPkg

import (
	// EXISTING_CODE
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/TrueBlocks/trueblocks-chifra/v6/internal/globals"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/caps"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/validate"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/walk"
	// EXISTING_CODE
)

// MonitorsOptions provides all command options for the chifra monitors command.
type MonitorsOptions struct {
	Addrs    []string              `json:"addrs,omitempty"`    // One or more addresses (0x...) to process
	Delete   bool                  `json:"delete,omitempty"`   // Delete a monitor, but do not remove it
	Undelete bool                  `json:"undelete,omitempty"` // Undelete a previously deleted monitor
	Remove   bool                  `json:"remove,omitempty"`   // Remove a previously deleted monitor
	Clean    bool                  `json:"clean,omitempty"`    // Clean (i.e. remove duplicate appearances) from monitors, optionally clear stage
	List     bool                  `json:"list,omitempty"`     // List monitors in the cache (--verbose for more detail)
	Count    bool                  `json:"count,omitempty"`    // Show the number of active monitors (included deleted but not removed monitors)
	Staged   bool                  `json:"staged,omitempty"`   // For --clean, --list, and --count options only, include staged monitors
	Truncate base.Blknum           `json:"truncate,omitempty"` // Remove appearances after this block and mark the monitor as scanned only to it
	All      bool                  `json:"all,omitempty"`      // For --truncate only, truncate every monitor rather than the given addresses
	DryRun   bool                  `json:"dryRun,omitempty"`   // For --truncate only, show what would be removed without changing anything
	Globals  globals.GlobalOptions `json:"globals,omitempty"`  // The global options
	Conn     *rpc.Connection       `json:"conn,omitempty"`     // The connection to the RPC server
	BadFlag  error                 `json:"badFlag,omitempty"`  // An error flag if needed
	// EXISTING_CODE
	// EXISTING_CODE
}

var defaultMonitorsOptions = MonitorsOptions{
	Truncate: base.NOPOSN,
}

// testLog is used only during testing to export the options for this test case.
func (opts *MonitorsOptions) testLog() {
	logger.TestLog(len(opts.Addrs) > 0, "Addrs: ", opts.Addrs)
	logger.TestLog(opts.Delete, "Delete: ", opts.Delete)
	logger.TestLog(opts.Undelete, "Undelete: ", opts.Undelete)
	logger.TestLog(opts.Remove, "Remove: ", opts.Remove)
	logger.TestLog(opts.Clean, "Clean: ", opts.Clean)
	logger.TestLog(opts.List, "List: ", opts.List)
	logger.TestLog(opts.Count, "Count: ", opts.Count)
	logger.TestLog(opts.Staged, "Staged: ", opts.Staged)
	logger.TestLog(opts.Truncate != base.NOPOSN, "Truncate: ", opts.Truncate)
	logger.TestLog(opts.All, "All: ", opts.All)
	logger.TestLog(opts.DryRun, "DryRun: ", opts.DryRun)
	opts.Conn.TestLog()
	opts.Globals.TestLog()
}

// String implements the Stringer interface
func (opts *MonitorsOptions) String() string {
	b, _ := json.MarshalIndent(opts, "", "  ")
	return string(b)
}

// monitorsFinishParseApi finishes the parsing for server invocations. Returns a new MonitorsOptions.
func monitorsFinishParseApi(w http.ResponseWriter, r *http.Request) *MonitorsOptions {
	values := r.URL.Query()
	if r.Header.Get("User-Agent") == "testRunner" {
		values.Set("testRunner", "true")
		if testCache := r.Header.Get("X-TB-Test-Cache"); testCache != "" {
			values.Set("testCache", testCache)
		}
	}
	return MonitorsFinishParseInternal(w, values)
}

func MonitorsFinishParseInternal(w io.Writer, values url.Values) *MonitorsOptions {
	copy := defaultMonitorsOptions
	copy.Globals.Caps = getCaps()
	opts := &copy
	opts.Truncate = base.NOPOSN
	for key, value := range values {
		switch key {
		case "addrs":
			for _, val := range value {
				s := strings.Split(val, " ") // may contain space separated items
				opts.Addrs = append(opts.Addrs, s...)
			}
		case "delete":
			opts.Delete = true
		case "undelete":
			opts.Undelete = true
		case "remove":
			opts.Remove = true
		case "clean":
			opts.Clean = true
		case "list":
			opts.List = true
		case "count":
			opts.Count = true
		case "staged":
			opts.Staged = true
		case "truncate":
			opts.Truncate = base.MustParseBlknum(value[0])
		case "all":
			opts.All = true
		case "dryRun":
			opts.DryRun = true
		default:
			if !copy.Globals.Caps.HasKey(key) {
				err := validate.Usage("Invalid key ({0}) in {1} route.", key, "monitors")
				if opts.BadFlag == nil || opts.BadFlag.Error() > err.Error() {
					opts.BadFlag = err
				}
			}
		}
	}
	opts.Conn = opts.Globals.FinishParseApi(w, values)

	// EXISTING_CODE
	// EXISTING_CODE
	opts.finishParse()

	return opts
}

// monitorsFinishParse finishes the parsing for command line invocations. Returns a new MonitorsOptions.
func monitorsFinishParse(args []string) *MonitorsOptions {
	defFmt := "txt"
	opts := GetOptions()
	opts.Conn = opts.Globals.FinishParse(args)

	// EXISTING_CODE
	for _, arg := range args {
		if base.IsValidAddress(arg) {
			opts.Addrs = append(opts.Addrs, arg)
		}
	}
	if opts.Truncate == 0 {
		opts.Truncate = base.NOPOSN
	}
	// EXISTING_CODE
	if len(opts.Globals.Format) == 0 || opts.Globals.Format == "none" {
		opts.Globals.Format = defFmt
	}
	opts.finishParse()

	return opts
}

// finishParse is the part of parsing the command line, the api and the sdk share. It runs once
// each has read its own input: deprecated options move to their replacements, aliases fold into
// their targets and names become addresses. Only then, with every option final, are the caches
// chosen.
func (opts *MonitorsOptions) finishParse() {
	opts.Addrs, _ = opts.Conn.GetEnsAddresses(opts.Addrs)
	opts.Conn.EnableCaches(opts.getCaches())
}

func GetOptions() *MonitorsOptions {
	// EXISTING_CODE
	// EXISTING_CODE
	return &defaultMonitorsOptions
}

func getCaps() caps.Capability {
	var capabilities caps.Capability // capabilities for chifra monitors
	capabilities = capabilities.Add(caps.Default)
	capabilities = capabilities.Add(caps.Caching)
	capabilities = capabilities.Add(caps.Names)
	// EXISTING_CODE
	// EXISTING_CODE
	return capabilities
}

func ResetOptions(testMode bool) {
	// We want to keep writer between command file calls
	w := GetOptions().Globals.Writer
	opts := MonitorsOptions{}
	globals.SetDefaults(&opts.Globals)
	opts.Globals.TestMode = testMode
	opts.Globals.Writer = w
	opts.Globals.Caps = getCaps()
	// EXISTING_CODE
	// EXISTING_CODE
	opts.Truncate = base.NOPOSN
	defaultMonitorsOptions = opts
}

func (opts *MonitorsOptions) getCaches() (caches map[walk.CacheType]bool) {
	// EXISTING_CODE
	// EXISTING_CODE
	return
}

// EXISTING_CODE
// EXISTING_CODE
