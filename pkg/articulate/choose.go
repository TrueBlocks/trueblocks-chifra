package articulate

import (
	"bytes"
	"encoding/hex"
	"math/big"
	"strings"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
	"github.com/ethereum/go-ethereum/accounts/abi"
)

// One encoding (four-byte or event topic) can have several definitions: different contracts
// give the same function different outputs (name() returns bytes32 on some old tokens, string
// on the rest) or index different event arguments. The choosers below take the definitions in
// order of preference and check each against the data. A definition fits exactly when the
// decoded values encode back to the very same bytes: the decoder ignores trailing bytes, so a
// wrong definition can decode without error and still give garbage, and only the round trip
// rejects it. A definition fits loosely when it fits exactly except for bytes no argument uses: at
// the end, or (for data not laid out the standard way) between its parts, every argument still
// reading back from where the data says it is. Those bytes are kept and shown, never decoded. A
// definition that fits neither way is not used.

// fitOf reports whether data fits args, the extra bytes left at the end if it fits only loosely,
// and the decoded values, so a record that fits need not be decoded a second time
func fitOf(args abi.Arguments, data []byte) (ok bool, extra []byte, values []any) {
	args = nonIndexed(args)
	if len(args) == 0 {
		return true, data, []any{}
	}
	values, err := args.Unpack(data)
	if err != nil {
		return false, nil, nil
	}
	packed, err := args.Pack(values...)
	if err != nil {
		return false, nil, nil
	}
	if bytes.Equal(packed, data) {
		return true, nil, values
	}
	if len(packed) < len(data) && bytes.Equal(packed, data[:len(packed)]) {
		return true, data[len(packed):], values
	}
	return fitByPointers(args, data, values)
}

// fitByPointers is the slower check, made only for data not laid out the standard way: each
// top-level argument must read back exactly from where the data itself says it is (its slot, or
// for a variable-size argument, where its offset points). Bytes that no argument covers, anywhere,
// are returned as extra. Anything nested inside an argument must be laid out the standard way.
func fitByPointers(args abi.Arguments, data []byte, values []any) (bool, []byte, []any) {
	used := make([]bool, len(data))
	mark := func(from, to int) {
		for i := from; i < to; i++ {
			used[i] = true
		}
	}
	at := 0
	for i, arg := range args {
		packed, err := abi.Arguments{arg}.Pack(values[i])
		if err != nil {
			return false, nil, nil
		}
		if !isDynamicType(arg.Type) {
			if at+len(packed) > len(data) || !bytes.Equal(packed, data[at:at+len(packed)]) {
				return false, nil, nil
			}
			mark(at, at+len(packed))
			at += len(packed)
			continue
		}
		if at+32 > len(data) || len(packed) < 32 {
			return false, nil, nil
		}
		offset := new(big.Int).SetBytes(data[at : at+32])
		tail := packed[32:]
		if !offset.IsInt64() || offset.Int64() > int64(len(data)-len(tail)) {
			return false, nil, nil
		}
		from := int(offset.Int64())
		if !bytes.Equal(tail, data[from:from+len(tail)]) {
			return false, nil, nil
		}
		mark(at, at+32)
		mark(from, from+len(tail))
		at += 32
	}
	var extra []byte
	for i, u := range used {
		if !u {
			extra = append(extra, data[i])
		}
	}
	return true, extra, values
}

// isDynamicType says whether a type is variable-size, and so sits behind an offset
func isDynamicType(t abi.Type) bool {
	switch t.T {
	case abi.StringTy, abi.BytesTy, abi.SliceTy:
		return true
	case abi.ArrayTy:
		return isDynamicType(*t.Elem)
	case abi.TupleTy:
		for _, elem := range t.TupleElems {
			if isDynamicType(*elem) {
				return true
			}
		}
	}
	return false
}

// nonIndexed is args.NonIndexed() without the copy when nothing is indexed (always so for a
// function's inputs and outputs)
func nonIndexed(args abi.Arguments) abi.Arguments {
	for _, arg := range args {
		if arg.Indexed {
			return args.NonIndexed()
		}
	}
	return args
}

// fitsExactly reports whether data decodes with args and the values encode back to the same bytes
func fitsExactly(args abi.Arguments, data []byte) bool {
	ok, extra, _ := fitOf(args, data)
	return ok && len(extra) == 0
}

// functionChoice is the definition chosen for a call, the bytes it leaves over, and the values
// the fit check decoded (nil for an output that did not fit, which is decoded as before)
type functionChoice struct {
	def             *types.Function
	extra, extraOut []byte
	inputs, outputs []any
}

// chooseFunction picks the definition for a call from its input and output (hex, no 0x, without
// the four-byte), and returns the extra bytes left over in each. A definition whose input fits
// exactly beats one whose input fits only loosely; among those, one whose output fits exactly
// beats one whose output fits loosely, which beats one whose output does not fit (it may be
// revert data, or missing). Output is checked only against definitions that declare outputs. A
// definition whose input does not fit is never chosen; if none fits, it returns nil.
func chooseFunction(defs []*types.Function, inputHex, outputHex string) functionChoice {
	input, inputOk := fromHex(inputHex)
	if !inputOk {
		return functionChoice{}
	}
	output, outputOk := fromHex(outputHex)
	var best functionChoice
	bestScore := -1
	for _, def := range defs {
		method, err := def.Clone().GetAbiMethod() // a copy: parsing caches onto the definition, which is shared
		if err != nil {
			continue
		}
		ok, extra, inputs := fitOf(method.Inputs, input)
		if !ok {
			continue
		}
		score := 0
		if len(extra) == 0 {
			score = 10
		}
		var extraOut []byte
		var outputs []any
		if outputOk && len(output) > 0 && len(method.Outputs) > 0 {
			if outFits, outExtra, outValues := fitOf(method.Outputs, output); outFits {
				outputs = outValues
				if len(outExtra) == 0 {
					score += 2
				} else {
					score++
					extraOut = outExtra
				}
			}
		}
		if score > bestScore {
			best = functionChoice{def: def, extra: extra, extraOut: extraOut, inputs: inputs, outputs: outputs}
			bestScore = score
		}
	}
	return best
}

// chooseEvent picks the definition for a log: its indexed arguments must match the log's extra
// topics in number, and its other arguments must fit the data. An exact fit beats a loose one;
// every candidate is checked, even a lone one. If none fits, it returns nil and the log is left
// undecoded.
func chooseEvent(defs []*types.Function, topics []base.Hash, dataHex string) (*types.Function, []byte, []any) {
	data, ok := fromHex(dataHex)
	if !ok {
		return nil, nil, nil
	}
	var loose *types.Function
	var looseExtra []byte
	var looseValues []any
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
		if nIndexed != len(topics)-1 {
			continue
		}
		if fits, extra, values := fitOf(event.Inputs, data); fits {
			if len(extra) == 0 {
				return def, nil, values
			}
			if loose == nil {
				loose, looseExtra, looseValues = def, extra, values
			}
		}
	}
	return loose, looseExtra, looseValues
}

func fromHex(s string) ([]byte, bool) {
	s = strings.TrimPrefix(s, "0x")
	b, err := hex.DecodeString(s)
	return b, err == nil
}

// withoutExtra drops the extra bytes from the end of hex data (no 0x), leaving what the definition decodes
func withoutExtra(dataHex string, extra []byte) string {
	if n := len(dataHex) - 2*len(extra); len(extra) > 0 && n >= 0 {
		return dataHex[:n]
	}
	return dataHex
}
