// Copyright 2016, 2024 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.
/*
 * Parts of this file were auto generated. Edit only those parts of
 * the code inside of 'EXISTING_CODE' tags.
 */

package cmd

// EXISTING_CODE
import (
	"os"

	exportPkg "github.com/TrueBlocks/trueblocks-chifra/v6/internal/export"
	"github.com/TrueBlocks/trueblocks-chifra/v6/internal/globals"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/caps"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/file"
	outputHelpers "github.com/TrueBlocks/trueblocks-chifra/v6/pkg/output/helpers"
	"github.com/spf13/cobra"
)

// EXISTING_CODE

// exportCmd represents the export command
var exportCmd = &cobra.Command{
	Use:     usageExport,
	Long:    longExport,
	Version: versionText,
	PreRun: outputHelpers.PreRunWithJsonWriter("export", func() *globals.GlobalOptions {
		return &exportPkg.GetOptions().Globals
	}),
	RunE: file.RunWithFileSupport("export", exportPkg.RunExport, exportPkg.ResetOptions),
	PostRun: outputHelpers.PostRunWithJsonWriter(func() *globals.GlobalOptions {
		return &exportPkg.GetOptions().Globals
	}),
}

const usageExport = `export [flags] <address> [address...] [topics...] [fourbytes...]

Arguments:
  addrs - one or more addresses (0x...) to export (required)
  topics - filter by one or more log topics (only for --logs and --receipts options)
  fourbytes - filter by one or more fourbytes (only for transactions and trace options)`

const longExport = `Purpose:
  Export full details of transactions for one or more addresses.`

const notesExport = `
Notes:
  - An address must be either an ENS name or start with '0x' and be forty-two characters long.
  - Articulating the export means turn the EVM's byte data into human-readable text (if possible).
  - For the --logs option, you may optionally specify one or more --emitter, one or more topics, or both. Topics may be given with --topic or as bare values after the addresses; both are combined.
  - Logs are limited to those that mention one of the exported addresses unless --all_logs is given. --emitter and topics narrow them further: a log must come from one of the emitters and contain at least one of the topics in any position.
  - The --logs option is significantly faster if you provide an --emitter or a --topic.
  - Neighbors include every address that appears in any transaction in which the export address also appears.
  - If present, --first_/--last_block are applied, followed by user-supplied filters such as asset or topic, followed by --first_/--max_record if present.
  - The --first_record and --max_record options are zero-based (as are the block options).
  - The _block and _record filters are ignored when used with the --count option.
  - If the --reversed option is present, the appearance list is reversed prior to all processing (including filtering).
  - The --decache option will remove all cache items (transactions, traces, statements, payouts, etc.) for the given address(es). With a data option (--statements, --traces, --withdrawals, --approvals, --balances) only that kind is removed (for --withdrawals, the payouts of the blocks that paid them) and the monitor is kept. With --first_block or --last_block, only items in that range are removed and the monitor is kept.
  - The --withdrawals option is only available on certain chains. It is ignored otherwise.
  - The --traces option requires your RPC to provide trace data. See the README for more information.
  - The accounting options (--statements, --transfers, --assets) require one address and an archive node, and may be combined with --traces but not with each other.
  - With --statements, --traces traces every transaction instead of only those whose balances don't add up, and may find ETH the normal export can't (amounts that cancel exactly). Its statements are cached like any others: clear the range with --statements --decache before using --traces, or you may see statements an earlier export cached. Once cached, they are the statements later exports report.
  - The accounting options do not support --first_record or --reversed. On chains other than mainnet, spot prices are reported as 1.00.
  - The --max_traces option is deprecated, there is no replacement.
  - The --relevant option is deprecated, there is no replacement.
  - The --flow option is deprecated, there is no replacement.
  - The --accounting option is deprecated, use --statements instead.`

