package types

import (
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
)

// Made-up payouts for RewardsFor (#4229). Amounts are small integers in wei so the sums are easy to read.
var (
	rfMiner = base.HexToAddress("0x1111111111111111111111111111111111111111")
	rfUncle = base.HexToAddress("0x2222222222222222222222222222222222222222")
	rfOther = base.HexToAddress("0x3333333333333333333333333333333333333333")
	rfW     = base.HexToAddress("0x4444444444444444444444444444444444444444")
	rfV     = base.HexToAddress("0x5555555555555555555555555555555555555555")
	rfPre   = base.HexToAddress("0x0000000000000000000000000000000000000004") // a precompile as miner
)

func rfItem(addr base.Address, kind uint64, amount int64) RewardItem {
	return RewardItem{Address: addr, Kind: kind, Amount: *base.NewWei(amount)}
}

// rfBlock makes a group; the miner is named only to make the tables read like the blocks they stand for.
func rfBlock(miner base.Address, rewards []RewardItem, withdrawals []Withdrawal) *Payouts {
	_ = miner
	return &Payouts{
		BlockNumber: 1000,
		Hash:        base.HexToHash("0xabcdef"),
		Timestamp:   1500000000,
		Rewards:     rewards,
		Withdrawals: withdrawals,
	}
}

func TestRewardsFor(t *testing.T) {
	// Miner M with no uncles: base and fee (nephew is 0, so it is not listed).
	plain := rfBlock(rfMiner, []RewardItem{
		rfItem(rfMiner, RewardKindBase, 5000),
		rfItem(rfMiner, RewardKindFee, 70),
	}, nil)

	// Miner M also mined one of the uncles; U mined two others.
	uncles := rfBlock(rfMiner, []RewardItem{
		rfItem(rfMiner, RewardKindBase, 5000),
		rfItem(rfMiner, RewardKindNephew, 468),
		rfItem(rfMiner, RewardKindFee, 70),
		rfItem(rfMiner, RewardKindUncle, 3750),
		rfItem(rfUncle, RewardKindUncle, 4375),
		rfItem(rfUncle, RewardKindUncle, 3125),
	}, nil)

	// A misconfigured miner (a precompile): the index records the sentinel instead.
	misconfig := rfBlock(rfPre, []RewardItem{
		rfItem(rfPre, RewardKindBase, 5000),
		rfItem(rfPre, RewardKindFee, 0),
	}, nil)

	// After the merge: no base or nephew entry, two withdrawals to W, one to V.
	withdrawals := rfBlock(rfMiner, []RewardItem{
		rfItem(rfMiner, RewardKindFee, 0),
	}, []Withdrawal{
		{Address: rfW, Amount: *base.NewWei(100)},
		{Address: rfV, Amount: *base.NewWei(7)},
		{Address: rfW, Amount: *base.NewWei(25)},
	})

	type rw struct{ block, nephew, fee, uncle int64 }
	tests := []struct {
		name    string
		block   *Payouts
		address base.Address
		index   base.Txnum
		from    base.Address
		value   int64
		rewards *rw // nil: the stand-in carries no breakdown (withdrawals)
	}{
		{"miner, no uncles", plain, rfMiner, BlockReward, base.BlockRewardSender, 5070, &rw{5000, 0, 70, 0}},
		{"misconfig: sentinel paid nothing", misconfig, base.SentinelAddr, MisconfigReward, base.SentinelAddr, 0, &rw{}},
		{"external: the miner", plain, rfMiner, ExternalReward, base.BlockRewardSender, 5070, &rw{5000, 0, 70, 0}},
		{"external: not the miner", plain, rfOther, ExternalReward, rfOther, 0, &rw{}},
		{"miner and uncle: block parts once", uncles, rfMiner, BlockReward, base.BlockRewardSender, 5538, &rw{5000, 468, 70, 0}},
		{"miner and uncle: uncle once (#4222)", uncles, rfMiner, UncleReward, base.UncleRewardSender, 3750, &rw{0, 0, 0, 3750}},
		{"two uncles by one miner add up", uncles, rfUncle, UncleReward, base.UncleRewardSender, 7500, &rw{0, 0, 0, 7500}},
		{"uncle appearance, mined no uncle", plain, rfMiner, UncleReward, rfMiner, 0, &rw{}},
		{"block appearance, not the miner", uncles, rfUncle, BlockReward, rfUncle, 0, &rw{}},
		{"two withdrawals to W add up", withdrawals, rfW, WithdrawalAmt, base.WithdrawalSender, 125, nil},
		{"one withdrawal to V", withdrawals, rfV, WithdrawalAmt, base.WithdrawalSender, 7, nil},
		{"after the merge: fee recipient gets 0 fee", withdrawals, rfMiner, BlockReward, base.BlockRewardSender, 0, &rw{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tx, err := RewardsFor(tt.block, tt.address, tt.index)
			if err != nil {
				t.Fatal(err)
			}
			if tx.BlockNumber != tt.block.BlockNumber || tx.TransactionIndex != tt.index ||
				tx.BlockHash != tt.block.Hash || tx.Timestamp != tt.block.Timestamp || tx.To != tt.address {
				t.Errorf("wrong identity: %d.%d %s %d to %s", tx.BlockNumber, tx.TransactionIndex, tx.BlockHash.Hex(), tx.Timestamp, tx.To.Hex())
			}
			if tx.From != tt.from {
				t.Errorf("from: got %s want %s", tx.From.Hex(), tt.from.Hex())
			}
			if tx.Value.Cmp(base.NewWei(tt.value)) != 0 {
				t.Errorf("value: got %s want %d", tx.Value.String(), tt.value)
			}
			if tt.rewards == nil {
				if tx.Rewards != nil {
					t.Errorf("rewards: got %+v want none", tx.Rewards)
				}
				return
			}
			if tx.Rewards == nil {
				t.Fatal("rewards: got none")
			}
			for _, c := range []struct {
				name string
				got  base.Wei
				want int64
			}{
				{"block", tx.Rewards.Block, tt.rewards.block},
				{"nephew", tx.Rewards.Nephew, tt.rewards.nephew},
				{"fee", tx.Rewards.TxFee, tt.rewards.fee},
				{"uncle", tx.Rewards.Uncle, tt.rewards.uncle},
			} {
				if c.got.Cmp(base.NewWei(c.want)) != 0 {
					t.Errorf("%s reward: got %s want %d", c.name, c.got.String(), c.want)
				}
			}
		})
	}
}

