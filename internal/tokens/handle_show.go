package tokensPkg

import (
	"errors"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/output"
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

					if balance, err := opts.Conn.GetBalanceAtToken(tokenAddr, holder, bn); balance == nil {
						errorChan <- err
					} else {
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
						}
						modelChan <- s
					}
				}
			}
		}
	}

	extraOpts := map[string]any{
		"parts":     []string{"all_held"},
		"loadNames": true,
	}

	return output.StreamMany(rCtx, fetchData, opts.Globals.OutputOptsWithExtra(extraOpts))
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
