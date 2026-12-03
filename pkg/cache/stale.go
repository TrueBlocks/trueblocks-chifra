package cache

import (
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/version"
)

// Staler is implemented by types whose class definition carries a stale_before rule. StaleBefore
// returns the rule's version and fork name, and the block of the copy being read.
type Staler interface {
	StaleBefore() (string, string, base.Blknum)
}

// isStale reports whether a saved copy must be thrown away: the value has a stale rule, the copy
// was written by a version older than the rule's version, and its block is at or after the
// rule's fork on this chain. A chain with no entry for the fork gives block zero, so every old
// copy on that chain is stale (safe: it is fetched again).
func isStale(chain string, fileVersion uint64, value any) bool {
	staler, ok := value.(Staler)
	if !ok {
		return false
	}
	vers, fork, blockNumber := staler.StaleBefore()
	staleBefore := version.NewVersion(vers)
	if fileVersion >= staleBefore.Uint64() {
		return false
	}
	return blockNumber >= base.KnownBlock(chain, fork)
}
