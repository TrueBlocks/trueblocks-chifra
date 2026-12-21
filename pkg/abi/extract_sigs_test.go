package abi

import (
	"testing"

	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/crypto"
)

// ExtractSigs reads Solidity-style declarations (as given to chifra abis --encode) and returns
// each one's canonical signature, the text the four-byte code is the hash of.
func TestExtractSigs(t *testing.T) {
	cases := []struct {
		name, in, wantType, wantSig string
	}{
		{"bare signature", "transfer(address,uint256)", "function", "transfer(address,uint256)"},
		{"names and keywords", "function acceptTheseAskRequestsAndBUY(uint[] _keys, uint[] _tokenAmounts, uint[] _dollarPrices) external notPaused payable ",
			"function", "acceptTheseAskRequestsAndBUY(uint256[],uint256[],uint256[])"},
		{"short names become full", "f(uint a, int b, byte c, uint8 d, int[3] e)", "function", "f(uint256,int256,bytes1,uint8,int256[3])"},
		{"event, by its capital letter", "Transfer(address indexed from, address indexed to, uint256 value)", "event", "Transfer(address,address,uint256)"},
		{"memory and calldata", "function g(bytes memory data, string calldata s)", "function", "g(bytes,string)"},
		{"odd spacing", "f(  address   a ,  uint256 b )", "function", "f(address,uint256)"},
		{"list of structures", "donate((address,uint256,address)[])", "function", "donate((address,uint256,address)[])"},
		{"nested structures", "function h((uint256,(address,bytes32)[])[2] x)", "function", "h((uint256,(address,bytes32)[])[2])"},
		{"names and spaces inside a structure", "function f((address a, uint b) c, bool d)", "function", "f((address,uint256),bool)"},
		{"no parameters", "function totalSupply() external view returns (uint256)", "function", "totalSupply()"},
		{"a name containing 'event'", "function preventDefault(uint x)", "function", "preventDefault(uint256)"},
		{"a name containing 'function'", "function functionCall(address target)", "function", "functionCall(address)"},
		{"address payable", "function pay(address payable to)", "function", "pay(address)"},
		{"declaration over several lines", "function f(\n  uint256 a,\n  address b\n)", "function", "f(uint256,address)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := ExtractSigs(c.in)
			if len(got) != 1 {
				t.Fatalf("want one declaration, got %d: %v", len(got), got)
			}
			if got[0].FunctionType != c.wantType || got[0].Signature != c.wantSig {
				t.Errorf("got %s %s, want %s %s", got[0].FunctionType, got[0].Signature, c.wantType, c.wantSig)
			}
		})
	}
}

func TestExtractSigs_Several(t *testing.T) {
	got := ExtractSigs("event Approval(address indexed owner, address indexed spender, uint value) function approve(address spender, uint amount) external returns (bool)")
	if len(got) != 2 || got[0].Signature != "Approval(address,address,uint256)" || got[0].FunctionType != "event" ||
		got[1].Signature != "approve(address,uint256)" || got[1].FunctionType != "function" {
		t.Errorf("got %v", got)
	}
}

func TestExtractSigs_Refused(t *testing.T) {
	for _, in := range []string{
		"functions throw an error or other message.", // no declaration at all
		"function f(uint257 x)",                      // not a type
		"function f(int7 x)",
		"function f(bytes33 x)",
		"function f((uint8, bytes0)[] x)",
		"function f(notAType x)",
		"function f((address,uint256 x)", // structure never closed
		"function 9lives(uint256 x)",     // not a name
	} {
		if got := ExtractSigs(in); len(got) != 0 {
			t.Errorf("%q: want nothing, got %v", in, got)
		}
	}
}

// The four-byte code is the hash of the canonical signature: uint[] must be hashed as uint256[]
func TestExtractSigs_Code(t *testing.T) {
	got := ExtractSigs("function acceptTheseAskRequestsAndBUY(uint[] _keys, uint[] _tokenAmounts, uint[] _dollarPrices)")
	if len(got) != 1 {
		t.Fatalf("got %v", got)
	}
	if code := hexutil.Encode(crypto.Keccak256([]byte(got[0].Signature)))[:10]; code != "0x9775fc80" {
		t.Errorf("got %s, want 0x9775fc80", code)
	}
	if code := hexutil.Encode(crypto.Keccak256([]byte(ExtractSigs("transfer(address to, uint amount)")[0].Signature)))[:10]; code != "0xa9059cbb" {
		t.Errorf("transfer: got %s, want 0xa9059cbb", code)
	}
}
