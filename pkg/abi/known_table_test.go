package abi

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/crypto"
)

// Two definitions share selector 0xa9059cbb (transfer(address,uint256)): the first returns
// bool, the second returns nothing. Transfer is an event. approve is a second selector.
const tableFirst = `[
{"type":"function","name":"transfer","inputs":[{"name":"to","type":"address"},{"name":"value","type":"uint256"}],"outputs":[{"name":"","type":"bool"}],"stateMutability":"nonpayable"},
{"type":"event","name":"Transfer","anonymous":false,"inputs":[{"name":"from","type":"address","indexed":true},{"name":"to","type":"address","indexed":true},{"name":"value","type":"uint256","indexed":false}]},
{"type":"function","name":"approve","inputs":[{"name":"spender","type":"address"},{"name":"value","type":"uint256"}],"outputs":[{"name":"","type":"bool"}],"stateMutability":"nonpayable"}
]`

const tableSecond = `[
{"type":"function","name":"transfer","inputs":[{"name":"to","type":"address"},{"name":"value","type":"uint256"}],"outputs":[],"stateMutability":"nonpayable"},
{"type":"function","name":"transfer","inputs":[{"name":"to","type":"address"},{"name":"value","type":"uint256"}],"outputs":[{"name":"","type":"bool"}],"stateMutability":"nonpayable"}
]`

