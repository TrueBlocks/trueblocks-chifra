package rpc

import (
	"bytes"
	"context"
	"errors"
	"sort"
	"sync"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc/query"
	"github.com/ethereum/go-ethereum/common"
)

var ErrNotAContract = errors.New("not a contract")

// IsContractAtLatest checks if an account is a contract at the latest block
func (conn *Connection) IsContractAtLatest(address base.Address) error {
	return conn.IsContractAt(address, base.NOPOSN)
}

// IsContractAt checks if an account is a contract
func (conn *Connection) IsContractAt(address base.Address, bn base.Blknum) error {
	if ec, err := conn.getClient(); err != nil {
		return err
	} else {
		defer ec.Close()

		ctx := context.Background()
		if code, err := ec.CodeAt(ctx, address.Common(), base.BiFromBn(bn)); err != nil {
			return err
		} else {
			if len(code) == 0 {
				return ErrNotAContract
			}
		}
		return nil
	}
}

// IsDelegationCode reports whether code is only an EIP-7702 pointer: a personal account pointing at
// another address's code. The pointer is always 0xef0100 followed by a 20-byte address, and no real
// contract can begin with 0xef (EIP-3541), so the test is exact.
func IsDelegationCode(code []byte) bool {
	return len(code) == 23 && code[0] == 0xef && code[1] == 0x01 && code[2] == 0x00
}

// GetContractCodeAt returns a code (if any) for an address at a block
func (conn *Connection) GetContractCodeAt(addr base.Address, bn base.Blknum) ([]byte, error) {
	if ec, err := conn.getClient(); err != nil {
		return []byte{}, err
	} else {
		defer ec.Close()
		return ec.CodeAt(context.Background(), addr.Common(), base.BiFromBn(bn))
	}
}

// standardSlots are the storage slots where standard proxies keep their implementation's address.
// Reading them runs no code, so they are checked first.
var standardSlots = []string{
	"0x360894a13ba1a3210667c828492db98dca3e2076cc3735a920a3ca505d382bbc", // EIP1967
	"0x7050c9e0f4ca769c69bd3a8ef740bc37934f8e2c036e5a723fd8ee048ed3f8c3", // EIP1967ZOS
	"0xc5f16f0fcc639fa48a6947836d9850f504798523bf8c9a3a87d5876cf622bcf7", // EIP1822
	"0x5f3b5dfeb7b28cdbd7faba78963ee202a494e2a2cc8c9978d5e30d2aebb8c197", // EIP1822ZOS
}

// slotZero holds the implementation of Gnosis Safe style proxies, but many ordinary contracts keep
// other addresses there (an owner, say), so it is checked last.
const slotZero = "0x"

// cloneHead and cloneTail surround the implementation's address in the code of an EIP-1167
// minimal proxy (a clone), which is always this 45-byte pattern.
var cloneHead = common.FromHex("0x363d3d373d3d3d363d73")
var cloneTail = common.FromHex("0x5af43d82803e903d91602b57fd5bf3")

// implementationSelectors are the functions a proxy may answer with its implementation's address
var implementationSelectors = []string{
	"0x5c60da1b", // implementation() (EIP-897, Aragon, OpenZeppelin)
	"0x59679b0f", // _implementation()
}

// proxyCheckGas limits the work each proxy-check call may do. With no limit the node allows its
// own maximum (50 million gas on Erigon), and some fall 2016 attack contracts, which loop until
// their gas runs out, then run for the node's full time limit (5 minutes) on every call. A real
// implementation() answers with a small fraction of this.
const proxyCheckGas = "0x186a0" // 100,000

// GetContractProxyAt returns the proxy address for a contract if any. It looks where reading runs no
// code first (the standard storage slots, then the clone pattern), then asks the contract
// (implementation() and _implementation(), with a gas limit), then reads slot 0.
func (conn *Connection) GetContractProxyAt(address base.Address, blockNumber base.Blknum) (base.Address, error) {
	if ec, err := conn.getClient(); err != nil {
		return base.Address{}, err
	} else {
		defer ec.Close()

		// fromSlot returns the contract named in a storage slot, or zero
		fromSlot := func(location string) (base.Address, error) {
			value, err := ec.StorageAt(context.Background(), address.Address, common.HexToHash(location), base.BiFromBn(blockNumber))
			if err != nil {
				return base.Address{}, err
			}
			proxy := base.BytesToAddress(value)
			if proxy.IsZero() || proxy.Hex() == address.Hex() {
				return base.Address{}, nil
			}
			if err := conn.IsContractAt(proxy, blockNumber); errors.Is(err, ErrNotAContract) {
				return base.Address{}, nil
			} else if err != nil {
				return base.Address{}, err
			}
			return proxy, nil
		}

		for _, location := range standardSlots {
			if proxy, err := fromSlot(location); err != nil || !proxy.IsZero() {
				return proxy, err
			}
		}

		if code, err := ec.CodeAt(context.Background(), address.Common(), base.BiFromBn(blockNumber)); err != nil {
			return base.Address{}, err
		} else if len(code) == len(cloneHead)+20+len(cloneTail) &&
			bytes.HasPrefix(code, cloneHead) && bytes.HasSuffix(code, cloneTail) {
			return base.BytesToAddress(code[len(cloneHead) : len(cloneHead)+20]), nil
		}

		for _, selector := range implementationSelectors {
			params := query.Params{
				map[string]any{
					"to":   address,
					"data": selector,
					"gas":  proxyCheckGas,
				},
				blockNumber,
			}
			if proxyAddr, err := query.Query[string](conn.Chain, "eth_call", params); err == nil && proxyAddr != nil {
				proxy := base.HexToAddress(*proxyAddr)
				if !proxy.IsZero() && proxy.Hex() != address.Hex() {
					return proxy, nil
				}
			}
		}

		return fromSlot(slotZero)
	}
}

// TODO: We could use a SyncMap here
var deployedCacheMutex sync.Mutex
var deployedCache = make(map[base.Address]base.Blknum)

func (conn *Connection) GetContractDeployBlock(address base.Address) (block base.Blknum, err error) {
	// TODO: Couldn't we wait here to lock until we need it? Doesn't this lock even when we only read the cache?
	deployedCacheMutex.Lock()
	defer deployedCacheMutex.Unlock()

	if cached, ok := deployedCache[address]; ok {
		block = cached
		return
	}

	latest := conn.GetLatestBlockNumber()
	if err = conn.IsContractAt(address, latest); err != nil {
		return
	}

	found := sort.Search(int(latest)+1, func(bn int) bool {
		err := conn.IsContractAt(address, base.Blknum(bn))
		return err == nil
	})

	block = base.Blknum(found)
	deployedCache[address] = block
	return
}
