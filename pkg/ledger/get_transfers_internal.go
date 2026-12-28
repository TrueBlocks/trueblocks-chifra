package ledger

import (
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// -----------------------------------------------------------------
func (r *Reconciler) getTransfersInternal(txs []*types.Transaction, fetchBalances bool) ([]*types.Transfer, []*types.Transfer, map[balanceOptions]*base.Wei, error) {
	var allEthTransfers []*types.Transfer
	var allTokenTransfers []*types.Transfer
	balances := make(map[balanceOptions]*base.Wei)

	for _, tx := range txs {
		ethXfers, tokenXfers, err := r.getUnreconciledTransfers(tx)
		if err != nil {
			return nil, nil, nil, err
		}

		for _, xfer := range append(ethXfers, tokenXfers...) {
			bn := xfer.BlockNumber
			key := assetHolder{Asset: xfer.Asset, Holder: xfer.Holder}

			if xfer.Asset == base.FAKE_ETH_ADDRESS {
				allEthTransfers = append(allEthTransfers, xfer)
			} else {
				allTokenTransfers = append(allTokenTransfers, xfer)
			}

			if fetchBalances {
				// Get balance for current block number if not already present
				ahbKey := balanceOptions{Asset: key.Asset, Holder: key.Holder, BlockNumber: bn}
				if _, exists := balances[ahbKey]; !exists {
					balance, err := r.balanceAt(key.Asset, key.Holder, bn)
					if err != nil {
						return nil, nil, nil, err
					}
					balances[ahbKey] = balance
				}

				// Get balance for previous block if bn > 0 and not already present
				if bn > 0 {
					prevBn := bn - 1
					prevAhbKey := balanceOptions{Asset: key.Asset, Holder: key.Holder, BlockNumber: prevBn}
					if _, exists := balances[prevAhbKey]; !exists {
						balance, err := r.balanceAt(key.Asset, key.Holder, prevBn)
						if err != nil {
							return nil, nil, nil, err
						}
						balances[prevAhbKey] = balance
					}
				}
			}
		}
	}

	return allEthTransfers, allTokenTransfers, balances, nil
}

// -----------------------------------------------------------------
// balanceAt is a holder's balance of an asset at a block: the account's ETH balance from the
// balances fetched for the batch if it is there (prefetchEth), otherwise asked of the node.
func (r *Reconciler) balanceAt(asset, holder base.Address, bn base.Blknum) (*base.Wei, error) {
	if asset == base.FAKE_ETH_ADDRESS && holder == r.Opts.AccountFor {
		if bal, ok := r.ethBal[bn]; ok {
			return bal, nil
		}
	}
	return r.Connection.GetBalanceAtToken(asset, holder, bn)
}
