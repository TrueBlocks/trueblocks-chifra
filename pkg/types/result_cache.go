package types

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/ethereum/go-ethereum/crypto"
)

// ArgsHash is the part of a Result's cache file name that tells calls to one function apart by
// their arguments (#4216): the first 8 bytes of the keccak256 of the encoded arguments, as 16 hex
// characters. A call with no arguments hashes the empty input, so every result name carries one.
func ArgsHash(encodedArguments string) string {
	hash := crypto.Keccak256(base.Hex2Bytes(strings.TrimPrefix(encodedArguments, "0x")))
	return base.Bytes2Hex(hash[:8])
}

// LegacyResultLocator names a result file the way versions before #4216 did: contract, selector
// and block, without the arguments' hash. Such a file may hold another call's answer, so it is
// never read, only removed (on a cache miss and by --decache).
type LegacyResultLocator struct {
	Address     base.Address
	Encoding    string
	BlockNumber base.Blknum
}

func (l *LegacyResultLocator) CacheLocations() (string, string, string) {
	paddedId := fmt.Sprintf("%s-%s-%09d", l.Address.Hex()[2:], l.Encoding[2:], l.BlockNumber)
	parts := []string{paddedId[:2], paddedId[2:4], paddedId[4:6]}
	directory := filepath.Join("results", filepath.Join(parts...))
	return directory, paddedId, "bin"
}
