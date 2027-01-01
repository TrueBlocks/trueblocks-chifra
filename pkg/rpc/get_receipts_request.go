// Copyright 2021 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.

package rpc

import (
	"errors"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// GetReceipts is the one way to ask the node for receipts. Every receipt request, for a whole
// block or for one transaction, comes through here, so how the fall 2016 attack on mainnet is
// handled (see pkg/types/shanghai.go) is decided in one place, as GetTraces does for traces. A
// block's logs (GetLogsByNumber) follow the same rules. Callers build a request with
// BlockReceipts or TxReceipt in a local variable and pass it in.

// ReceiptMode says what to do with the receipts of attack transactions. Its field is private, so
// AllReceipts and HideAttackReceipts are the only values outside this package; the empty value is
// refused.
type ReceiptMode struct{ v uint8 }

var (
	// AllReceipts returns every receipt as the node gives it. The scraper must always use it:
	// hiding anything there would change the index.
	AllReceipts = ReceiptMode{1}
	// HideAttackReceipts never asks the node for the receipt of a transaction listed in
	// shanghai.csv, which takes it minutes to build: that receipt is left empty (no logs, no gas
	// used). A listed plain send is the exception: its receipt is quick, so it is asked for, with a
	// short time limit (listedPlainSendReceipt, #4189).
	HideAttackReceipts = ReceiptMode{2}
)

// ReceiptRequest describes one receipt request. Its fields are private: build one with
// BlockReceipts or TxReceipt.
type ReceiptRequest struct {
	scope       requestScope
	mode        ReceiptMode
	blockNumber base.Blknum
	txid        base.Txnum     // perTx: the transaction
	ts          base.Timestamp // the block's timestamp (zero for perTx: look it up)
}

// BlockReceipts asks for every receipt in the block. ts is the block's timestamp, used to cache
// them.
func BlockReceipts(bn base.Blknum, ts base.Timestamp, mode ReceiptMode) ReceiptRequest {
	return ReceiptRequest{scope: perBlock, mode: mode, blockNumber: bn, ts: ts}
}

// TxReceipt asks for one transaction's receipt. ts, the block's timestamp, is put on its logs;
// zero means look it up.
func TxReceipt(bn base.Blknum, txid base.Txnum, ts base.Timestamp, mode ReceiptMode) ReceiptRequest {
	return ReceiptRequest{scope: perTx, mode: mode, blockNumber: bn, txid: txid, ts: ts}
}

// check refuses a request that was not built by one of the constructors
func (req ReceiptRequest) check() error {
	if req.mode != AllReceipts && req.mode != HideAttackReceipts {
		return errors.New("a receipt request needs a mode: rpc.AllReceipts or rpc.HideAttackReceipts")
	}
	return nil
}

// GetReceipts returns the receipts the request asks for: one for a transaction request, every
// one in the block for a block request.
func (conn *Connection) GetReceipts(req ReceiptRequest) ([]types.Receipt, error) {
	if err := req.check(); err != nil {
		return nil, err
	}

	if req.scope == perTx {
		receipt, err := conn.getTxReceipt(req.blockNumber, req.txid, req.mode)
		if err != nil {
			return nil, err
		}
		ts := req.ts
		if ts == 0 {
			ts = conn.GetBlockTimestamp(req.blockNumber)
		}
		for i := range receipt.Logs {
			receipt.Logs[i].Timestamp = ts
		}
		return []types.Receipt{receipt}, nil
	}

	if req.mode == HideAttackReceipts {
		if listed, err := types.BlockHasListedAttack(conn.Chain, req.blockNumber); err != nil {
			return nil, err
		} else if listed {
			if receipts, ok := conn.cachedBlockReceipts(req.blockNumber); ok {
				return receipts, nil // real receipts, cached by an earlier run
			}
			return conn.getBlockReceiptsOneByOne(req.blockNumber)
		}
	}
	return conn.getBlockReceipts(req.blockNumber, req.ts)
}

// getBlockReceiptsOneByOne is for a block holding a transaction listed in shanghai.csv. Asking for
// the whole block would ask for the listed one too, so each transaction is asked for on its own
// and each listed one is left empty (unless it is a plain send, see getTxReceipt). The result is not cached: a later run with TB_READ_DDOS must
// be able to ask for the real ones.
func (conn *Connection) getBlockReceiptsOneByOne(bn base.Blknum) ([]types.Receipt, error) {
	header, err := conn.GetBlockHeaderByNumber(bn)
	if err != nil {
		return nil, err
	}
	receipts := make([]types.Receipt, 0, len(header.Transactions))
	for txid := range header.Transactions {
		receipt, err := conn.getTxReceipt(bn, base.Txnum(txid), HideAttackReceipts)
		if err != nil {
			return nil, err
		}
		receipts = append(receipts, receipt)
	}
	return receipts, nil
}

// receiptsByIndex returns the receipts keyed by transaction index
func receiptsByIndex(receipts []types.Receipt) map[base.Txnum]*types.Receipt {
	ret := make(map[base.Txnum]*types.Receipt, len(receipts))
	for i := range receipts {
		ret[receipts[i].TransactionIndex] = &receipts[i]
	}
	return ret
}