func init() {
	var capabilities caps.Capability // capabilities for chifra export
	capabilities = capabilities.Add(caps.Default)
	capabilities = capabilities.Add(caps.Caching)
	capabilities = capabilities.Add(caps.Ether)
	capabilities = capabilities.Add(caps.Names)

	exportCmd.Flags().SortFlags = false

	exportCmd.Flags().BoolVarP(&exportPkg.GetOptions().Appearances, "appearances", "p", false, `export a list of appearances`)
	exportCmd.Flags().BoolVarP(&exportPkg.GetOptions().Receipts, "receipts", "r", false, `export receipts instead of transactional data`)
	exportCmd.Flags().BoolVarP(&exportPkg.GetOptions().Logs, "logs", "l", false, `export logs instead of transactional data`)
	exportCmd.Flags().BoolVarP(&exportPkg.GetOptions().Approvals, "approvals", "O", false, `export all token approval transactions for the given address`)
	exportCmd.Flags().BoolVarP(&exportPkg.GetOptions().Traces, "traces", "t", false, `export traces instead of transactional data`)
	exportCmd.Flags().BoolVarP(&exportPkg.GetOptions().Neighbors, "neighbors", "n", false, `export the neighbors of the given address`)
	exportCmd.Flags().BoolVarP(&exportPkg.GetOptions().Summary, "summary", "", false, `for --neighbors (which it implies), count how often each neighbor appears instead of listing them (add --verbose to count by role)`)
	exportCmd.Flags().BoolVarP(&exportPkg.GetOptions().Statements, "statements", "A", false, `export only statements`)
	exportCmd.Flags().BoolVarP(&exportPkg.GetOptions().Transfers, "transfers", "X", false, `export only eth or token transfers`)
	exportCmd.Flags().BoolVarP(&exportPkg.GetOptions().Assets, "assets", "s", false, `list all assets (with names) that appear in any transfer`)
	exportCmd.Flags().BoolVarP(&exportPkg.GetOptions().Balances, "balances", "b", false, `traverse the transaction history and show each change in ETH balances`)
	exportCmd.Flags().BoolVarP(&exportPkg.GetOptions().Withdrawals, "withdrawals", "i", false, `export withdrawals for the given address`)
	exportCmd.Flags().BoolVarP(&exportPkg.GetOptions().Articulate, "articulate", "a", false, `articulate transactions, traces, logs, and outputs`)
	exportCmd.Flags().BoolVarP(&exportPkg.GetOptions().Strict, "strict", "", false, `with --articulate, decode with each contract's own verified ABI first, falling back to known definitions`)
	exportCmd.Flags().BoolVarP(&exportPkg.GetOptions().CacheTraces, "cache_traces", "R", false, `force the transaction's traces into the cache`)
	exportCmd.Flags().BoolVarP(&exportPkg.GetOptions().Count, "count", "U", false, `for --appearances mode only, display only the count of records`)
	exportCmd.Flags().Uint64VarP(&exportPkg.GetOptions().FirstRecord, "first_record", "c", 0, `the first record to process`)
	exportCmd.Flags().Uint64VarP(&exportPkg.GetOptions().MaxRecords, "max_records", "e", 250, `the maximum number of records to process`)
	exportCmd.Flags().Uint64VarP(&exportPkg.GetOptions().MaxTraces, "max_traces", "", 250, `deprecated, there is no replacement (hidden)`)
	exportCmd.Flags().BoolVarP(&exportPkg.GetOptions().Relevant, "relevant", "N", false, `deprecated, there is no replacement`)
	exportCmd.Flags().BoolVarP(&exportPkg.GetOptions().AllLogs, "all_logs", "", false, `show every log in each transaction, not only the logs that mention one of the exported addresses`)
	exportCmd.Flags().StringSliceVarP(&exportPkg.GetOptions().Emitter, "emitter", "m", nil, `for the --logs and --approvals options only, filter logs to show only those logs emitted by the given address(es)`)
	exportCmd.Flags().StringSliceVarP(&exportPkg.GetOptions().Topic, "topic", "B", nil, `for the --logs and --receipts options only, filter logs to show only those with this topic(s)`)
	exportCmd.Flags().BoolVarP(&exportPkg.GetOptions().Nfts, "nfts", "T", false, `for the --logs option only, filter logs to show only nft transfers`)
	exportCmd.Flags().BoolVarP(&exportPkg.GetOptions().Reverted, "reverted", "V", false, `export only transactions that were reverted`)
	exportCmd.Flags().StringSliceVarP(&exportPkg.GetOptions().Asset, "asset", "P", nil, `export transfers, balances, or statements only for this asset`)
	exportCmd.Flags().StringVarP(&exportPkg.GetOptions().Flow, "flow", "f", "", `deprecated, there is no replacement
One of [ in | out | zero ]`)
	exportCmd.Flags().BoolVarP(&exportPkg.GetOptions().Factory, "factory", "y", false, `for --traces only, report addresses created by (or self-destructed by) the given address(es)`)
	exportCmd.Flags().BoolVarP(&exportPkg.GetOptions().Unripe, "unripe", "u", false, `export transactions labeled unripe (i.e. less than 28 blocks old)`)
	exportCmd.Flags().BoolVarP(&exportPkg.GetOptions().Reversed, "reversed", "E", false, `produce results in reverse chronological order`)
	exportCmd.Flags().BoolVarP(&exportPkg.GetOptions().NoZero, "no_zero", "z", false, `for the --count option only, suppress the display of zero appearance accounts`)
	exportCmd.Flags().Uint64VarP((*uint64)(&exportPkg.GetOptions().FirstBlock), "first_block", "F", 0, `first block to process (inclusive)`)
	exportCmd.Flags().Uint64VarP((*uint64)(&exportPkg.GetOptions().LastBlock), "last_block", "L", 0, `last block to process (inclusive)`)
	exportCmd.Flags().BoolVarP(&exportPkg.GetOptions().Accounting, "accounting", "C", false, `deprecated, use --statements instead (hidden)`)
	if !base.IsTestMode() {
		_ = exportCmd.Flags().MarkHidden("max_traces")
		_ = exportCmd.Flags().MarkHidden("accounting")
	}
	_ = exportCmd.Flags().MarkHidden("max_traces")
	_ = exportCmd.Flags().MarkHidden("relevant")
	_ = exportCmd.Flags().MarkHidden("flow")
	_ = exportCmd.Flags().MarkHidden("accounting")
	globals.InitGlobals("export", exportCmd, &exportPkg.GetOptions().Globals, capabilities)

	exportCmd.SetUsageTemplate(UsageWithNotes(notesExport))
	exportCmd.SetOut(os.Stderr)

	// EXISTING_CODE
	// This no-op makes scripting a bit easier. You may provide `--txs` option to the chifra export command, and it will be the same as no parameters at all.
	var unused bool
	exportCmd.Flags().BoolVarP(&unused, "txs", "", false, "no-op options shows transactions (same as default)")
	_ = exportCmd.Flags().MarkHidden("txs")
	// EXISTING_CODE

	chifraCmd.AddCommand(exportCmd)
}