func writeTableFiles(t *testing.T) []string {
	t.Helper()
	dir := t.TempDir()
	paths := []string{filepath.Join(dir, "a.json"), filepath.Join(dir, "b.json")}
	for i, text := range []string{tableFirst, tableSecond} {
		if err := os.WriteFile(paths[i], []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return paths
}

func buildTestTable(t *testing.T) (*knownTable, []byte) {
	t.Helper()
	entries, err := collectKnownEntries(writeTableFiles(t))
	if err != nil {
		t.Fatal(err)
	}
	data, err := buildKnownTable(entries)
	if err != nil {
		t.Fatal(err)
	}
	table, err := openKnownTable(data)
	if err != nil {
		t.Fatal(err)
	}
	return table, data
}

func Test_KnownTable_Layout(t *testing.T) {
	table, data := buildTestTable(t)
	// The exact duplicate in the second file is dropped: three functions, one event
	if table.nFuncs != 3 || table.nEvents != 1 {
		t.Fatalf("got %d functions and %d events; want 3 and 1", table.nFuncs, table.nEvents)
	}
	if table.textAt != knownHeaderSize+3*knownFuncEntrySize+1*knownEventEntrySize {
		t.Errorf("text starts at %d", table.textAt)
	}
	if len(data) <= table.textAt {
		t.Errorf("no text region")
	}
	if got := len(table.encodings()); got != 3 {
		t.Errorf("got %d distinct encodings; want 3", got)
	}
}

func Test_KnownTable_AlternativesKeepOrder(t *testing.T) {
	table, _ := buildTestTable(t)
	abiMap := &SelectorSyncMap{}
	abiMap.attachKnown(table)

	list := abiMap.GetValues("0xa9059cbb")
	if len(list) != 2 {
		t.Fatalf("got %d definitions for transfer; want 2", len(list))
	}
	if len(list[0].Outputs) != 1 || len(list[1].Outputs) != 0 {
		t.Errorf("order lost: first has %d outputs, second %d; want 1 then 0", len(list[0].Outputs), len(list[1].Outputs))
	}
	if abiMap.GetValue("0x095ea7b3") == nil {
		t.Errorf("approve not found")
	}
	if abiMap.GetValue("0x12345678") != nil {
		t.Errorf("found a definition for an unknown selector")
	}
}

func Test_KnownTable_Events(t *testing.T) {
	table, _ := buildTestTable(t)
	abiMap := &SelectorSyncMap{}
	abiMap.attachKnown(table)

	topic := "0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef"
	event := abiMap.GetValue(topic)
	if event == nil || event.Name != "Transfer" || event.FunctionType != "event" {
		t.Fatalf("Transfer event not found: %+v", event)
	}
	// A four-byte lookup never reaches the event table
	if abiMap.GetValue(topic[:10]) != nil {
		t.Errorf("a four-byte prefix of a topic found a definition")
	}
}

// Known is frozen and first. A contract's ABI adds its definitions behind known and behind
// anything met earlier in the run, and they serve every contract: a code known lacks, learned from
// the first contract that has it, decodes all later contracts with that code.
func Test_KnownTable_EncounteredGoesBehind(t *testing.T) {
	table, _ := buildTestTable(t)
	abiMap := &SelectorSyncMap{}
	abiMap.attachKnown(table)

	// The first contract relabels a known function and brings swap, which known lacks
	first := `[
{"type":"function","name":"transfer","inputs":[{"name":"dst","type":"address"},{"name":"wad","type":"uint256"}],"outputs":[{"name":"","type":"bool"}],"stateMutability":"nonpayable"},
{"type":"function","name":"swap","inputs":[{"name":"amountIn","type":"uint256"},{"name":"amountOut","type":"uint256"}],"outputs":[],"stateMutability":"nonpayable"}
]`
	// A later, unrelated contract has swap with other labels
	second := `[
{"type":"function","name":"swap","inputs":[{"name":"a","type":"uint256"},{"name":"b","type":"uint256"}],"outputs":[],"stateMutability":"nonpayable"}
]`
	for _, contractAbi := range []string{first, second} {
		if err := parseAbiIntoMap(strings.NewReader(contractAbi), abiMap); err != nil {
			t.Fatal(err)
		}
	}

	transfer := abiMap.GetValues("0xa9059cbb")
	if len(transfer) != 3 {
		t.Fatalf("got %d definitions for transfer; want the two known plus the contract's", len(transfer))
	}
	if transfer[0].Inputs[0].Name != "to" || len(transfer[0].Outputs) != 1 {
		t.Errorf("known is not first: %s", transfer[0].Inputs[0].Name)
	}
	if transfer[1].Inputs[0].Name != "to" || len(transfer[1].Outputs) != 0 {
		t.Errorf("known's second definition is not second: %s", transfer[1].Inputs[0].Name)
	}
	if transfer[2].Inputs[0].Name != "dst" {
		t.Errorf("contract's definition is not behind known: %s", transfer[2].Inputs[0].Name)
	}

	swap := abiMap.GetValues("0x" + hexSelector("swap(uint256,uint256)"))
	if len(swap) != 2 {
		t.Fatalf("got %d definitions for swap; want both contracts'", len(swap))
	}
	if swap[0].Inputs[0].Name != "amountIn" || swap[1].Inputs[0].Name != "a" {
		t.Errorf("swap order: got %s then %s; want the first contract's, then the second's", swap[0].Inputs[0].Name, swap[1].Inputs[0].Name)
	}
}

func hexSelector(signature string) string {
	return hex.EncodeToString(crypto.Keccak256([]byte(signature))[:4])
}

func Test_KnownTable_ListsEverything(t *testing.T) {
	table, _ := buildTestTable(t)
	abiMap := &SelectorSyncMap{}
	abiMap.attachKnown(table)
	if got := len(abiMap.Keys()); got != 3 {
		t.Errorf("Keys gave %d encodings; want 3", got)
	}
	if got := len(abiMap.Values()); got != 4 {
		t.Errorf("Values gave %d definitions; want 4", got)
	}
}

func Test_KnownTable_RejectsOtherFiles(t *testing.T) {
	_, data := buildTestTable(t)
	cases := map[string][]byte{
		"empty":         {},
		"short":         data[:10],
		"old format":    append([]byte{0, 0, 0, 0, 0, 0, 0, 0}, data[8:]...),
		"other version": otherVersion(data),
		"cut text":      data[:len(data)-5],
	}
	for name, bad := range cases {
		if _, err := openKnownTable(bad); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// otherVersion returns a copy of the file as if another version of chifra had written it
func otherVersion(data []byte) []byte {
	bad := append([]byte{}, data...)
	bad[4] ^= 0xff
	return bad
}
