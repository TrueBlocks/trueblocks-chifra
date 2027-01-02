package rpc

import (
	"context"
	"errors"
	"fmt"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc/query"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/walk"
)

// isClientFailure says an error from go-ethereum's client is the node's failure, not its answer
// (#4215): an answer the node sent back carries an error code.
func isClientFailure(err error) bool {
	var nodeErr interface{ ErrorCode() int }
	return !errors.As(err, &nodeErr)
}

type StateFilters struct {
	BalanceCheck func(address base.Address, balance *base.Wei) bool
}

// GetState returns account state (search: FromRpc)
func (conn *Connection) GetState(fieldBits types.StatePart, address base.Address, blockNumber base.Blknum, filters StateFilters) (*types.State, error) {
	state := &types.State{
		BlockNumber: blockNumber,
		Address:     address,
	}
	if err := conn.ReadFromCache(state); err == nil {
		if state.Parts&fieldBits == fieldBits {
			if filters.BalanceCheck != nil {
				if !filters.BalanceCheck(address, &state.Balance) {
					return nil, nil
				}
				return state, nil
			}
		}
		fieldBits |= state.Parts // preserve what's there
	}

	// We always ask for balance even if we dont' need it. Not sure why.
	blockTs := conn.GetBlockTimestamp(blockNumber)
	rpcPayload := []query.BatchPayload{
		{
			Key: "balance",
			Payload: &query.Payload{
				Method: "eth_getBalance",
				Params: query.Params{
					address,
					fmt.Sprintf("0x%x", blockNumber),
				},
			},
		},
	}

	if (fieldBits & types.Nonce) != 0 {
		rpcPayload = append(rpcPayload, query.BatchPayload{
			Key: "nonce",
			Payload: &query.Payload{
				Method: "eth_getTransactionCount",
				Params: query.Params{
					address,
					fmt.Sprintf("0x%x", blockNumber),
				},
			},
		})
	}

	if (fieldBits & types.Code) != 0 {
		rpcPayload = append(rpcPayload, query.BatchPayload{
			Key: "code",
			Payload: &query.Payload{
				Method: "eth_getCode",
				Params: query.Params{
					address,
					fmt.Sprintf("0x%x", blockNumber),
				},
			},
		})
	}

	batch, err := query.QueryBatch[string](conn.Chain, rpcPayload)
	if err != nil {
		return nil, err
	}
	// Any part the node didn't answer is an error, never a zero, and nothing is cached (#4240).
	queryResults := make(map[string]*string, len(batch))
	for _, pl := range rpcPayload {
		reply := batch[pl.Key]
		if reply == nil || reply.Err != nil || reply.Result == nil {
			var replyErr error = query.ErrNoReply
			if reply != nil && reply.Err != nil {
				replyErr = reply.Err
			}
			return nil, fmt.Errorf("%s of %s at block %d: %w", pl.Method, address.Hex(), blockNumber, replyErr)
		}
		queryResults[pl.Key] = reply.Result
	}

	value := queryResults["balance"]
	balance := base.NewWei(0)
	if _, ok := balance.SetString(*value, 0); !ok {
		return nil, fmt.Errorf("eth_getBalance of %s at block %d: not a number: %q", address.Hex(), blockNumber, *value)
	}

	state = &types.State{
		Address:     address,
		BlockNumber: blockNumber,
		Deployed:    base.NOPOSN,
		Timestamp:   blockTs,
		Parts:       fieldBits,
	}

	if (fieldBits & types.Balance) != 0 {
		state.Balance = *balance
	}

	if (fieldBits & types.Nonce) != 0 {
		if value, ok := queryResults["nonce"]; ok {
			state.Nonce = base.MustParseValue(*value)
		}
	}

	if (fieldBits & types.Code) != 0 {
		if value, ok := queryResults["code"]; ok {
			code := *value
			if code != "0x" {
				state.Code = code
			}
		}
	}

	if (fieldBits & types.Deployed) != 0 {
		block, err := conn.GetContractDeployBlock(address)
		if err != nil && !errors.Is(err, ErrNotAContract) {
			return nil, err
		}
		// If err is ErrNotAContract, then we'll use the default value
		if err == nil {
			state.Deployed = block
		}
	}

	var proxy base.Address

	if (fieldBits&types.Proxy) != 0 || (fieldBits&types.Type) != 0 {
		proxy, err = conn.GetContractProxyAt(address, blockNumber)
		if err != nil {
			return nil, err
		}
		if (fieldBits & types.Proxy) != 0 {
			state.Proxy = proxy
		}
	}

	if (fieldBits & types.Type) != 0 {
		if !proxy.IsZero() {
			state.AccountType = "Proxy"
		} else {
			state.AccountType = conn.getTypeNonProxy(address, blockNumber)
		}
	}

	err = conn.WriteToCache(state, walk.Cache_State, blockTs)
	if filters.BalanceCheck != nil {
		if !filters.BalanceCheck(address, &state.Balance) {
			return nil, err
		}
	}
	return state, err
}

// getBalanceAt returns a balance for an address at a block
func (conn *Connection) getBalanceAt(addr base.Address, bn base.Blknum) (*base.Wei, error) {
	state := &types.State{
		Address:     addr,
		BlockNumber: bn,
		Parts:       types.Balance,
	}
	if err := conn.ReadFromCache(state); err == nil {
		return &state.Balance, nil
	}

	var balance *base.Wei

	if ec, err := conn.getClient(); err != nil {
		var zero base.Wei
		return &zero, err
	} else {
		defer ec.Close()
		// This call goes through go-ethereum's client, not query, so it is retried here (#4215).
		what := fmt.Sprintf("a balance read at block %d", bn)
		err := query.WithRetry(what, func() error {
			ret, err := ec.BalanceAt(context.Background(), addr.Common(), base.BiFromBn(bn))
			balance = (*base.Wei)(ret)
			return err
		}, isClientFailure)
		if err != nil {
			return balance, err
		}
	}

	// Write to disk cache using State type
	state.Balance = *balance
	if ts, ok := conn.cacheTimestamp(bn); ok {
		state.Timestamp = ts
		if err := conn.WriteToCache(state, walk.Cache_State, state.Timestamp); err != nil {
			logger.Warn("Failed to write ETH balance to cache:", err)
		}
	}

	return balance, nil
}

func (conn *Connection) getTypeNonProxy(address base.Address, bn base.Blknum) string {
	isContractErr := conn.IsContractAt(address, bn)
	if errors.Is(isContractErr, ErrNotAContract) {
		return "EOA"
	}
	return "Contract"
}
