package topics

import (
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
)

// TestTopicValues pins every computed topic to the value it must have, so a typo in a signature
// can never silently change which logs match.
func TestTopicValues(t *testing.T) {
	cases := []struct {
		name string
		got  base.Hash
		want string
	}{
		{"TransferTopic", TransferTopic, "0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef"},
		{"ApprovalTopic", ApprovalTopic, "0x8c5be1e5ebec7d5bd14f71427d1e84f3dd0314c0f7b2291e5b200ac8c7c3b925"},
		{"ApprovalForAllTopic", ApprovalForAllTopic, "0x17307eab39ab6107e8899845ad3d59bd9653f200f220920489ca2b5937696c31"},
		{"DepositTopic", DepositTopic, "0xe1fffcc4923d04b559f4d29a8bfc6cda04eb5b0d3c460751c2402c5c5cc9109c"},
		{"WithdrawalTopic", WithdrawalTopic, "0x7fcf532c15f0a6db0bd6d0e038bea71d30d808c7d98cb3bf7268a95bf5081b65"},
		{"MintTopic", MintTopic, "0x0f6798a560793a54c3bcfe86a93cde1e73087d944c0ea20544137d4121396885"},
		{"BurnTopic", BurnTopic, "0xcc16f5dbb4873280815c1ee09dbd06736cffcc184412cf7a71a0fdb75d397ca5"},
	}
	for _, c := range cases {
		if c.got != base.HexToHash(c.want) {
			t.Errorf("%s: got %s, want %s", c.name, c.got.Hex(), c.want)
		}
	}

	if ApprovalFourbyte != "0x095ea7b3" {
		t.Errorf("ApprovalFourbyte: got %s, want 0x095ea7b3", ApprovalFourbyte)
	}
}
