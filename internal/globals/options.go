// Copyright 2021 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.

package globals

import (
	"io"
	"net/url"
	"os"
	"strings"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/caps"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/colors"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/config"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/output"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/tslib"
	"github.com/spf13/cobra"
)

// CacheReadOff is testRunner's cache switch (a test row's cache_read_off): the store reads
// nothing, even items that are there, and writes only with --cache, as always.
const CacheReadOff = "cache_read_off"

type GlobalOptions struct {
	Wei     bool            `json:"wei,omitempty"`
	Ether   bool            `json:"ether,omitempty"`
	Help    bool            `json:"help,omitempty"`
	File    string          `json:"file,omitempty"`
	Version bool            `json:"version,omitempty"`
	Noop    bool            `json:"noop,omitempty"`
	NoColor bool            `json:"noColor,omitempty"`
	Cache   bool            `json:"cache,omitempty"`
	Decache bool            `json:"decache,omitempty"`
	Caps    caps.Capability `json:"-"`
	// TestCache is set only by testRunner, in test mode, to the cache switch a test row names:
	// TB_TEST_CACHE for the command line and the SDK, header X-TB-Test-Cache for the API, each
	// carrying the row's word unchanged. It is not an option: no flag, no help, no docs. The one
	// switch today is CacheReadOff: the store reads nothing, and writes only with --cache.
	TestCache string `json:"-"`
	output.OutputOptions
}

func (opts *GlobalOptions) TestLog() {
	// Names is internal use only
	cc := opts.Caps.Remove(caps.Names)

	logger.TestLog(opts.Verbose, "Verbose: ", opts.Verbose)
	logger.TestLog(opts.NoHeader, "NoHeader: ", opts.NoHeader)
	logger.TestLog(len(opts.Chain) > 0 && opts.Chain != config.GetSettings().DefaultChain, "Chain: ", opts.Chain)
	logger.TestLog(opts.Wei, "Wei: ", opts.Wei)
	logger.TestLog(opts.Ether, "Ether: ", opts.Ether)
	logger.TestLog(opts.Help, "Help: ", opts.Help)
	logger.TestLog(len(opts.File) > 0, "File: ", opts.File)
	logger.TestLog(opts.Version, "Version: ", opts.Version)
	logger.TestLog(opts.Noop, "Noop: ", opts.Noop)
	logger.TestLog(opts.NoColor, "NoColor: ", opts.NoColor)
	logger.TestLog(len(opts.OutputFn) > 0, "OutputFn: ", opts.OutputFn)
	logger.TestLog(opts.Append, "Append: ", opts.Append)
	logger.TestLog(opts.Cache, "Cache: ", opts.Cache)
	logger.TestLog(opts.Decache, "Decache: ", opts.Decache)
	logger.TestLog(cc != caps.Default, "Caps: ", opts.Caps.Show())
	logger.TestLog(len(opts.Format) > 0, "Format: ", opts.Format)
	// logger.TestLog(opts.TestMode, "TestMode: ", opts.TestMode)
}

func SetDefaults(opts *GlobalOptions) {
	if len(opts.Chain) == 0 {
		opts.Chain = config.GetSettings().DefaultChain
	}
}

func (opts *GlobalOptions) ShouldLoadNames(force bool) bool {
	return opts.Caps.Has(caps.Names) && (force || opts.Verbose)
}

// TODO: These options should be in a data file
func InitGlobals(whoAmI string, cmd *cobra.Command, opts *GlobalOptions, c caps.Capability) {
	opts.TestMode = base.IsTestMode()
	opts.Caps = c

	if opts.Caps.Has(caps.Ether) {
		cmd.Flags().BoolVarP(&opts.Ether, "ether", "H", false, "specify value in ether")
	}

	if opts.Caps.Has(caps.Wei) {
		cmd.Flags().BoolVarP(&opts.Wei, "wei", "W", false, "specify value in wei (the default)")
	}
	_ = cmd.Flags().MarkHidden("wei")

	if opts.Caps.Has(caps.Caching) {
		if whoAmI != "monitors" {
			cmd.Flags().BoolVarP(&opts.Cache, "cache", "o", false, "force the results of the query into the cache")
		}
		cmd.Flags().BoolVarP(&opts.Decache, "decache", "D", false, "removes related items from the cache")
	}

	if opts.Caps.Has(caps.Fmt) {
		cmd.Flags().StringVarP(&opts.Format, "fmt", "x", "", "export format, one of [none|json*|txt|csv]")
	}

	if opts.Caps.Has(caps.Verbose) {
		cmd.Flags().BoolVarP(&opts.Verbose, "verbose", "v", false, "enable verbose output")
	}

	cmd.Flags().BoolVarP(&opts.Help, "help", "h", false, "display this help screen")

	if opts.Caps.Has(caps.Chain) {
		cmd.Flags().StringVarP(&opts.Chain, "chain", "", "", "EVM compatible chain you're running against")
	}
	_ = cmd.Flags().MarkHidden("chain")

	if opts.Caps.Has(caps.Version) {
		cmd.Flags().BoolVarP(&opts.Version, "version", "", false, "display the current version of the tool")
	}
	_ = cmd.Flags().MarkHidden("version")

	if opts.Caps.Has(caps.Noop) {
		cmd.Flags().BoolVarP(&opts.Noop, "noop", "", false, "")
	}
	_ = cmd.Flags().MarkHidden("noop")

	if opts.Caps.Has(caps.NoColor) {
		cmd.Flags().BoolVarP(&opts.NoColor, "nocolor", "", false, "")
	}
	_ = cmd.Flags().MarkHidden("nocolor")

	if opts.Caps.Has(caps.NoHeader) {
		cmd.Flags().BoolVarP(&opts.NoHeader, "no_header", "", false, "suppress export of header row for csv and txt exports")
	}
	_ = cmd.Flags().MarkHidden("no_header")

	// if opts.Caps.Has(caps.File) {
	cmd.Flags().StringVarP(&opts.File, "file", "", "", "specify multiple command line options in a file")
	// }
	_ = cmd.Flags().MarkHidden("file")

	if opts.Caps.Has(caps.Output) {
		cmd.Flags().StringVarP(&opts.OutputFn, "output", "", "", "redirect results from stdout to the given file, create if not present")
	}
	_ = cmd.Flags().MarkHidden("output")

	if opts.Caps.Has(caps.Append) {
		cmd.Flags().BoolVarP(&opts.Append, "append", "", false, "if true, open OutputFn for append (truncate otherwise)")
	}
	_ = cmd.Flags().MarkHidden("append")

	SetDefaults(opts)
}

