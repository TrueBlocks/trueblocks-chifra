package uniq

import (
	"os"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// insufficientBalance is the error a node gives a call that failed because the caller
// did not hold the ether it tried to send. Such a call never reaches its target.
const insufficientBalance = "Insufficient balance for transfer"

// skipTo reports whether a trace's to address is left out of the appearances: the
// target of a call that failed for insufficient balance, unless TB_INDEX_FAILED_TRANSFERS
// is "true". Leaving it out matches the published index, built from a node that did not
// report these calls.
func skipTo(trace *types.Trace) bool {
	return trace.TraceType == "call" &&
		trace.Error == insufficientBalance &&
		os.Getenv("TB_INDEX_FAILED_TRANSFERS") != "true"
}
