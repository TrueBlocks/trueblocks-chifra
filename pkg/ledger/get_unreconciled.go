package ledger

import (
	"fmt"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc/query"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/tokenfacts"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// -----------------------------------------------------------------
// getUnreconciledTransfers extracts and returns unreconciled ETH and token
// transfers from a transaction. It uses traces or logs based on the
// configuration and applies filters to determine material transfers.
//
// With withProbes (statements only), it also returns probes (#4249): an empty transfer for each
// token whose log in the transaction names the account under an event chifra doesn't read, when
// the account has no transfer of that token in the transaction. A probe claims nothing. Settling
// its block reads the token's balance before and after, so if the event moved the balance, the
// difference shows in the right block (unreadEvent) instead of as a gap at the token's next
// statement.
func (r *Reconciler) getUnreconciledTransfers(trans *types.Transaction, withProbes bool) ([]*types.Transfer, []*types.Transfer, []*types.Transfer, error) {
	var ethTransfers, tokenTransfers, probes []*types.Transfer
	if types.IsAssetOfInterest(base.FAKE_ETH_ADDRESS, r.buildFilters(r.pending)) {
		var xfr *types.Transfer
		if r.Opts.UseTraces {
			traceReq := rpc.TxTracesOf(trans, rpc.HideAttack)
			if traces, _, err := r.Connection.GetTraces(traceReq); err != nil {
				return nil, nil, nil, fmt.Errorf("reading traces: %w", err)
			} else {
				var err error
				if xfr, err = trans.TracesToTransfer(traces, r.Opts.AccountFor); err != nil {
					return nil, nil, nil, err
				}
			}
		} else {
			var err error
			if xfr, err = trans.ToTransfer(r.Opts.AccountFor); err != nil {
				return nil, nil, nil, err
			}
		}
		if xfr.IsMaterial() {
			ethTransfers = append(ethTransfers, xfr)
		}
	}

	if trans.Receipt != nil {
		r.nodeErr = nil
		logXfrs, err := trans.Receipt.ToTranfers(r.Opts.AccountFor, r.buildFilters(r.pending), r.Opts.AppFilters, r.isToken, r.isNft)
		if r.nodeErr != nil {
			// isToken or isNft couldn't get an answer: the transfers are not known (#4215)
			err, r.nodeErr = r.nodeErr, nil
			return nil, nil, nil, err
		}
		if err != nil {
			return nil, nil, nil, err
		} else {
			for _, logXfr := range logXfrs {
				logXfr.Transaction = trans
				if logXfr.IsMaterial() {
					tokenTransfers = append(tokenTransfers, logXfr)
				}
			}
		}
		if withProbes {
			var err error
			if probes, err = r.probesFor(trans, tokenTransfers); err != nil {
				return nil, nil, nil, err
			}
		}
	}

	return ethTransfers, tokenTransfers, probes, nil
}

// -----------------------------------------------------------------
// probesFor makes the transaction's probes (see getUnreconciledTransfers): one empty transfer
// for each token whose log names the account under an unread event (Receipt.UnreadAssets) and
// that the account has no transfer of in the transaction. The contract must be a token (isToken:
// it answers name, symbol or decimals), must also answer balanceOf (without a balance there is
// nothing to settle against: this rules out exchanges such as OpenSea's Wyvern, which answer name
// but keep no balances), and must not be an NFT (whose balance counts items, not amounts). Each
// contract is asked each question once per run.
func (r *Reconciler) probesFor(trans *types.Transaction, tokenTransfers []*types.Transfer) ([]*types.Transfer, error) {
	have := make(map[base.Address]bool, len(tokenTransfers))
	for _, xfr := range tokenTransfers {
		have[xfr.Asset] = true
	}
	var probes []*types.Transfer
	r.nodeErr = nil
	for _, log := range trans.Receipt.UnreadAssets(r.Opts.AccountFor, r.buildFilters(r.pending), r.Opts.AppFilters, have) {
		isToken := r.isToken(log.Address)
		if r.nodeErr != nil {
			err := r.nodeErr
			r.nodeErr = nil
			return nil, err
		}
		if !isToken {
			continue
		}
		if ok, err := r.answersBalanceOf(log.Address, log.BlockNumber); err != nil {
			return nil, err
		} else if !ok {
			continue
		}
		isNft := r.isNft(log.Address)
		if r.nodeErr != nil {
			err := r.nodeErr
			r.nodeErr = nil
			return nil, err
		}
		if isNft {
			continue
		}
		probes = append(probes, &types.Transfer{
			Log:              log,
			Transaction:      trans,
			BlockNumber:      log.BlockNumber,
			TransactionIndex: log.TransactionIndex,
			LogIndex:         log.LogIndex,
			Asset:            log.Address,
			Holder:           r.Opts.AccountFor,
			Decimals:         18,
		})
	}
	return probes, nil
}

// -----------------------------------------------------------------
// answersBalanceOf says whether the contract at addr gives the account a balance (balanceOf) at
// block bn, the block of the log that would probe it. Each contract is asked once per run, and
// a contract that gives none is never probed, without a warning: a probe is only a check. If the
// node never answered (query.NodeFailed), nothing is remembered and the error is returned (#4215).
func (r *Reconciler) answersBalanceOf(addr base.Address, bn base.Blknum) (bool, error) {
	if known, ok := r.balanceOf[addr]; ok {
		return known, nil
	}
	_, err := r.Connection.GetBalanceAtToken(addr, r.Opts.AccountFor, bn)
	if query.NodeFailed(err) {
		return false, fmt.Errorf("asking %s for a balance: %w", addr.Hex(), err)
	}
	if r.balanceOf == nil {
		r.balanceOf = make(map[base.Address]bool)
	}
	r.balanceOf[addr] = err == nil
	return err == nil, nil
}

// -----------------------------------------------------------------
// isToken says whether the contract at addr is a token (it answers name, symbol or decimals).
// Each contract is asked once per run. If the contract can't answer, the answer is no. If the
// node never answered (query.NodeFailed), nothing is remembered and r.nodeErr says why, so the
// export stops instead of leaving the token's transfers out (#4215).
func (r *Reconciler) isToken(addr base.Address) bool {
	if known, ok := r.tokens[addr]; ok {
		return known
	}
	if r.nodeErr != nil {
		return false // the transaction is given up already: don't wait on the node again
	}
	_, err := r.Connection.GetTokenState(addr, "latest")
	if query.NodeFailed(err) {
		r.nodeErr = fmt.Errorf("asking whether %s is a token: %w", addr.Hex(), err)
		return false
	}
	r.tokens[addr] = err == nil
	return r.tokens[addr]
}

// -----------------------------------------------------------------
// isNft says whether the contract at addr is a non-fungible token (rpc IsNft). Each contract is
// asked once per run. If the node never answered, nothing is remembered and r.nodeErr says why
// (#4215). An NFT from before ERC-721 is answered from the token facts without asking, since the
// chain can't tell it from a token (#4254): an nft-id contract is an NFT (its Transfer carries an
// item id, not an amount); an nft-count contract is reconciled as a token with 0 decimals (its
// amounts count items).
func (r *Reconciler) isNft(addr base.Address) bool {
	if known, ok := r.nfts[addr]; ok {
		return known
	}
	if kind := r.facts().Kind(addr); kind != tokenfacts.KindNone {
		r.nfts[addr] = kind == tokenfacts.KindNftId
		return r.nfts[addr]
	}
	if r.nodeErr != nil {
		return false // as in isToken
	}
	isNft, err := r.Connection.IsNft(addr)
	if err != nil {
		r.nodeErr = err
		return false
	}
	r.nfts[addr] = isNft
	return isNft
}

// -----------------------------------------------------------------
func (r *Reconciler) HasFilters() bool {
	return len(r.Opts.AssetFilters) > 0
}
