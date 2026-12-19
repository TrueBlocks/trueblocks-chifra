package articulate

import (
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// decodeRecord is the one decoding process for transactions, traces and logs. try decodes the record
// against the definitions loaded so far. It is tried first with what is already loaded (the known
// definitions, preloaded); only if nothing fits, and the record was aimed at a contract at its block,
// is that contract's own ABI loaded and the record tried again.
func (abiCache *AbiCache) decodeRecord(address base.Address, bn base.Blknum, hasSelector bool, try func() (*types.Function, error)) (*types.Function, error) {
	if found, err := try(); err != nil || found != nil {
		return found, err
	}

	usable, err := abiCache.abiUsable(address, bn, hasSelector)
	if err != nil || !usable {
		return nil, err
	}

	return try()
}
