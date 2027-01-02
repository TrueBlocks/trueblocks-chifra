package types

import (
	"slices"
	"strconv"
	"strings"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/topics"
)

// ------------------------------------------------------------------------------------------
func (trans *Transaction) ToTransfer(holder base.Address) (*Transfer, error) {
	to := trans.To
	if trans.To.IsZero() && trans.Receipt != nil && !trans.Receipt.ContractAddress.IsZero() {
		to = trans.Receipt.ContractAddress
	}

	xfr := &Transfer{
		Transaction:      trans,
		Log:              nil,
		BlockNumber:      trans.BlockNumber,
		TransactionIndex: trans.TransactionIndex,
		LogIndex:         0,
		Recipient:        to,
		Sender:           trans.From,
		Holder:           holder,
		Asset:            base.FAKE_ETH_ADDRESS,
		Decimals:         18,
	}

	isSender, isRecipient := xfr.Sender == holder, xfr.Recipient == holder
	if isSender {
		gasUsed := new(base.Wei)
		if trans.Receipt != nil {
			gasUsed.SetUint64(uint64(trans.Receipt.GasUsed))
		}
		gasPrice := new(base.Wei).SetUint64(uint64(trans.GasPrice))
		gasOut := new(base.Wei).Mul(gasUsed, gasPrice)
		// A failed transaction sends nothing; only its gas is spent.
		if !trans.IsError {
			xfr.AmountOut = trans.Value
		}
		xfr.GasOut = *gasOut

		// The blob fee (blob transactions only, post Dencun) is paid by the sender like gas.
		blobGasUsed, blobGasPrice := new(base.Wei), new(base.Wei)
		if trans.Receipt != nil {
			blobGasUsed.SetUint64(uint64(trans.Receipt.BlobGasUsed))
			blobGasPrice.SetUint64(uint64(trans.Receipt.BlobGasPrice))
		}
		xfr.BlobGasOut = *new(base.Wei).Mul(blobGasUsed, blobGasPrice)
	}

	if isRecipient {
		if xfr.BlockNumber == 0 {
			xfr.PrefundIn = trans.Value
		} else {
			if trans.Rewards != nil {
				xfr.MinerBaseRewardIn = trans.Rewards.Block
				xfr.MinerNephewRewardIn = trans.Rewards.Nephew
				xfr.MinerTxFeeIn = trans.Rewards.TxFee
				xfr.MinerUncleRewardIn = trans.Rewards.Uncle
			} else if trans.From == base.WithdrawalSender {
				xfr.WithdrawalIn = trans.Value
			} else if !trans.IsError {
				// A failed transaction delivers nothing.
				xfr.AmountIn = trans.Value
			}
		}
	}

	return xfr, nil
}

// ------------------------------------------------------------------------------------------
func (trans *Transaction) TracesToTransfer(traces []Trace, holder base.Address) (*Transfer, error) {
	if xfr, err := trans.ToTransfer(holder); err != nil {
		return nil, err

	} else {
		failed := failedCalls(traces)
		wasModified := false
		for i, trace := range traces {
			// skip over the first trace, we've already gotten its values from the transaction; skip
			// any call that failed or sits under one that failed, since none of its ETH moved
			if i > 0 && !wasUndone(trace.TraceAddress, failed) {
				if modified, err := trace.updateTransfer(xfr); err != nil {
					return nil, err
				} else {
					wasModified = wasModified || modified
					// logger.TestLog(modified, fmt.Sprintf("tx: %d.%d trace: %d of %d modifed transfer", trans.BlockNumber, trans.TransactionIndex, i, len(traces)))
				}
			}
		}
		return xfr, nil
	}
}

// ------------------------------------------------------------------------------------------
// failedCalls returns the trace addresses of the calls that failed. When a call fails, every call
// it made is undone with it, even though those traces carry no error of their own.
func failedCalls(traces []Trace) map[string]bool {
	failed := make(map[string]bool)
	for _, t := range traces {
		if len(t.Error) > 0 {
			failed[traceKey(t.TraceAddress)] = true
		}
	}
	return failed
}

// wasUndone is true if the call at addr failed or was made, at any depth, by a call that failed.
func wasUndone(addr []uint64, failed map[string]bool) bool {
	if len(failed) == 0 {
		return false
	}
	for n := 0; n <= len(addr); n++ {
		if failed[traceKey(addr[:n])] {
			return true
		}
	}
	return false
}

// traceKey turns a trace address such as [1 0 2] into a map key.
func traceKey(addr []uint64) string {
	var b strings.Builder
	for _, v := range addr {
		b.WriteString(strconv.FormatUint(v, 10))
		b.WriteByte('.')
	}
	return b.String()
}

