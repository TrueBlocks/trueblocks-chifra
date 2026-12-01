// Copyright 2021 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.

package rpc

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/utils"
	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"golang.org/x/net/idna"
)

// GetEnsAddresses converts an array of strings, if they contains .eth, into addresses. Note, we take
// chain parameter, but ignore it choosing to look at mainnet ENS only
func (conn *Connection) GetEnsAddresses(addrs []string) (out []string, found bool) {
	has := false
	for _, addr := range addrs {
		if strings.Contains(addr, ".eth") {
			has = true
			break
		}
	}
	if !has {
		for _, term := range addrs {
			out = append(out, utils.LowerIfHex(term))
		}
		return out, false
	}

	// Note: we use ENS on mainnet always
	tc := TempConnection("mainnet")
	if ec, err := tc.getClient(); err != nil {
		return
	} else {
		defer ec.Close()
		for _, term := range addrs {
			if strings.Contains(term, ".eth") {
				if val, err := ensResolve(ec, term); err == nil {
					term = val.Hex()
					found = true
				}
			}
			out = append(out, utils.LowerIfHex(term))
		}
		return
	}
}

// GetEnsAddress converts a single string, if it contains .eth, into an address. Note, we take
// chain parameter, but ignore it choosing to look at mainnet ENS only
func (conn *Connection) GetEnsAddress(addrOrEns string) (string, bool) {
	if !strings.Contains(addrOrEns, ".eth") {
		return utils.LowerIfHex(addrOrEns), false
	}

	// Note: we use ENS on mainnet always
	tc := TempConnection("mainnet")
	if ec, err := tc.getClient(); err != nil {
		return "", false
	} else {
		defer ec.Close()
		if val, err := ensResolve(ec, addrOrEns); err == nil {
			return utils.LowerIfHex(val.Hex()), true
		}
		return utils.LowerIfHex(addrOrEns), false
	}
}

// GetEnsName converts an address into an ens name if registered, returns the address otherwise.
func (conn *Connection) GetEnsName(addr string) (string, bool) {
	if !base.IsValidAddress(addr) {
		return utils.LowerIfHex(addr), false
	}

	// Note: we use ENS on mainnet always
	tc := TempConnection("mainnet")
	if ec, err := tc.getClient(); err != nil {
		return "", false
	} else {
		defer ec.Close()
		if val, err := ensReverse(ec, common.HexToAddress(addr)); err == nil && len(val) > 0 {
			return utils.LowerIfHex(val), true
		}
		return utils.LowerIfHex(addr), false
	}
}

// IsSame returns true if the two strings are the same, ignoring case.
// If not equal, it also tried to interpret the strings as addresses using ENS.
func IsSame(a string, b string) bool {
	if strings.EqualFold(a, b) {
		return true
	}
	if !strings.HasSuffix(b, ".eth") {
		return false
	}
	unused := TempConnection("mainnet")
	ensAddr, _ := unused.GetEnsAddress(b)
	return ensAddr == a
}

// ensUniversalResolver is the ENS Universal Resolver on mainnet. It resolves names whether or
// not they have been migrated to ENS v2 (migrated names no longer have a resolver in the v1
// registry, so the older registry-then-resolver lookup fails for them).
var ensUniversalResolver = common.HexToAddress("0xeEeEEEeE14D718C2B47D9923Deab1335E144EeEe")

// ensCoinTypeEth is the ENSIP-9 coin type for Ethereum addresses, used by reverse resolution.
var ensCoinTypeEth = big.NewInt(60)

const ensAbiJson = `[
	{"type":"function","name":"resolve","stateMutability":"view",
	 "inputs":[{"name":"name","type":"bytes"},{"name":"data","type":"bytes"}],
	 "outputs":[{"name":"","type":"bytes"},{"name":"","type":"address"}]},
	{"type":"function","name":"reverse","stateMutability":"view",
	 "inputs":[{"name":"lookupAddress","type":"bytes"},{"name":"coinType","type":"uint256"}],
	 "outputs":[{"name":"","type":"string"},{"name":"","type":"address"},{"name":"","type":"address"}]},
	{"type":"function","name":"addr","stateMutability":"view",
	 "inputs":[{"name":"node","type":"bytes32"}],
	 "outputs":[{"name":"","type":"address"}]}
]`

