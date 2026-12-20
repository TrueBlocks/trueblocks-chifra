package articulate

import (
	"encoding/hex"
	"strings"
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
	"github.com/ethereum/go-ethereum/accounts/abi"
)

func defsFrom(t *testing.T, abiJSONs ...string) []*types.Function {
	t.Helper()
	ret := []*types.Function{}
	for _, j := range abiJSONs {
		parsed, err := abi.JSON(strings.NewReader(j))
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range parsed.Methods {
			ret = append(ret, types.FunctionFromAbiMethod(&m))
		}
		for _, e := range parsed.Events {
			ret = append(ret, types.FunctionFromAbiEvent(&e))
		}
	}
	return ret
}

const nameString = `[{"type":"function","name":"name","inputs":[],"outputs":[{"name":"","type":"string"}],"stateMutability":"view"}]`
const nameBytes32 = `[{"type":"function","name":"name","inputs":[],"outputs":[{"name":"","type":"bytes32"}],"stateMutability":"view"}]`

// "Dai Stablecoin v1.0" as a string return: offset, length, padded text
var stringOutput = "" +
	"0000000000000000000000000000000000000000000000000000000000000020" +
	"0000000000000000000000000000000000000000000000000000000000000013" +
	hex.EncodeToString([]byte("Dai Stablecoin v1.0")) + strings.Repeat("00", 32-19)

// "Sai" as a bytes32 return (SAI, EOS and other early tokens)
var bytes32Output = hex.EncodeToString([]byte("Sai")) + strings.Repeat("00", 29)

func outputType(f *types.Function) string {
	if f == nil || len(f.Outputs) == 0 {
		return ""
	}
	return f.Outputs[0].ParameterType
}

func Test_ChooseFunction_NameOutputs(t *testing.T) {
	cases := []struct {
		name   string
		order  []string
		output string
		want   string
	}{
		// a string output read as bytes32 decodes without error; only the round trip rejects it
		{"string data, bytes32 first", []string{nameBytes32, nameString}, stringOutput, "string"},
		{"string data, string first", []string{nameString, nameBytes32}, stringOutput, "string"},
		{"bytes32 data, string first", []string{nameString, nameBytes32}, bytes32Output, "bytes32"},
		{"bytes32 data, bytes32 first", []string{nameBytes32, nameString}, bytes32Output, "bytes32"},
		// no output (a revert, say): nothing fits both, so the first that fits the input wins
		{"no output", []string{nameBytes32, nameString}, "", "bytes32"},
	}
	for _, c := range cases {
		got := chooseFunction(defsFrom(t, c.order...), "", c.output).def
		if outputType(got) != c.want {
			t.Errorf("%s: got %q, want %q", c.name, outputType(got), c.want)
		}
	}
}

func Test_ChooseFunction_InputCollision(t *testing.T) {
	// two definitions sharing nothing but their place in the list; the input decides
	addrArg := `[{"type":"function","name":"f","inputs":[{"name":"a","type":"address"}],"outputs":[]}]`
	twoArgs := `[{"type":"function","name":"f","inputs":[{"name":"a","type":"uint256"},{"name":"b","type":"uint256"}],"outputs":[]}]`
	twoWords := strings.Repeat("0", 63) + "1" + strings.Repeat("0", 63) + "2"
	got := chooseFunction(defsFrom(t, addrArg, twoArgs), twoWords, "").def
	if got == nil || len(got.Inputs) != 2 {
		t.Errorf("two words of input should pick the two-argument definition, got %v", got)
	}
}

func Test_ChooseFunction_NoneFits(t *testing.T) {
	// the output fits neither definition, but the input (none) fits both: the first is kept
	defs := defsFrom(t, nameString, nameBytes32)
	if got := chooseFunction(defs, "", "00").def; got != defs[0] {
		t.Errorf("expected the first definition when only the input fits")
	}
}

