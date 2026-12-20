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
// order of preference and check each against the data. A definition fits exactly when the
// decoded values encode back to the very same bytes: the decoder ignores trailing bytes, so a
// wrong definition can decode without error and still give garbage, and only the round trip
// rejects it. A definition fits loosely when it fits exactly except for extra bytes at the end;
// those bytes are kept and shown, never decoded. A definition that fits neither way is not used.

// fitOf reports whether data fits args, and the extra bytes left at the end if it fits only loosely
func fitOf(args abi.Arguments, data []byte) (ok bool, extra []byte) {
	args = args.NonIndexed()
	if len(args) == 0 {
		return true, data
	}
	values, err := args.Unpack(data)
	if err != nil {
		return false, nil
	}
	packed, err := args.Pack(values...)
	if err != nil {
		return false, nil
	}
	if bytes.Equal(packed, data) {
		return true, nil
	}
	if len(packed) < len(data) && bytes.Equal(packed, data[:len(packed)]) {
		return true, data[len(packed):]
	}
	return false, nil
}

// fitsExactly reports whether data decodes with args and the values encode back to the same bytes
func fitsExactly(args abi.Arguments, data []byte) bool {
	ok, extra := fitOf(args, data)
	return ok && len(extra) == 0
}

// chooseFunction picks the definition for a call from its input and output (hex, no 0x, without
// the four-byte), and returns the extra bytes left over in each. A definition whose input fits
// exactly beats one whose input fits only loosely; among those, one whose output fits exactly
// beats one whose output fits loosely, which beats one whose output does not fit (it may be
// revert data, or missing). Output is checked only against definitions that declare outputs. A
// definition whose input does not fit is never chosen; if none fits, it returns nil.
func chooseFunction(defs []*types.Function, inputHex, outputHex string) (*types.Function, []byte, []byte) {
	input, inputOk := fromHex(inputHex)
	if !inputOk {
		return nil, nil, nil
	}
	output, outputOk := fromHex(outputHex)
	var best *types.Function
	var bestExtra, bestExtraOut []byte
	bestScore := -1
	for _, def := range defs {
		method, err := def.Clone().GetAbiMethod() // a copy: parsing caches onto the definition, which is shared
		if err != nil {
			continue
		}
		ok, extra := fitOf(method.Inputs, input)
		if !ok {
			continue
		}
		score := 0
		if len(extra) == 0 {
			score = 10
		}
		var extraOut []byte
		if outputOk && len(output) > 0 && len(method.Outputs) > 0 {
			if outFits, outExtra := fitOf(method.Outputs, output); outFits {
				if len(outExtra) == 0 {
					score += 2
				} else {
					score++
					extraOut = outExtra
				}
			}
		}
		if score > bestScore {
			best, bestExtra, bestExtraOut, bestScore = def, extra, extraOut, score
		}
	}
	return best, bestExtra, bestExtraOut
}

// chooseEvent picks the definition for a log: its indexed arguments must match the log's extra
// topics in number, and its other arguments must fit the data. An exact fit beats a loose one;
// every candidate is checked, even a lone one. If none fits, it returns nil and the log is left
// undecoded.
func chooseEvent(defs []*types.Function, topics []base.Hash, dataHex string) (*types.Function, []byte) {
	data, ok := fromHex(dataHex)
	if !ok {
		return nil, nil
	}
	var loose *types.Function
	var looseExtra []byte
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
		if fits, extra := fitOf(event.Inputs.NonIndexed(), data); fits {
			if len(extra) == 0 {
				return def, nil
			}
			if loose == nil {
				loose, looseExtra = def, extra
			}
		}
	}
	return loose, looseExtra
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
