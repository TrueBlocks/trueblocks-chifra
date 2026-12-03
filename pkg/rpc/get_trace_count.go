// Copyright 2021 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.

package rpc

import (
	"encoding/json"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc/query"
)

// HasNTraces returns true if the transaction has at least n traces (including the root).
func (conn *Connection) HasNTraces(txHash string, n uint64) (bool, error) {
	if n <= 1 {
		// Every transaction has at least 1 trace (the root)
		return true, nil
	}
	cnt, err := conn.GetTracesCount(txHash)
	if err != nil {
		return false, err
	}
	return cnt >= n, nil
}

// GetTracesCount returns the total number of traces in a transaction (including the root). It
// asks the node for the whole trace list with one trace_transaction call and counts it without
// decoding the traces. An earlier version searched with trace_get, assuming a flat index; the
// node treats that index as a tree position, so nested traces were missed. Counting the list is
// correct and, measured on a 17,122-trace transaction, about 14 times faster (see #4058).
func (conn *Connection) GetTracesCount(txHash string) (uint64, error) {
	method := "trace_transaction"
	params := query.Params{txHash}
	traces, err := query.Query[[]json.RawMessage](conn.Chain, method, params)
	if err != nil {
		return 0, err
	}
	if traces == nil {
		return 0, nil
	}
	return uint64(len(*traces)), nil
}
