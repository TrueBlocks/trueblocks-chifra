// Copyright 2021 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.

package rpc

import (
	"errors"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// GetTraces is the one way to ask the node for traces. Every trace request, for a whole block
// or for one transaction, comes through here, so how the fall 2016 attack on mainnet is handled
// (see pkg/types/trace_ddos.go) is decided in one place. Callers build a request with
// BlockTraces, TxTraces or TxTracesOf in a local variable and pass it in.

// TraceMode says what to do with the traces of attack transactions. Its field is private, so
// AllTraces and HideAttack are the only values outside this package; the empty value is refused.
type TraceMode struct{ v uint8 }

var (
	// AllTraces returns every trace as the node gives it. The scraper must always use it:
	// hiding anything there would change the index.
	AllTraces = TraceMode{1}
	// HideAttack never traces a transaction listed in shanghai.csv: it returns one placeholder
	// trace for it instead (types.NewDdosTrace). See pkg/types/shanghai.go.
	HideAttack = TraceMode{2}
)

// requestScope says whether a request (traces or receipts) is for one transaction or a whole
// block. It is set by the constructor the caller picks.
type requestScope uint8

const (
	perTx    requestScope = iota // trace_transaction
	perBlock                     // trace_block
)

// TraceRequest describes one trace request. Its fields are private: build one with BlockTraces,
// TxTraces or TxTracesOf.
type TraceRequest struct {
	scope       requestScope
	mode        TraceMode
	blockNumber base.Blknum        // perBlock: the block
	app         *types.Appearance  // perTx: the transaction at this appearance
	tx          *types.Transaction // perTx: or this transaction, already read
}

// BlockTraces asks for every trace in the block, in one request
func BlockTraces(bn base.Blknum, mode TraceMode) TraceRequest {
	return TraceRequest{scope: perBlock, mode: mode, blockNumber: bn}
}

// TxTraces asks for the traces of the transaction at the appearance; GetTraces reads the
// transaction too and returns it
func TxTraces(app *types.Appearance, mode TraceMode) TraceRequest {
	return TraceRequest{scope: perTx, mode: mode, app: app}
}

// TxTracesOf asks for the traces of a transaction the caller has already read
func TxTracesOf(tx *types.Transaction, mode TraceMode) TraceRequest {
	return TraceRequest{scope: perTx, mode: mode, tx: tx}
}

// check refuses a request that was not built by one of the constructors, or was given nil
func (req TraceRequest) check() error {
	if req.mode != AllTraces && req.mode != HideAttack {
		return errors.New("a trace request needs a mode: rpc.AllTraces or rpc.HideAttack")
	}
	if req.scope == perTx && req.app == nil && req.tx == nil {
		return errors.New("a transaction trace request needs an appearance or a transaction")
	}
	return nil
}

// GetTraces returns the traces the request asks for and, for a transaction request, the
// transaction: read from the appearance (with its traces also in tx.Traces), or the one passed
// in. For a block request the transaction is nil.
func (conn *Connection) GetTraces(req TraceRequest) ([]types.Trace, *types.Transaction, error) {
	if err := req.check(); err != nil {
		return nil, nil, err
	}

	switch {
	case req.scope == perBlock:
		if req.mode == HideAttack {
			if listed, err := types.BlockHasListedAttack(conn.Chain, req.blockNumber); err != nil {
				return nil, nil, err
			} else if listed {
				if traces, ok := conn.cachedTraces(req.blockNumber, base.NOPOSN); ok {
					return traces, nil, nil // real traces, cached by an earlier run with TB_READ_DDOS
				}
				traces, err := conn.getBlockTracesOneByOne(req.blockNumber)
				return traces, nil, err
			}
		}
		traces, err := conn.getTracesByBlockNumber(req.blockNumber)
		return traces, nil, err

	case req.tx != nil:
		traces, err := conn.getTxTraces(req)
		return traces, req.tx, err

	default:
		tx, err := conn.getTransactionByAppearance(req.app, &req)
		if err != nil || tx == nil {
			return nil, tx, err
		}
		return tx.Traces, tx, nil
	}
}

// getTxTraces fetches the traces of req.tx, or with HideAttack returns the placeholder trace if
// the transaction is listed in shanghai.csv
func (conn *Connection) getTxTraces(req TraceRequest) ([]types.Trace, error) {
	if req.mode == HideAttack {
		if listed, err := types.IsListedAttack(conn.Chain, req.tx.BlockNumber, req.tx.TransactionIndex); err != nil {
			return nil, err
		} else if listed {
			if traces, ok := conn.cachedTraces(req.tx.BlockNumber, req.tx.TransactionIndex); ok {
				return traces, nil // real traces, cached by an earlier run with TB_READ_DDOS
			}
			return []types.Trace{types.NewDdosTrace(req.tx)}, nil
		}
	}
	return conn.getTracesByTransactionHash(req.tx.Hash.Hex(), req.tx)
}

// cachedTraces returns the traces cached for a transaction, or for a whole block when txid is
// base.NOPOSN, without asking the node. A listed attack transaction is only in the cache if an
// earlier run traced it with TB_READ_DDOS set; then its real traces are shown, not the placeholder.
func (conn *Connection) cachedTraces(bn base.Blknum, txid base.Txnum) ([]types.Trace, bool) {
	traceGroup := &types.TraceGroup{
		BlockNumber:      bn,
		TransactionIndex: txid,
	}
	if err := conn.ReadFromCache(traceGroup); err != nil {
		return nil, false
	}
	return traceGroup.Traces, true
}

// getBlockTracesOneByOne is for a block holding a transaction listed in shanghai.csv. Asking for
// the whole block would trace the listed one too, so each transaction is asked for on its own
// and each listed one gets the placeholder trace. The block and uncle reward traces, which a
// whole-block request returns after the transactions' traces, are built from the block itself.
func (conn *Connection) getBlockTracesOneByOne(bn base.Blknum) ([]types.Trace, error) {
	block, err := conn.GetBlockBodyByNumber(bn)
	if err != nil {
		return nil, err
	}
	traces := make([]types.Trace, 0, len(block.Transactions)+2)
	for i := range block.Transactions {
		tx := &block.Transactions[i]
		txReq := TxTracesOf(tx, HideAttack)
		txTraces, err := conn.getTxTraces(txReq)
		if err != nil {
			return nil, err
		}
		traces = append(traces, txTraces...)
	}
	rewards, err := conn.rewardTraces(&block)
	if err != nil {
		return nil, err
	}
	return append(traces, rewards...), nil
}

// rewardTraces builds the reward traces the node returns at the end of a whole-block request,
// from the block's payouts (the one place the reward rules live, see buildRewards): one for the
// miner (its base and nephew rewards) and one for each uncle's miner, in the payouts' order. Fees
// are not part of them. A block with no base reward (after the merge) has none.
func (conn *Connection) rewardTraces(block *types.Block) ([]types.Trace, error) {
	payouts, err := conn.blockPayouts(block.BlockNumber, types.BlockReward)
	if err != nil {
		return nil, err
	}

	reward := func(author base.Address, rewardType string, value *base.Wei) types.Trace {
		return types.Trace{
			BlockHash:    block.Hash,
			BlockNumber:  block.BlockNumber,
			Timestamp:    block.Timestamp,
			TraceAddress: []uint64{},
			TraceType:    "reward",
			Action: &types.TraceAction{
				Author:     author,
				RewardType: rewardType,
				Value:      *value,
			},
			Result: &types.TraceResult{},
		}
	}

	miner := base.NewWei(0)
	hasBase := false
	for _, r := range payouts.Rewards {
		switch r.Kind {
		case types.RewardKindBase:
			hasBase = true
			miner = new(base.Wei).Add(miner, &r.Amount)
		case types.RewardKindNephew:
			miner = new(base.Wei).Add(miner, &r.Amount)
		}
	}
	if !hasBase {
		return nil, nil
	}
	ret := []types.Trace{reward(block.Miner, "block", miner)}
	for _, r := range payouts.Rewards {
		if r.Kind == types.RewardKindUncle {
			ret = append(ret, reward(r.Address, "uncle", &r.Amount))
		}
	}
	return ret, nil
}
