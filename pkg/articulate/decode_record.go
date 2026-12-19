package articulate

import (
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/abi"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// decodeRecord is the one decoding process for transactions, traces and logs. try decodes the record
// against the definitions in the given map. It is tried first with what is already loaded (the known
// definitions, preloaded); only if nothing fits, and the record was aimed at a contract at its block,
// is that contract's own ABI loaded and the record tried again.
//
// With --strict, the record is first tried with only its contract's own verified ABI (from disk, or
// downloaded). If that fits, it is used and marked as verified; otherwise decoding goes on as above.
func (abiCache *AbiCache) decodeRecord(address base.Address, bn base.Blknum, hasSelector bool, try func(*abi.SelectorSyncMap) (*types.Function, error)) (*types.Function, error) {
	if abiCache.Strict {
		if own := abiCache.ownAbi(address, bn, hasSelector); own != nil {
			if found, err := try(own); err == nil && found != nil {
				found.SetSource(types.SourceVerified)
				return found, nil
			}
		}
	}

	if found, err := try(&abiCache.AbiMap); err != nil || found != nil {
		return found, err
	}

	usable, err := abiCache.abiUsable(address, bn, hasSelector)
	if err != nil || !usable {
		return nil, err
	}

	return try(&abiCache.AbiMap)
}
