package exportPkg

import (
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

func TestNeighborReason(t *testing.T) {
	addr := func(s string) base.Address { return base.HexToAddress(s) }
	from := addr("0x1111111111111111111111111111111111111111")
	to := addr("0x2222222222222222222222222222222222222222")
	created := addr("0x3333333333333333333333333333333333333333")
	emitter := addr("0x4444444444444444444444444444444444444444")
	inInput := addr("0x5555555555555555555555555555555555555555")
	inTopic0 := addr("0x6666666666666666666666666666666666666666")
	inTopic2 := addr("0x7777777777777777777777777777777777777777")
	inData := addr("0x8888888888888888888888888888888888888888")
	inInputAndLog := addr("0x9999999999999999999999999999999999999999")
	nowhere := addr("0xaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")

	pad := func(a base.Address) string { return "000000000000000000000000" + a.Hex()[2:] }
	tx := &types.Transaction{
		From:  from,
		To:    to,
		Input: "0xa9059cbb" + pad(inInput) + pad(inInputAndLog),
		Receipt: &types.Receipt{
			ContractAddress: created,
			Logs: []types.Log{
				{Address: emitter, Topics: []base.Hash{base.HexToHash("0x" + pad(inTopic0))}},
				{
					Address: addr("0xbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"),
					Topics:  []base.Hash{base.HexToHash("0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef"), base.HexToHash("0x" + pad(to)), base.HexToHash("0x" + pad(inTopic2))},
					Data:    "0x" + pad(inData) + pad(inInputAndLog),
				},
			},
		},
	}

	cases := []struct {
		addr base.Address
		want string
	}{
		{from, "from"},
		{to, "to"}, // also in a log topic, but "to" is checked first
		{created, "creation"},
		{emitter, "log_0_generator"},
		{inTopic0, "log_0_topic_0"},
		{inInput, "input"},
		{inTopic2, "log_1_topic_2"},
		{inData, "log_1_data"},
		{inInputAndLog, "log_1_data"}, // the last weak match wins
		{nowhere, "trace"},
	}
	for _, c := range cases {
		if got := neighborReason(c.addr, tx); got != c.want {
			t.Errorf("%s: got %q, want %q", c.addr.Hex(), got, c.want)
		}
	}
}

func TestLabelNeighborsMadeUpTransactions(t *testing.T) {
	cases := []struct {
		bn   uint32
		txid base.Txnum
		want string
	}{
		{0, 5, "prefund"},
		{100, types.BlockReward, "miner"},
		{100, types.UncleReward, "miner"},
		{100, types.MisconfigReward, "miner"},
		{100, types.ExternalReward, "external"},
		{100, types.WithdrawalAmt, "withdrawal"},
	}
	for _, c := range cases {
		n := &types.Appearance{Address: base.HexToAddress("0x1234567890123456789012345678901234567890")}
		app := &types.Appearance{BlockNumber: c.bn, TransactionIndex: uint32(c.txid)}
		// a nil connection proves nothing is fetched for these
		if err := labelNeighbors(nil, app, []*types.Appearance{n}); err != nil {
			t.Fatal(err)
		}
		if n.Reason != c.want {
			t.Errorf("%d.%d: got %q, want %q", c.bn, c.txid, n.Reason, c.want)
		}
	}
}

func TestSummaryRole(t *testing.T) {
	for in, want := range map[string]string{
		"from": "from", "to": "to", "trace": "trace", "miner": "miner",
		"log_0_generator": "log_generator", "log_12_topic_2": "log_topic_2", "log_3_data": "log_data", "log_1_topic_0": "log_topic_0",
	} {
		if got := summaryRole(in); got != want {
			t.Errorf("%s: got %q, want %q", in, got, want)
		}
	}
}
