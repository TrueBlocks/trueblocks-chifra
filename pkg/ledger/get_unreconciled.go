package ledger

import (
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc"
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
				return nil, nil, err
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
		if logXfrs, err := trans.Receipt.ToTranfers(r.Opts.AccountFor, r.buildFilters(r.pending), r.Opts.AppFilters, r.isToken, r.isNft); err != nil {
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
// Each contract is asked once per run. If the question cannot be answered, the answer is no.
func (r *Reconciler) isToken(addr base.Address) bool {
	if known, ok := r.tokens[addr]; ok {
		return known
	}
	_, err := r.Connection.GetTokenState(addr, "latest")
	r.tokens[addr] = err == nil
	return r.tokens[addr]
}

// -----------------------------------------------------------------
// isNft says whether the contract at addr is a non-fungible token (rpc IsNft). Each contract is
// asked once per run.
func (r *Reconciler) isNft(addr base.Address) bool {
	if known, ok := r.nfts[addr]; ok {
		return known
	}
	r.nfts[addr] = r.Connection.IsNft(addr)
	return r.nfts[addr]
}

// -----------------------------------------------------------------
func (r *Reconciler) HasFilters() bool {
	return len(r.Opts.AssetFilters) > 0
}
