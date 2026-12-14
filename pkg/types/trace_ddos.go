// Copyright 2021 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.

package types

import "github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"

// The fall 2016 DDoS attack on mainnet produced transactions with thousands of traces each.
// chifra export --traces and chifra traces show such a transaction as a single placeholder
// trace (call type "ddos") instead of all of its traces, so the user sees that something
// was left out. The old C++ code could also skip any transaction to or from a list of
// addresses involved in the attack; that list was not carried over. See #4031 and
// https://trueblocks.io/blog/defeating-the-ethereum-ddos-attacks/ for the list.
const (
	ddosFirstBlock = base.Blknum(2283440)
	ddosLastBlock  = base.Blknum(2718436)
)

var ddosAddress = base.HexToAddress("0xdd05dd05dd05dd05dd05dd05dd05dd05dd05dd05")

// IsDdosTransaction returns true if the transaction is on mainnet, inside the fall 2016 DDoS
// window, and has more than maxTraces traces.
func IsDdosTransaction(chain string, tx *Transaction, maxTraces uint64) bool {
	return chain == "mainnet" &&
		tx.BlockNumber >= ddosFirstBlock &&
		tx.BlockNumber <= ddosLastBlock &&
		uint64(len(tx.Traces)) > maxTraces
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
