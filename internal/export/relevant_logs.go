package exportPkg

import (
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// keepRelevantLogs cuts the transaction's receipt down to the logs that mention one of
// the exported addresses (as emitter, in a topic, or in the data), unless --all_logs was
// given. It is called before articulation, so the logs it drops are never decoded.
//
// It replaces tx.Receipt with a trimmed copy rather than changing the receipt in place:
// only what is shown is trimmed, never what is stored, so --all_logs can always get
// every log back from the cache.
func (opts *ExportOptions) keepRelevantLogs(tx *types.Transaction, filter *types.AppearanceFilter, addrs []base.Address) {
	if opts.AllLogs || tx.Receipt == nil {
		return
	}
	kept := make([]types.Log, 0, len(tx.Receipt.Logs))
	for _, log := range tx.Receipt.Logs {
		if filter.PassesLogFilter(&log, addrs) {
			kept = append(kept, log)
		}
	}
	trimmed := *tx.Receipt
	trimmed.Logs = kept
	tx.Receipt = &trimmed
}
