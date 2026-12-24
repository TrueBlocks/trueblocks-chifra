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
// (see pkg/types/trace_ddos.go) is decided in one place. Callers build a TraceRequest in a local
// variable and pass it in.

// TraceScope says whether a request is for one transaction's traces or a whole block's
type TraceScope int

const (
	// PerTx asks for one transaction's traces (trace_transaction)
	PerTx TraceScope = iota
	// PerBlock asks for every trace in a block in one request (trace_block)
	PerBlock
)

// TraceMode says what to do with the traces of attack transactions
type TraceMode int

const (
	// AllTraces returns every trace as the node gives it. The scraper must always use it:
	// hiding anything there would change the index.
	AllTraces TraceMode = iota
	// HideAttack replaces an attack transaction's traces with one placeholder trace
	// (types.NewDdosTrace)
	HideAttack
)

// TraceRequest describes one trace request. A PerTx request names either the appearance (the
// transaction is read for you) or a transaction you already have.
type TraceRequest struct {
	Scope       TraceScope
	Mode        TraceMode
	BlockNumber base.Blknum        // PerBlock: the block
	App         *types.Appearance  // PerTx: the transaction at this appearance
	Tx          *types.Transaction // PerTx: or this transaction, already read
	MaxTraces   uint64             // HideAttack: more traces than this marks an attack transaction
}

// GetTraces returns the traces the request asks for and, for a PerTx request, the transaction:
// read from App (with its traces also in tx.Traces), or the Tx passed in. For a PerBlock request
// the transaction is nil.
func (conn *Connection) GetTraces(req TraceRequest) ([]types.Trace, *types.Transaction, error) {
	switch {
	case req.Scope == PerBlock:
		traces, err := conn.getTracesByBlockNumber(req.BlockNumber)
		if err == nil && req.Mode == HideAttack {
			traces = types.ReplaceDdosTraces(conn.Chain, traces, req.MaxTraces)
		}
		return traces, nil, err

	case req.Tx != nil:
		traces, err := conn.getTxTraces(req)
		return traces, req.Tx, err

	case req.App != nil:
		tx, err := conn.getTransactionByAppearance(req.App, &req)
		if err != nil || tx == nil {
			return nil, tx, err
		}
		return tx.Traces, tx, nil

	default:
		return nil, nil, errors.New("a per-transaction trace request needs an appearance or a transaction")
	}
}

// getTxTraces fetches the traces of req.Tx and applies the request's mode
func (conn *Connection) getTxTraces(req TraceRequest) ([]types.Trace, error) {
	traces, err := conn.getTracesByTransactionHash(req.Tx.Hash.Hex(), req.Tx)
	if err != nil || req.Mode == AllTraces {
		return traces, err
	}
	withTraces := *req.Tx
	withTraces.Traces = traces
	if types.IsDdosTransaction(conn.Chain, &withTraces, req.MaxTraces) {
		return []types.Trace{types.NewDdosTrace(req.Tx)}, nil
	}
	return traces, nil
}
