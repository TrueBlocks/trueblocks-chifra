package tokensPkg

import (
	"errors"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/output"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/tslib"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
	"github.com/ethereum/go-ethereum"
)

func (opts *TokensOptions) HandleShow(rCtx *output.RenderCtx) error {
	chain := opts.Globals.Chain

	var singleAddr base.Address
	var addrRange []string

	if opts.ByAcct {
		singleAddr = base.HexToAddress(opts.Addrs[len(opts.Addrs)-1]) // by_acct case. Last address is for balance, all others are token addresses.
		addrRange = uniqueAddrs(opts.Addrs[:len(opts.Addrs)-1])
	} else {
		singleAddr = base.HexToAddress(opts.Addrs[0]) // normal case. First address is token, the rest are addresses for balances.
		addrRange = uniqueAddrs(opts.Addrs[1:])       // a token may hold itself, so it may appear here once
	}

	extraOpts := map[string]any{
		"parts":     []string{"all_held"},
		"loadNames": true,
	}
	outputOpts := opts.Globals.OutputOptsWithExtra(extraOpts) // loads the names into extraOpts

	// each token's name, symbol and decimals, looked up once per run (#4240)
	described := make(map[base.Address]*types.Token)
	describe := func(tokenAddr base.Address) (*types.Token, error) {
		if desc, ok := described[tokenAddr]; ok {
			return desc, nil
		}
		desc, err := describeToken(opts.Conn, extraOpts, tokenAddr)
		if err != nil {
			return nil, err
		}
		described[tokenAddr] = desc
		return desc, nil
	}

	fetchData := func(modelChan chan types.Modeler, errorChan chan error) {
		for _, address := range addrRange {
			currentBn := base.Blknum(0)
			currentTs := base.Timestamp(0)
			for _, br := range opts.BlockIds {
				blockNums, err := br.ResolveBlocks(chain)
				if err != nil {
					errorChan <- err
					if errors.Is(err, ethereum.NotFound) {
						continue
					}
					rCtx.Cancel()
					return
				}

				for _, bn := range blockNums {
					tokenAddr := singleAddr
					holder := base.HexToAddress(address)
					if opts.ByAcct {
						tokenAddr = base.HexToAddress(address)
						holder = singleAddr
					}

					balance, err := opts.Conn.GetBalanceAtToken(tokenAddr, holder, bn)
					if errors.Is(err, rpc.ErrNoBalance) {
						// the balance is unknown, not zero: no row (#4240)
						logger.Warn("Token", tokenAddr.Hex(), "gives no balance for", holder.Hex(), "at block", bn, "(balanceOf failed or answered no number)")
						continue
					} else if err != nil || balance == nil {
						errorChan <- err
						continue
					}
					desc, err := describe(tokenAddr)
					if err != nil {
						errorChan <- err
						continue
					}
					if opts.Globals.Verbose {
						if bn == 0 || bn != currentBn {
							currentTs, _ = tslib.FromBnToTs(chain, bn)
						}
						currentBn = bn
					}
					s := &types.Token{
						Holder:      holder,
						Address:     tokenAddr,
						Balance:     *balance,
						BlockNumber: bn,
						Timestamp:   currentTs,
						TokenType:   types.TokenErc20,
						Name:        desc.Name,
						Symbol:      desc.Symbol,
						Decimals:    desc.Decimals,
					}
					modelChan <- s
				}
			}
		}
	}

	return output.StreamMany(rCtx, fetchData, outputOpts)
}

// describeToken is a token's name, symbol and decimals: from the names database, and from the
// chain (at the latest block) for whatever the names database lacks. A contract that answers none
// of them gets none: decimals 0 and an empty symbol, never a made-up 18 or address prefix. A node
// error is returned (#4240).
func describeToken(conn *rpc.Connection, extraOpts map[string]any, tokenAddr base.Address) (*types.Token, error) {
	desc := &types.Token{Address: tokenAddr}
	if name, found := types.NameOf(extraOpts, tokenAddr); found {
		desc.Name, desc.Symbol, desc.Decimals = name.Name, name.Symbol, name.Decimals
	}
	if desc.Symbol != "" && desc.Decimals != 0 {
		return desc, nil
	}
	state, err := conn.GetTokenState(tokenAddr, "latest")
	if errors.Is(err, rpc.ErrNotAToken) {
		return desc, nil
	} else if err != nil {
		return nil, err
	}
	if desc.Name == "" {
		desc.Name = state.Name
	}
	if desc.Symbol == "" {
		desc.Symbol = state.Symbol
	}
	if desc.Decimals == 0 {
		desc.Decimals = state.Decimals
	}
	return desc, nil
}

// uniqueAddrs returns the addresses with repeats removed, keeping the first of each in order.
// Nothing upstream removes repeats (command line, API or SDK), and a repeated holder or token
// would only print the same row twice.
func uniqueAddrs(addrs []string) []string {
	out := make([]string, 0, len(addrs))
	seen := make(map[base.Address]bool, len(addrs))
	for _, addr := range addrs {
		a := base.HexToAddress(addr)
		if !seen[a] {
			seen[a] = true
			out = append(out, addr)
		}
	}
	return out
}
