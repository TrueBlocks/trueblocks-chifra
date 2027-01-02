package ledger

import (
	"errors"
	"fmt"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// -----------------------------------------------------------------
// getTransfersInternal gathers the transactions' ETH and token transfers. With fetchBalances
// (statements), it also gathers the probes (#4249, see getUnreconciledTransfers) and the chain
// balances every transfer and probe will be settled against: the balance at its block and at the
// block before.
func (r *Reconciler) getTransfersInternal(txs []*types.Transaction, fetchBalances bool) ([]*types.Transfer, []*types.Transfer, []*types.Transfer, map[balanceOptions]*base.Wei, error) {
	var allEthTransfers []*types.Transfer
	var allTokenTransfers []*types.Transfer
	var allProbes []*types.Transfer
	balances := make(map[balanceOptions]*base.Wei)

	for _, tx := range txs {
		ethXfers, tokenXfers, probes, err := r.getUnreconciledTransfers(tx, fetchBalances)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		allProbes = append(allProbes, probes...)

		for _, xfer := range append(append(ethXfers, tokenXfers...), probes...) {
			bn := xfer.BlockNumber
			key := assetHolder{Asset: xfer.Asset, Holder: xfer.Holder}

			if containsTransfer(probes, xfer) {
				// a probe is kept apart, in allProbes; only its balances are gathered here
			} else if xfer.Asset == base.FAKE_ETH_ADDRESS {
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
						return nil, nil, nil, nil, err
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
							return nil, nil, nil, nil, err
						}
						balances[prevAhbKey] = balance
					}
				}
			}
		}
	}

	return allEthTransfers, allTokenTransfers, allProbes, balances, nil
}

// containsTransfer is true if xfer is one of xfrs (the same transfer, not an equal one).
func containsTransfer(xfrs []*types.Transfer, xfer *types.Transfer) bool {
	for _, x := range xfrs {
		if x == xfer {
			return true
		}
	}
	return false
}

// -----------------------------------------------------------------
// balanceAt is a holder's balance of an asset at a block: the account's ETH balance from the
// balances fetched for the batch if it is there (prefetchEth), otherwise asked of the node.
// A token contract that gives no balance (rpc.ErrNoBalance) is not an error: the balance is
// returned as nil, meaning unknown, and settleGroup notes balanceUnreadable on the statement
// that needed it. It is warned about once and not asked again in this run (#4240).
func (r *Reconciler) balanceAt(asset, holder base.Address, bn base.Blknum) (*base.Wei, error) {
	if asset == base.FAKE_ETH_ADDRESS && holder == r.Opts.AccountFor {
		if bal, ok := r.ethBal[bn]; ok {
			return bal, nil
		}
	}
	key := balanceOptions{Asset: asset, Holder: holder, BlockNumber: bn}
	if r.unreadable[key] {
		return nil, nil
	}
	bal, err := r.Connection.GetBalanceAtToken(asset, holder, bn)
	if errors.Is(err, rpc.ErrNoBalance) {
		if r.unreadable == nil {
			r.unreadable = make(map[balanceOptions]bool)
		}
		r.unreadable[key] = true
		logger.Warn("Token", asset.Hex(), "gives no balance for", holder.Hex(), "at block", bn, "(balanceOf failed or answered no number)")
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading the balance of %s at block %d: %w", asset.Hex(), bn, err)
	}
	return bal, nil
}
