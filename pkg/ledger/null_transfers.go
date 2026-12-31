package ledger

import (
	"fmt"
	"math/bits"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// A null transfer is a transfer a token contract announces (a Transfer event) that moves no
// balance: spam, fake airdrops, fake "you sent" transfers. When a token's block doesn't add up,
// findNullTransfers looks for the transfers whose amounts add up exactly to the shortfall; those
// are the null transfers (#4193).

// maxNullCandidates is the most transfers the search looks at in one group: every set of them is
// tried, and 16 is 65,536 sets. A group with more is not searched.
const maxNullCandidates = 16

// -----------------------------------------------------------------
// spamSigns says a token transfer looks like spam, from data already in hand: (a) its transaction
// has more than 10 events; (b) the sender is the zero address; (c) the sender is the contract the
// transaction called (its to); or (d) it goes out of the account in a transaction the account
// didn't send. It is used only to choose between several null-transfer matches, and is never
// written out or cached.
func (r *Reconciler) spamSigns(trans *types.Transaction, stmt *types.Statement) bool {
	if trans.Receipt != nil && len(trans.Receipt.Logs) > 10 {
		return true
	}
	if stmt.Sender.IsZero() || stmt.Sender == trans.To {
		return true
	}
	return stmt.Sender == stmt.AccountedFor && trans.From != stmt.AccountedFor
}

// -----------------------------------------------------------------
// findNullTransfers looks, in a token group that doesn't add up, for the transfers that explain
// the whole difference (what the group's statements claim moved less what the chain says moved).
// A candidate is a statement whose transfer amount isn't zero, counted + if incoming and − if
// outgoing. Every set of candidates whose amounts add up exactly to the difference is a match. The
// winner is the only match, or, if there are several, the only one made entirely of transfers with
// spam signs. Each winning transfer's amount moves from amountIn (or amountOut) to nullTransfer,
// outside the totals; nothing is added to correctingReasons. With no winner nothing changes, and
// the difference is left to the ending-balance correction. It returns how many were found.
func findNullTransfers(group []*pendingItem, difference *base.Wei) int {
	cands := make([]*pendingItem, 0, len(group))
	values := make([]*base.Wei, 0, len(group))
	spam := make([]bool, 0, len(group))
	for _, it := range group {
		if value, ok := transferValue(it.stmt); ok {
			cands = append(cands, it)
			values = append(values, value)
			spam = append(spam, it.spam)
		}
	}

	first := group[0].stmt
	logger.TestLog(true, "Null transfers:", first.Asset.Hex(), "block:", first.BlockNumber, "difference:", difference.Text(10), "candidates:", len(cands))
	if len(cands) == 0 {
		return 0
	}
	if len(cands) > maxNullCandidates {
		logger.TestLog(true, "Null transfers: not searched, more than", maxNullCandidates, "candidates")
		return 0
	}

	matches := matchingSets(values, difference)
	winner, ok := pickWinner(spam, matches)
	if !ok {
		logger.TestLog(true, "Null transfers: no single answer,", len(matches), "matching sets")
		return 0
	}

	found := 0
	for i, it := range cands {
		if winner&(1<<i) == 0 {
			continue
		}
		stmt := it.stmt
		dir := "in"
		if !stmt.AmountIn.IsZero() {
			stmt.NullTransfer = *new(base.Wei).Add(&stmt.AmountIn, base.ZeroWei)
			stmt.AmountIn = *base.NewWei(0)
		} else {
			stmt.NullTransfer = *new(base.Wei).Add(&stmt.AmountOut, base.ZeroWei)
			stmt.AmountOut = *base.NewWei(0)
			dir = "out"
		}
		found++
		logger.TestLog(true, "Null transfer:", fmt.Sprintf("%d.%d.%d", stmt.BlockNumber, stmt.TransactionIndex, stmt.LogIndex),
			dir, stmt.NullTransfer.Text(10), "spam signs:", it.spam, "of", len(matches), "matching sets")
	}
	return found
}

// -----------------------------------------------------------------
// transferValue is a token statement's transfer amount, + if incoming and − if outgoing, and
// whether it is a candidate at all: exactly one of amountIn and amountOut is non-zero. A
// self-transfer (both) moves nothing and is not a candidate.
func transferValue(stmt *types.Statement) (*base.Wei, bool) {
	in, out := !stmt.AmountIn.IsZero(), !stmt.AmountOut.IsZero()
	switch {
	case in && !out:
		return new(base.Wei).Add(&stmt.AmountIn, base.ZeroWei), true
	case out && !in:
		return new(base.Wei).Sub(base.ZeroWei, &stmt.AmountOut), true
	default:
		return nil, false
	}
}

// -----------------------------------------------------------------
// matchingSets tries every non-empty set of the values (a bitmask, bit i for values[i]) and
// returns the ones whose sum is exactly target. Each set's sum is the sum of the set without its
// lowest member plus that member, so each set costs one addition.
func matchingSets(values []*base.Wei, target *base.Wei) []uint32 {
	total := uint32(1) << len(values)
	sums := make([]*base.Wei, total)
	sums[0] = base.NewWei(0)
	matches := make([]uint32, 0)
	for set := uint32(1); set < total; set++ {
		lowest := bits.TrailingZeros32(set)
		sums[set] = new(base.Wei).Add(sums[set&(set-1)], values[lowest])
		if sums[set].Cmp(target) == 0 {
			matches = append(matches, set)
		}
	}
	return matches
}

// -----------------------------------------------------------------
// pickWinner chooses among the matching sets: the only one, or, if there are several, the only
// one whose every member has spam signs. Otherwise there is no winner.
func pickWinner(spam []bool, matches []uint32) (uint32, bool) {
	if len(matches) == 1 {
		return matches[0], true
	}
	allSpam := make([]uint32, 0)
	for _, set := range matches {
		every := true
		for i := range spam {
			if set&(1<<i) != 0 && !spam[i] {
				every = false
				break
			}
		}
		if every {
			allSpam = append(allSpam, set)
		}
	}
	if len(allSpam) == 1 {
		return allSpam[0], true
	}
	return 0, false
}
