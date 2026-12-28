package ledger

import (
	"fmt"
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// ethItem is an ETH statement for transaction txid with the given amounts in and out.
func ethItem(node *types.AppNode[types.Transaction], in, out int64) *pendingItem {
	stmt := tbStatement(node.CurTxId(), in, out)
	stmt.Asset = base.FAKE_ETH_ADDRESS
	return &pendingItem{stmt: stmt, node: node}
}

func tokenItem(node *types.AppNode[types.Transaction], in int64) *pendingItem {
	return &pendingItem{stmt: tbStatement(node.CurTxId(), in, 0), node: node}
}

func txOrder(pb *pendingBlock) []string {
	out := make([]string, 0, len(pb.items))
	for _, it := range pb.items {
		kind := "tok"
		if it.stmt.IsEth() {
			kind = "eth"
		}
		out = append(out, fmt.Sprintf("%s@%d", kind, it.node.CurTxId()))
	}
	return out
}

// A statement made from traces lands after earlier transactions' statements and before its own
// transaction's token statements (ETH first).
func TestInsertEthItemOrder(t *testing.T) {
	n1, n2, n3 := tbNode(1), tbNode(2), tbNode(3)
	pb := &pendingBlock{items: []*pendingItem{ethItem(n1, 5, 0), tokenItem(n2, 7), tokenItem(n3, 9)}}

	insertEthItem(pb, ethItem(n2, 1, 0))
	insertEthItem(pb, ethItem(n3, 2, 0))
	got := txOrder(pb)
	want := []string{"eth@1", "eth@2", "tok@2", "eth@3", "tok@3"}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}

	pb = &pendingBlock{items: []*pendingItem{tokenItem(n1, 7)}}
	insertEthItem(pb, ethItem(n3, 1, 0))
	if got := txOrder(pb); got[1] != "eth@3" {
		t.Fatalf("a later transaction's statement goes last: got %v", got)
	}
}

// Claimed counts ETH statements only, in minus out.
func TestEthClaimed(t *testing.T) {
	n1, n2 := tbNode(1), tbNode(2)
	pb := &pendingBlock{items: []*pendingItem{ethItem(n1, 100, 30), tokenItem(n1, 999), ethItem(n2, 0, 20)}}
	if got := ethClaimed(pb); got.Cmp(base.NewWei(50)) != 0 {
		t.Fatalf("claimed %s, want 50", got.Text(10))
	}
	if got := ethClaimed(&pendingBlock{}); got.Cmp(base.NewWei(0)) != 0 {
		t.Fatalf("an empty block claims %s, want 0", got.Text(10))
	}
}

// ethItemFor finds a transaction's ETH statement and ignores its token statements.
func TestEthItemFor(t *testing.T) {
	n1, n2 := tbNode(1), tbNode(2)
	e1 := ethItem(n1, 1, 0)
	pb := &pendingBlock{items: []*pendingItem{e1, tokenItem(n2, 3)}}
	if ethItemFor(pb, n1) != e1 {
		t.Fatal("did not find transaction 1's ETH statement")
	}
	if ethItemFor(pb, n2) != nil {
		t.Fatal("transaction 2 has only a token statement")
	}
}
