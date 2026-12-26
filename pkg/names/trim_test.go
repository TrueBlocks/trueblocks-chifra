package names

import (
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// Every name written by --create or --update (and by --clean) goes through TrimFields
// first: customCreateName and regularCreateName call it, and updates go through them.
// The test runner cannot carry stray spaces into those commands (it strips spaces from
// .env lines), so the trimming is tested here.
func TestTrimFields(t *testing.T) {
	tests := []struct {
		name     string
		in       types.Name
		want     types.Name
		modified bool
	}{
		{
			name:     "Nothing to trim",
			in:       types.Name{Tags: "30-Contracts", Name: "Seaport 1.6", Symbol: "", Source: "History list"},
			want:     types.Name{Tags: "30-Contracts", Name: "Seaport 1.6", Symbol: "", Source: "History list"},
			modified: false,
		},
		{
			name:     "Ordinary spaces and tabs at both ends",
			in:       types.Name{Tags: " TAGS\t", Name: "  NAME  ", Symbol: "\tSYM", Source: "Etherscan "},
			want:     types.Name{Tags: "TAGS", Name: "NAME", Symbol: "SYM", Source: "Etherscan"},
			modified: true,
		},
		{
			name:     "Zero-width and no-break characters",
			in:       types.Name{Name: "\u200BUSD Coin\u00A0", Symbol: "USDC\uFEFF", Source: "\u2060On chain\u200D"},
			want:     types.Name{Name: "USD Coin", Symbol: "USDC", Source: "On chain"},
			modified: true,
		},
		{
			name:     "Spaces inside are kept",
			in:       types.Name{Name: "Tornado Cash 0.1 ETH pool", Source: "History  list"},
			want:     types.Name{Name: "Tornado Cash 0.1 ETH pool", Source: "History  list"},
			modified: false,
		},
		{
			name:     "Only spaces becomes empty",
			in:       types.Name{Symbol: " \u200B "},
			want:     types.Name{Symbol: ""},
			modified: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.in
			if modified := TrimFields(&got); modified != tt.modified {
				t.Errorf("modified = %v, want %v", modified, tt.modified)
			}
			if got.Tags != tt.want.Tags || got.Name != tt.want.Name || got.Symbol != tt.want.Symbol || got.Source != tt.want.Source {
				t.Errorf("got %q %q %q %q, want %q %q %q %q",
					got.Tags, got.Name, got.Symbol, got.Source,
					tt.want.Tags, tt.want.Name, tt.want.Symbol, tt.want.Source)
			}
		})
	}
}
