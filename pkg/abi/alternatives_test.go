package abi

import (
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

func nameFn(out string) *types.Function {
	return &types.Function{
		FunctionType: "function",
		Name:         "name",
		Signature:    "name()",
		Encoding:     "0x06fdde03",
		Outputs:      []types.Parameter{{ParameterType: out}},
	}
}

func outputTypes(list []*types.Function) []string {
	ret := []string{}
	for _, f := range list {
		ret = append(ret, f.Outputs[0].ParameterType)
	}
	return ret
}

func Test_SelectorSyncMap_Alternatives(t *testing.T) {
	m := SelectorSyncMap{}

	// known files add in order of preference; a repeat keeps its place
	m.AddValue("0x06fdde03", nameFn("string"))
	m.AddValue("0x06fdde03", nameFn("bytes32"))
	m.AddValue("0x06fdde03", nameFn("string"))
	if got := outputTypes(m.GetValues("0x06fdde03")); len(got) != 2 || got[0] != "string" || got[1] != "bytes32" {
		t.Fatalf("AddValue order: got %v", got)
	}

	// a contract's own ABI goes first, and its copy is not repeated further back
	m.SetValue("0x06fdde03", nameFn("bytes32"))
	if got := outputTypes(m.GetValues("0x06fdde03")); len(got) != 2 || got[0] != "bytes32" || got[1] != "string" {
		t.Fatalf("SetValue order: got %v", got)
	}
	if m.GetValue("0x06fdde03").Outputs[0].ParameterType != "bytes32" {
		t.Fatal("GetValue should return the preferred definition")
	}

	// Values carries every alternative; Keys and Count count encodings
	if n := len(m.Values()); n != 2 {
		t.Fatalf("Values: got %d, want 2", n)
	}
	if m.Count() != 1 || len(m.Keys()) != 1 {
		t.Fatalf("Count/Keys should count encodings")
	}
	if m.GetValue("0xdeadbeef") != nil || m.GetValues("0xdeadbeef") != nil {
		t.Fatal("an unknown encoding should give nil")
	}
}
