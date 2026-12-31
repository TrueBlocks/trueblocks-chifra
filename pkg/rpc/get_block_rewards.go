// Copyright 2021 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.

package rpc

import (
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/walk"
)

// TODO: The following most likely does not work for non-mainnet chains which
// TODO: don't know anything about the Known blocks.

// getBlockReward returns the block reward for a given block number
func (conn *Connection) getBlockReward(bn base.Blknum) *base.Wei {
	if bn == 0 {
		return base.NewWei(0)
	} else if bn < base.KnownBlock(conn.Chain, base.Byzantium) {
		return base.NewWei(5000000000000000000)
	} else if bn < base.KnownBlock(conn.Chain, base.Constantinople) {
		return base.NewWei(3000000000000000000)
	} else if bn < base.KnownBlock(conn.Chain, base.Merge) {
		return base.NewWei(2000000000000000000)
	} else {
		return base.NewWei(0)
	}
}

// blockPayouts returns the block's payouts, good enough for the appearance index: a
// withdrawal (99995) needs only the withdrawals, a reward (99999 ... 99996) needs the built list.
// Stand-ins are made from it by RewardsFor.
func (conn *Connection) blockPayouts(bn base.Blknum, index base.Txnum) (*types.Payouts, error) {
	if group, ok := conn.readPayouts(bn); ok && (index == types.WithdrawalAmt || group.RewardsWorkedOut()) {
		return group, nil
	}
	if index == types.WithdrawalAmt {
		// The header has the withdrawals; fetching it also writes the group if it is missing.
		header, err := conn.GetBlockHeaderByNumber(bn)
		if err != nil {
			return nil, err
		}
		return &types.Payouts{
			BlockNumber: header.BlockNumber,
			Hash:        header.Hash,
			Timestamp:   header.Timestamp,
			Withdrawals: header.Withdrawals,
		}, nil
	}
	return conn.buildRewards(bn)
}

// buildRewards works out who the block paid and how much, and writes the block's reward cache
// group with the list (final blocks only; the store decides):
//
//	the miner: the block reward, 1/32 of it for each uncle included, and the fees (less the
//	burned base fee since London, #4089). The fee entry is always written, even when 0.
//	one entry per uncle for its miner: the block reward times (uncle + 8 - block) / 8.
//
// It asks the node directly and never reads a cached block, which holds only transaction hashes
// and would be read back one transaction at a time (#3431). Nothing else is written.
func (conn *Connection) buildRewards(bn base.Blknum) (*types.Payouts, error) {
	block, err := conn.getBlockFromRpc(bn, notAHash)
	if err != nil {
		return nil, err
	}
	receipts, err := conn.GetReceipts(BlockReceipts(bn, block.Timestamp, HideAttackReceipts))
	if err != nil {
		return nil, err
	}
	receiptMap := receiptsByIndex(receipts)
	uncles, err := conn.GetUncleBodiesByNumber(bn)
	if err != nil {
		return nil, err
	}

	item := func(addr base.Address, kind uint64, amount *base.Wei) types.RewardItem {
		return types.RewardItem{Address: addr, Kind: kind, Amount: *amount}
	}

	rewards := make([]types.RewardItem, 0, 3+len(uncles))
	blockReward := conn.getBlockReward(bn)
	if !blockReward.IsZero() {
		rewards = append(rewards, item(block.Miner, types.RewardKindBase, blockReward))
		if len(uncles) > 0 {
			nephew := new(base.Wei).Mul(blockReward, base.NewWei(int64(len(uncles))))
			nephew = new(base.Wei).Div(nephew, base.NewWei(32))
			rewards = append(rewards, item(block.Miner, types.RewardKindNephew, nephew))
		}
	}

	fees := base.NewWei(0)
	for _, tx := range block.Transactions {
		receipt := receiptMap[tx.TransactionIndex]
		if receipt == nil {
			txReceipts, err := conn.GetReceipts(TxReceipt(bn, tx.TransactionIndex, block.Timestamp, HideAttackReceipts))
			if err != nil {
				return nil, err
			}
			receipt = &txReceipts[0]
		}
		gp := base.NewWei(int64(tx.GasPrice))
		gu := base.NewWei(int64(receipt.GasUsed))
		fees = new(base.Wei).Add(fees, new(base.Wei).Mul(gp, gu))
	}
	burned := new(base.Wei).Mul(base.NewWei(int64(block.BaseFeePerGas)), base.NewWei(int64(block.GasUsed)))
	fees = new(base.Wei).Sub(fees, burned)
	rewards = append(rewards, item(block.Miner, types.RewardKindFee, fees))

	for _, uncle := range uncles {
		reward := base.NewWei(0)
		if bn <= uncle.BlockNumber+6 {
			diff := uncle.BlockNumber + 8 - bn // at least 2, since bn <= uncle + 6
			reward = new(base.Wei).Mul(blockReward, base.NewWei(int64(diff)))
			reward = new(base.Wei).Div(reward, base.NewWei(8))
		}
		rewards = append(rewards, item(uncle.Miner, types.RewardKindUncle, reward))
	}

	group := &types.Payouts{
		BlockNumber: block.BlockNumber,
		Hash:        block.Hash,
		Timestamp:   block.Timestamp,
		Withdrawals: block.Withdrawals,
		Rewards:     rewards,
	}
	_ = conn.WriteToCache(group, walk.Cache_Payouts, group.Timestamp)
	return group, nil
}

// readPayouts reads the block's payouts, if one is cached.
func (conn *Connection) readPayouts(bn base.Blknum) (*types.Payouts, bool) {
	if conn.Store == nil {
		return nil, false
	}
	group := &types.Payouts{BlockNumber: bn}
	if err := conn.ReadFromCache(group); err != nil {
		return nil, false
	}
	return group, true
}

// cachedWithdrawals gives a block read from the cache its withdrawals, which are kept in the
// block's payouts, not in the block file. From Shanghai on, a cached block without a
// group is reported as not cached: it would otherwise show no withdrawals.
func (conn *Connection) cachedWithdrawals(bn base.Blknum) ([]types.Withdrawal, bool) {
	if group, ok := conn.readPayouts(bn); ok {
		return group.Withdrawals, true
	}
	return nil, bn < base.KnownBlock(conn.Chain, base.Shanghai)
}

// writePayoutsIfMissing writes a withdrawals-only payouts for a block just fetched
// from the node (from Shanghai on, where the block reader needs one). It never replaces a cached
// group, which may hold the built rewards list.
func (conn *Connection) writePayoutsIfMissing(bn base.Blknum, hash base.Hash, ts base.Timestamp, withdrawals []types.Withdrawal) {
	if bn < base.KnownBlock(conn.Chain, base.Shanghai) {
		return
	}
	if _, ok := conn.readPayouts(bn); ok {
		return
	}
	group := &types.Payouts{BlockNumber: bn, Hash: hash, Timestamp: ts, Withdrawals: withdrawals}
	_ = conn.WriteToCache(group, walk.Cache_Payouts, ts)
}
