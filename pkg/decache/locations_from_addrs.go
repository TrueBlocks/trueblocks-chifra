package decache

import (
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/cache"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/identifiers"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// LocationsFromAddressAndEncodings returns, for each block, the cache file of one contract call
// (its name carries a hash of the call's arguments) and the file an older version may have
// written for it without that hash (#4216).
func LocationsFromAddressAndEncodings(conn *rpc.Connection, address base.Address, encoding, encodedArguments string, ids []identifiers.Identifier) ([]cache.Locator, error) {
	locations := make([]cache.Locator, 0)
	for _, br := range ids {
		blockNums, err := br.ResolveBlocks(conn.Chain)
		if err != nil {
			return nil, err
		}
		for _, bn := range blockNums {
			// walk.Cache_Results
			locations = append(locations, &types.Result{
				BlockNumber:      bn,
				Encoding:         encoding,
				EncodedArguments: encodedArguments,
				Address:          address,
			})
			locations = append(locations, &types.LegacyResultLocator{
				BlockNumber: bn,
				Encoding:    encoding,
				Address:     address,
			})
		}
	}
	return locations, nil
}
