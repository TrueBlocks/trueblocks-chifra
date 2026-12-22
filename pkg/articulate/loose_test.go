package articulate

import (
	"encoding/hex"
	"strings"
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/abi"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// helloWord is "hello" padded to a 32-byte word, as text tacked onto a call often is
var helloWord = hex.EncodeToString([]byte("hello")) + strings.Repeat("0", 64-10)

// a transfer with a word of text tacked onto the end
var transferWithNote = transferInput + helloWord

func Test_ChooseFunction_LoneDefinitionMustFit(t *testing.T) {
	defs := defsFrom(t, `[{"type":"function","name":"f","inputs":[{"name":"a","type":"uint256"},{"name":"b","type":"uint256"}],"outputs":[]}]`)
	if got := chooseFunction(defs, strings.Repeat("0", 64), "").def; got != nil {
		t.Errorf("one word cannot hold two inputs; want no definition, got %v", got.Name)
	}
}

func Test_ChooseFunction_ExactBeatsLoose(t *testing.T) {
	oneArg := `[{"type":"function","name":"one","inputs":[{"name":"a","type":"uint256"}],"outputs":[]}]`
	twoArgs := `[{"type":"function","name":"two","inputs":[{"name":"a","type":"uint256"},{"name":"b","type":"uint256"}],"outputs":[]}]`
	twoWords := strings.Repeat("0", 63) + "1" + strings.Repeat("0", 63) + "2"

	c := chooseFunction(defsFrom(t, oneArg, twoArgs), twoWords, "")
	got, extra := c.def, c.extra
	if got == nil || got.Name != "two" || len(extra) != 0 {
		t.Errorf("the exact fit should win over the loose one, got %v with %d extra bytes", got, len(extra))
	}
	c = chooseFunction(defsFrom(t, oneArg), twoWords, "")
	got, extra = c.def, c.extra
	if got == nil || got.Name != "one" || len(extra) != 32 || extra[31] != 2 {
		t.Errorf("a loose fit alone is chosen with its extra word, got %v with %x", got, extra)
	}
}

func Test_ChooseFunction_OutputExtraBytes(t *testing.T) {
	defs := defsFrom(t, `[{"type":"function","name":"ok","inputs":[],"outputs":[{"name":"","type":"bool"}]}]`)
	output := strings.Repeat("0", 63) + "1" + helloWord
	c := chooseFunction(defs, "", output)
	got, extra, extraOut := c.def, c.extra, c.extraOut
	if got == nil || len(extra) != 0 || len(extraOut) != 32 {
		t.Errorf("want the definition with one extra output word, got %v, %d, %d", got, len(extra), len(extraOut))
	}
}

func Test_ChooseEvent_ExtraBytes(t *testing.T) {
	erc20 := `[{"type":"event","name":"Transfer","inputs":[{"name":"from","type":"address","indexed":true},{"name":"to","type":"address","indexed":true},{"name":"value","type":"uint256","indexed":false}],"anonymous":false}]`
	defs := defsFrom(t, erc20)
	topic0 := base.HexToHash(defs[0].Encoding)
	one := base.HexToHash("0x01")
	got, extra, _ := chooseEvent(defs, []base.Hash{topic0, one, one}, "0x"+strings.Repeat("0", 63)+"5"+helloWord)
	if got == nil || len(extra) != 32 {
		t.Errorf("want Transfer with one extra word, got %v with %d extra bytes", got, len(extra))
	}
}

// looseCache has a known transfer and, if given, guesses; it never loads a contract's ABI
func looseCache(t *testing.T, guesses string) *AbiCache {
	t.Helper()
	cache := guessCache(t, guesses)
	f := definition(t, knownTransfer)
	f.MarkKnown()
	cache.AbiMap.AddValue(f.Encoding, f)
	return cache
}

func Test_Loose_KnownWithExtraBytesWhenNothingFitsExactly(t *testing.T) {
	cache := looseCache(t, "function\t0xa9059cbb\tother(address,uint256)\t1\n")
	tx := &types.Transaction{Input: transferWithNote, To: strictContract}
	_ = cache.ArticulateTransaction(tx)
	got := tx.ArticulatedTx
	if got == nil || got.Name != "transfer" || got.Source() != types.SourceKnown {
		t.Fatalf("want the known transfer, marked known, over a guess that also fits loosely; got %v", got)
	}
	if string(got.ExtraBytes()[:5]) != "hello" || got.Inputs[1].Value != "1000" {
		t.Errorf("want the inputs decoded and the note kept as extra bytes, got %q and %v", got.ExtraBytes(), got.Inputs[1].Value)
	}
	if tx.Message != "" {
		t.Errorf("a definition fits, so there is no message; got %q", tx.Message)
	}
}

func Test_Loose_ExactGuessBeatsLooseKnown(t *testing.T) {
	cache := looseCache(t, "function\t0xa9059cbb\ttransferNote(address,uint256,bytes32)\t1\n")
	tx := &types.Transaction{Input: transferWithNote, To: strictContract}
	_ = cache.ArticulateTransaction(tx)
	got := tx.ArticulatedTx
	if got == nil || got.Name != "transferNote" || got.Source() != types.SourceGuess || got.IsLoose() {
		t.Errorf("a guess that fits exactly should beat a known definition that fits loosely, got %v", got)
	}
}

func Test_Loose_GuessWithExtraBytesLast(t *testing.T) {
	cache := guessCache(t, "function\t0xa9059cbb\tother(address,uint256)\t1\n")
	tx := &types.Transaction{Input: transferWithNote, To: strictContract}
	_ = cache.ArticulateTransaction(tx)
	got := tx.ArticulatedTx
	if got == nil || got.Name != "other" || got.Source() != types.SourceGuess || !got.IsLoose() {
		t.Errorf("with nothing else, a guess that fits loosely is used with its extra bytes, got %v", got)
	}
}

func Test_Loose_ContractAbiExactBeatsLooseKnown(t *testing.T) {
	// the known definition takes one input, so a transfer's second word is left over; the
	// contract's own ABI fits exactly and wins
	knownOneArg := `{"encoding":"0xa9059cbb","name":"transfer","signature":"transfer(address)","type":"function",
		"inputs":[{"name":"_to","type":"address"}],"outputs":[]}`
	cache := &AbiCache{
		AbiMap:    abi.SelectorSyncMap{},
		loadedMap: abi.AddressSyncMap{},
		skipMap:   abi.AddressSyncMap{},
		contracts: &contractCache{hasCode: func(base.Address, base.Blknum) (bool, error) { return true, nil }},
		proxyOf:   func(base.Address, base.Blknum) (base.Address, error) { return base.Address{}, nil },
		loader: func(address base.Address, m *abi.SelectorSyncMap) error {
			f := definition(t, ownTransfer)
			m.AddValue(f.Encoding, f)
			return nil
		},
	}
	f := definition(t, knownOneArg)
	f.MarkKnown()
	cache.AbiMap.AddValue("0xa9059cbb", f)

	tx := &types.Transaction{Input: transferInput, To: strictContract}
	_ = cache.ArticulateTransaction(tx)
	got := tx.ArticulatedTx
	if got == nil || len(got.Inputs) != 2 || got.Inputs[0].Name != "dst" || got.IsLoose() {
		t.Errorf("the contract's exact definition should win over the loose known one, got %v", got)
	}
}
