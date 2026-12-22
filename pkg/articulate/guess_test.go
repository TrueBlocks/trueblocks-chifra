package articulate

import (
	"strings"
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/abi"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

func guessCache(t *testing.T, text string) *AbiCache {
	t.Helper()
	data, err := abi.BuildGuessTable([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	table, err := abi.OpenGuessTable(data)
	if err != nil {
		t.Fatal(err)
	}
	return &AbiCache{
		AbiMap:    abi.SelectorSyncMap{},
		loadedMap: abi.AddressSyncMap{},
		skipMap:   abi.AddressSyncMap{},
		contracts: &contractCache{hasCode: func(base.Address, base.Blknum) (bool, error) { return false, nil }},
		guesses:   table,
	}
}

func Test_Guess_CallDecodesAndIsMarked(t *testing.T) {
	cache := guessCache(t, "function\t0xa9059cbb\ttransfer(address,uint256)\t1\n")
	tx := &types.Transaction{Input: transferInput, To: strictContract}
	if err := cache.ArticulateTransaction(tx); err != nil {
		t.Fatal(err)
	}
	got := tx.ArticulatedTx
	if got == nil || got.Name != "transfer" || got.Source() != types.SourceGuess {
		t.Fatalf("want transfer marked guess, got %v", got)
	}
	if got.Inputs[0].Name != "" || got.Inputs[0].DisplayName(0) != "val_0" {
		t.Errorf("a guess has no parameter names; want val_0, got %q", got.Inputs[0].DisplayName(0))
	}
}

func Test_Guess_KnownWinsAndGuessIsNotAsked(t *testing.T) {
	cache := guessCache(t, "function\t0xa9059cbb\tsomethingElse(address,uint256)\t1\n")
	f := definition(t, knownTransfer)
	f.MarkKnown()
	cache.AbiMap.AddValue(f.Encoding, f)
	tx := &types.Transaction{Input: transferInput, To: strictContract}
	_ = cache.ArticulateTransaction(tx)
	if tx.ArticulatedTx == nil || tx.ArticulatedTx.Name != "transfer" || tx.ArticulatedTx.Source() != types.SourceKnown {
		t.Errorf("known should decode it, marked known; got %v", tx.ArticulatedTx)
	}
}

func Test_Guess_TwoThatFitGiveNone(t *testing.T) {
	// two signatures that hash alike in this pretend table, both fitting the data
	cache := guessCache(t, "function\t0xa9059cbb\ttransfer(address,uint256)\t1\nfunction\t0xa9059cbb\tother(address,uint256)\t1\n")
	tx := &types.Transaction{Input: transferInput, To: strictContract}
	_ = cache.ArticulateTransaction(tx)
	if tx.ArticulatedTx != nil {
		t.Errorf("two guesses fit; want none, got %v", tx.ArticulatedTx.Name)
	}
}

func Test_Guess_WrongShapeIsNotUsed(t *testing.T) {
	cache := guessCache(t, "function\t0xa9059cbb\ttransfer(address,uint256,uint256)\t1\n")
	tx := &types.Transaction{Input: transferInput, To: strictContract}
	_ = cache.ArticulateTransaction(tx)
	if tx.ArticulatedTx != nil {
		t.Errorf("three inputs cannot fit 64 bytes; want none, got %v", tx.ArticulatedTx.Name)
	}
}

func Test_Guess_EventNeedsOneArrangement(t *testing.T) {
	topic := "0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef"
	one := base.HexToHash("0x01")
	word := "0x" + strings.Repeat("0", 63) + "5"

	// Transfer(address,address,uint256) with two indexed topics: the data slot (5) is not an
	// address-shaped value only by chance, so several arrangements fit and none is shown
	cache := guessCache(t, "event\t"+topic+"\tTransfer(address,address,uint256)\t1\n")
	log := types.Log{Topics: []base.Hash{base.HexToHash(topic), one, one}, Data: word}
	_ = cache.ArticulateLog(&log)
	if log.ArticulatedLog != nil {
		t.Errorf("more than one arrangement fits; want none, got %v", log.ArticulatedLog.Name)
	}

	// three indexed topics and no data: one arrangement, so it decodes
	log = types.Log{Topics: []base.Hash{base.HexToHash(topic), one, one, one}, Data: "0x"}
	_ = cache.ArticulateLog(&log)
	if log.ArticulatedLog == nil || log.ArticulatedLog.Source() != types.SourceGuess {
		t.Errorf("one arrangement fits; want a guess, got %v", log.ArticulatedLog)
	}
}
