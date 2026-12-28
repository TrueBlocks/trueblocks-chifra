package types

import (
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
)

type NullTest struct {
	NLogs int
	To    base.Address
}

func (s *Statement) IsNullTransfer(nLogs int, to base.Address) bool {
	lotsOfLogs := nLogs > 10
	mayBeAirdrop := s.Sender.IsZero() || s.Sender == to
	if !lotsOfLogs && !mayBeAirdrop {
		return false
	}

	// Judged on the transfer alone, from the chain's balance at the start of the block: a
	// beginning-balance correction (#4191) is neither part of the transfer nor a balance change in
	// this block.
	in, out := s.transferInOut()
	hasBalanceChange := (in.IsZero() && out.IsZero()) || !s.EndBal.Equal(s.BegBalOnChain())
	if hasBalanceChange {
		return false
	}

	logger.TestLog(true, "A possible nullTransfer")
	logger.TestLog(true, "  nLogs:            ", nLogs)
	logger.TestLog(true, "    lotsOfLogs:      -->", lotsOfLogs)
	logger.TestLog(true, "  Sender.IsZero:    ", s.Sender, s.Sender.IsZero())
	logger.TestLog(true, "  or Sender == To:  ", s.Sender == to)
	logger.TestLog(true, "    mayBeAirdrop:    -->", mayBeAirdrop)
	logger.TestLog(true, "  EndBal-BegBal:    ", s.EndBal.Cmp(s.BegBalOnChain()))
	logger.TestLog(true, "  Material:         ", !in.IsZero() || !out.IsZero())
	logger.TestLog(true, "    hasBalanceChange: -->", hasBalanceChange)
	return true
}

func (s *Statement) CorrectForNullTransfer() bool {
	logger.TestLog(true, "Correcting token transfer for a null transfer")
	amt, _ := s.transferInOut() // the incoming amount is the amount that was faked
	s.AmountOut = *base.ZeroWei
	s.AmountIn = *base.ZeroWei
	s.CorrectAmountIn = *amt
	s.CorrectAmountOut = *amt
	s.CorrectingReasons += "nullTransfer,"
	return s.Reconciled()
}

// BegBalOnChain is the chain's balance at the start of the statement's block when the statement is
// the first of its block: begBal carries the previous statement's ending balance and any gap is in
// the beginning-balance corrections (#4191). Without a gap it is begBal.
func (s *Statement) BegBalOnChain() *base.Wei {
	v := new(base.Wei).Add(&s.BegBal, &s.CorrectBegBalIn)
	return new(base.Wei).Sub(v, &s.CorrectBegBalOut)
}

// transferInOut is totalIn and totalOut without the beginning-balance corrections: what the
// statement's own transfer and corrections to it claim moved in this block.
func (s *Statement) transferInOut() (*base.Wei, *base.Wei) {
	in := new(base.Wei).Sub(s.TotalIn(), &s.CorrectBegBalIn)
	out := new(base.Wei).Sub(s.TotalOut(), &s.CorrectBegBalOut)
	return in, out
}