// An address appearing at both 99999 and 99996 in one block is paid at both (behaviour kept from before #4229).
func TestRewardsForBlockAndExternalBothPaid(t *testing.T) {
	block := rfBlock(rfMiner, []RewardItem{
		rfItem(rfMiner, RewardKindBase, 5000),
		rfItem(rfMiner, RewardKindFee, 70),
	}, nil)
	total := base.NewWei(0)
	for _, idx := range []base.Txnum{BlockReward, ExternalReward} {
		tx, err := RewardsFor(block, rfMiner, idx)
		if err != nil {
			t.Fatal(err)
		}
		total = new(base.Wei).Add(total, &tx.Value)
	}
	if total.Cmp(base.NewWei(10140)) != 0 {
		t.Errorf("got %s want 10140", total.String())
	}
}

func TestRewardsForInvalidIndex(t *testing.T) {
	for _, idx := range []base.Txnum{0, 5, NephewReward} {
		if _, err := RewardsFor(rfBlock(rfMiner, nil, nil), rfMiner, idx); err == nil {
			t.Errorf("index %d: want an error", idx)
		}
	}
}

func TestRewardsWorkedOut(t *testing.T) {
	tests := []struct {
		name    string
		rewards []RewardItem
		want    bool
	}{
		{"never built", nil, false},
		{"uncle entries only", []RewardItem{rfItem(rfUncle, RewardKindUncle, 1)}, false},
		{"before the merge", []RewardItem{rfItem(rfMiner, RewardKindBase, 5000), rfItem(rfMiner, RewardKindFee, 70)}, true},
		{"after the merge, no tips", []RewardItem{rfItem(rfMiner, RewardKindFee, 0)}, true},
	}
	for _, tt := range tests {
		if got := rfBlock(rfMiner, tt.rewards, nil).RewardsWorkedOut(); got != tt.want {
			t.Errorf("%s: got %v want %v", tt.name, got, tt.want)
		}
	}
}