func Test_ChooseEvent_IndexedCount(t *testing.T) {
	// Transfer with three indexed arguments (ERC-721) and with two (ERC-20)
	erc721 := `[{"type":"event","name":"Transfer","inputs":[{"name":"from","type":"address","indexed":true},{"name":"to","type":"address","indexed":true},{"name":"tokenId","type":"uint256","indexed":true}],"anonymous":false}]`
	erc20 := `[{"type":"event","name":"Transfer","inputs":[{"name":"from","type":"address","indexed":true},{"name":"to","type":"address","indexed":true},{"name":"value","type":"uint256","indexed":false}],"anonymous":false}]`
	topic0 := base.HexToHash("0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef")
	from := base.HexToHash("0x0000000000000000000000000000000000000000000000000000000000000001")
	to := base.HexToHash("0x0000000000000000000000000000000000000000000000000000000000000002")
	id := base.HexToHash("0x0000000000000000000000000000000000000000000000000000000000000003")
	word := "0x" + strings.Repeat("0", 63) + "5"

	defs := defsFrom(t, erc721, erc20)
	if got, _, _ := chooseEvent(defs, []base.Hash{topic0, from, to}, word); got == nil || got.Inputs[2].Name != "value" {
		t.Errorf("two indexed topics and one data word should pick ERC-20 Transfer, got %v", got)
	}
	if got, _, _ := chooseEvent(defs, []base.Hash{topic0, from, to, id}, "0x"); got == nil || got.Inputs[2].Name != "tokenId" {
		t.Errorf("three indexed topics and no data should pick ERC-721 Transfer, got %v", got)
	}
}

// TradeExecute as one known file defines it: three indexed arguments and four data words
const tradeExecute = `[{"type":"event","name":"TradeExecute","inputs":[{"name":"origin","type":"address","indexed":true},{"name":"src","type":"address","indexed":true},{"name":"srcAmount","type":"uint256","indexed":false},{"name":"destToken","type":"address","indexed":false},{"name":"destAmount","type":"uint256","indexed":false},{"name":"destAddress","type":"address","indexed":false}],"anonymous":false}]`

func Test_ChooseEvent_LoneCandidateMustFit(t *testing.T) {
	defs := defsFrom(t, tradeExecute)
	topic0 := base.HexToHash(defs[0].Encoding)
	one := base.HexToHash("0x01")
	four := "0x" + strings.Repeat("0", 64*4)
	three := "0x" + strings.Repeat("0", 64*3)

	if got, _, _ := chooseEvent(defs, []base.Hash{topic0, one, one}, four); got != defs[0] {
		t.Errorf("a lone definition that fits should be chosen")
	}
	if got, _, _ := chooseEvent(defs, []base.Hash{topic0, one, one}, three); got != nil {
		t.Errorf("a lone definition that does not fit the data should not be chosen")
	}
	if got, _, _ := chooseEvent(defs, []base.Hash{topic0, one, one, one}, four); got != nil {
		t.Errorf("a lone definition with the wrong number of indexed topics should not be chosen")
	}
}

func Test_ChooseEvent_NoneFits(t *testing.T) {
	erc721 := `[{"type":"event","name":"Transfer","inputs":[{"name":"from","type":"address","indexed":true},{"name":"to","type":"address","indexed":true},{"name":"tokenId","type":"uint256","indexed":true}],"anonymous":false}]`
	erc20 := `[{"type":"event","name":"Transfer","inputs":[{"name":"from","type":"address","indexed":true},{"name":"to","type":"address","indexed":true},{"name":"value","type":"uint256","indexed":false}],"anonymous":false}]`
	defs := defsFrom(t, erc721, erc20)
	topic0 := base.HexToHash(defs[0].Encoding)
	one := base.HexToHash("0x01")
	if got, _, _ := chooseEvent(defs, []base.Hash{topic0, one}, "0x"); got != nil {
		t.Errorf("no definition fits one indexed topic and no data; got %v", got.Name)
	}
	if got, _, _ := chooseEvent(defs, []base.Hash{topic0, one, one}, "0xzz"); got != nil {
		t.Errorf("data that is not hex fits nothing")
	}
}
