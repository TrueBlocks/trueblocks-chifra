package types

import (
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
)

// BegBalOnChain is the chain's balance at the start of the statement's block when the statement is
// the first of its block: begBal carries the previous statement's ending balance and any gap is in
// the beginning-balance corrections (#4191). Without a gap it is begBal.
func (s *Statement) BegBalOnChain() *base.Wei {
	v := new(base.Wei).Add(&s.BegBal, &s.CorrectBegBalIn)
	return new(base.Wei).Sub(v, &s.CorrectBegBalOut)
}
