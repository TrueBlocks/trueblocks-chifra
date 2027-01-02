// Copyright 2016, 2024 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.
/*
 * Parts of this file were auto generated. Edit only those parts of
 * the code inside of 'EXISTING_CODE' tags.
 */

package exportPkg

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

// ExportOptions provides all command options for the chifra export command.
type ExportOptions struct {
	Addrs       []string              `json:"addrs,omitempty"`       // One or more addresses (0x...) to export
	Topics      []string              `json:"topics,omitempty"`      // Filter by one or more log topics (only for --logs and --receipts options)
	Fourbytes   []string              `json:"fourbytes,omitempty"`   // Filter by one or more fourbytes (only for transactions and trace options)
	Appearances bool                  `json:"appearances,omitempty"` // Export a list of appearances
	Receipts    bool                  `json:"receipts,omitempty"`    // Export receipts instead of transactional data
	Logs        bool                  `json:"logs,omitempty"`        // Export logs instead of transactional data
	Approvals   bool                  `json:"approvals,omitempty"`   // Export all token approval transactions for the given address
	Traces      bool                  `json:"traces,omitempty"`      // Export traces instead of transactional data
	Neighbors   bool                  `json:"neighbors,omitempty"`   // Export the neighbors of the given address
	Summary     bool                  `json:"summary,omitempty"`     // For --neighbors (which it implies), count how often each neighbor appears instead of listing them (add --verbose to count by role)
	Statements  bool                  `json:"statements,omitempty"`  // Export only statements
	Transfers   bool                  `json:"transfers,omitempty"`   // Export only eth or token transfers
	Assets      bool                  `json:"assets,omitempty"`      // List all assets (with names) that appear in any transfer
	Balances    bool                  `json:"balances,omitempty"`    // Traverse the transaction history and show each change in ETH balances
	Withdrawals bool                  `json:"withdrawals,omitempty"` // Export withdrawals for the given address
	Articulate  bool                  `json:"articulate,omitempty"`  // Articulate transactions, traces, logs, and outputs
	Strict      bool                  `json:"strict,omitempty"`      // With --articulate, decode with each contract's own verified ABI first, falling back to known definitions
	CacheTraces bool                  `json:"cacheTraces,omitempty"` // Force the transaction's traces into the cache
	Count       bool                  `json:"count,omitempty"`       // For --appearances mode only, display only the count of records
	FirstRecord uint64                `json:"firstRecord,omitempty"` // The first record to process
	MaxRecords  uint64                `json:"maxRecords,omitempty"`  // The maximum number of records to process
	MaxTraces   uint64                `json:"maxTraces,omitempty"`   // Deprecated, there is no replacement
	Relevant    bool                  `json:"relevant,omitempty"`    // Deprecated, there is no replacement
	AllLogs     bool                  `json:"allLogs,omitempty"`     // Show every log in each transaction, not only the logs that mention one of the exported addresses
	Emitter     []string              `json:"emitter,omitempty"`     // For the --logs and --approvals options only, filter logs to show only those logs emitted by the given address(es)
	Topic       []string              `json:"topic,omitempty"`       // For the --logs and --receipts options only, filter logs to show only those with this topic(s)
	Nfts        bool                  `json:"nfts,omitempty"`        // For the --logs option only, filter logs to show only nft transfers
	Reverted    bool                  `json:"reverted,omitempty"`    // Export only transactions that were reverted
	Asset       []string              `json:"asset,omitempty"`       // Export transfers, balances, or statements only for this asset
	Flow        string                `json:"flow,omitempty"`        // Deprecated, there is no replacement
	Factory     bool                  `json:"factory,omitempty"`     // For --traces only, report addresses created by (or self-destructed by) the given address(es)
	Unripe      bool                  `json:"unripe,omitempty"`      // Export transactions labeled unripe (i.e. less than 28 blocks old)
	Reversed    bool                  `json:"reversed,omitempty"`    // Produce results in reverse chronological order
	NoZero      bool                  `json:"noZero,omitempty"`      // For the --count option only, suppress the display of zero appearance accounts
	FirstBlock  base.Blknum           `json:"firstBlock,omitempty"`  // First block to process (inclusive)
	LastBlock   base.Blknum           `json:"lastBlock,omitempty"`   // Last block to process (inclusive)
	Accounting  bool                  `json:"accounting,omitempty"`  // Deprecated, use --statements instead
	Globals     globals.GlobalOptions `json:"globals,omitempty"`     // The global options
	Conn        *rpc.Connection       `json:"conn,omitempty"`        // The connection to the RPC server
	BadFlag     error                 `json:"badFlag,omitempty"`     // An error flag if needed
	// EXISTING_CODE
	// EXISTING_CODE
}

