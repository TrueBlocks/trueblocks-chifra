// Copyright 2021 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.

package types

import "github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"

// The fall 2016 DDoS attack on mainnet produced transactions that take the node a very long time
// to trace. chifra does not trace the ones listed in shanghai.csv (see shanghai.go); it shows a
// single placeholder trace (call type "ddos") for each instead, so the user sees that something
// was left out. See https://trueblocks.io/blog/defeating-the-ethereum-ddos-attacks/.
const (
	ddosFirstBlock = base.Blknum(2283416)
	ddosLastBlock  = base.Blknum(2718436)
)

var ddosAddress = base.HexToAddress("0xdd05dd05dd05dd05dd05dd05dd05dd05dd05dd05")

// InDdosRange returns true if the block is on mainnet and inside the fall 2016 DDoS window
func InDdosRange(chain string, bn base.Blknum) bool {
	return chain == "mainnet" && bn >= ddosFirstBlock && bn <= ddosLastBlock
}

// IsDdosTrace returns true if the trace is the placeholder made by NewDdosTrace
func IsDdosTrace(trace *Trace) bool {
	return trace.Action != nil && trace.Action.CallType == "ddos"
}

// NewDdosTrace returns the placeholder trace that stands in for all of a DDoS transaction's
// traces. Its block and transaction fields are real; its action is marked as fake.
func NewDdosTrace(tx *Transaction) Trace {
	return Trace{
		BlockHash:        tx.BlockHash,
		BlockNumber:      tx.BlockNumber,
		Timestamp:        tx.Timestamp,
		TransactionHash:  tx.Hash,
		TransactionIndex: tx.TransactionIndex,
		TraceAddress:     []uint64{},
		Action: &TraceAction{
			CallType: "ddos",
			From:     ddosAddress,
			To:       ddosAddress,
			Input:    "0xdd05",
			Value:    tx.Value,
		},
		Result: &TraceResult{},
	}
}
