package types

import (
	"bytes"
	"reflect"
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/cache"
)

func TestBlockCache(t *testing.T) {
	expected := &LightBlock{
		BlockNumber:   4000001,
		BaseFeePerGas: 0,
		Difficulty:    1097113993909745,
		GasLimit:      6712392,
		GasUsed:       337966,
		Hash:          base.HexToHash("0x79990fd526c4751139a7a3afc7420cde1a1141b1920d2afd411858ecb4926a39"),
		Miner:         base.HexToAddress("0xea674fdde714fd979de3edf0f56aa9716b898ec8"),
		ParentHash:    base.HexToHash("0xb8a3f7f5cfc1748f91a684f20fe89031202cbadcd15078c49b85ec2a57f43853"),
		Timestamp:     1499633571,
		Transactions: []string{
			"0x62974c8152c87e14880c54007260e0d5fe9d182c2cd22c58797735a9ae88370a",
		},
	}
	store, err := cache.NewStore(&cache.StoreOptions{Location: cache.MemoryCache})
	if err != nil {
		t.Fatal(err)
	}

	if err := store.Write(expected); err != nil {
		t.Fatal(err)
	}

	// Read
	readBack := &LightBlock{
		BlockNumber: expected.BlockNumber,
	}
	if err := store.ReadFromStore(readBack); err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(expected, readBack) {
		t.Fatalf("value mismatch: got %+v want %+v\n", readBack, expected)
	}
}

// A block's withdrawals are not kept in its cache file: they live in the block's reward cache
// group (#4229). A cached withdrawal holds no copy of its block's number or timestamp; the group
// fills both on read, and keeps the rewards list.
func TestBlockCacheWithdrawalsAndRewards(t *testing.T) {
	w1 := Withdrawal{Address: base.HexToAddress("0x6193f68d97921f4765d72a3e6964fc990c59e0e5"), Amount: *base.NewWeiStr("4451500756000000000"), Index: 1, ValidatorIndex: 10, BlockNumber: 17034871, Timestamp: 1681338479}
	w2 := Withdrawal{Address: base.HexToAddress("0x9d213de20afd12c56075137bcb68d0d386122a0c"), Amount: *base.NewWeiStr("4547643423000000000"), Index: 2, ValidatorIndex: 20, BlockNumber: 17034871, Timestamp: 1681338479}
	hash := base.HexToHash("0x79990fd526c4751139a7a3afc7420cde1a1141b1920d2afd411858ecb4926a39")

	// The withdrawal's cache bytes do not depend on its block number or timestamp.
	with, without := new(bytes.Buffer), new(bytes.Buffer)
	bare := w1
	bare.BlockNumber, bare.Timestamp = 0, 0
	if err := w1.MarshalCache(with); err != nil {
		t.Fatal(err)
	}
	if err := bare.MarshalCache(without); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(with.Bytes(), without.Bytes()) {
		t.Fatal("a cached withdrawal still holds its block number or timestamp")
	}

	store, err := cache.NewStore(&cache.StoreOptions{Location: cache.MemoryCache})
	if err != nil {
		t.Fatal(err)
	}

	// The block file comes back without withdrawals.
	block := &LightBlock{
		BlockNumber:  17034871,
		Hash:         hash,
		Timestamp:    1681338479,
		Transactions: []string{},
		Withdrawals:  []Withdrawal{w1, w2},
	}
	if err := store.Write(block); err != nil {
		t.Fatal(err)
	}
	blockBack := &LightBlock{BlockNumber: block.BlockNumber}
	if err := store.ReadFromStore(blockBack); err != nil {
		t.Fatal(err)
	}
	if len(blockBack.Withdrawals) != 0 {
		t.Fatalf("the block file holds %d withdrawals, want none", len(blockBack.Withdrawals))
	}
	blockBack.Withdrawals = block.Withdrawals
	if !reflect.DeepEqual(block, blockBack) {
		t.Fatalf("value mismatch: got %+v want %+v\n", blockBack, block)
	}

	// The group comes back whole, each withdrawal with the group's number and timestamp.
	group := &Payouts{
		BlockNumber: 17034871,
		Hash:        hash,
		Timestamp:   1681338479,
		Withdrawals: []Withdrawal{w1, w2},
		Rewards: []RewardItem{
			{Address: base.HexToAddress("0xea674fdde714fd979de3edf0f56aa9716b898ec8"), Kind: RewardKindFee, Amount: *base.NewWei(12345)},
		},
	}
	if err := store.Write(group); err != nil {
		t.Fatal(err)
	}
	groupBack := &Payouts{BlockNumber: group.BlockNumber}
	if err := store.ReadFromStore(groupBack); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(group, groupBack) {
		t.Fatalf("value mismatch: got %+v want %+v\n", groupBack, group)
	}
}
