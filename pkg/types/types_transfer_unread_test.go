package types

import (
	"strings"
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/topics"
)

// Tests for the events chifra reads from a receipt besides Transfer (#4249): DSToken's Mint and
// Burn are read for their amount (topics.BalanceTopics); any other event naming the account is
// returned by UnreadAssets, so that the token's balance is checked instead.

var (
	unHolder = base.HexToAddress("0x1db3439a222c519ab44bb1144fc28167b4fa6ee6")
	unOther  = base.HexToAddress("0x00000000000000000000000000000000000000bb")
	unPeth   = base.HexToAddress("0xf53ad2c6851052a81b42133467480961b2321c09")
	unPair   = base.HexToAddress("0x00000000000000000000000000000000000000cc")
	unSwap   = base.HexToHash("0xd78ad95fa46c994b6551d0da85fc275fe613ce37657fb8d5e3d130840159d822") // Swap(address,uint256,uint256,uint256,uint256,address)
)

func unWord(addr base.Address) string {
	return "000000000000000000000000" + strings.TrimPrefix(strings.ToLower(addr.Hex()), "0x")
}

func unAmount(n int64) string {
	return strings.TrimPrefix(base.NewWei(n).Text(16), "0x")
}

func unPad(hex string) string {
	return strings.Repeat("0", 64-len(hex)) + hex
}

func unLog(asset base.Address, idx base.Lognum, data string, tops ...base.Hash) Log {
	return Log{Address: asset, LogIndex: idx, BlockNumber: 4757768, TransactionIndex: 205, Topics: tops, Data: "0x" + data}
}

func addrTopic(addr base.Address) base.Hash {
	return base.HexToHash("0x" + unWord(addr))
}

func yes(base.Address) bool { return true }
func no(base.Address) bool  { return false }

// A DSToken Mint for the holder is a transfer in; a Burn is a transfer out. A Mint for someone
// else is not the holder's.
func TestDSTokenMintAndBurnAreTransfers(t *testing.T) {
	receipt := Receipt{Logs: []Log{
		unLog(unPeth, 0, unPad(unAmount(500)), topics.MintTopic, addrTopic(unHolder)),
		unLog(unPeth, 1, unPad(unAmount(200)), topics.BurnTopic, addrTopic(unHolder)),
		unLog(unPeth, 2, unPad(unAmount(900)), topics.MintTopic, addrTopic(unOther)),
	}}
	xfrs, err := receipt.ToTranfers(unHolder, nil, nil, yes, no)
	if err != nil {
		t.Fatal(err)
	}
	if len(xfrs) != 2 {
		t.Fatalf("got %d transfers, want 2", len(xfrs))
	}
	if xfrs[0].AmountIn.Cmp(base.NewWei(500)) != 0 || !xfrs[0].AmountOut.IsZero() || xfrs[0].Recipient != unHolder {
		t.Errorf("Mint: in %s out %s to %s", xfrs[0].AmountIn.Text(10), xfrs[0].AmountOut.Text(10), xfrs[0].Recipient.Hex())
	}
	if xfrs[1].AmountOut.Cmp(base.NewWei(200)) != 0 || !xfrs[1].AmountIn.IsZero() || xfrs[1].Sender != unHolder {
		t.Errorf("Burn: in %s out %s from %s", xfrs[1].AmountIn.Text(10), xfrs[1].AmountOut.Text(10), xfrs[1].Sender.Hex())
	}
}

// A Mint from a contract that isn't a token is not read.
func TestMintFromNonTokenIsNotATransfer(t *testing.T) {
	receipt := Receipt{Logs: []Log{unLog(unPeth, 0, unPad(unAmount(500)), topics.MintTopic, addrTopic(unHolder))}}
	xfrs, err := receipt.ToTranfers(unHolder, nil, nil, no, no)
	if err != nil {
		t.Fatal(err)
	}
	if len(xfrs) != 0 {
		t.Errorf("got %d transfers, want 0", len(xfrs))
	}
}

// UnreadAssets returns one log per contract whose unread event names the holder, in a topic or a
// data word; never for Transfer, Approval or ApprovalForAll, a contract in skip, or a log that
// names someone else.
func TestUnreadAssets(t *testing.T) {
	inData := base.HexToAddress("0x00000000000000000000000000000000000000dd")
	skipped := base.HexToAddress("0x00000000000000000000000000000000000000ee")
	receipt := Receipt{Logs: []Log{
		unLog(unPeth, 0, unPad(unAmount(1)), topics.ApprovalTopic, addrTopic(unHolder), addrTopic(unOther)),
		unLog(unPeth, 1, "", topics.ApprovalForAllTopic, addrTopic(unHolder), addrTopic(unOther)),
		unLog(unPeth, 2, unPad(unAmount(1)), topics.TransferTopic, addrTopic(unOther), addrTopic(unHolder)),
		unLog(unPair, 3, unPad(unAmount(1))+unPad(unAmount(2)), unSwap, addrTopic(unOther), addrTopic(unHolder)),
		unLog(unPair, 4, unPad(unAmount(1)), unSwap, addrTopic(unOther), addrTopic(unHolder)), // same contract again
		unLog(inData, 5, unPad(unAmount(7))+unWord(unHolder), unSwap),
		unLog(skipped, 6, "", unSwap, addrTopic(unHolder)),
		unLog(unOther, 7, unWord(unOther), unSwap, addrTopic(unOther)),
	}}
	got := receipt.UnreadAssets(unHolder, nil, nil, map[base.Address]bool{skipped: true})
	want := []base.Lognum{3, 5}
	if len(got) != len(want) {
		t.Fatalf("got %d logs, want %d", len(got), len(want))
	}
	for i, log := range got {
		if log.LogIndex != want[i] {
			t.Errorf("log %d: index %d, want %d", i, log.LogIndex, want[i])
		}
	}
}

// An asset filter leaves out other contracts.
func TestUnreadAssetsFiltered(t *testing.T) {
	receipt := Receipt{Logs: []Log{unLog(unPair, 0, "", unSwap, addrTopic(unHolder))}}
	if got := receipt.UnreadAssets(unHolder, []base.Address{unPeth}, nil, nil); len(got) != 0 {
		t.Errorf("got %d logs, want 0", len(got))
	}
}
