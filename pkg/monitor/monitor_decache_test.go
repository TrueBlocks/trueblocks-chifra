package monitor

import (
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/ranges"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/walk"
)

func TestFileInRange(t *testing.T) {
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
		// one file per holder and block since #4194; the names above are the older ones
		{"f503017d7baf7fbc0fff7492b751025c6a78179b-012704455.bin", narrow, false},
		{"f503017d7baf7fbc0fff7492b751025c6a78179b-012704456.bin", narrow, true},
		{"f503017d7baf7fbc0fff7492b751025c6a78179b-012705893.bin", narrow, true},
		{"f503017d7baf7fbc0fff7492b751025c6a78179b-012705894.bin", narrow, false},
		{"f503017d7baf7fbc0fff7492b751025c6a78179b-0-012705000-00003.bin", narrow, true},
	}
	for _, tt := range tests {
		if got := fileInRange(walk.Cache_Statements, tt.file, tt.br); got != tt.want {
			t.Errorf("fileInRange(statements, %s, %v) = %v, want %v", tt.file, tt.br, got, tt.want)
		}
	}
	addr := "f503017d7baf7fbc0fff7492b751025c6a78179b"
	tok := "6b175474e89094c44da98b954eedeac495271d0f"
	others := []struct {
		ct   walk.CacheType
		file string
		want bool
	}{
		{walk.Cache_State, addr + "-012704456.bin", true},
		{walk.Cache_State, addr + "-012704455.bin", false},
		{walk.Cache_Tokens, addr + "-" + tok + "-012705893.bin", true},
		{walk.Cache_Tokens, addr + "-" + tok + "-012705894.bin", false},
		{walk.Cache_Approvals, addr + "-" + tok + "-" + tok + "-012705000.bin", true},
		{walk.Cache_Approvals, addr + "-" + tok + "-" + tok + "-012704000.bin", false},
		{walk.Cache_State, addr + "-" + tok + "-012705000.bin", false}, // wrong shape
		{walk.Cache_Transactions, addr + "-012705000.bin", false},          // not found by prefix
	}
	for _, tt := range others {
		if got := fileInRange(tt.ct, tt.file, narrow); got != tt.want {
			t.Errorf("fileInRange(%s, %s) = %v, want %v", tt.ct, tt.file, got, tt.want)
		}
	}
	if !IsFullRange(full) || IsFullRange(narrow) || IsFullRange(open) {
		t.Error("IsFullRange is wrong")
	}
	if got := rangeText(open); got != "blocks 12704456 to latest" {
		t.Errorf("rangeText(open) = %q", got)
	}
}
