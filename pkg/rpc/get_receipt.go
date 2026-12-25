// Copyright 2021 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.

package rpc

import (
	"fmt"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc/query"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/walk"
)

// getTxReceipt returns one transaction's receipt (without timestamps on its logs): from the
// transaction cache, or else from the node. With HideAttackReceipts, a transaction listed in
// shanghai.csv is not asked for: its receipt is left empty, no logs and no gas used.
func (conn *Connection) getTxReceipt(bn base.Blknum, txid base.Txnum, mode ReceiptMode) (receipt types.Receipt, err error) {
	tx := &types.Transaction{
		BlockNumber:      bn,
		TransactionIndex: txid,
	}
	if err := conn.ReadFromCache(tx); err == nil {
		if tx.Receipt == nil {
			return receipt, nil
		}
		return *tx.Receipt, nil
	}

	if mode == HideAttackReceipts {
		if listed, err := types.IsListedAttack(conn.Chain, bn, txid); err != nil {
			return receipt, err
		} else if listed {
			return types.Receipt{BlockNumber: bn, TransactionIndex: txid}, nil
		}
	}

	return conn.getReceiptFromRpc(bn, txid)
}

// getReceiptFromRpc fetches transaction given blockNumber and transactionIndex
func (conn *Connection) getReceiptFromRpc(bn base.Blknum, txid base.Txnum) (receipt types.Receipt, err error) {
	if txHash, err := conn.GetTransactionHashByNumberAndID(bn, txid); err != nil {
		return types.Receipt{}, err

	} else {
		method := "eth_getTransactionReceipt"
		params := query.Params{txHash}

		if receipt, err := query.Query[types.Receipt](conn.Chain, method, params); err != nil {
			return types.Receipt{}, err
		} else {
			receipt.IsError = receipt.Status == 0
			return *receipt, nil
		}
	}
}

// cachedBlockReceipts returns a block's receipts if the whole block is in the cache
func (conn *Connection) cachedBlockReceipts(bn base.Blknum) ([]types.Receipt, bool) {
	receiptGroup := &types.ReceiptGroup{
		BlockNumber:      bn,
		TransactionIndex: base.NOPOSN,
	}
	if err := conn.ReadFromCache(receiptGroup); err != nil {
		return nil, false
	}
	return receiptGroup.Receipts, true
}

// getBlockReceipts returns all of a block's receipts: from the cache, or else from the node in one
// request (and then cached)
func (conn *Connection) getBlockReceipts(bn base.Blknum, ts base.Timestamp) ([]types.Receipt, error) {
	if receipts, ok := conn.cachedBlockReceipts(bn); ok {
		return receipts, nil
	}

	receipts, err := conn.getBlockReceiptsFromRpc(bn)
	if err != nil {
		return receipts, err
	}
	receiptGroup := &types.ReceiptGroup{
		BlockNumber:      bn,
		TransactionIndex: base.NOPOSN,
		Receipts:         receipts,
	}
	err = conn.WriteToCache(receiptGroup, walk.Cache_Receipts, ts)
	return receipts, err
}

// getBlockReceiptsFromRpc fetches receipts from the RPC using eth_getBlockReceipts. It returns
// an array of Receipts with the timestamp set to the block timestamp.
func (conn *Connection) getBlockReceiptsFromRpc(bn base.Blknum) ([]types.Receipt, error) {
	method := "eth_getBlockReceipts"
	params := query.Params{fmt.Sprintf("0x%x", bn)}

	if receipts, err := query.Query[[]types.Receipt](conn.Chain, method, params); err != nil {
		return []types.Receipt{}, err

	} else if receipts == nil || len(*receipts) == 0 {
		return []types.Receipt{}, nil

	} else {
		var ret []types.Receipt
		for _, receipt := range *receipts {
			receipt.IsError = receipt.Status == 0
			ret = append(ret, receipt)
		}
		return ret, nil
	}
}
