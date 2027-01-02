package namesPkg

import (
	"reflect"
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

func Test_cleanCommon(t *testing.T) {
	type args struct {
		name *types.Name
	}
	tests := []struct {
		name         string
		args         args
		wantModified bool
	}{
		{
			// #4164: tags 80 and up are no longer skipped
			name: "Source tidied for a 90 tag",
			args: args{
				name: &types.Name{
					Tags:   "90-Individuals:Other",
					Source: "etherscan",
				},
			},
			wantModified: true,
		},
		{
			name: "Nothing to tidy",
			args: args{
				name: &types.Name{
					Tags:   "90-Individuals:Other",
					Source: "On chain",
				},
			},
			wantModified: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if gotModified := cleanCommon(tt.args.name); gotModified != tt.wantModified {
				t.Errorf("cleanCommon() = %v, want %v", gotModified, tt.wantModified)
			}
		})
	}
}

func Test_cleanNonContract(t *testing.T) {
	type args struct {
		name *types.Name
	}
	tests := []struct {
		name         string
		args         args
		wantModified bool
		expectedName *types.Name
	}{
		{
			name: "Humanity DAO",
			args: args{
				name: &types.Name{
					Tags: "30-Contracts:Humanity DAO",
				},
			},
			wantModified: true,
			expectedName: &types.Name{
				Tags: "90-Individuals:Humanity DAO",
			},
		},
		{
			name: "empty tags",
			args: args{
				name: &types.Name{},
			},
			wantModified: true,
			expectedName: &types.Name{
				Tags: "90-Individuals:Other",
			},
		},
		{
			// #4164: a contract whose code is gone is not a person
			name: "Self-destructed token keeps its tag and is noted",
			args: args{
				name: &types.Name{
					Tags:       "50-Tokens:ERC20",
					Name:       "TestDAI",
					IsContract: true,
				},
			},
			wantModified: true,
			expectedName: &types.Name{
				Tags:       "50-Tokens:ERC20",
				Name:       "TestDAI",
				Notes:      "self-destructed",
				IsContract: true,
			},
		},
		{
			name: "Self-destructed and already noted: nothing to do",
			args: args{
				name: &types.Name{
					Tags:       "30-Contracts",
					Name:       "Chainlink GBP-USD Aggregator (v1)",
					Notes:      "deprecated, self-destructed",
					IsContract: true,
				},
			},
			wantModified: false,
			expectedName: &types.Name{
				Tags:       "30-Contracts",
				Name:       "Chainlink GBP-USD Aggregator (v1)",
				Notes:      "deprecated, self-destructed",
				IsContract: true,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if gotModified := cleanNonContract(tt.args.name); gotModified != tt.wantModified {
				t.Errorf("cleanNonContract() = %v, want %v", gotModified, tt.wantModified)
			}
			if !reflect.DeepEqual(tt.args.name, tt.expectedName) {
				t.Errorf("cleanNonContract() = %v, want %v", tt.args.name, tt.expectedName)
			}
		})
	}
}

