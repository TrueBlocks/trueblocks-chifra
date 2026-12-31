package types

import (
	"errors"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
)

// The kinds of entry in a payouts's rewards list (RewardItem.Kind). Withdrawals are
// not listed: the group's Withdrawals already holds them.
const (
	RewardKindBase   uint64 = 0 // the miner's block reward
	RewardKindNephew uint64 = 1 // the miner's reward for including uncles (1/32 of the block reward each)
	RewardKindFee    uint64 = 2 // the miner's transaction fees, less the burned base fee; always written, even when 0
	RewardKindUncle  uint64 = 3 // one entry per uncle, paid to the uncle's miner
)

// RewardsWorkedOut reports whether the group's rewards list has been built. A group written when
// its block was fetched holds only the withdrawals. The miner's fee entry is always written, so a
// built list is never empty, even after the merge.
func (s *Payouts) RewardsWorkedOut() bool {
	for _, r := range s.Rewards {
		if r.Kind == RewardKindFee {
			return true
		}
	}
	return false
}

// RewardsFor makes the stand-in transaction for a reward or withdrawal appearance of address
// in a block, from the block's payouts alone. Stand-ins are never cached.
//
//	99999, 99997, 99996: the address's base, nephew and fee entries
//	99998:               the sum of the address's uncle entries
//	99995:               the sum of the group's withdrawals to the address (in wei)
//
// An address with no entry of the asked kind gets a zero-valued stand-in sent by itself, as before.
func RewardsFor(block *Payouts, address base.Address, index base.Txnum) (*Transaction, error) {
	tx := &Transaction{
		BlockNumber:      block.BlockNumber,
		TransactionIndex: index,
		BlockHash:        block.Hash,
		Timestamp:        block.Timestamp,
		From:             address,
		To:               address,
	}

	switch index {
	case BlockReward, MisconfigReward, ExternalReward:
		blockReward, nephewReward, feeReward := base.NewWei(0), base.NewWei(0), base.NewWei(0)
		for _, r := range block.Rewards {
			if r.Address != address {
				continue
			}
			switch r.Kind {
			case RewardKindBase:
				blockReward = new(base.Wei).Add(blockReward, &r.Amount)
			case RewardKindNephew:
				nephewReward = new(base.Wei).Add(nephewReward, &r.Amount)
			case RewardKindFee:
				feeReward = new(base.Wei).Add(feeReward, &r.Amount)
			default:
				continue
			}
			tx.From = base.BlockRewardSender
		}
		rewards, total := NewReward(blockReward, nephewReward, feeReward, base.NewWei(0))
		tx.Value = total
		tx.Rewards = &rewards

	case UncleReward:
		// An address may have mined more than one of the block's uncles; their rewards add up.
		// The block, nephew and fee rewards belong to the block appearance, never here (#4222).
		uncleReward := base.NewWei(0)
		for _, r := range block.Rewards {
			if r.Address == address && r.Kind == RewardKindUncle {
				uncleReward = new(base.Wei).Add(uncleReward, &r.Amount)
				tx.From = base.UncleRewardSender
			}
		}
		rewards, total := NewReward(base.NewWei(0), base.NewWei(0), base.NewWei(0), uncleReward)
		tx.Value = total
		tx.Rewards = &rewards

	case WithdrawalAmt:
		// A block may pay several withdrawals to the same address. They become one stand-in
		// whose value is their sum.
		value := base.NewWei(0)
		for _, w := range block.Withdrawals {
			if w.Address == address {
				value = new(base.Wei).Add(value, &w.Amount)
			}
		}
		tx.From = base.WithdrawalSender
		tx.Value = *value

	default:
		return nil, errors.New("invalid reward type")
	}

	return tx, nil
}
