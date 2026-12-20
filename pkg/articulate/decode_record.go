package articulate

import (
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/abi"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// decodeRecord is the one decoding process for transactions, traces and logs. try decodes the record
// against the definitions in the given map. It is tried first with what is already loaded (the known
// definitions, preloaded); only if nothing fits, and the record was aimed at a contract at its block,
// is that contract's own ABI loaded and the record tried again. If it still does not fit and the
// contract is a proxy, its implementation's ABI is loaded and the record tried once more: the proxy
// is invisible.
//
// With --strict, the record is first tried with only its contract's own verified ABI (from disk, or
// downloaded), then, for a proxy, its implementation's. If that fits, it is used and marked verified
// (or verified-proxy); otherwise decoding goes on as above.
//
// A record decoded through a proxy in that default path is marked proxy. If nothing decodes it,
// a guess is tried last (see decodeGuess).
func (abiCache *AbiCache) decodeRecord(address base.Address, bn base.Blknum, hasSelector bool, rec record, try func(*abi.SelectorSyncMap) (*types.Function, error)) (*types.Function, error) {
	if abiCache.Strict {
		if found := abiCache.decodeVerified(address, bn, hasSelector, try); found != nil {
			return found, nil
		}
	}

	found, err := abiCache.decodeShared(address, bn, hasSelector, try)
	if err != nil {
		return found, err
	}
	if found == nil {
		return abiCache.decodeGuess(rec, try), nil
	}
	if abiCache.throughProxy(address, bn, hasSelector, found) {
		found.SetSource(types.SourceProxy)
	}
	return found, nil
}

// decodeVerified tries the contract's own verified ABI, then its implementation's (--strict)
func (abiCache *AbiCache) decodeVerified(address base.Address, bn base.Blknum, hasSelector bool, try func(*abi.SelectorSyncMap) (*types.Function, error)) *types.Function {
	if own := abiCache.ownAbi(address, bn, hasSelector); own != nil {
		if found, err := try(own); err == nil && found != nil {
			found.SetSource(types.SourceVerified)
			return found
		}
	}
	if impl := abiCache.implementation(address, bn, hasSelector, false); !impl.IsZero() {
		if own := abiCache.ownAbi(impl, bn, true); own != nil {
			if found, err := try(own); err == nil && found != nil {
				found.SetSource(types.SourceVerified + "-" + types.SourceProxy)
				return found
			}
		}
	}
	return nil
}

// decodeShared tries the shared definitions, loading the contract's ABI and then, for a proxy, its
// implementation's ABI, when nothing fits
func (abiCache *AbiCache) decodeShared(address base.Address, bn base.Blknum, hasSelector bool, try func(*abi.SelectorSyncMap) (*types.Function, error)) (*types.Function, error) {
	if found, err := try(&abiCache.AbiMap); err != nil || found != nil {
		return found, err
	}

	usable, err := abiCache.abiUsable(address, bn, hasSelector)
	if err != nil || !usable {
		return nil, err
	}
	if found, err := try(&abiCache.AbiMap); err != nil || found != nil {
		return found, err
	}

	// The remembered implementation first; if it has one and its ABI does not fit, ask again at
	// this block in case the proxy was upgraded. A contract that is not a proxy is asked once.
	tried := base.Address{}
	for _, fresh := range []bool{false, true} {
		if fresh && tried.IsZero() {
			break
		}
		impl := abiCache.implementation(address, bn, hasSelector, fresh)
		if impl.IsZero() || impl == tried {
			continue
		}
		tried = impl
		if usable, err := abiCache.abiUsable(impl, bn, true); err != nil || !usable {
			continue
		}
		if found, err := try(&abiCache.AbiMap); err != nil || found != nil {
			return found, err
		}
	}
	return nil, nil
}

// record is what the guesses need to know about a record: its four-byte or topic, its data (hex,
// no 0x, after the four-byte for a call), and for a log how many topics are indexed
type record struct {
	encoding string
	data     string
	nIndexed int // -1 for a call
}

func callRecord(input string) record {
	if len(input) < 10 {
		return record{nIndexed: -1}
	}
	return record{encoding: input[:10], data: input[10:], nIndexed: -1}
}

// decodeGuess tries the guesses for the record: bare signatures whose shape fits, then only those
// that fit the data exactly. A guess is used only if exactly one fits; a wrong name shown as a
// guess is worse than none. The record is marked guess.
func (abiCache *AbiCache) decodeGuess(rec record, try func(*abi.SelectorSyncMap) (*types.Function, error)) *types.Function {
	if abiCache.guesses == nil || rec.encoding == "" {
		return nil
	}
	data, ok := fromHex(rec.data)
	if !ok {
		return nil
	}
	var fitting []*types.Function
	if rec.nIndexed < 0 {
		for _, def := range abiCache.guesses.Functions(rec.encoding, len(data)) {
			if method, err := def.Clone().GetAbiMethod(); err == nil && fitsExactly(method.Inputs, data) {
				fitting = append(fitting, def)
			}
		}
	} else {
		for _, def := range abiCache.guesses.Events(rec.encoding, rec.nIndexed, len(data)) {
			if event, err := def.Clone().GetAbiEvent(); err == nil && fitsExactly(event.Inputs.NonIndexed(), data) {
				fitting = append(fitting, def)
			}
		}
	}
	if len(fitting) != 1 {
		return nil
	}
	m := &abi.SelectorSyncMap{}
	m.AddValue(rec.encoding, fitting[0])
	found, err := try(m)
	if err != nil || found == nil {
		return nil
	}
	found.SetSource(types.SourceGuess)
	return found
}
