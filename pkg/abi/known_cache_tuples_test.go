package abi_test

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/abi"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/articulate"
)

// Two real mainnet calls whose parameters are lists of structures: Gitcoin's donate
// (tx 0x2f83088f…) and dYdX's operate (tx 0xfa62ab03…). The wanted values are the
// decodes in the getTrans gold files. A definition must decode them the same whether it
// was read from its JSON file or reloaded from the known.bin cache.
type tupleCall struct {
	Name  string `json:"name"`
	Input string `json:"input"`
	Want  string `json:"want"`
}

func Test_KnownCache_KeepsStructures(t *testing.T) {
	fromJson := &abi.SelectorSyncMap{}
	if err := abi.LoadTestFile("testdata/tuple_definitions.json", fromJson); err != nil {
		t.Fatal(err)
	}
	fromCache, err := abi.RoundTripKnownCache("testdata/tuple_definitions.json")
	if err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile("testdata/tuple_calls.json")
	if err != nil {
		t.Fatal(err)
	}
	var calls []tupleCall
	if err := json.Unmarshal(data, &calls); err != nil {
		t.Fatal(err)
	}

	sources := []struct {
		label  string
		abiMap *abi.SelectorSyncMap
	}{
		{"json", fromJson},
		{"known.bin", fromCache},
	}
	for _, call := range calls {
		for _, source := range sources {
			t.Run(call.Name+"/"+source.label, func(t *testing.T) {
				found := source.abiMap.GetValue(call.Input[:10])
				if found == nil {
					t.Fatalf("no definition for %s", call.Input[:10])
				}
				decoded := found.Clone()
				if err := articulate.ArticulateFunction(decoded, call.Input[10:], ""); err != nil {
					t.Fatal(err)
				}
				values := map[string]any{}
				for _, input := range decoded.Inputs {
					values[input.Name] = input.Value
				}
				got, err := json.Marshal(values)
				if err != nil {
					t.Fatal(err)
				}
				if string(got) != call.Want {
					t.Errorf("decode differs from gold\n got: %s\nwant: %s", got, call.Want)
				}
			})
		}
	}
}
