package tslib

import (
	"fmt"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc"
	"github.com/ethereum/go-ethereum"
)

// FromDateToBn returns a chain-specific block number given a date string (date strings are valid JSON dates).
func FromDateToBn(chain, dateStr string) (base.Blknum, error) {
	ts, err := FromDateToTs(dateStr)
	if err != nil {
		return 0, err
	}
	return FromTsToBn(chain, ts)
}

// FromNameToBn returns the chain-specific block number (if found) given the name of a special block. The list of special blocks is per-chain.
func FromNameToBn(chain, name string) (base.Blknum, error) {
	if name == "latest" {
		conn := rpc.TempConnection(chain)
		meta, err := conn.GetMetaData(false)
		if err != nil {
			return 0, err
		}
		return meta.Latest, nil
	}

	specials, _ := GetSpecials(chain) // it's okay if it's empty
	for _, value := range specials {
		if value.Name == name {
			return value.BlockNumber, nil
		}
	}

	return base.NOPOSN, fmt.Errorf("block at %s returned an error: %w", name, ethereum.NotFound)
}

// FromTsToBn returns a chain-specific block number given a Linux timestamp: the last block at or
// before that time. Inside the timestamp file it reads the file. Past the end of the file and
// before the chain's newest block it searches the node. After the newest block it estimates,
// counting forward from the newest block.
func FromTsToBn(chain string, ts base.Timestamp) (base.Blknum, error) {
	ret, err := FromTs(chain, ts)
	if err == nil {
		return base.Blknum(ret.Bn), nil
	} else if err != ErrInTheFuture {
		return 0, err
	}

	last, err := lastRecord(chain)
	if err != nil {
		return 0, err
	}
	return nodeTsToBn(chain, ts, last)
}
