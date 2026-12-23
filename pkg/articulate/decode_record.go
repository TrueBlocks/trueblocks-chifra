package articulate

import (
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/abi"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
	goEthAbi "github.com/ethereum/go-ethereum/accounts/abi"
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
// A record decoded in that default path is marked known (its definition came from the known set) or
// abi (from a contract's ABI), or proxy if it was decoded through a proxy. If nothing decodes it, a
// guess is tried last (see decodeGuess).
//
// A definition that fits only loosely (exactly, but for extra bytes at the end) does not stop the
// search: the first such fit is remembered and the search goes on. If nothing fits exactly, not
// even a guess, the remembered fit is used, its extra bytes shown; failing that, a guess that
// fits loosely.
func (abiCache *AbiCache) decodeRecord(address base.Address, bn base.Blknum, hasSelector bool, rec record, try func(*abi.SelectorSyncMap) (*types.Function, error)) (*types.Function, error) {
	var loose *types.Function
	if abiCache.Strict {
		found, verifiedLoose := abiCache.decodeVerified(address, bn, hasSelector, try)
		if found != nil {
			return found, nil
		}
		loose = verifiedLoose
	}

	found, sharedLoose, err := abiCache.decodeShared(address, bn, hasSelector, try)
	if err != nil {
		return found, err
	}
	if found != nil {
		abiCache.markShared(address, bn, hasSelector, found)
		return found, nil
	}
	if loose == nil && sharedLoose != nil {
		loose = sharedLoose
		abiCache.markShared(address, bn, hasSelector, loose)
	}

	guess, ambiguous := abiCache.decodeGuess(rec, try, false)
	if guess != nil {
		return guess, nil
	}
	if loose != nil {
		return loose, nil
	}
	if ambiguous {
		return nil, nil // more than one guess fits exactly; a loose one cannot settle it
	}
	guess, _ = abiCache.decodeGuess(rec, try, true)
	return guess, nil
}

// markShared marks where a definition found in the default path came from: known (the known set),
// abi (the contract's own ABI), proxy (its implementation's ABI), or borrowed (another contract's
// ABI, loaded earlier in the run: the table is shared). Known definitions never cost a proxy lookup.
func (abiCache *AbiCache) markShared(address base.Address, bn base.Blknum, hasSelector bool, f *types.Function) {
	switch {
	case f.IsKnown():
		f.SetSource(types.SourceKnown)
	case abiCache.loadedMap.GetValue(address) && holds(abiCache.ownAbi(address, bn, hasSelector), f):
		f.SetSource(types.SourceAbi)
	case abiCache.fromImplementation(address, bn, hasSelector, f):
		f.SetSource(types.SourceProxy)
	default:
		f.SetSource(types.SourceBorrowed)
	}
}

// keep sorts a try's result: an exact fit is returned; the first loose fit is remembered in loose
func keep(found *types.Function, loose **types.Function) *types.Function {
	if found == nil {
		return nil
	}
	if found.IsLoose() {
		if *loose == nil {
			*loose = found
		}
		return nil
	}
	return found
}

// decodeVerified tries the contract's own verified ABI, then its implementation's (--strict). It
// returns an exact fit, or else the first loose fit.
func (abiCache *AbiCache) decodeVerified(address base.Address, bn base.Blknum, hasSelector bool, try func(*abi.SelectorSyncMap) (*types.Function, error)) (found, loose *types.Function) {
	if own := abiCache.ownAbi(address, bn, hasSelector); own != nil {
		if f, err := try(own); err == nil && f != nil {
			f.SetSource(types.SourceVerified)
			if found = keep(f, &loose); found != nil {
				return found, nil
			}
		}
	}
	if impl := abiCache.implementation(address, bn, hasSelector, false); !impl.IsZero() {
		if own := abiCache.ownAbi(impl, bn, true); own != nil {
			if f, err := try(own); err == nil && f != nil {
				f.SetSource(types.SourceVerified + "-" + types.SourceProxy)
				if found = keep(f, &loose); found != nil {
					return found, nil
				}
			}
		}
	}
	return nil, loose
}

// decodeShared tries the shared definitions, loading the contract's ABI and then, for a proxy, its
// implementation's ABI, when nothing fits exactly. It returns an exact fit, or else the first
// loose fit.
func (abiCache *AbiCache) decodeShared(address base.Address, bn base.Blknum, hasSelector bool, try func(*abi.SelectorSyncMap) (*types.Function, error)) (found, loose *types.Function, err error) {
	if f, err := try(&abiCache.AbiMap); err != nil {
		return f, loose, err
	} else if found = keep(f, &loose); found != nil {
		return found, nil, nil
	}

	usable, err := abiCache.abiUsable(address, bn, hasSelector)
	if err != nil || !usable {
		return nil, loose, err
	}
	if f, err := try(&abiCache.AbiMap); err != nil {
		return f, loose, err
	} else if found = keep(f, &loose); found != nil {
		return found, nil, nil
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
		if f, err := try(&abiCache.AbiMap); err != nil {
			return f, loose, err
		} else if found = keep(f, &loose); found != nil {
			return found, nil, nil
		}
	}
	return nil, loose, nil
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
// that fit the data exactly (or, with loose, only those that fit with extra bytes at the end). A
// guess is used only if exactly one fits; a wrong name shown as a guess is worse than none. It
// says whether more than one fit. The record is marked guess.
func (abiCache *AbiCache) decodeGuess(rec record, try func(*abi.SelectorSyncMap) (*types.Function, error), loose bool) (*types.Function, bool) {
	if abiCache.guesses == nil || rec.encoding == "" {
		return nil, false
	}
	data, ok := fromHex(rec.data)
	if !ok {
		return nil, false
	}
	wanted := func(args goEthAbi.Arguments) bool {
		fits, extra, _ := fitOf(args, data)
		return fits && (len(extra) > 0) == loose
	}
	var fitting []*types.Function
	if rec.nIndexed < 0 {
		for _, def := range abiCache.guesses.Functions(rec.encoding, len(data), loose) {
			if method, err := def.Clone().GetAbiMethod(); err == nil && wanted(method.Inputs) {
				fitting = append(fitting, def)
			}
		}
	} else {
		for _, def := range abiCache.guesses.Events(rec.encoding, rec.nIndexed, len(data), loose) {
			if event, err := def.Clone().GetAbiEvent(); err == nil && wanted(event.Inputs.NonIndexed()) {
				fitting = append(fitting, def)
			}
		}
	}
	if len(fitting) != 1 {
		return nil, len(fitting) > 1
	}
	m := &abi.SelectorSyncMap{}
	m.AddValue(rec.encoding, fitting[0])
	found, err := try(m)
	if err != nil || found == nil {
		return nil, false
	}
	found.SetSource(types.SourceGuess)
	return found, false
}