// FinishParseApi reads the global options of an api or sdk request, then connects. Which caches
// are on is not decided here: the route decides it last, once every option is final.
func (opts *GlobalOptions) FinishParseApi(w io.Writer, values url.Values) *rpc.Connection {
	opts.Writer = w

	for key, value := range values {
		switch key {
		case "append":
			opts.Append = true
		case "cache":
			opts.Cache = true
		case "chain":
			opts.Chain = value[0]
		case "decache":
			opts.Decache = true
		case "ether":
			opts.Ether = true
		case "file":
			opts.File = value[0]
		case "fmt":
			opts.Format = value[0]
		case "nocolor":
			opts.NoColor = true
		case "noHeader":
			opts.NoHeader = true
		case "noop":
			// do nothing
		case "output":
			opts.OutputFn = value[0]
		case "verbose":
			opts.Verbose = true
		case "version":
			opts.Version = true
		case "wei":
			opts.Wei = true
		case "testCache":
			// Present only when testRunner names a cache switch: the route turns the X-TB-Test-Cache
			// header into this key (<route>FinishParseApi), and the SDK adds it from TB_TEST_CACHE
			// (sdk.withTestSwitches). Outside test mode the key is ignored.
			if base.IsTestMode() {
				opts.TestCache = value[0]
			}
		case "testRunner":
			opts.TestMode = true
			colors.ColorsOff()
		}
	}

	if len(opts.Format) == 0 || opts.Format == "none" {
		opts.Format = "json"
		opts.formatFromOutput()
	}

	return opts.connect()
}

// FinishParse finishes the global options of a command line (cobra has already read them),
// then connects. As with FinishParseApi, the route decides which caches are on afterwards.
func (opts *GlobalOptions) FinishParse(args []string) *rpc.Connection {
	_ = args
	if len(opts.Format) == 0 || opts.Format == "none" {
		opts.formatFromOutput()
	}
	opts.TestCache = ""
	if base.IsTestMode() {
		opts.TestCache = os.Getenv("TB_TEST_CACHE")
	}

	return opts.connect()
}

// formatFromOutput takes the format from the --output file's extension, if it names one.
func (opts *GlobalOptions) formatFromOutput() {
	if len(opts.OutputFn) == 0 {
		return
	}
	parts := strings.Split(opts.OutputFn, ".")
	if last := parts[len(parts)-1]; last == "txt" || last == "csv" || last == "json" {
		opts.Format = last
	}
}

// connect is the part of parsing every path shares: the chain and the connection to it.
func (opts *GlobalOptions) connect() *rpc.Connection {
	if len(opts.Chain) == 0 {
		opts.Chain = config.GetSettings().DefaultChain
	}

	if config.IsChainConfigured(opts.Chain) {
		// The cache is on only when the user asks for it (--cache). Decoding (--articulate)
		// does not turn it on: ABI files are written on their own and decoded results are
		// not cached, so the store would only keep data the user did not ask to keep.
		conn := rpc.NewConnection(opts.Chain, opts.Cache, nil)
		if opts.TestCache == CacheReadOff {
			conn.Store.SkipReads()
		}
		publisher, _ := conn.GetEnsAddress(config.GetPublisher(""))
		publisherAddr := base.HexToAddress(publisher)
		if err := tslib.EstablishTimestamps(opts.Chain, publisherAddr); err != nil {
			logger.Warn(err)
		}
		return conn
	} else {
		// the error will be reported by the validator
		return rpc.TempConnection(opts.Chain)
	}
}
