// Copyright 2021 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.

package rpc

import (
	"fmt"
	"time"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc/query"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/walk"
)

// getTxReceipt returns one transaction's receipt (without timestamps on its logs): from the
// transaction cache, or else from the node. With HideAttackReceipts, a transaction listed in
// shanghai.csv is not asked for, unless it is a plain send (see listedPlainSendReceipt): its
// receipt is left empty, no logs and no gas used.
func (conn *Connection) getTxReceipt(bn base.Blknum, txid base.Txnum, mode ReceiptMode) (receipt types.Receipt, err error) {
	tx := &types.Transaction{
		BlockNumber:      bn,
		TransactionIndex: txid,
	}
	if err := conn.ReadFromCache(tx); err == nil {
		if err := conn.repairCachedReceipt(tx); err != nil {
			return receipt, err
		}
		if tx.Receipt == nil {
			return receipt, nil
		}
		return *tx.Receipt, nil
	}

	if mode == HideAttackReceipts {
		if listed, err := types.IsListedAttack(conn.Chain, bn, txid); err != nil {
			return receipt, err
		} else if listed {
			if trans, err := conn.getTransactionFromRpc(notAHash, notAHash, bn, txid); err == nil {
				if receipt, ok := conn.listedPlainSendReceipt(trans); ok {
					return receipt, nil
				}
			}
			return types.Receipt{BlockNumber: bn, TransactionIndex: txid}, nil
		}
	}

	return conn.getReceiptFromRpc(bn, txid)
}

// repairCachedReceipt fixes a cached transaction whose receipt was left empty because it is listed
// in shanghai.csv. Every real receipt uses gas, so an empty one in the attack window is always one
// of these. Runs before #4189 left even plain sends empty, and a run without TB_READ_DDOS leaves
// the others empty, so:
//   - with TB_READ_DDOS set (the transaction no longer counts as listed), the receipt is fetched
//   - a listed plain send gets its receipt as listedPlainSendReceipt does
//   - any other listed transaction is left as it is
//
// A receipt that was fetched is put on the transaction, which is cached again.
func (conn *Connection) repairCachedReceipt(tx *types.Transaction) error {
	if (tx.Receipt != nil && tx.Receipt.GasUsed != 0) || !types.InDdosRange(conn.Chain, tx.BlockNumber) {
		return nil
	}

	var receipt types.Receipt
	if listed, err := types.IsListedAttack(conn.Chain, tx.BlockNumber, tx.TransactionIndex); err != nil {
		return err
	} else if listed {
		var ok bool
		if receipt, ok = conn.listedPlainSendReceipt(tx); !ok {
			return nil
		}
	} else if receipt, err = conn.getReceiptFromRpc(tx.BlockNumber, tx.TransactionIndex); err != nil {
		return err
	}

	for i := range receipt.Logs {
		receipt.Logs[i].Timestamp = tx.Timestamp
	}
	tx.GasUsed = receipt.GasUsed
	tx.IsError = receipt.IsError
	tx.Receipt = &receipt
	return conn.WriteToCache(tx, walk.Cache_Transactions, tx.Timestamp)
}

// attackReceiptTimeout is how long a listed plain send's receipt is waited for. Such a receipt
// comes back in well under a second; if the node takes longer, the transaction was not as simple
// as it looked, and its receipt is left empty as for any other listed transaction.
const attackReceiptTimeout = 5 * time.Second

// listedPlainSendReceipt returns the receipt of a transaction listed in shanghai.csv if it is a
// plain send: no input data, sent to an account with no code. Nothing runs in such a transaction,
// so the node builds its receipt at once, and without it the sender's gas goes missing from its
// statement (#4189, case J). The second value is false if the transaction is not a plain send, or
// if a request fails or takes longer than attackReceiptTimeout.
func (conn *Connection) listedPlainSendReceipt(trans *types.Transaction) (types.Receipt, bool) {
	if trans.To.IsZero() || (trans.Input != "" && trans.Input != "0x") {
		return types.Receipt{}, false
	}
	if code, err := conn.GetContractCodeAt(trans.To, trans.BlockNumber); err != nil || len(code) > 0 {
		return types.Receipt{}, false
	}
	receipt, err := query.QueryWithin[types.Receipt](conn.Chain, "eth_getTransactionReceipt", query.Params{trans.Hash}, attackReceiptTimeout)
	if err != nil {
		logger.Warn(fmt.Sprintf("listed transaction %d.%d: no receipt within %s, left empty: %v", trans.BlockNumber, trans.TransactionIndex, attackReceiptTimeout, err))
		return types.Receipt{}, false
	}
	receipt.IsError = receipt.Status == 0
	return *receipt, true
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
