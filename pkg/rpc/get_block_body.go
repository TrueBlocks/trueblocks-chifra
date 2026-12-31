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
	"github.com/ethereum/go-ethereum"
)

// GetBlockBodyByNumber fetches the block with transactions from the RPC.
func (conn *Connection) GetBlockBodyByNumber(bn base.Blknum) (types.Block, error) {
	lightBlock := &types.LightBlock{
		BlockNumber: bn,
	}
	withdrawals, haveWithdrawals := []types.Withdrawal(nil), false
	if err := conn.ReadFromCache(lightBlock); err == nil {
		withdrawals, haveWithdrawals = conn.cachedWithdrawals(bn)
	}
	if haveWithdrawals {
		lightBlock.Withdrawals = withdrawals
		var err error
		// We need to fill in the actual transactions (from cache hopefully, but
		// if not, then from the RPC)
		transactions := make([]types.Transaction, 0, len(lightBlock.Transactions))
		for index := range lightBlock.Transactions {
			tx, thisErr := conn.GetTransactionByNumberAndId(lightBlock.BlockNumber, base.Txnum(index))
			if thisErr != nil {
				err = thisErr
				break
			}
			transactions = append(transactions, *tx)
		}

		if err == nil && len(transactions) == len(lightBlock.Transactions) {
			lightToBody := func(block *types.LightBlock) *types.Block {
				var ret types.Block
				ret.BaseFeePerGas = block.BaseFeePerGas
				ret.BlobGasUsed = block.BlobGasUsed
				ret.BlockNumber = block.BlockNumber
				ret.Difficulty = block.Difficulty
				ret.ExcessBlobGas = block.ExcessBlobGas
				ret.GasLimit = block.GasLimit
				ret.GasUsed = block.GasUsed
				ret.Hash = block.Hash
				ret.Miner = block.Miner
				ret.ParentHash = block.ParentHash
				ret.Timestamp = block.Timestamp
				ret.Uncles = block.Uncles
				ret.Withdrawals = block.Withdrawals
				return &ret
			}

			ret := lightToBody(lightBlock)
			ret.Transactions = transactions
			// TODO: BOGUS - avoid copy
			return *ret, err
		}
	}

	// The block is not in the cache, or reading the cache failed. We
	// need to fetch the block from the RPC.
	block, err := conn.getBlockFromRpc(bn, notAHash)
	if err != nil {
		return types.Block{}, err
	}

	blockReq := BlockReceipts(bn, block.Timestamp, HideAttackReceipts)
	blockReceipts, _ := conn.GetReceipts(blockReq)
	receiptMap := receiptsByIndex(blockReceipts)
	for i := 0; i < len(block.Transactions); i++ {
		receipt := receiptMap[block.Transactions[i].TransactionIndex]
		if receipt == nil {
			txReq := TxReceipt(bn, block.Transactions[i].TransactionIndex, block.Timestamp, HideAttackReceipts)
			receipts, err := conn.GetReceipts(txReq)
			if err != nil {
				return types.Block{}, err
			}
			receipt = &receipts[0]
		}
		block.Transactions[i].GasUsed = receipt.GasUsed
		block.Transactions[i].IsError = receipt.IsError
		block.Transactions[i].Receipt = receipt
		block.Transactions[i].Timestamp = block.Timestamp

		_ = conn.WriteToCache(&block.Transactions[i], walk.Cache_Transactions, block.Timestamp)
	}

	err = conn.WriteToCache(block, walk.Cache_Blocks, block.Timestamp)
	conn.writePayoutsIfMissing(block.BlockNumber, block.Hash, block.Timestamp, block.Withdrawals)
	return *block, err
}

// getBlockFromRpc returns the block as received from the node
func (conn *Connection) getBlockFromRpc(bn base.Blknum, hash base.Hash) (*types.Block, error) {
	method := "eth_getBlockByNumber"
	params := query.Params{fmt.Sprintf("0x%x", bn), true}
	if hash != notAHash {
		method = "eth_getBlockByHash"
		params = query.Params{hash, true}
	}

	if block, err := query.Query[types.Block](conn.Chain, method, params); err != nil {
		return &types.Block{}, err
	} else {
		block.BlockNumber = block.Number
		if bn == 0 {
			block.Timestamp = conn.GetBlockTimestamp(0)
		} else if block.Timestamp == 0 {
			return &types.Block{}, fmt.Errorf("block at %s returned an error: %w", fmt.Sprintf("%d", bn), ethereum.NotFound)
		}
		// The node sends withdrawal amounts in gwei (EIP-4895). They are kept in wei, like every
		// other amount, and shown in gwei. This is the only place they are converted.
		for i := 0; i < len(block.Withdrawals); i++ {
			block.Withdrawals[i].BlockNumber = block.BlockNumber
			block.Withdrawals[i].Timestamp = block.Timestamp
			block.Withdrawals[i].Amount = *new(base.Wei).Mul(&block.Withdrawals[i].Amount, base.NewWei(1000000000))
		}
		return block, nil
	}
}
