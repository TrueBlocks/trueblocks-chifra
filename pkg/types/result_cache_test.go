package types

import (
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
)

// #4216: two calls to one function on one contract at one block, differing only in their
// arguments, must get different cache files; an old file (no hash) has today's legacy name.
func TestResultCacheNameCarriesArgsHash(t *testing.T) {
	factory := base.HexToAddress("0x5c69bee701ef814a2b6a3edd4b1652cb9cc5aa6f")
	const weth = "000000000000000000000000c02aaa39b223fe8d0a0e5c4f27ead9083c756cc2"
	daiWeth := "0000000000000000000000006b175474e89094c44da98b954eedeac495271d0f" + weth
	usdcWeth := "000000000000000000000000a0b86991c6218b36c1d19d4a2e9eb0ce3606eb48" + weth

	call := func(args string) *Result {
		return &Result{Address: factory, Encoding: "0xe6a43905", EncodedArguments: args, BlockNumber: 15000000}
	}

	dirA, nameA, extA := call(daiWeth).CacheLocations()
	dirB, nameB, _ := call(usdcWeth).CacheLocations()
	if nameA == nameB {
		t.Fatalf("calls with different arguments share the file name %s", nameA)
	}
	if dirA != dirB || extA != "bin" {
		t.Errorf("folder or extension changed: %s %s %s", dirA, dirB, extA)
	}

	want := "5c69bee701ef814a2b6a3edd4b1652cb9cc5aa6f-e6a43905-" + ArgsHash(daiWeth) + "-015000000"
	if nameA != want {
		t.Errorf("name = %s, want %s", nameA, want)
	}

	// A call with no arguments still carries a hash: that of the empty input.
	_, nameEmpty, _ := call("").CacheLocations()
	if wantEmpty := "5c69bee701ef814a2b6a3edd4b1652cb9cc5aa6f-e6a43905-c5d2460186f7233c-015000000"; nameEmpty != wantEmpty {
		t.Errorf("no-argument name = %s, want %s", nameEmpty, wantEmpty)
	}

	// The same arguments with or without 0x hash alike.
	if ArgsHash(daiWeth) != ArgsHash("0x"+daiWeth) || len(ArgsHash(daiWeth)) != 16 {
		t.Errorf("ArgsHash is not stable: %s %s", ArgsHash(daiWeth), ArgsHash("0x"+daiWeth))
	}

	legacy := &LegacyResultLocator{Address: factory, Encoding: "0xe6a43905", BlockNumber: 15000000}
	dirL, nameL, extL := legacy.CacheLocations()
	if nameL != "5c69bee701ef814a2b6a3edd4b1652cb9cc5aa6f-e6a43905-015000000" || dirL != dirA || extL != "bin" {
		t.Errorf("legacy location = %s %s %s", dirL, nameL, extL)
	}
}
