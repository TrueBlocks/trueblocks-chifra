package ledger

import (
	"fmt"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc/query"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// -----------------------------------------------------------------
// getUnreconciledTransfers extracts and returns unreconciled ETH and token
// transfers from a transaction. It uses traces or logs based on the
// configuration and applies filters to determine material transfers.
func (r *Reconciler) getUnreconciledTransfers(trans *types.Transaction) ([]*types.Transfer, []*types.Transfer, error) {
	var ethTransfers, tokenTransfers []*types.Transfer
	if types.IsAssetOfInterest(base.FAKE_ETH_ADDRESS, r.buildFilters(r.pending)) {
		var xfr *types.Transfer
		if r.Opts.UseTraces {
			traceReq := rpc.TxTracesOf(trans, rpc.HideAttack)
			if traces, _, err := r.Connection.GetTraces(traceReq); err != nil {
				return nil, nil, fmt.Errorf("reading traces: %w", err)
			} else {
				var err error
				if xfr, err = trans.TracesToTransfer(traces, r.Opts.AccountFor); err != nil {
					return nil, nil, err
				}
			}
		} else {
			var err error
			if xfr, err = trans.ToTransfer(r.Opts.AccountFor); err != nil {
				return nil, nil, err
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
			return nil, nil, err
		}
		if err != nil {
			return nil, nil, err
		} else {
			for _, logXfr := range logXfrs {
				logXfr.Transaction = trans
				if logXfr.IsMaterial() {
					tokenTransfers = append(tokenTransfers, logXfr)
				}
			}
		}
	}

	return ethTransfers, tokenTransfers, nil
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
// (#4215).
func (r *Reconciler) isNft(addr base.Address) bool {
	if known, ok := r.nfts[addr]; ok {
		return known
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
