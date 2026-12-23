package articulate

import (
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/abi"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
	goEthAbi "github.com/ethereum/go-ethereum/accounts/abi"
)

// decodeRecord is the one decoding process for transactions, traces and logs. try decodes the record
// against the definitions in the given map. The order is:
//
//  1. the contract's own ABI: read from disk, or, if there is neither an ABI nor a note saying it has
//     none, downloaded once (Sourcify, then Etherscan with a key). Marked abi.
//  2. if the contract is a proxy, its implementation's own ABI, got the same way: the proxy is
//     invisible. Marked proxy.
//  3. the known set. Marked known.
//  4. another contract's ABI, loaded earlier in the run (the borrowed pool). Marked borrowed.
//  5. a guess (see decodeGuess). Marked guess.
//
// So a contract's own names win whenever its ABI can be had. Every contract is asked about once,
// and from then on its ABI or its note is on disk, so steps 1 to 3 do not depend on which records
// came before. Step 4 does: it holds what the run happened to load, which is why it comes after
// the known set and has its own mark.
//
// A definition that fits only loosely (exactly, but for extra bytes at the end) does not stop the
// search: the first such fit is remembered and the search goes on. If nothing fits exactly, not
// even a guess, the remembered fit is used, its extra bytes shown; failing that, a guess that
// fits loosely.
func (abiCache *AbiCache) decodeRecord(address base.Address, bn base.Blknum, hasSelector bool, rec record, try func(*abi.SelectorSyncMap) (*types.Function, error)) (*types.Function, error) {
	found, loose := abiCache.decodeOwn(address, bn, hasSelector, try)
	if found != nil {
		return found, nil
	}

	f, err := try(&abiCache.AbiMap)
	if err != nil {
		return f, err
	}
	if f != nil {
		f.SetSource(types.SourceKnown)
		if found = keep(f, &loose); found != nil {
			return found, nil
		}
	}

	if f, err := try(&abiCache.borrowed); err == nil && f != nil {
		f.SetSource(types.SourceBorrowed)
		if found = keep(f, &loose); found != nil {
			return found, nil
		}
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

// decodeOwn tries the contract's own ABI, then, for a proxy, its implementation's. The remembered
// implementation is tried first; if its ABI does not fit, the node is asked again at this block in
// case the proxy was upgraded. A contract whose own ABI fits costs no proxy lookup. It returns an
// exact fit, or else the first loose fit.
func (abiCache *AbiCache) decodeOwn(address base.Address, bn base.Blknum, hasSelector bool, try func(*abi.SelectorSyncMap) (*types.Function, error)) (found, loose *types.Function) {
	if own := abiCache.ownAbi(address, bn, hasSelector); own != nil {
		if f, err := try(own); err == nil && f != nil {
			f.SetSource(types.SourceAbi)
			if found = keep(f, &loose); found != nil {
				return found, nil
			}
		}
	}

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
		if own := abiCache.ownAbi(impl, bn, true); own != nil {
			if f, err := try(own); err == nil && f != nil {
				f.SetSource(types.SourceProxy)
				if found = keep(f, &loose); found != nil {
					return found, nil
				}
			}
		}
	}
	return nil, loose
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
