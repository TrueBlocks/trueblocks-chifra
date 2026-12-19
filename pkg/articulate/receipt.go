package articulate

import (
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// ArticulateReceipt decodes every log in the receipt. A log that fails does not stop the others;
// the first error is reported after all of them have been tried.
func (abiCache *AbiCache) ArticulateReceipt(receipt *types.Receipt) error {
	var firstErr error
	if receipt != nil {
		for index := range receipt.Logs {
			if err := abiCache.ArticulateLog(&receipt.Logs[index]); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}

	return abiCache.returnError(firstErr)
}
