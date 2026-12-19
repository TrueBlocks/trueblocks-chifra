package articulate

import (
	"bytes"
	"encoding/hex"
	"strings"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
	"github.com/ethereum/go-ethereum/accounts/abi"
)

// One encoding (four-byte or event topic) can have several definitions: different contracts
// give the same function different outputs (name() returns bytes32 on some old tokens, string
// on the rest) or index different event arguments. The choosers below take the definitions in
// order of preference and return the first that fits the data exactly. "Exactly" means the
// decoded values encode back to the very same bytes: the decoder ignores trailing bytes, so a
// wrong definition can decode without error and still give garbage, and only the round trip
// rejects it. If none fits exactly, the most preferred definition is returned and decoded as
// before, so nothing that decoded before stops decoding.

// chooseFunction picks the definition for a call from its input and output (hex, no 0x, without
// the four-byte). A definition that fits both wins; then one that fits the input alone (the
// output may be revert data, or missing); then the first.
func chooseFunction(defs []*types.Function, inputHex, outputHex string) *types.Function {
	if len(defs) < 2 {
		return first(defs)
	}
	input, inputOk := fromHex(inputHex)
	output, outputOk := fromHex(outputHex)
	var inputOnly *types.Function
	for _, def := range defs {
		method, err := def.Clone().GetAbiMethod() // a copy: parsing caches onto the definition, which is shared
		if err != nil || !inputOk || !fitsExactly(method.Inputs, input) {
			continue
		}
		if outputOk && len(output) > 0 && fitsExactly(method.Outputs, output) {
			return def
		}
		if inputOnly == nil {
			inputOnly = def
		}
	}
	if inputOnly != nil {
		return inputOnly
	}
	return defs[0]
}

// chooseEvent picks the definition for a log: its indexed arguments must match the log's extra
// topics in number, and its other arguments must fit the data exactly. Every candidate is checked,
// even a lone one. If none fits, it returns nil and the log is left undecoded.
func chooseEvent(defs []*types.Function, topics []base.Hash, dataHex string) *types.Function {
	data, ok := fromHex(dataHex)
	if !ok {
		return nil
	}
	for _, def := range defs {
		event, err := def.Clone().GetAbiEvent()
		if err != nil {
			continue
		}
		nIndexed := 0
		for _, in := range event.Inputs {
			if in.Indexed {
				nIndexed++
			}
		}
		if nIndexed == len(topics)-1 && fitsExactly(event.Inputs.NonIndexed(), data) {
			return def
		}
	}
	return nil
}

// fitsExactly reports whether data decodes with args and the values encode back to the same bytes
func fitsExactly(args abi.Arguments, data []byte) bool {
	args = args.NonIndexed()
	if len(args) == 0 {
		return len(data) == 0
	}
	values, err := args.Unpack(data)
	if err != nil {
		return false
	}
	packed, err := args.Pack(values...)
	if err != nil {
		return false
	}
	return bytes.Equal(packed, data)
}

func fromHex(s string) ([]byte, bool) {
	s = strings.TrimPrefix(s, "0x")
	b, err := hex.DecodeString(s)
	return b, err == nil
}

func first(defs []*types.Function) *types.Function {
	if len(defs) == 0 {
		return nil
	}
	return defs[0]
}
