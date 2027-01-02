package names

import (
	"bytes"
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// A row that states 0 decimals keeps them through a write and a read; an empty field stays empty,
// meaning the decimals aren't known (#4254).
func TestDecimalsZeroRoundTrip(t *testing.T) {
	rows := []types.Name{
		{Address: base.HexToAddress("0xb47e3cd837ddf8e4c57f05d70ab865de6e193bbb"), Name: "CRYPTOPUNKS", Tags: "50-Tokens:NFT-Early", Decimals: 0, DecimalsSet: true},
		{Address: base.HexToAddress("0x6b175474e89094c44da98b954eedeac495271d0f"), Name: "Dai", Tags: "50-Tokens:ERC20", Decimals: 18, DecimalsSet: true},
		{Address: base.HexToAddress("0x00000000000000000000000000000000000000cc"), Name: "Unknown", Tags: "30-Contracts"},
	}
	buf := bytes.Buffer{}
	w := NewNameWriter(&buf)
	for i := range rows {
		if err := w.Write(&rows[i]); err != nil {
			t.Fatal(err)
		}
	}
	w.Flush()

	reader, err := NewNameReader(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range rows {
		got, err := reader.Read()
		if err != nil {
			t.Fatal(err)
		}
		if got.Decimals != want.Decimals || got.DecimalsSet != want.DecimalsSet {
			t.Errorf("%s: decimals %d (stated %t), want %d (stated %t)", want.Name, got.Decimals, got.DecimalsSet, want.Decimals, want.DecimalsSet)
		}
		if WrittenDecimals(&got) != WrittenDecimals(&want) {
			t.Errorf("%s: written %q, want %q", want.Name, WrittenDecimals(&got), WrittenDecimals(&want))
		}
	}
}

func TestWrittenDecimals(t *testing.T) {
	cases := []struct {
		name types.Name
		want string
	}{
		{types.Name{Decimals: 0}, ""},
		{types.Name{Decimals: 0, DecimalsSet: true}, "0"},
		{types.Name{Decimals: 18}, "18"},
		{types.Name{Decimals: 18, DecimalsSet: true}, "18"},
	}
	for _, c := range cases {
		if got := WrittenDecimals(&c.name); got != c.want {
			t.Errorf("decimals %d stated %t: got %q, want %q", c.name.Decimals, c.name.DecimalsSet, got, c.want)
		}
	}
}
