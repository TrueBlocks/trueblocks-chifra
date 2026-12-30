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
	seen := make(map[base.Blknum]bool)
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
		case walk.Cache_Withdrawals:
			// One file per block, holding all of the block's withdrawals.
			if !seen[bn] {
				seen[bn] = true
				locations = append(locations, &types.WithdrawalGroup{
					BlockNumber: bn,
				})
			}
		}
	}

	return locations, nil
}
