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
	ddosFirstBlock = base.Blknum(2283416)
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

// ReplaceDdosTraces is for a block's traces, which arrive as one list rather than grouped by
// transaction. It replaces the traces of each DDoS transaction among them with one placeholder
// trace, whose value is taken from that transaction's first (root) trace.
func ReplaceDdosTraces(chain string, traces []Trace, maxTraces uint64) []Trace {
	if chain != "mainnet" || len(traces) == 0 {
		return traces
	}
	if bn := traces[0].BlockNumber; bn < ddosFirstBlock || bn > ddosLastBlock {
		return traces
	}

	counts := make(map[base.Hash]uint64)
	for i := range traces {
		counts[traces[i].TransactionHash]++
	}

	ret := make([]Trace, 0, len(traces))
	replaced := make(map[base.Hash]bool)
	for i := range traces {
		trace := &traces[i]
		hash := trace.TransactionHash
		if hash.IsZero() || counts[hash] <= maxTraces {
			ret = append(ret, *trace)
		} else if !replaced[hash] {
			replaced[hash] = true
			tx := Transaction{
				BlockHash:        trace.BlockHash,
				BlockNumber:      trace.BlockNumber,
				Timestamp:        trace.Timestamp,
				Hash:             hash,
				TransactionIndex: trace.TransactionIndex,
			}
			if trace.Action != nil {
				tx.Value = trace.Action.Value
			}
			ret = append(ret, NewDdosTrace(&tx))
		}
	}
	return ret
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
