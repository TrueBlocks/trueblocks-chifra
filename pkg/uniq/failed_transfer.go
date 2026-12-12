package uniq

import (
	"os"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// insufficientBalance is the error a node gives a call that failed because the caller
// did not hold the ether it tried to send. Such a call never reaches its target.
const insufficientBalance = "Insufficient balance for transfer"

// skipTrace reports whether a trace is left out of the appearances entirely (its to, and
// any address in its input or output): a call that failed for insufficient balance, unless
// TB_INDEX_FAILED_TRANSFERS is "true". These traces are valid, but the older Erigon whose
// traces built the published index did not emit them; Erigon 3.x does. Skipping them keeps a
// fresh build identical to the published index until the index is rebuilt and re-published
// with them. A skipped trace's from is the target of its parent call, so that appearance is
// recorded anyway.
func skipTrace(trace *types.Trace) bool {
	return trace.TraceType == "call" &&
		trace.Error == insufficientBalance &&
		os.Getenv("TB_INDEX_FAILED_TRANSFERS") != "true"
}