var defaultExportOptions = ExportOptions{
	MaxRecords: 250,
	MaxTraces:  250,
	LastBlock:  base.NOPOSN,
}

// testLog is used only during testing to export the options for this test case.
func (opts *ExportOptions) testLog() {
	logger.TestLog(len(opts.Addrs) > 0, "Addrs: ", opts.Addrs)
	logger.TestLog(len(opts.Topics) > 0, "Topics: ", opts.Topics)
	logger.TestLog(len(opts.Fourbytes) > 0, "Fourbytes: ", opts.Fourbytes)
	logger.TestLog(opts.Appearances, "Appearances: ", opts.Appearances)
	logger.TestLog(opts.Receipts, "Receipts: ", opts.Receipts)
	logger.TestLog(opts.Logs, "Logs: ", opts.Logs)
	logger.TestLog(opts.Approvals, "Approvals: ", opts.Approvals)
	logger.TestLog(opts.Traces, "Traces: ", opts.Traces)
	logger.TestLog(opts.Neighbors, "Neighbors: ", opts.Neighbors)
	logger.TestLog(opts.Summary, "Summary: ", opts.Summary)
	logger.TestLog(opts.Statements, "Statements: ", opts.Statements)
	logger.TestLog(opts.Transfers, "Transfers: ", opts.Transfers)
	logger.TestLog(opts.Assets, "Assets: ", opts.Assets)
	logger.TestLog(opts.Balances, "Balances: ", opts.Balances)
	logger.TestLog(opts.Withdrawals, "Withdrawals: ", opts.Withdrawals)
	logger.TestLog(opts.Articulate, "Articulate: ", opts.Articulate)
	logger.TestLog(opts.Strict, "Strict: ", opts.Strict)
	logger.TestLog(opts.CacheTraces, "CacheTraces: ", opts.CacheTraces)
	logger.TestLog(opts.Count, "Count: ", opts.Count)
	logger.TestLog(opts.FirstRecord != 0, "FirstRecord: ", opts.FirstRecord)
	logger.TestLog(opts.MaxRecords != 250, "MaxRecords: ", opts.MaxRecords)
	logger.TestLog(opts.AllLogs, "AllLogs: ", opts.AllLogs)
	logger.TestLog(len(opts.Emitter) > 0, "Emitter: ", opts.Emitter)
	logger.TestLog(len(opts.Topic) > 0, "Topic: ", opts.Topic)
	logger.TestLog(opts.Nfts, "Nfts: ", opts.Nfts)
	logger.TestLog(opts.Reverted, "Reverted: ", opts.Reverted)
	logger.TestLog(len(opts.Asset) > 0, "Asset: ", opts.Asset)
	logger.TestLog(opts.Factory, "Factory: ", opts.Factory)
	logger.TestLog(opts.Unripe, "Unripe: ", opts.Unripe)
	logger.TestLog(opts.Reversed, "Reversed: ", opts.Reversed)
	logger.TestLog(opts.NoZero, "NoZero: ", opts.NoZero)
	logger.TestLog(opts.FirstBlock != 0, "FirstBlock: ", opts.FirstBlock)
	logger.TestLog(opts.LastBlock != base.NOPOSN && opts.LastBlock != 0, "LastBlock: ", opts.LastBlock)
	opts.Conn.TestLog()
	opts.Globals.TestLog()
}

// String implements the Stringer interface
func (opts *ExportOptions) String() string {
	b, _ := json.MarshalIndent(opts, "", "  ")
	return string(b)
}