func Test_cleanToken(t *testing.T) {
	type args struct {
		token *types.Token
		name  *types.Name
	}
	tests := []struct {
		name         string
		args         args
		wantModified bool
		expectedName *types.Name
	}{
		{
			name: "ERC-20 token",
			args: args{
				name: &types.Name{},
				token: &types.Token{
					TokenType: types.TokenErc20,
				},
			},
			wantModified: true,
			expectedName: &types.Name{
				IsErc20: true,
				Source:  "On chain",
				Tags:    "50-Tokens:ERC20",
			},
		},
		{
			name: "NFT (ERC-721)",
			args: args{
				name: &types.Name{},
				token: &types.Token{
					TokenType: types.TokenErc721,
				},
			},
			wantModified: true,
			expectedName: &types.Name{
				IsErc721: true,
				Source:   "On chain",
				Tags:     "50-Tokens:ERC721",
			},
		},
		{
			name: "Fix airdrops tags",
			args: args{
				name: &types.Name{
					Tags: "60-Airdrops",
				},
				token: &types.Token{
					TokenType: types.TokenErc20,
				},
			},
			wantModified: true,
			expectedName: &types.Name{
				IsErc20: true,
				Source:  "On chain",
				Tags:    "50-Tokens:ERC20",
			},
		},
		{
			name: "Fix token tags",
			args: args{
				name: &types.Name{
					Tags: "token",
				},
				token: &types.Token{
					TokenType: types.TokenErc20,
				},
			},
			wantModified: true,
			expectedName: &types.Name{
				IsErc20: true,
				Source:  "On chain",
				Tags:    "50-Tokens:ERC20",
			},
		},
		{
			name: "Fix contracts tags",
			args: args{
				name: &types.Name{
					Tags: "30-contracts",
				},
				token: &types.Token{
					TokenType: types.TokenErc20,
				},
			},
			wantModified: true,
			expectedName: &types.Name{
				IsErc20: true,
				Source:  "On chain",
				Tags:    "50-Tokens:ERC20",
			},
		},
		{
			name: "Fix defi tags",
			args: args{
				name: &types.Name{
					Tags: "55-defi",
				},
				token: &types.Token{
					TokenType: types.TokenErc20,
				},
			},
			wantModified: true,
			expectedName: &types.Name{
				IsErc20: true,
				Source:  "On chain",
				Tags:    "50-Tokens:ERC20",
			},
		},
		{
			name: "Fill token name",
			args: args{
				name: &types.Name{},
				token: &types.Token{
					Name:      "TrueBlocksCoin",
					TokenType: types.TokenErc20,
				},
			},
			wantModified: true,
			expectedName: &types.Name{
				Name:    "TrueBlocksCoin",
				IsErc20: true,
				Source:  "On chain",
				Tags:    "50-Tokens:ERC20",
			},
		},
		{
			name: "Fill token symbol",
			args: args{
				name: &types.Name{},
				token: &types.Token{
					Symbol:    "TBC",
					TokenType: types.TokenErc20,
				},
			},
			wantModified: true,
			expectedName: &types.Name{
				Symbol:  "TBC",
				IsErc20: true,
				Source:  "On chain",
				Tags:    "50-Tokens:ERC20",
			},
		},
		{
			name: "Fill token decimals",
			args: args{
				name: &types.Name{},
				token: &types.Token{
					Decimals:  18,
					TokenType: types.TokenErc20,
				},
			},
			wantModified: true,
			expectedName: &types.Name{
				Decimals:    18,
				DecimalsSet: true, // an answered decimals() is stated (#4254)
				IsErc20:     true,
				Source:      "On chain",
				Tags:        "50-Tokens:ERC20",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if gotModified := cleanToken(tt.args.name, tt.args.token); gotModified != tt.wantModified {
				t.Errorf("cleanToken() = %v, want %v", gotModified, tt.wantModified)
			}
			if !reflect.DeepEqual(tt.args.name, tt.expectedName) {
				t.Errorf("cleanToken() = %+v, want %+v", tt.args.name, tt.expectedName)
			}
		})
	}
}

func Test_cleanContract(t *testing.T) {
	type args struct {
		token     *types.Token
		name      *types.Name
		unchecked bool // the token question could not be answered
	}
	tests := []struct {
		name         string
		args         args
		wantModified bool
		wantErr      bool
		expectedName *types.Name
	}{
		{
			name: "Fix IsContract",
			args: args{
				name: &types.Name{},
			},
			wantModified: true,
			wantErr:      false,
			expectedName: &types.Name{
				IsContract: true,
				Tags:       "30-Contracts",
			},
		},
		{
			name: "Trim name and symbol",
			args: args{
				name: &types.Name{
					Name:   "  Name with spaces  ",
					Symbol: "WEIRD   ",
				},
			},
			wantModified: true,
			wantErr:      false,
			expectedName: &types.Name{
				Name:       "Name with spaces",
				Symbol:     "WEIRD",
				IsContract: true,
				Tags:       "30-Contracts",
			},
		},
		{
			// #4164: the node did not answer, so a real token must keep its token fields
			name: "Token question failed: keep token fields",
			args: args{
				name: &types.Name{
					Name:       "PieDAO BTC++",
					Symbol:     "BTC++",
					Decimals:   18,
					IsContract: true,
					IsErc20:    true,
					Tags:       "50-Tokens:ERC20",
				},
				unchecked: true,
			},
			wantModified: false,
			wantErr:      false,
			expectedName: &types.Name{
				Name:       "PieDAO BTC++",
				Symbol:     "BTC++",
				Decimals:   18,
				IsContract: true,
				IsErc20:    true,
				Tags:       "50-Tokens:ERC20",
			},
		},
		{
			// The contract answered with no token data, so the token fields go
			name: "Answered not a token: clear token fields",
			args: args{
				name: &types.Name{
					Name:       "Hifi Governor Bravo",
					IsContract: true,
					IsErc20:    true,
					Tags:       "50-Tokens:ERC20",
				},
			},
			wantModified: true,
			wantErr:      false,
			expectedName: &types.Name{
				Name:       "Hifi Governor Bravo",
				IsContract: true,
				Tags:       "30-Contracts",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotModified, err := cleanContract(tt.args.token, tt.args.name, !tt.args.unchecked)
			if (err != nil) != tt.wantErr {
				t.Errorf("cleanContract() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if gotModified != tt.wantModified {
				t.Errorf("cleanContract() = %v, want %v", gotModified, tt.wantModified)
			}
			if !reflect.DeepEqual(tt.args.name, tt.expectedName) {
				t.Errorf("cleanContract() = %+v, want %+v", tt.args.name, tt.expectedName)
			}
		})
	}
}