// ------------------------------------------------------------------------------------------
func (t *Trace) updateTransfer(xfr *Transfer) (bool, error) {
	modified := false

	// delegate calls are not included in the transaction's gas cost, so we skip them
	if t.Action.CallType == "delegatecall" && t.Action.To != xfr.Holder {
		return modified, nil
	}

	plusEq := func(a1, a2 *base.Wei) base.Wei {
		return *a1.Add(a1, a2)
	}

	// Do not collapse, more than one of these can be true at the same time
	if t.Action.From == xfr.Holder {
		xfr.InternalOut = plusEq(&xfr.InternalOut, &t.Action.Value)
		xfr.Sender = t.Action.From
		if t.Action.To.IsZero() {
			if t.Result != nil {
				xfr.Recipient = t.Result.Address
			}
		} else {
			xfr.Recipient = t.Action.To
		}
		modified = true
	}

	if t.Action.To == xfr.Holder {
		xfr.InternalIn = plusEq(&xfr.InternalIn, &t.Action.Value)
		xfr.Sender = t.Action.From
		xfr.Recipient = t.Action.To
		modified = true
	}

	if t.Action.SelfDestructed == xfr.Holder {
		xfr.SelfDestructOut = plusEq(&xfr.SelfDestructOut, &t.Action.Balance)
		xfr.Sender = t.Action.SelfDestructed
		if xfr.Sender.IsZero() {
			xfr.Sender = t.Action.Address
		}
		xfr.Recipient = t.Action.RefundAddress
		modified = true
	}

	if t.Action.RefundAddress == xfr.Holder {
		xfr.SelfDestructIn = plusEq(&xfr.SelfDestructIn, &t.Action.Balance)
		xfr.Sender = t.Action.SelfDestructed
		if xfr.Sender.IsZero() {
			xfr.Sender = t.Action.Address
		}
		xfr.Recipient = t.Action.RefundAddress
		modified = true
	}

	if t.Action.Address == xfr.Holder && !t.Action.RefundAddress.IsZero() {
		xfr.SelfDestructOut = plusEq(&xfr.SelfDestructOut, &t.Action.Balance)
		xfr.Sender = t.Action.Address
		xfr.Recipient = t.Action.RefundAddress
		modified = true
	}

	if t.Result != nil {
		if t.Result.Address == xfr.Holder {
			xfr.InternalIn = plusEq(&xfr.InternalIn, &t.Action.Value)
			xfr.Sender = t.Action.From
			xfr.Recipient = t.Result.Address
			modified = true
		}
	}

	return modified, nil
}

// ------------------------------------------------------------------------------------------
// ToTranfers returns the holder's token transfers in the receipt's logs, in log order: every
// Transfer, and every event in topics.BalanceTopics (such as WETH's Deposit and Withdrawal, or
// DSToken's Mint and Burn) that
// passes its checks. isToken says whether a contract is a token; it is asked only about the
// contracts of such events. isNft says whether a contract is a non-fungible token; it is asked
// about the contract of every Transfer that names the holder, and an NFT's Transfers are skipped.
func (s *Receipt) ToTranfers(holder base.Address, assetFilters []base.Address, appFilter *AppearanceFilter, isToken, isNft func(base.Address) bool) ([]*Transfer, error) {
	xfrs := make([]*Transfer, 0, 20)

	for _, log := range s.Logs {
		if len(log.Topics) > 0 {
			isTransfer := log.Topics[0] == topics.TransferTopic
			in, isBalanceEvent := topics.BalanceTopics[log.Topics[0]]
			isOfIterest := IsAssetOfInterest(log.Address, assetFilters)
			passesFilter := appFilter.PassesLogFilter(&log, []base.Address{holder})
			if isBalanceEvent && isOfIterest && passesFilter {
				if xfr := log.balanceEventToTransfer(holder, in, s.Logs, isToken); xfr != nil {
					xfrs = append(xfrs, xfr)
				}
			} else if isTransfer && isOfIterest && passesFilter {
				if xfr, err := log.toTransfer(holder, isNft); err != nil {
					return nil, err

				} else if xfr == nil {
					continue

				} else {
					xfrs = append(xfrs, xfr)
				}
			}
		}
	}

	return xfrs, nil
}

// ------------------------------------------------------------------------------------------
// balanceEventToTransfer turns an event from topics.BalanceTopics into a transfer for the holder,
// or returns nil if the event does not count: it names someone else, it does not have the shape
// (one indexed address and a 32-byte amount), the same contract logs a Transfer to or from 0x0
// for the holder in this transaction (counting both would count it twice), or the contract is
// not a token. in says whether the amount comes in to the named address or goes out of it.
func (log *Log) balanceEventToTransfer(holder base.Address, in bool, logs []Log, isToken func(base.Address) bool) *Transfer {
	if len(log.Topics) != 2 || len(strings.TrimPrefix(log.Data, "0x")) != 64 {
		return nil
	}
	if base.HexToAddress(log.Topics[1].Hex()) != holder {
		return nil
	}
	if mintsOrBurns(logs, log.Address, holder, in) {
		return nil
	}
	if isToken != nil && !isToken(log.Address) {
		return nil
	}

	amount := base.HexToWei(log.Data)
	xfr := &Transfer{
		Log:              log,
		BlockNumber:      log.BlockNumber,
		TransactionIndex: log.TransactionIndex,
		LogIndex:         log.LogIndex,
		Asset:            log.Address,
		Holder:           holder,
		Decimals:         18,
	}
	if in {
		xfr.Sender, xfr.Recipient = log.Address, holder
		xfr.AmountIn = *amount
	} else {
		xfr.Sender, xfr.Recipient = holder, log.Address
		xfr.AmountOut = *amount
	}
	return xfr
}

