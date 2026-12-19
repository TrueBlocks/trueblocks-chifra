package articulate

import (
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/abi"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// proxyFinder returns the implementation a proxy hands its calls to at a block, or zero if the
// address is not a proxy (rpc.GetContractProxyAt: implementation(), then the EIP-1967 and EIP-1822
// storage slots).
type proxyFinder func(address base.Address, bn base.Blknum) (base.Address, error)

// implementation returns the contract's implementation if it is a proxy, or zero. The answer is
// remembered for the run; with fresh, the node is asked again at this block (the proxy may have
// been upgraded) and the new answer remembered. A node that cannot answer means not a proxy.
func (abiCache *AbiCache) implementation(address base.Address, bn base.Blknum, hasSelector bool, fresh bool) base.Address {
	if abiCache.proxyOf == nil {
		return base.Address{}
	}
	if !fresh {
		if v, ok := abiCache.proxies.Load(address); ok {
			return v.(base.Address)
		}
	}
	if isContract, err := abiCache.contracts.wasContract(address, bn, hasSelector); err != nil || !isContract {
		abiCache.proxies.Store(address, base.Address{})
		return base.Address{}
	}
	impl, err := abiCache.proxyOf(address, bn)
	if err != nil || impl == address {
		impl = base.Address{}
	}
	abiCache.proxies.Store(address, impl)
	return impl
}

// holds says whether the map has the definition (same kind and signature)
func holds(m *abi.SelectorSyncMap, f *types.Function) bool {
	if m == nil {
		return false
	}
	for _, d := range m.GetValues(f.Encoding) {
		if d.FunctionType == f.FunctionType && d.Signature == f.Signature {
			return true
		}
	}
	return false
}

// throughProxy says whether a record aimed at address was decoded through a proxy: the
// definition is not from the known set, not from the contract's own ABI, and the contract is a
// proxy whose implementation's ABI holds it. Known definitions never cost a proxy lookup.
func (abiCache *AbiCache) throughProxy(address base.Address, bn base.Blknum, hasSelector bool, found *types.Function) bool {
	if found.IsKnown() {
		return false
	}
	if abiCache.loadedMap.GetValue(address) && holds(abiCache.ownAbi(address, bn, hasSelector), found) {
		return false
	}
	impl := abiCache.implementation(address, bn, hasSelector, false)
	if impl.IsZero() {
		return false
	}
	return holds(abiCache.ownAbi(impl, bn, true), found)
}
