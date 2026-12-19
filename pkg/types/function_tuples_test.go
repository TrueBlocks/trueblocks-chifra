package types

import (
	"bytes"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/accounts/abi"
)

// describeParams writes parameters as name, type and, for a structure, its fields, at every level
func describeParams(params []Parameter) string {
	parts := make([]string, 0, len(params))
	for _, p := range params {
		s := p.Name + " " + p.ParameterType
		if len(p.Components) > 0 {
			s += "{" + describeParams(p.Components) + "}"
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, ", ")
}

// describeType writes go-ethereum's view of a type the same way, so the two can be compared
func describeType(t *abi.Type) string {
	switch t.T {
	case abi.TupleTy:
		parts := make([]string, 0, len(t.TupleElems))
		for i, elem := range t.TupleElems {
			parts = append(parts, t.TupleRawNames[i]+" "+describeType(elem))
		}
		return "tuple{" + strings.Join(parts, ", ") + "}"
	case abi.SliceTy:
		return describeType(t.Elem) + "[]"
	case abi.ArrayTy:
		return describeType(t.Elem) + "[" + strconv.Itoa(t.Size) + "]"
	}
	return t.String()
}

func loadTupleMethods(t *testing.T) map[string]abi.Method {
	t.Helper()
	data, err := os.ReadFile("testdata/tuple_definitions.json")
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := abi.JSON(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return parsed.Methods
}

// chifra's copy of a definition keeps every field of a structure, with its name, at every level,
// and writes structured types the standard way (tuple, tuple[]), as ABI files do.
func Test_Function_KeepsStructures(t *testing.T) {
	want := map[string]string{
		"donate": "_donations tuple[]{token address, amount uint256, dest address}",
		"operate": "accounts tuple[]{owner address, number uint256}, " +
			"actions tuple[]{actionType uint8, accountId uint256, " +
			"amount tuple{sign bool, denomination uint8, ref uint8, value uint256}, " +
			"primaryMarketId uint256, secondaryMarketId uint256, otherAddress address, " +
			"otherAccountId uint256, data bytes}",
	}
	methods := loadTupleMethods(t)
	for name, wantText := range want {
		method, ok := methods[name]
		if !ok {
			t.Fatalf("%s not in the fixture", name)
		}
		function := FunctionFromAbiMethod(&method)
		if got := describeParams(function.Inputs); got != wantText {
			t.Errorf("%s inputs\n got: %s\nwant: %s", name, got, wantText)
		}
	}
}

// A definition rebuilt from chifra's copy alone (no go-ethereum definition attached) is the same
// definition: same signature, and every type with every field name at every level.
func Test_Function_RebuildsFromCopy(t *testing.T) {
	for name, method := range loadTupleMethods(t) {
		original := method
		copied := *FunctionFromAbiMethod(&original)
		copied.SetAbiMethod(nil)
		rebuilt, err := copied.AbiMethodFromFunction()
		if err != nil {
			t.Errorf("%s: rebuild failed: %v", name, err)
			continue
		}
		if rebuilt.Sig != original.Sig {
			t.Errorf("%s signature: got %s, want %s", name, rebuilt.Sig, original.Sig)
		}
		if len(rebuilt.Inputs) != len(original.Inputs) {
			t.Errorf("%s: got %d inputs, want %d", name, len(rebuilt.Inputs), len(original.Inputs))
			continue
		}
		for i := range original.Inputs {
			got, want := describeType(&rebuilt.Inputs[i].Type), describeType(&original.Inputs[i].Type)
			if got != want {
				t.Errorf("%s input %d\n got: %s\nwant: %s", name, i, got, want)
			}
		}
	}
}

// Printed definitions follow one rule at every level: a field shows internalType only when it is set
// and differs from type. Fields inside a structure used to be written raw and always showed it.
func Test_Parameter_ComponentsPrintLikeTopLevel(t *testing.T) {
	var check func(name string, model map[string]any)
	check = func(name string, model map[string]any) {
		if it, ok := model["internalType"]; ok && it == model["type"] {
			t.Errorf("%s: internalType %v repeats type", name, it)
		}
		components, ok := model["components"]
		if !ok {
			return
		}
		list, ok := components.([]map[string]any)
		if !ok {
			t.Fatalf("%s: components printed raw (%T), not through the printer", name, components)
		}
		for _, c := range list {
			check(name+"."+fmt.Sprint(c["name"]), c)
		}
	}
	for name, method := range loadTupleMethods(t) {
		function := FunctionFromAbiMethod(&method)
		for _, input := range function.Inputs {
			check(name+"."+input.Name, input.Model("mainnet", "json", true, nil).Data)
		}
	}
}
