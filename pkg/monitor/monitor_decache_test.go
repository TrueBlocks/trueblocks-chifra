package monitor

import (
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/ranges"
)

func TestStatementInRange(t *testing.T) {
	name := func(block string) string {
		return "f503017d7baf7fbc0fff7492b751025c6a78179b-eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee-" + block + "-00092.bin"
	}
	full := ranges.BlockRange{First: 0, Last: base.NOPOSN}
	narrow := ranges.BlockRange{First: 12704456, Last: 12705893}
	open := ranges.BlockRange{First: 12704456, Last: base.NOPOSN}
	tests := []struct {
		file string
		br   ranges.BlockRange
		want bool
	}{
		{name("012704455"), narrow, false},
		{name("012704456"), narrow, true},
		{name("012705893"), narrow, true},
		{name("012705894"), narrow, false},
		{name("012705894"), open, true},
		{name("000000001"), full, true},
		{"not-a-statement.bin", narrow, false},
		{"not-a-statement.bin", full, true},
	}
	for _, tt := range tests {
		if got := statementInRange(tt.file, tt.br); got != tt.want {
			t.Errorf("statementInRange(%s, %v) = %v, want %v", tt.file, tt.br, got, tt.want)
		}
	}
	if !IsFullRange(full) || IsFullRange(narrow) || IsFullRange(open) {
		t.Error("IsFullRange is wrong")
	}
	if got := rangeText(open); got != "blocks 12704456 to latest" {
		t.Errorf("rangeText(open) = %q", got)
	}
}
