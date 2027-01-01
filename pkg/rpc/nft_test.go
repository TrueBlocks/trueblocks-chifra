package rpc

import (
	"strings"
	"testing"
)

// TestNftFromAnswers feeds nftFromAnswers made-up answers for the kinds of contract IsNft meets,
// since what a fallback function answers can't be asked with chifra (#4234).
func TestNftFromAnswers(t *testing.T) {
	word := func(last string) string { return "0x" + strings.Repeat("0", 64-len(last)) + last }
	yes, no, none := word("1"), word("0"), ""
	decimals18 := word("12")
	decimals0 := word("0")

	cases := []struct {
		name                                   string
		erc721, draft, erc165, invalid, decims string
		want                                   bool
	}{
		// TheDAO: its fallback answers true to every call it doesn't know
		{"fallback says yes to all (TheDAO)", yes, yes, yes, yes, word("10"), false},
		{"fallback says yes to all, no decimals", yes, yes, yes, yes, none, false},
		{"modern ERC-721", yes, no, yes, no, none, true},
		{"CryptoKitties (draft id)", no, yes, yes, no, none, true},
		{"Blockchain Cuties (ERC-165, no decimals)", no, no, yes, no, none, true},
		{"Blockchain Cuties, decimals a zero word", no, no, yes, no, decimals0, false},
		{"ERC-165 token with decimals", no, no, yes, no, decimals18, false},
		{"old ERC-20, no supportsInterface (OMG)", none, none, none, none, decimals18, false},
		{"ERC-721 yes but no ERC-165", yes, no, none, none, none, false},
		{"0xffffffff reverts", yes, no, yes, none, none, false},
		{"0xffffffff answers 0x", yes, no, yes, "0x", none, false},
		{"0xffffffff answers a string (last byte 0)", yes, no, yes, "0x" + strings.Repeat("0", 62) + "20" + strings.Repeat("0", 64), none, false},
		{"ERC-165 answers 257 (last byte 1)", yes, no, word("101"), no, none, false},
		{"ERC-721 answers two words ending in 1", word("1") + strings.Repeat("0", 63) + "1", no, yes, no, decimals18, false},
	}
	for _, c := range cases {
		results := map[string]string{
			"erc721":        c.erc721,
			"erc721draft":   c.draft,
			"erc165":        c.erc165,
			"erc165invalid": c.invalid,
			"decimals":      c.decims,
		}
		if got := nftFromAnswers(results); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

// TestErc721FromAnswers checks GetTokenState's ERC-721 token type: a yes to the ERC-721 id counts
// only from a contract that really implements ERC-165 (#4234).
func TestErc721FromAnswers(t *testing.T) {
	word := func(last string) string { return "0x" + strings.Repeat("0", 64-len(last)) + last }
	yes, no, none := word("1"), word("0"), ""

	cases := []struct {
		name                    string
		erc721, erc165, invalid string
		want                    bool
	}{
		{"fallback says yes to all (TheDAO)", yes, yes, yes, false},
		{"modern ERC-721", yes, yes, no, true},
		{"ERC-165 but not ERC-721 (CryptoKitties)", no, yes, no, false},
		{"old ERC-20, no supportsInterface", none, none, none, false},
		{"ERC-721 yes but no ERC-165", yes, none, none, false},
		{"0xffffffff reverts", yes, yes, none, false},
	}
	for _, c := range cases {
		results := map[string]string{"erc721": c.erc721, "erc165": c.erc165, "erc165invalid": c.invalid}
		if got := erc721FromAnswers(results); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

// TestWordBool checks that only one 32-byte word holding 0 or 1 reads as a bool.
func TestWordBool(t *testing.T) {
	cases := []struct {
		reply     string
		value, ok bool
	}{
		{"0x" + strings.Repeat("0", 63) + "1", true, true},
		{"0x" + strings.Repeat("0", 64), false, true},
		{strings.Repeat("0", 63) + "1", true, true},
		{"", false, false},
		{"0x", false, false},
		{"0x01", false, false},
		{"0x" + strings.Repeat("0", 62) + "02", false, false},
		{"0x" + strings.Repeat("0", 61) + "101", false, false},
		{"0x" + strings.Repeat("0", 127) + "1", false, false},
		{"0x" + strings.Repeat("0", 63) + "x", false, false},
	}
	for _, c := range cases {
		value, ok := wordBool(c.reply)
		if value != c.value || ok != c.ok {
			t.Errorf("wordBool(%q) = %v, %v; want %v, %v", c.reply, value, ok, c.value, c.ok)
		}
	}
}
