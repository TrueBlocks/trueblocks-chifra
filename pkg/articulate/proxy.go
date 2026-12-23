package articulate

import (
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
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
