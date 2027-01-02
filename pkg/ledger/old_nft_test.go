package ledger

import (
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/tokenfacts"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

var (
	punks   = base.HexToAddress("0xb47e3cd837ddf8e4c57f05d70ab865de6e193bbb")
	cryptog = base.HexToAddress("0xefabe332d31c3982b76f8630a306c960169bd5b3")
)

// oldNftReconciler has token facts for one nft-count and one nft-id contract, and names that say
// 18 decimals for both (as names.tab did before #4254): the facts decide.
func oldNftReconciler() *Reconciler {
	r := tbReconciler()
	r.nfts = map[base.Address]bool{}
	r.Opts.Facts = tokenfacts.New()
	r.Opts.Facts.SetKind(punks, tokenfacts.KindNftCount)
	r.Opts.Facts.SetKind(cryptog, tokenfacts.KindNftId)
	r.Names = map[base.Address]types.Name{
		punks:   {Address: punks, Symbol: "Ͼ", Decimals: 18, DecimalsSet: true},
		cryptog: {Address: cryptog, Symbol: "POGS", Decimals: 18, DecimalsSet: true},
		tbAsset: {Address: tbAsset, Symbol: "DAI", Decimals: 18, DecimalsSet: true},
	}
	return r
}

// An NFT from before ERC-721 is answered from the token facts, with no question to the chain (this
// reconciler has no connection): an nft-id contract is an NFT, an nft-count one is a token (#4254).
func TestIsNftFromTokenFacts(t *testing.T) {
	r := oldNftReconciler()
	if !r.isNft(cryptog) {
		t.Error("an nft-id contract is an NFT")
	}
	if r.isNft(punks) {
		t.Error("an nft-count contract is reconciled as a token, not an NFT")
	}
	if r.nodeErr != nil {
		t.Errorf("asked the chain: %v", r.nodeErr)
	}
}

// An nft-count token's statements have 0 decimals whatever its name says, so one punk reads 1. A
// name that states its decimals gives them, even 0; one that doesn't gives 18, as before (#4254).
func TestTokenStatementDecimals(t *testing.T) {
	r := oldNftReconciler()
	zero := base.HexToAddress("0x89205a3a3b2a69de6dbf7f01ed13b2108b2c43e7") // Unicorns: 0 decimals, fungible
	unknown := base.HexToAddress("0x00000000000000000000000000000000000000bb")
	r.Names[zero] = types.Name{Address: zero, Decimals: 0, DecimalsSet: true}
	r.Names[unknown] = types.Name{Address: unknown}
	cases := []struct {
		asset base.Address
		want  base.Value
	}{
		{punks, 0},
		{zero, 0},
		{tbAsset, 18},
		{unknown, 18},
	}
	for _, c := range cases {
		xfr := &types.Transfer{Asset: c.asset, Holder: tbHolder, BlockNumber: tbBlock, AmountIn: *base.NewWei(1)}
		stmt := r.tokenStatement(xfr, &types.Transaction{BlockNumber: tbBlock})
		if stmt == nil {
			t.Fatalf("%s: no statement", c.asset.Hex())
		}
		if stmt.Decimals != c.want {
			t.Errorf("%s: decimals %d, want %d", c.asset.Hex(), stmt.Decimals, c.want)
		}
	}
}
