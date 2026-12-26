package names

import (
	"bytes"
	"strings"
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// A names file written before #4178 has no notes column. Its rows must read with empty notes,
// not with the tags (which a missing column used to give, as index 0).
func TestReadFileWithoutNotes(t *testing.T) {
	old := "tags\taddress\tname\tsymbol\tsource\tdecimals\tdeleted\tisCustom\tisPrefund\tisContract\tisErc20\tisErc721\n" +
		"30-Contracts\t0x0000000000000068f116a894984e2db1123eb395\tSeaport 1.6\t\tHistory list\t\tfalse\tfalse\tfalse\ttrue\tfalse\tfalse\n"
	reader, err := NewNameReader(strings.NewReader(old))
	if err != nil {
		t.Fatal(err)
	}
	name, err := reader.Read()
	if err != nil {
		t.Fatal(err)
	}
	if name.Notes != "" || name.Tags != "30-Contracts" || name.Name != "Seaport 1.6" || !name.IsContract {
		t.Errorf("read %+v", name)
	}
}

// Notes written by the writer read back the same, commas and all.
func TestNotesRoundTrip(t *testing.T) {
	in := types.Name{
		Tags:       "50-Tokens:ERC20",
		Address:    base.HexToAddress("0x9556e84520978032b52b4ea6af068d46b21252ff"),
		Name:       "TestDAI",
		Symbol:     "TDAI",
		IsContract: true,
		IsErc20:    true,
		Notes:      "self-destructed, a test token",
	}
	buf := bytes.Buffer{}
	w := NewNameWriter(&buf)
	if err := w.Write(&in); err != nil {
		t.Fatal(err)
	}
	w.Flush()

	reader, err := NewNameReader(&buf)
	if err != nil {
		t.Fatal(err)
	}
	out, err := reader.Read()
	if err != nil {
		t.Fatal(err)
	}
	if out.Notes != in.Notes || out.Name != in.Name || out.Tags != in.Tags || out.Symbol != in.Symbol {
		t.Errorf("wrote %+v, read %+v", in, out)
	}
}
