package articulate

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/abi"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// transfer(address,uint256) as a known file names it, and as the contract's own ABI names it
const knownTransfer = `{"encoding":"0xa9059cbb","name":"transfer","signature":"transfer(address,uint256)","type":"function","stateMutability":"nonpayable",
	"inputs":[{"name":"_to","type":"address"},{"name":"_value","type":"uint256"}],"outputs":[{"name":"_success","type":"bool"}]}`
const ownTransfer = `{"encoding":"0xa9059cbb","name":"transfer","signature":"transfer(address,uint256)","type":"function","stateMutability":"nonpayable",
	"inputs":[{"name":"dst","type":"address"},{"name":"wad","type":"uint256"}],"outputs":[{"name":"","type":"bool"}]}`

// approve(address,uint256), only in the contract's own ABI
const ownApprove = `{"encoding":"0x095ea7b3","name":"approve","signature":"approve(address,uint256)","type":"function","stateMutability":"nonpayable",
	"inputs":[{"name":"guy","type":"address"},{"name":"wad","type":"uint256"}],"outputs":[{"name":"","type":"bool"}]}`

const transferInput = "0xa9059cbb" +
	"0000000000000000000000001111111111111111111111111111111111111111" +
	"00000000000000000000000000000000000000000000000000000000000003e8"

var strictContract = base.HexToAddress("0x00000000000000000000000000000000000000a1")

func definition(t *testing.T, text string) *types.Function {
	t.Helper()
	var f types.Function
	if err := json.Unmarshal([]byte(text), &f); err != nil {
		t.Fatal(err)
	}
	return &f
}

// strictCache holds knownTransfer in the shared map, and own as the contract's own ABI (nil: none)
func strictCache(t *testing.T, strict bool, own []string) *AbiCache {
	t.Helper()
	cache := &AbiCache{
		AbiMap:    abi.SelectorSyncMap{},
		contracts: &contractCache{hasCode: func(base.Address, base.Blknum) (bool, error) { return true, nil }},
		Strict:    strict,
	}
	known := definition(t, knownTransfer)
	known.MarkKnown()
	cache.AbiMap.AddValue("0xa9059cbb", known)
	if own == nil {
		cache.ownAbis.Store(strictContract, (*abi.SelectorSyncMap)(nil))
	} else {
		m := &abi.SelectorSyncMap{}
		for _, text := range own {
			f := definition(t, text)
			m.AddValue(f.Encoding, f)
		}
		cache.ownAbis.Store(strictContract, m)
	}
	return cache
}

func decodeTransfer(t *testing.T, cache *AbiCache) *types.Function {
	t.Helper()
	tx := &types.Transaction{Input: transferInput, To: strictContract, BlockNumber: 100}
	if err := cache.ArticulateTransaction(tx); err != nil {
		t.Fatal(err)
	}
	if tx.ArticulatedTx == nil {
		t.Fatal("not decoded")
	}
	return tx.ArticulatedTx
}

func inputNames(f *types.Function) []string {
	names := []string{}
	for _, in := range f.Inputs {
		names = append(names, in.Name)
	}
	return names
}

func Test_Strict_ContractAbiWinsAndIsMarked(t *testing.T) {
	got := decodeTransfer(t, strictCache(t, true, []string{ownTransfer, ownApprove}))
	if names := inputNames(got); names[0] != "dst" || names[1] != "wad" {
		t.Errorf("strict: want the contract's own names dst, wad; got %v", names)
	}
	if got.Source() != types.SourceVerified {
		t.Errorf("strict: want source %q, got %q", types.SourceVerified, got.Source())
	}
}

func Test_Strict_DefaultUsesKnownMarkedKnown(t *testing.T) {
	got := decodeTransfer(t, strictCache(t, false, []string{ownTransfer}))
	if names := inputNames(got); names[0] != "_to" || names[1] != "_value" {
		t.Errorf("default: want the known names _to, _value; got %v", names)
	}
	if got.Source() != types.SourceKnown {
		t.Errorf("default: want source %q, got %q", types.SourceKnown, got.Source())
	}
}

func Test_Strict_FallsBackWhenContractAbiLacksIt(t *testing.T) {
	got := decodeTransfer(t, strictCache(t, true, []string{ownApprove}))
	if names := inputNames(got); names[0] != "_to" {
		t.Errorf("fallback: want the known names, got %v", names)
	}
	if got.Source() != types.SourceKnown {
		t.Errorf("fallback: want source %q, got %q", types.SourceKnown, got.Source())
	}
}

func Test_Strict_FallsBackWhenNoContractAbi(t *testing.T) {
	got := decodeTransfer(t, strictCache(t, true, nil))
	if names := inputNames(got); names[0] != "_to" {
		t.Errorf("no ABI: want the known names, got %v", names)
	}
	if got.Source() != types.SourceKnown {
		t.Errorf("no ABI: want source %q, got %q", types.SourceKnown, got.Source())
	}
}

// The mark must not leak into the shared definitions
func Test_Strict_MarkDoesNotLeak(t *testing.T) {
	cache := strictCache(t, true, []string{ownTransfer})
	_ = decodeTransfer(t, cache)
	for _, f := range cache.AbiMap.GetValues("0xa9059cbb") {
		if f.Source() != "" {
			t.Errorf("shared definition marked %q", f.Source())
		}
	}
}

// A log that fails to decode must not stop the logs after it
func Test_Receipt_BadLogDoesNotStopTheRest(t *testing.T) {
	transfer := `{"encoding":"0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef","name":"Transfer","signature":"Transfer(address,address,uint256)","type":"event",
		"inputs":[{"name":"from","type":"address","indexed":true},{"name":"to","type":"address","indexed":true},{"name":"value","type":"uint256"}]}`
	cache := &AbiCache{
		AbiMap:    abi.SelectorSyncMap{},
		contracts: &contractCache{hasCode: func(base.Address, base.Blknum) (bool, error) { return false, nil }},
	}
	def := definition(t, transfer)
	cache.AbiMap.AddValue(def.Encoding, def)

	topic0 := base.HexToHash(def.Encoding)
	one := base.HexToHash("0x01")
	word := "0x" + strings.Repeat("0", 63) + "5"
	receipt := &types.Receipt{Logs: []types.Log{
		{Topics: []base.Hash{topic0, one, one}, Data: "0x" + strings.Repeat("0", 32)}, // too short: does not fit
		{Topics: []base.Hash{topic0, one, one}, Data: word},                           // fits
	}}
	_ = cache.ArticulateReceipt(receipt)
	if receipt.Logs[0].ArticulatedLog != nil {
		t.Errorf("the log that does not fit should be left undecoded")
	}
	if receipt.Logs[1].ArticulatedLog == nil || receipt.Logs[1].ArticulatedLog.Name != "Transfer" {
		t.Errorf("the log after it should still be decoded")
	}
}