// exportFinishParseApi finishes the parsing for server invocations. Returns a new ExportOptions.
func exportFinishParseApi(w http.ResponseWriter, r *http.Request) *ExportOptions {
	values := r.URL.Query()
	if r.Header.Get("User-Agent") == "testRunner" {
		values.Set("testRunner", "true")
		if testCache := r.Header.Get("X-TB-Test-Cache"); testCache != "" {
			values.Set("testCache", testCache)
		}
	}
	return ExportFinishParseInternal(w, values)
}

func ExportFinishParseInternal(w io.Writer, values url.Values) *ExportOptions {
	copy := defaultExportOptions
	copy.Globals.Caps = getCaps()
	opts := &copy
	opts.MaxRecords = 250
	opts.MaxTraces = 250
	opts.LastBlock = base.NOPOSN
	for key, value := range values {
		switch key {
		case "addrs":
			for _, val := range value {
				s := strings.Split(val, " ") // may contain space separated items
				opts.Addrs = append(opts.Addrs, s...)
			}
		case "topics":
			for _, val := range value {
				s := strings.Split(val, " ") // may contain space separated items
				opts.Topics = append(opts.Topics, s...)
			}
		case "fourbytes":
			for _, val := range value {
				s := strings.Split(val, " ") // may contain space separated items
				opts.Fourbytes = append(opts.Fourbytes, s...)
			}
		case "appearances":
			opts.Appearances = true
		case "receipts":
			opts.Receipts = true
		case "logs":
			opts.Logs = true
		case "approvals":
			opts.Approvals = true
		case "traces":
			opts.Traces = true
		case "neighbors":
			opts.Neighbors = true
		case "summary":
			opts.Summary = true
		case "statements":
			opts.Statements = true
		case "transfers":
			opts.Transfers = true
		case "assets":
			opts.Assets = true
		case "balances":
			opts.Balances = true
		case "withdrawals":
			opts.Withdrawals = true
		case "articulate":
			opts.Articulate = true
		case "strict":
			opts.Strict = true
		case "cacheTraces":
			opts.CacheTraces = true
		case "count":
			opts.Count = true
		case "firstRecord":
			opts.FirstRecord = base.MustParseUint64(value[0])
		case "maxRecords":
			opts.MaxRecords = base.MustParseUint64(value[0])
		case "maxTraces":
			opts.MaxTraces = base.MustParseUint64(value[0])
		case "relevant":
			opts.Relevant = true
		case "allLogs":
			opts.AllLogs = true
		case "emitter":
			for _, val := range value {
				s := strings.Split(val, " ") // may contain space separated items
				opts.Emitter = append(opts.Emitter, s...)
			}
		case "topic":
			for _, val := range value {
				s := strings.Split(val, " ") // may contain space separated items
				opts.Topic = append(opts.Topic, s...)
			}
		case "nfts":
			opts.Nfts = true
		case "reverted":
			opts.Reverted = true
		case "asset":
			for _, val := range value {
				s := strings.Split(val, " ") // may contain space separated items
				opts.Asset = append(opts.Asset, s...)
			}
		case "flow":
			opts.Flow = value[0]
		case "factory":
			opts.Factory = true
		case "unripe":
			opts.Unripe = true
		case "reversed":
			opts.Reversed = true
		case "noZero":
			opts.NoZero = true
		case "firstBlock":
			opts.FirstBlock = base.MustParseBlknum(value[0])
		case "lastBlock":
			opts.LastBlock = base.MustParseBlknum(value[0])
		case "accounting":
			opts.Accounting = true
		default:
			if !copy.Globals.Caps.HasKey(key) {
				err := validate.Usage("Invalid key ({0}) in {1} route.", key, "export")
				if opts.BadFlag == nil || opts.BadFlag.Error() > err.Error() {
					opts.BadFlag = err
				}
			}
		}
	}
	opts.Conn = opts.Globals.FinishParseApi(w, values)

	// EXISTING_CODE
	if len(opts.Addrs) > 0 {
		addrs := []string{}
		for _, addr := range opts.Addrs {
			if validate.IsValidTopic(addr) {
				opts.Topics = append(opts.Topics, addr)
			} else if validate.IsValidFourByte(addr) {
				opts.Fourbytes = append(opts.Fourbytes, addr)
			} else {
				addrs = append(addrs, addr)
			}
		}
		opts.Addrs = addrs
	}
	// EXISTING_CODE
	opts.finishParse()

	return opts
}

