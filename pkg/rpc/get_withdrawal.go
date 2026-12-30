// Copyright 2021 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.

package rpc

import (
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// GetMinerAndWithdrawals returns the miner and withdrawals for a block
func (conn *Connection) GetMinerAndWithdrawals(bn base.Blknum) ([]types.Withdrawal, base.Address, error) {
	if bn < base.KnownBlock(conn.Chain, base.Merge) {
		return []types.Withdrawal{}, base.ZeroAddr, nil
	}

	if block, err := conn.GetBlockHeaderByNumber(bn); err != nil {
		return []types.Withdrawal{}, base.ZeroAddr, nil
	} else {
		if withdrawals, err := conn.GetWithdrawalsByNumber(bn); err != nil {
			return []types.Withdrawal{}, base.ZeroAddr, nil
		} else {
			return withdrawals, block.Miner, nil
		}
	}
}

// GetWithdrawalsByNumber returns all withdrawals in a block. They come with the block's header
// (and are kept in its cache file); there is no separate withdrawals cache.
func (conn *Connection) GetWithdrawalsByNumber(bn base.Blknum) ([]types.Withdrawal, error) {
	if bn < base.KnownBlock(conn.Chain, base.Shanghai) {
		return []types.Withdrawal{}, nil
	}

	if block, err := conn.GetBlockHeaderByNumber(bn); err != nil {
		return []types.Withdrawal{}, err
	} else {
		return block.Withdrawals, nil
	}
}
