package names

import (
	"strconv"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// WrittenDecimals is the decimals field as names.tab holds it: empty when the decimals aren't
// known, else the number, 0 included (#4254).
func WrittenDecimals(name *types.Name) string {
	if name.Decimals > 0 || name.DecimalsSet {
		return strconv.FormatUint(name.Decimals, 10)
	}
	return ""
}