// UnreadAssets returns, in log order, one log for each contract whose logs in the receipt name the
// holder under an event ToTranfers does not read (#4249): any event but Transfer, Approval and
// ApprovalForAll, naming the holder in one of its topics or in a 32-byte word of its data. A contract in skip
// (one the holder already has a transfer with in this transaction) is left out, as is one not
// asked for (assetFilters, appFilter). Nothing is asked of the node here: the caller decides
// whether the contract is a token, and the chain's balance, not the event, says what moved.
func (s *Receipt) UnreadAssets(holder base.Address, assetFilters []base.Address, appFilter *AppearanceFilter, skip map[base.Address]bool) []*Log {
	ret := make([]*Log, 0)
	seen := make(map[base.Address]bool)
	for i := range s.Logs {
		log := &s.Logs[i]
		if len(log.Topics) > 0 {
			switch log.Topics[0] {
			case topics.TransferTopic, topics.ApprovalTopic, topics.ApprovalForAllTopic:
				continue
			}
		}
		if skip[log.Address] || seen[log.Address] || !log.Names(holder) {
			continue
		}
		if !IsAssetOfInterest(log.Address, assetFilters) || !appFilter.PassesLogFilter(log, []base.Address{holder}) {
			continue
		}
		seen[log.Address] = true
		ret = append(ret, log)
	}
	return ret
}

// Names is true if the log holds addr in one of its indexed topics (after the event's signature)
// or in a 32-byte word of its data, where an address is stored right-aligned after 12 zero bytes.
func (log *Log) Names(addr base.Address) bool {
	for i := 1; i < len(log.Topics); i++ {
		if base.HexToAddress(log.Topics[i].Hex()) == addr {
			return true
		}
	}
	want := "000000000000000000000000" + strings.TrimPrefix(strings.ToLower(addr.Hex()), "0x")
	data := strings.ToLower(strings.TrimPrefix(log.Data, "0x"))
	for i := 0; i+64 <= len(data); i += 64 {
		if data[i:i+64] == want {
			return true
		}
	}
	return false
}

// mintsOrBurns is true if, among logs, the contract at asset logs a Transfer from 0x0 to holder
// (in) or from holder to 0x0 (out).
func mintsOrBurns(logs []Log, asset, holder base.Address, in bool) bool {
	for i := range logs {
		l := &logs[i]
		if l.Address != asset || len(l.Topics) != 3 || l.Topics[0] != topics.TransferTopic {
			continue
		}
		from := base.HexToAddress(l.Topics[1].Hex())
		to := base.HexToAddress(l.Topics[2].Hex())
		if (in && from.IsZero() && to == holder) || (!in && from == holder && to.IsZero()) {
			return true
		}
	}
	return false
}

// ------------------------------------------------------------------------------------------
// toTransfer turns a Transfer log into a transfer for the holder, or returns nil if it names
// someone else or moves an NFT: either the ERC-721 layout (the token id indexed, four topics) or
// a contract isNft says is non-fungible. Early NFTs (CryptoKitties, Blockchain Cuties) log their
// Transfers in the ERC-20 layout, so only asking the contract tells them apart; otherwise their
// token ids would be read as amounts.
func (log *Log) toTransfer(holder base.Address, isNft func(base.Address) bool) (*Transfer, error) {
	if normalized, err := NormalizeKnownLogs(log); err != nil {
		return nil, err

	} else if normalized.IsNFT() {
		return nil, nil

	} else {
		sender := base.HexToAddress(normalized.Topics[1].Hex())
		recipient := base.HexToAddress(normalized.Topics[2].Hex())
		isSender, isRecipient := holder == sender, holder == recipient
		if !isSender && !isRecipient {
			return nil, nil
		}
		if isNft != nil && isNft(normalized.Address) {
			return nil, nil
		}

		var amountIn, amountOut base.Wei
		amount, _ := new(base.Wei).SetString(strings.ReplaceAll(normalized.Data, "0x", ""), 16)
		if amount == nil {
			amount = base.ZeroWei
		}

		// can be both
		if isSender {
			amountOut = *amount
		}

		// can be both
		if isRecipient {
			amountIn = *amount
		}

		xfr := &Transfer{
			Log:              normalized,
			BlockNumber:      normalized.BlockNumber,
			TransactionIndex: normalized.TransactionIndex,
			LogIndex:         normalized.LogIndex,
			Sender:           sender,
			Recipient:        recipient,
			Asset:            normalized.Address,
			Holder:           holder,
			AmountIn:         amountIn,
			AmountOut:        amountOut,
			Decimals:         18,
		}
		return xfr, nil
	}
}

// ------------------------------------------------------------------------------------------
func IsAssetOfInterest(needle base.Address, filters []base.Address) bool {
	if len(filters) == 0 {
		return true
	}
	return slices.ContainsFunc(filters, func(asset base.Address) bool {
		return asset.Hex() == needle.Hex()
	})
}
