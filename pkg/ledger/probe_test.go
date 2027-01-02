package ledger

import (
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
)

// Probes (#4249): an empty statement for a token whose log names the account under an event chifra
// doesn't read. Settling reads the token's balance before and after the block.

func probeGroup() []*pendingItem {
	return []*pendingItem{{stmt: tbStatement(3, 0, 0), node: tbNode(3), probe: true}}
}

// The balance moved: the probe keeps the move as its ending-balance correction, says why
// (unreadEvent), and shows the money coming from the token.
func TestProbeBalanceMoved(t *testing.T) {
	r := tbReconciler()
	group := probeGroup()
	if err := r.settleGroup(tbKey(), group, tbBalances(100, 150)); err != nil {
		t.Fatal(err)
	}
	stmt := group[0].stmt
	wantWei(t, "correctEndBalIn", &stmt.CorrectEndBalIn, 50)
	if stmt.CorrectingReasons != "endBalIn,unreadEvent," {
		t.Errorf("reasons = %q", stmt.CorrectingReasons)
	}
	if stmt.Sender != tbAsset || stmt.Recipient != tbHolder {
		t.Errorf("sender %s recipient %s, want the token then the holder", stmt.Sender.Hex(), stmt.Recipient.Hex())
	}
	if !stmt.IsMaterial() || !stmt.Reconciled() {
		t.Errorf("material %v reconciled %v, want both", stmt.IsMaterial(), stmt.Reconciled())
	}
}

// Money out is shown going to the token.
func TestProbeBalanceFell(t *testing.T) {
	r := tbReconciler()
	group := probeGroup()
	if err := r.settleGroup(tbKey(), group, tbBalances(100, 40)); err != nil {
		t.Fatal(err)
	}
	stmt := group[0].stmt
	wantWei(t, "correctEndBalOut", &stmt.CorrectEndBalOut, 60)
	if stmt.CorrectingReasons != "endBalOut,unreadEvent," || stmt.Sender != tbHolder || stmt.Recipient != tbAsset {
		t.Errorf("reasons %q sender %s recipient %s", stmt.CorrectingReasons, stmt.Sender.Hex(), stmt.Recipient.Hex())
	}
}

// The balance didn't move: nothing is said, and the statement is not material (it is dropped).
func TestProbeBalanceUnchanged(t *testing.T) {
	r := tbReconciler()
	group := probeGroup()
	if err := r.settleGroup(tbKey(), group, tbBalances(100, 100)); err != nil {
		t.Fatal(err)
	}
	stmt := group[0].stmt
	if stmt.CorrectingReasons != "" || stmt.IsMaterial() {
		t.Errorf("reasons %q material %v, want none and not material", stmt.CorrectingReasons, stmt.IsMaterial())
	}
}

// A probe is dropped when its token has a statement from a transfer in the same block; a probe
// for another token stays.
func TestDropCoveredProbes(t *testing.T) {
	other := base.HexToAddress("0x00000000000000000000000000000000000000ff")
	transfer := &pendingItem{stmt: tbStatement(1, 10, 0), node: tbNode(1)}
	covered := &pendingItem{stmt: tbStatement(2, 0, 0), node: tbNode(2), probe: true}
	alone := &pendingItem{stmt: tbStatement(3, 0, 0), node: tbNode(3), probe: true}
	alone.stmt.Asset = other
	pb := &pendingBlock{items: []*pendingItem{transfer, covered, alone}}
	dropCoveredProbes(pb)
	if len(pb.items) != 2 || pb.items[0] != transfer || pb.items[1] != alone {
		t.Errorf("kept %d items, want the transfer and the other token's probe", len(pb.items))
	}
}
