package rpc

import (
	"fmt"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc/query"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// balanceBatchSize is how many balances one batch request asks for.
const balanceBatchSize = 100

// GetBalancesAt returns addr's ETH balance at each of the given blocks. Balances already in the
// cache are read from it; the rest are asked of the node in batch requests (one round trip per
// hundred blocks) instead of one request each. Nothing is written to the cache, so no block
// header is fetched for a timestamp. A block the node gave no answer for is left out of the
// result; the caller reads it one at a time.
func (conn *Connection) GetBalancesAt(addr base.Address, blocks []base.Blknum) (map[base.Blknum]*base.Wei, error) {
	result := make(map[base.Blknum]*base.Wei, len(blocks))
	missing := make([]base.Blknum, 0, len(blocks))
	for _, bn := range blocks {
		state := &types.State{Address: addr, BlockNumber: bn, Parts: types.Balance}
		if err := conn.ReadFromCache(state); err == nil {
			bal := state.Balance
			result[bn] = &bal
		} else {
			missing = append(missing, bn)
		}
	}

	for start := 0; start < len(missing); start += balanceBatchSize {
		end := min(start+balanceBatchSize, len(missing))
		payloads := make([]query.BatchPayload, 0, end-start)
		for _, bn := range missing[start:end] {
			payloads = append(payloads, query.BatchPayload{
				Key: fmt.Sprintf("%d", bn),
				Payload: &query.Payload{
					Method: "eth_getBalance",
					Params: query.Params{addr, fmt.Sprintf("0x%x", bn)},
				},
			})
		}
		answers, err := query.QueryBatch[string](conn.Chain, payloads)
		if err != nil {
			return result, err
		}
		for _, bn := range missing[start:end] {
			// a block whose reply is missing, an error, or empty is left out (matched by id, #4240)
			if reply, ok := answers[fmt.Sprintf("%d", bn)]; ok && reply.Err == nil && reply.Result != nil && *reply.Result != "" {
				result[bn] = base.HexToWei(*reply.Result)
			}
		}
	}
	return result, nil
}
