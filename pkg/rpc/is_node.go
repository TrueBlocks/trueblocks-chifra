package rpc

import (
	"context"
	"math/big"
	"os"
	"strings"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/ethclient"
)

// IsNodeArchive returns true if the node can serve historical state. It asks the node
// (never chifra's cache) for a balance at an early block. An archive node answers; a
// pruned node returns an error such as "missing trie node" or "history not available".
func (conn *Connection) IsNodeArchive() bool {
	ec, err := conn.getClient()
	if err != nil {
		return false
	}
	defer ec.Close()
	return probeArchive(context.Background(), ec)
}

// archiveProbeAddress is the ecrecover precompile (0x...01). It exists on every EVM
// chain, so asking for its balance is always a valid question.
var archiveProbeAddress = common.HexToAddress("0x0000000000000000000000000000000000000001")

// probeArchive asks for a balance at block 1 (or block 0 on a chain that has no block 1
// yet). Block 0 is avoided otherwise because pruned nodes usually still serve genesis
// state. Any error means the node cannot serve old state (or cannot be reached).
func probeArchive(ctx context.Context, ec *ethclient.Client) bool {
	probeBlock := uint64(1)
	head, err := ec.BlockNumber(ctx)
	if err != nil {
		return false
	}
	if head < probeBlock {
		probeBlock = head
	}
	_, err = ec.BalanceAt(ctx, archiveProbeAddress, new(big.Int).SetUint64(probeBlock))
	return err == nil
}

// IsNodeTracing returns true if the node exposes the `block_trace` RPC endpoint.
// It queries block 1 or a user supplied block (which we presume exists). The function
// returns false if block_trace returns an error or doesn't exist.
func (conn *Connection) IsNodeTracing() (error, bool) {
	firstTrace := max(1, base.KnownBlock(conn.Chain, base.FirstTrace))
	varName := "TB_" + strings.ToUpper(conn.Chain) + "_FIRSTTRACE"
	if len(os.Getenv(varName)) > 0 {
		firstTrace = max(firstTrace, base.MustParseValue(os.Getenv(varName)))
	}
	traceReq := TraceRequest{
		Scope:       PerBlock,
		Mode:        AllTraces,
		BlockNumber: firstTrace,
	}
	_, _, err := conn.GetTraces(traceReq)
	return err, err == nil
}
