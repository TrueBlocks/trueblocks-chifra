package ledger

import (
	"sort"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// -----------------------------------------------------------------
func (r *Reconciler) GetAssets(txs []*types.Transaction) ([]*types.Name, bool, error) {
	ethTransfers, tokenTransfers, _, _, err := r.getTransfersInternal(txs, false)
	if err != nil {
		return nil, false, err
	}

	transfers := append(ethTransfers, tokenTransfers...)

	finished := false
	slice := make([]*types.Name, 0, len(transfers))
	for _, item := range transfers {
		key := newAssetHolderKey(item.Asset, r.Opts.AccountFor)
		if _, ok := r.AssetMap[key]; !ok {
			var name types.Name
			if name, ok = r.Names[item.Asset]; !ok {
				name = types.Name{
					Address:  item.Asset,
					Name:     item.Asset.Display(3, 3),
					Decimals: 18,
				}
			}
			// ETH is not a token; every other asset here moved as a token Transfer (NFTs are excluded)
			name.IsErc20 = item.Asset != base.FAKE_ETH_ADDRESS
			r.AssetMap[key] = &name
			slice = append(slice, &name)
		}
	}

	sort.Slice(slice, func(i, j int) bool {
		return slice[i].Address.LessThan(slice[j].Address)
	})

	results := make([]*types.Name, 0, len(slice))
	for _, item := range slice {
		var passes bool
		passes, finished = r.Opts.AppFilters.PassesCountFilter()
		if passes {
			results = append(results, item)
		}
		if finished {
			break
		}
	}

	return results, finished, nil
}