var ensAbi = func() abi.ABI {
	parsed, err := abi.JSON(strings.NewReader(ensAbiJson))
	if err != nil {
		panic(fmt.Sprintf("invalid ENS abi: %v", err))
	}
	return parsed
}()

// ensNormalizer is the same IDNA profile the go-ens library used, so names normalize as before.
var ensNormalizer = idna.New(idna.MapForLookup(), idna.ValidateLabels(false), idna.CheckHyphens(false), idna.StrictDomainName(false), idna.Transitional(false))

// ensResolve returns the address an ENS name resolves to, or an error if it does not resolve.
func ensResolve(ec *ethclient.Client, name string) (common.Address, error) {
	normalized, err := ensNormalize(name)
	if err != nil {
		return common.Address{}, err
	}
	dnsName, err := ensDnsEncode(normalized)
	if err != nil {
		return common.Address{}, err
	}
	node := ensNameHash(normalized)
	addrCall, err := ensAbi.Pack("addr", node)
	if err != nil {
		return common.Address{}, err
	}
	results, err := ensCall(ec, "resolve", dnsName, addrCall)
	if err != nil {
		return common.Address{}, err
	}
	encoded, ok := results[0].([]byte)
	if !ok {
		return common.Address{}, errors.New("unexpected resolve result")
	}
	values, err := ensAbi.Unpack("addr", encoded)
	if err != nil {
		return common.Address{}, err
	}
	address, ok := values[0].(common.Address)
	if !ok || address == (common.Address{}) {
		return common.Address{}, errors.New("no address")
	}
	return address, nil
}

// ensReverse returns the primary ENS name of an address, or an error if it has none.
func ensReverse(ec *ethclient.Client, address common.Address) (string, error) {
	results, err := ensCall(ec, "reverse", address.Bytes(), ensCoinTypeEth)
	if err != nil {
		return "", err
	}
	name, ok := results[0].(string)
	if !ok || name == "" {
		return "", errors.New("no resolution")
	}
	return name, nil
}

// ensCall calls a Universal Resolver function at the latest block and returns its unpacked outputs.
func ensCall(ec *ethclient.Client, method string, args ...any) ([]any, error) {
	data, err := ensAbi.Pack(method, args...)
	if err != nil {
		return nil, err
	}
	msg := ethereum.CallMsg{To: &ensUniversalResolver, Data: data}
	output, err := ec.CallContract(context.Background(), msg, nil)
	if err != nil {
		return nil, err
	}
	return ensAbi.Unpack(method, output)
}

// ensNormalize normalizes an ENS name (UTS-46), keeping a leading period as go-ens did.
func ensNormalize(name string) (string, error) {
	output, err := ensNormalizer.ToUnicode(name)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(name, ".") && !strings.HasPrefix(output, ".") {
		output = "." + output
	}
	return output, nil
}

// ensNameHash computes the EIP-137 namehash of a normalized name.
func ensNameHash(name string) [32]byte {
	var node [32]byte
	if name == "" {
		return node
	}
	labels := strings.Split(name, ".")
	for i := len(labels) - 1; i >= 0; i-- {
		labelHash := crypto.Keccak256([]byte(labels[i]))
		copy(node[:], crypto.Keccak256(node[:], labelHash))
	}
	return node
}

// ensDnsEncode encodes a normalized name in DNS wire format, as the Universal Resolver expects.
func ensDnsEncode(name string) ([]byte, error) {
	var out []byte
	for _, label := range strings.Split(name, ".") {
		if len(label) == 0 || len(label) > 255 {
			return nil, fmt.Errorf("invalid ENS name %q", name)
		}
		out = append(out, byte(len(label)))
		out = append(out, label...)
	}
	return append(out, 0), nil
}
