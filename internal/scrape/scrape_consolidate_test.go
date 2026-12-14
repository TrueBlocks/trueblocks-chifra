package scrapePkg

import (
	"strings"
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/ranges"
)

func TestChunkFollows(t *testing.T) {
	finalized := []ranges.FileRange{
		{First: 0, Last: 0},
		{First: 1, Last: 590510},
		{First: 590511, Last: 864345},
	}
	tests := []struct {
		name      string
		finalized []ranges.FileRange
		rng       ranges.FileRange
		wantErr   string
	}{
		{"starts the block after the last chunk", finalized, ranges.FileRange{First: 864346, Last: 900000}, ""},
		{"leaves a gap", finalized, ranges.FileRange{First: 864347, Last: 900000}, "want first block 864346"},
		{"overlaps the last chunk", finalized, ranges.FileRange{First: 864345, Last: 900000}, "want first block 864346"},
		{"no finalized chunks", nil, ranges.FileRange{First: 1, Last: 590510}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := chunkFollows(tt.finalized, tt.rng)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("err = %v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}
