package namesPkg

import (
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/names"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// A decimals() that answers 0 is written as 0; one that doesn't answer leaves the row's decimals as
// they were (#4254).
func TestCleanDecimalsZero(t *testing.T) {
	unicorns := types.Name{Tags: "50-Tokens:ERC20", Name: "Unicorns", Symbol: "🦄", Decimals: 18, DecimalsSet: true, IsContract: true, IsErc20: true}
	if !cleanToken(&unicorns, &types.Token{Name: "Unicorns", Symbol: "🦄", Decimals: 0, HasDecimals: true, TokenType: types.TokenErc20}) {
		t.Error("the row should have changed")
	}
	if names.WrittenDecimals(&unicorns) != "0" {
		t.Errorf("decimals written %q, want \"0\"", names.WrittenDecimals(&unicorns))
	}

	unknown := types.Name{Tags: "50-Tokens:ERC20", Name: "NoDecimals", Symbol: "ND", Decimals: 8, DecimalsSet: true, IsContract: true, IsErc20: true}
	cleanToken(&unknown, &types.Token{Name: "NoDecimals", Symbol: "ND", TokenType: types.TokenErc20})
	if names.WrittenDecimals(&unknown) != "8" {
		t.Errorf("decimals written %q, want \"8\" (no answer leaves them)", names.WrittenDecimals(&unknown))
	}
}

// The display tag for old NFTs survives a clean with no special case: cleaning retags a token only
// when its tag is empty or looks generic (#4254).
func TestCleanKeepsOldNftTag(t *testing.T) {
	punks := types.Name{Tags: "50-Tokens:NFT-Early", Name: "CRYPTOPUNKS", Symbol: "Ͼ", Source: "On chain", IsContract: true, IsErc20: true, Decimals: 0, DecimalsSet: true}
	cleanToken(&punks, &types.Token{Name: "CRYPTOPUNKS", Symbol: "Ͼ", Decimals: 0, HasDecimals: true, TokenType: types.TokenErc20})
	if punks.Tags != "50-Tokens:NFT-Early" || punks.IsErc721 || names.WrittenDecimals(&punks) != "0" {
		t.Errorf("got %+v", punks)
	}
}
