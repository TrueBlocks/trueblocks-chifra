package decache

import (
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/cache"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/walk"
)

func LocationsFromAddressAndAppearances(address base.Address, apps []types.Appearance, cT walk.CacheType) ([]cache.Locator, error) {
	_ = address
	locations := make([]cache.Locator, 0)
	seen := make(map[base.Blknum]bool) // one payouts file per block
	for _, app := range apps {
		bn := base.Blknum(app.BlockNumber)
		txid := base.Txnum(app.TransactionIndex)
		switch cT {
		case walk.Cache_Transactions:
			locations = append(locations, &types.Transaction{
				BlockNumber:      bn,
				TransactionIndex: txid,
			})
		case walk.Cache_Traces:
			locations = append(locations, &types.TraceGroup{
				BlockNumber:      bn,
				TransactionIndex: txid,
			})
		case walk.Cache_Payouts:
			if !seen[bn] {
				seen[bn] = true
				locations = append(locations, &types.Payouts{
					BlockNumber: bn,
				})
			}
		}
	}

	return locations, nil
}