// exportFinishParse finishes the parsing for command line invocations. Returns a new ExportOptions.
func exportFinishParse(args []string) *ExportOptions {
	defFmt := "txt"
	opts := GetOptions()
	opts.Conn = opts.Globals.FinishParse(args)

	// EXISTING_CODE
	for _, arg := range args {
		if validate.IsValidTopic(arg) {
			opts.Topics = append(opts.Topics, arg)
		} else if validate.IsValidFourByte(arg) {
			opts.Fourbytes = append(opts.Fourbytes, arg)
		} else {
			opts.Addrs = append(opts.Addrs, arg)
		}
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
func (opts *ExportOptions) finishParse() {
	if opts.MaxTraces != 250 {
		logger.Warn("The --max_traces option is deprecated, there is no replacement.")
	}

	if opts.Relevant {
		logger.Warn("The --relevant option is deprecated, there is no replacement.")
	}

	if opts.Flow != "" {
		logger.Warn("The --flow option is deprecated, there is no replacement.")
	}

	if opts.Accounting {
		logger.Warn("The --accounting option is deprecated, use --statements instead.")
		if !opts.Statements {
			opts.Statements = opts.Accounting
		}
		opts.Accounting = false
	}

	for _, v := range opts.Topics { // alias
		found := false
		for _, t := range opts.Topic {
			if t == v {
				found = true
				break
			}
		}
		if !found {
			opts.Topic = append(opts.Topic, v)
		}
	}
	opts.Topics = nil
	opts.Addrs, _ = opts.Conn.GetEnsAddresses(opts.Addrs)
	opts.Emitter, _ = opts.Conn.GetEnsAddresses(opts.Emitter)
	opts.Asset, _ = opts.Conn.GetEnsAddresses(opts.Asset)
	opts.Conn.EnableCaches(opts.getCaches())
}

func GetOptions() *ExportOptions {
	// EXISTING_CODE
	// EXISTING_CODE
	return &defaultExportOptions
}

func getCaps() caps.Capability {
	var capabilities caps.Capability // capabilities for chifra export
	capabilities = capabilities.Add(caps.Default)
	capabilities = capabilities.Add(caps.Caching)
	capabilities = capabilities.Add(caps.Ether)
	capabilities = capabilities.Add(caps.Names)
	// EXISTING_CODE
	// EXISTING_CODE
	return capabilities
}

func ResetOptions(testMode bool) {
	// We want to keep writer between command file calls
	w := GetOptions().Globals.Writer
	opts := ExportOptions{}
	globals.SetDefaults(&opts.Globals)
	opts.Globals.TestMode = testMode
	opts.Globals.Writer = w
	opts.Globals.Caps = getCaps()
	// EXISTING_CODE
	// EXISTING_CODE
	opts.MaxRecords = 250
	opts.MaxTraces = 250
	opts.LastBlock = base.NOPOSN
	defaultExportOptions = opts
}

func (opts *ExportOptions) getCaches() (caches map[walk.CacheType]bool) {
	// EXISTING_CODE
	caches = map[walk.CacheType]bool{
		// TODO: Enable neighbors cache
		walk.Cache_Transactions: true,
		walk.Cache_Payouts:      true,
		walk.Cache_Statements:   opts.Statements || opts.Approvals,
		// the balances and logs statements read, locating gaps included (#4249): each is keyed by
		// its block and written only once the block is final, so it never changes
		walk.Cache_Tokens: opts.Statements,
		walk.Cache_State:  opts.Statements,
		walk.Cache_Logs:   opts.Statements,
		walk.Cache_Traces: opts.CacheTraces || (opts.Globals.Cache && (opts.Traces || opts.Neighbors)),
	}
	// EXISTING_CODE
	return
}

// EXISTING_CODE
// Validate calls into the opts validateExport routine
func (opts *ExportOptions) Validate() error {
	return opts.validateExport()
}

// EXISTING_CODE
