package articulate

import (
	"errors"
	"sync"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/abi"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc"
)

// codeChecker says whether an address holds code at a block (base.NOPOSN means the latest block).
type codeChecker func(address base.Address, bn base.Blknum) (bool, error)

func nodeCodeChecker(conn *rpc.Connection) codeChecker {
	return func(address base.Address, bn base.Blknum) (bool, error) {
		err := conn.IsContractAt(address, bn)
		if errors.Is(err, rpc.ErrNotAContract) {
			return false, nil
		}
		return err == nil, err
	}
}

type codeKey struct {
	address base.Address
	bn      base.Blknum
}

// contractCache remembers which addresses hold code, so each question goes to the node once.
type contractCache struct {
	hasCode codeChecker
	latest  sync.Map // base.Address -> bool
	history sync.Map // codeKey -> bool
}

// wasContract says whether a record at block bn was aimed at a contract. An address with code at
// the latest block counts as a contract. One without code now may have destroyed itself since, so
// it counts if it had code at the end of the record's own block (created in or before it) or, if
// not, at the end of the block before (it destroyed itself during the record's block). Only records that
// carry a selector are worth the second look: nothing else could be decoded anyway.
func (c *contractCache) wasContract(address base.Address, bn base.Blknum, hasSelector bool) (bool, error) {
	if address.IsZero() {
		return false, nil
	}

	now, ok := c.latest.Load(address)
	if !ok {
		has, err := c.hasCode(address, base.NOPOSN)
		if err != nil {
			return false, err
		}
		c.latest.Store(address, has)
		now = has
	}
	if now.(bool) {
		return true, nil
	}

	if !hasSelector || bn == 0 || bn == base.NOPOSN {
		return false, nil
	}

	key := codeKey{address, bn}
	if was, ok := c.history.Load(key); ok {
		return was.(bool), nil
	}
	// A node without historical state cannot answer; then the record is treated as it always was
	// (not a contract), rather than failing.
	was, err := c.hasCode(address, bn)
	if err == nil && !was {
		was, err = c.hasCode(address, bn-1)
	}
	if err != nil {
		was = false
	}
	c.history.Store(key, was)
	return was, nil
}

// abiUsable makes sure the ABI of the contract a record at block bn is aimed at is loaded, and
// says whether to decode against it. Not being a contract is not an error: the record is simply
// not decoded against a contract ABI.
func (abiCache *AbiCache) abiUsable(address base.Address, bn base.Blknum, hasSelector bool) (bool, error) {
	if abiCache.skipMap.GetValue(address) {
		return false, nil
	}

	isContract, err := abiCache.contracts.wasContract(address, bn, hasSelector)
	if err != nil {
		abiCache.skipMap.SetValue(address, true)
		return false, err
	}
	if !isContract {
		return false, nil
	}

	if !abiCache.loadedMap.GetValue(address) {
		if err = abiCache.loadContract(address, &abiCache.AbiMap); err != nil {
			abiCache.skipMap.SetValue(address, true)
			return false, err
		}
		abiCache.loadedMap.SetValue(address, true)
	}
	return true, nil
}

// ownAbi returns a map holding only the contract's own ABI, read from disk or downloaded once per
// run, for --strict. It is nil when the record was not aimed at a contract, or the ABI cannot be had.
// A saved "no ABI" placeholder holds no definition that can fit, so such a contract falls back.
func (abiCache *AbiCache) ownAbi(address base.Address, bn base.Blknum, hasSelector bool) *abi.SelectorSyncMap {
	if v, ok := abiCache.ownAbis.Load(address); ok {
		own, _ := v.(*abi.SelectorSyncMap)
		return own
	}

	var own *abi.SelectorSyncMap
	if isContract, err := abiCache.contracts.wasContract(address, bn, hasSelector); err == nil && isContract {
		m := &abi.SelectorSyncMap{}
		if err := abiCache.loadContract(address, m); err == nil {
			own = m
		}
	}
	abiCache.ownAbis.Store(address, own)
	return own
}

// loadContract reads the contract's ABI from disk, or downloads it, into the map
func (abiCache *AbiCache) loadContract(address base.Address, m *abi.SelectorSyncMap) error {
	if abiCache.loader != nil {
		return abiCache.loader(address, m)
	}
	return abi.LoadContractAbi(abiCache.Conn, address, m)
}
