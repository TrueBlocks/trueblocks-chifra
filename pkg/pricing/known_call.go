package pricing

import (
	"fmt"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/abi"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/call"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// The known ABI files that hold the definitions pricing calls. Each holds exactly one definition
// of the function used (the known-set test in dev-tools/freshenKnown guards that they exist).
const (
	uniswapFactoryAbi = "known-000/uniswap.json"      // getPair(address,address)
	uniswapPairAbi    = "known-000/uniswap-pair.json" // getReserves()
	makerAbi          = "known-010/maker-v1.json"     // peek()
)

// newKnownCall builds a call to one of the contracts chifra queries by itself, using a known ABI
// file shipped with chifra, never an ABI downloaded or read from the ABI cache.
func newKnownCall(conn *rpc.Connection, address base.Address, theCall, knownFile string) (*call.ContractCall, error) {
	abiMap := &abi.SelectorSyncMap{}
	if err := abi.LoadKnownAbiFile(knownFile, abiMap); err != nil {
		return nil, fmt.Errorf("cannot read the known ABI %s: %w", knownFile, err)
	}
	contractCall, _, err := call.NewContractCallWithAbi(conn, address, theCall, abiMap)
	return contractCall, err
}

// outputAt returns the i-th decoded output of a call, by position, so the result does not depend
// on what the ABI happens to name it. It returns "" if there is no such output.
func outputAt(result *types.Result, i int) string {
	if result == nil || result.ArticulatedOut == nil || i >= len(result.ArticulatedOut.Outputs) {
		return ""
	}
	if v := result.ArticulatedOut.Outputs[i].Value; v != nil {
		return fmt.Sprint(v)
	}
	return ""
}
