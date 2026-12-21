package abi

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
	"github.com/ethereum/go-ethereum/accounts/abi"
)

// ExtractSigs reads Solidity-style declarations (as given to chifra abis --encode), such as
// "function transfer(address to, uint amount) external returns (bool)" or a bare
// "Transfer(address,address,uint256)", and returns each one with its canonical signature: the
// text its four-byte code is the hash of. Parameter names and keywords are dropped, short type
// names are written in full (uint is uint256), and go-ethereum checks every type, so a
// declaration that is not valid is left out rather than given a wrong code. Without the word
// function or event, a name starting with a capital letter is taken as an event.
func ExtractSigs(code string) []types.Function {
	ret := []types.Function{}
	for _, decl := range splitDeclarations(code) {
		name, params, ok := splitLine(decl.text)
		if !ok || !identifier.MatchString(name) {
			continue
		}
		args, err := parseParams(params)
		if err != nil {
			continue
		}
		signature, err := canonicalSignature(decl.kind, name, args)
		if err != nil {
			continue
		}
		ret = append(ret, types.Function{
			FunctionType: decl.kind,
			Name:         name,
			Signature:    signature,
		})
	}
	return ret
}

var (
	identifier = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]*$`)
	keyword    = regexp.MustCompile(`\b(function|event)\b`)
	arrays     = regexp.MustCompile(`^(\s*\[\s*[0-9]*\s*\])*`)
	shortType  = regexp.MustCompile(`^(uint|int|byte)((\[[0-9]*\])*)$`)
)

type declaration struct {
	kind, text string // kind is "function" or "event"
}

// splitDeclarations cuts the text at each whole word function or event. Words that only contain
// them (preventDefault, functionCall) are left alone.
func splitDeclarations(code string) []declaration {
	code = strings.ReplaceAll(code, "|", "")
	code = strings.NewReplacer("\r", " ", "\n", " ", "\t", " ").Replace(code)
	code = strings.TrimSpace(code)
	if code == "" {
		return nil
	}

	found := keyword.FindAllStringIndex(code, -1)
	if len(found) == 0 {
		kind := "function"
		if first := code[0:1]; first == strings.ToUpper(first) && first != strings.ToLower(first) {
			kind = "event"
		}
		return []declaration{{kind: kind, text: code}}
	}

	ret := make([]declaration, 0, len(found))
	for i, at := range found {
		end := len(code)
		if i+1 < len(found) {
			end = found[i+1][0]
		}
		ret = append(ret, declaration{kind: code[at[0]:at[1]], text: code[at[1]:end]})
	}
	return ret
}

// splitLine returns the name before the first parenthesis and the text inside it (up to its
// matching closing parenthesis)
func splitLine(line string) (string, string, bool) {
	openIndex := strings.Index(line, "(")
	if openIndex == -1 {
		return "", "", false
	}
	closeIndex := matching(line, openIndex)
	if closeIndex == -1 {
		return "", "", false
	}
	return strings.TrimSpace(line[:openIndex]), line[openIndex+1 : closeIndex], true
}

// matching returns the index of the parenthesis closing the one at open, or -1
func matching(s string, open int) int {
	depth := 0
	for i := open; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// parseParams reads a parameter list such as "uint[] keys, (address a, uint b)[2] pairs" into
// go-ethereum's form, keeping only each parameter's type
func parseParams(list string) ([]abi.ArgumentMarshaling, error) {
	if strings.TrimSpace(list) == "" {
		return nil, nil
	}
	pieces := []string{}
	depth, start := 0, 0
	for i := 0; i < len(list); i++ {
		switch list[i] {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				pieces = append(pieces, list[start:i])
				start = i + 1
			}
		}
	}
	pieces = append(pieces, list[start:])

	args := make([]abi.ArgumentMarshaling, 0, len(pieces))
	for i, piece := range pieces {
		arg, err := parseParam(strings.TrimSpace(piece))
		if err != nil {
			return nil, err
		}
		arg.Name = fmt.Sprintf("val_%d", i) // go-ethereum needs a name for each part of a structure
		args = append(args, arg)
	}
	return args, nil
}

// parseParam reads one parameter, "uint[] keys" or "(address a, uint b)[2] pairs", dropping its
// name and any keyword after the type (indexed, memory, calldata, payable)
func parseParam(piece string) (abi.ArgumentMarshaling, error) {
	if piece == "" {
		return abi.ArgumentMarshaling{}, fmt.Errorf("empty parameter")
	}
	if piece[0] == '(' {
		closeIndex := matching(piece, 0)
		if closeIndex == -1 {
			return abi.ArgumentMarshaling{}, fmt.Errorf("structure not closed: %s", piece)
		}
		components, err := parseParams(piece[1:closeIndex])
		if err != nil {
			return abi.ArgumentMarshaling{}, err
		}
		suffix := strings.Join(strings.Fields(arrays.FindString(piece[closeIndex+1:])), "")
		return abi.ArgumentMarshaling{Type: "tuple" + suffix, Components: components}, nil
	}
	typ := strings.Fields(piece)[0]
	if m := shortType.FindStringSubmatch(typ); m != nil {
		typ = map[string]string{"uint": "uint256", "int": "int256", "byte": "bytes1"}[m[1]] + m[2]
	}
	if !validSize(typ) {
		return abi.ArgumentMarshaling{}, fmt.Errorf("not a type: %s", typ)
	}
	return abi.ArgumentMarshaling{Type: typ}, nil
}

var sized = regexp.MustCompile(`^(u?int|bytes)([0-9]+)`)

// validSize checks what go-ethereum does not: an integer's size is a multiple of 8 from 8 to 256,
// and fixed-size bytes are 1 to 32 long
func validSize(typ string) bool {
	m := sized.FindStringSubmatch(typ)
	if m == nil {
		return true
	}
	n, err := strconv.Atoi(m[2])
	if err != nil {
		return false
	}
	if m[1] == "bytes" {
		return n >= 1 && n <= 32
	}
	return n >= 8 && n <= 256 && n%8 == 0
}

// canonicalSignature has go-ethereum check every type and write the signature
func canonicalSignature(kind, name string, params []abi.ArgumentMarshaling) (string, error) {
	args := make(abi.Arguments, 0, len(params))
	for _, p := range params {
		t, err := abi.NewType(p.Type, "", p.Components)
		if err != nil {
			return "", err
		}
		args = append(args, abi.Argument{Name: p.Name, Type: t})
	}
	if kind == "event" {
		return abi.NewEvent(name, name, false, args).Sig, nil
	}
	return abi.NewMethod(name, name, abi.Function, "", false, false, args, nil).Sig, nil
}
