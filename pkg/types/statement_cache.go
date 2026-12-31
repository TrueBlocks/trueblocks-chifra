package types

import (
	"fmt"
	"path/filepath"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
)

// LegacyStatementLocator names a statement file the way versions before #4194 did: one file per
// holder, asset and transaction (asset 0x0 meaning every asset). Statements are now cached one
// file per holder and block, so such a file is never read, only removed (on a cache miss and by
// --decache).
type LegacyStatementLocator struct {
	Holder           base.Address
	Asset            base.Address
	BlockNumber      base.Blknum
	TransactionIndex base.Txnum
}

func (l *LegacyStatementLocator) CacheLocations() (string, string, string) {
	paddedId := fmt.Sprintf("%s-%s-%09d-%05d", l.Holder.Hex()[2:], l.Asset.Hex()[2:], l.BlockNumber, l.TransactionIndex)
	parts := []string{paddedId[:2], paddedId[2:4], paddedId[4:6]}
	directory := filepath.Join("statements", filepath.Join(parts...))
	return directory, paddedId, "bin"
}
