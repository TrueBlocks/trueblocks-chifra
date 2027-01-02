package ledger

import (
	"errors"
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// These tests run trial balances entirely in memory: the chain balances come from the balances
// map, and the asset is DAI, which is priced as a stable coin without asking the node.

var (
	tbHolder = base.HexToAddress("0x00000000000000000000000000000000000000aa")
	tbAsset  = base.HexToAddress("0x6b175474e89094c44da98b954eedeac495271d0f") // DAI
)

const tbBlock = base.Blknum(1000)

func tbReconciler() *Reconciler {
	noChain := errors.New("no chain in this test")
	return &Reconciler{
		Opts:    &ReconcilerOptions{AccountFor: tbHolder},
		Running: make(map[assetHolder]runningBalance),
		balanceReader: func(base.Address, base.Address, base.Blknum) (*base.Wei, error) {
			return nil, noChain
		},
		logsReader: func(base.Blknum) ([]types.Log, error) { return nil, noChain },
		keptNotes:  &[]string{},
	}
}

// tbNode is a transaction alone in its list (there is no next node).
func tbNode(txid base.Txnum) *types.AppNode[types.Transaction] {
	trans := &types.Transaction{BlockNumber: tbBlock, TransactionIndex: txid}
	app := &types.NodeAppearance{BlockNumber: tbBlock, TransactionIndex: txid}
	return types.NewAppNode(app, trans)
}

// tbBalances gives the chain's balance at the end of the block before and of the block itself.
func tbBalances(before, after int64) map[balanceOptions]*base.Wei {
	return map[balanceOptions]*base.Wei{
		{Asset: tbAsset, Holder: tbHolder, BlockNumber: tbBlock - 1}: base.NewWei(before),
		{Asset: tbAsset, Holder: tbHolder, BlockNumber: tbBlock}:     base.NewWei(after),
	}
}

func tbStatement(txid base.Txnum, in, out int64) *types.Statement {
	return &types.Statement{
		Asset:            tbAsset,
		AccountedFor:     tbHolder,
		Holder:           tbHolder,
		BlockNumber:      tbBlock,
		TransactionIndex: txid,
		Decimals:         18,
		AmountIn:         *base.NewWei(in),
		AmountOut:        *base.NewWei(out),
	}
}

func tbKey() assetHolder {
	return newAssetHolderKey(tbAsset, tbHolder)
}

func wantWei(t *testing.T, what string, got *base.Wei, want int64) {
	t.Helper()
	if got.Cmp(base.NewWei(want)) != 0 {
		t.Errorf("%s = %s, want %d", what, got.Text(10), want)
	}
}


func tbGroup(stmts ...*types.Statement) []*pendingItem {
	group := make([]*pendingItem, 0, len(stmts))
	for _, s := range stmts {
		group = append(group, &pendingItem{stmt: s, node: tbNode(s.TransactionIndex)})
	}
	return group
}

func wantReasons(t *testing.T, what string, stmt *types.Statement, want string) {
	t.Helper()
	if stmt.CorrectingReasons != want {
		t.Errorf("%s correctingReasons = %q, want %q", what, stmt.CorrectingReasons, want)
	}
}

// The asset's first statement in this run starts at the chain's balance, wherever it sits among
// the transaction's other transfers. (Before #4192 a token that was not the transaction's first
// transfer took its beginning balance from a running balance that did not exist yet: zero.)
func TestFirstStatementStartsAtChain(t *testing.T) {
	r := tbReconciler()
	stmt := tbStatement(70, 85, 0) // the chain had 5243 before the block and 5328 after
	if err := r.settleGroup(tbKey(), tbGroup(stmt), tbBalances(5243, 5328)); err != nil {
		t.Fatal(err)
	}
	wantWei(t, "begBal", &stmt.BegBal, 5243)
	wantWei(t, "endBal", &stmt.EndBal, 5328)
	wantReasons(t, "stmt", stmt, "")
	if !stmt.Reconciled() {
		t.Error("expected reconciled")
	}
	running := r.Running[tbKey()]
	wantWei(t, "running balance", &running.amt, 5328)
}

// Several statements in one block chain from one to the next, and only the last ends at the
// chain's balance.
func TestGroupChainsBalances(t *testing.T) {
	r := tbReconciler()
	a := tbStatement(1, 100, 0)
	b := tbStatement(2, 0, 30)
	c := tbStatement(3, 50, 0)
	if err := r.settleGroup(tbKey(), tbGroup(a, b, c), tbBalances(1000, 1120)); err != nil {
		t.Fatal(err)
	}
	wantWei(t, "a begBal", &a.BegBal, 1000)
	wantWei(t, "a endBal", &a.EndBal, 1100)
	wantWei(t, "b begBal", &b.BegBal, 1100)
	wantWei(t, "b endBal", &b.EndBal, 1070)
	wantWei(t, "c begBal", &c.BegBal, 1070)
	wantWei(t, "c endBal", &c.EndBal, 1120)
	for _, s := range []*types.Statement{a, b, c} {
		wantReasons(t, "each", s, "")
		if !s.Reconciled() {
			t.Errorf("statement %d not reconciled", s.TransactionIndex)
		}
	}
}

// A group that doesn't add up is corrected once, on its last statement; the earlier statements
// carry no correction and no negative balance.
func TestGroupCorrectionOnLastOnly(t *testing.T) {
	r := tbReconciler()
	a := tbStatement(1, 0, 0)
	a.AmountOut = *base.NewWei(10) // claims 10 left a zero balance
	b := tbStatement(2, 5, 0)
	if err := r.settleGroup(tbKey(), tbGroup(a, b), tbBalances(10, 5)); err != nil {
		t.Fatal(err)
	}
	wantWei(t, "a begBal", &a.BegBal, 10)
	wantWei(t, "a endBal", &a.EndBal, 0)
	wantReasons(t, "a", a, "")
	wantWei(t, "b begBal", &b.BegBal, 0)
	wantWei(t, "b endBal", &b.EndBal, 5)
	wantReasons(t, "b", b, "")

	r = tbReconciler()
	a = tbStatement(1, 100, 0)
	b = tbStatement(2, 50, 0)
	if err := r.settleGroup(tbKey(), tbGroup(a, b), tbBalances(0, 170)); err != nil {
		t.Fatal(err)
	}
	wantReasons(t, "a", a, "")
	wantWei(t, "a endBal", &a.EndBal, 100)
	wantReasons(t, "b", b, "endBalIn,")
	wantWei(t, "b correctEndBalIn", &b.CorrectEndBalIn, 20)
	wantWei(t, "b endBal", &b.EndBal, 170)
	if !b.Reconciled() {
		t.Error("expected last statement reconciled after correction")
	}
	running := r.Running[tbKey()]
	wantWei(t, "running balance", &running.amt, 170)
}

// A gap between the asset's previous block and this one goes on the group's first statement as a
// beginning-balance correction (#4191), and the group still adds up from there.
func TestGroupGapOnFirst(t *testing.T) {
	r := tbReconciler()
	earlier := tbStatement(0, 0, 0)
	earlier.BlockNumber = tbBlock - 5
	r.Running[tbKey()] = runningBalance{amt: *base.NewWei(1000), stmt: earlier}

	a := tbStatement(1, 100, 0)
	b := tbStatement(2, 0, 50)
	if err := r.settleGroup(tbKey(), tbGroup(a, b), tbBalances(1300, 1350)); err != nil {
		t.Fatal(err)
	}
	wantWei(t, "a begBal", &a.BegBal, 1000)
	wantWei(t, "a correctBegBalIn", &a.CorrectBegBalIn, 300)
	wantReasons(t, "a", a, "begBalIn,")
	wantWei(t, "a endBal", &a.EndBal, 1400)
	wantWei(t, "b begBal", &b.BegBal, 1400)
	wantWei(t, "b endBal", &b.EndBal, 1350)
	wantReasons(t, "b", b, "")
}

// A token that gives no balance at the start or the end of the block (#4240) gets no statements
// there, and its running balance is left as it was: nothing is settled against a made-up 0.
func TestGroupSkippedWhenBalanceUnreadable(t *testing.T) {
	for _, side := range []string{"start", "end", "both"} {
		t.Run(side, func(t *testing.T) {
			r := tbReconciler()
			prev := tbStatement(1, 0, 0)
			prev.BlockNumber = tbBlock - 5
			r.Running[tbKey()] = runningBalance{amt: *base.NewWei(700), stmt: prev}
			balances := tbBalances(1000, 1000)
			if side != "end" {
				balances[balanceOptions{Asset: tbAsset, Holder: tbHolder, BlockNumber: tbBlock - 1}] = nil
			}
			if side != "start" {
				balances[balanceOptions{Asset: tbAsset, Holder: tbHolder, BlockNumber: tbBlock}] = nil
			}
			if !unreadable(tbKey(), tbBlock, balances) {
				t.Fatal("unreadable = false, want true")
			}
			group := tbGroup(tbStatement(2, 0, 9400))
			if err := r.settleGroup(tbKey(), group, balances); err != nil {
				t.Fatal(err)
			}
			if !group[0].skip {
				t.Error("statement kept, want skipped")
			}
			if running := r.Running[tbKey()]; running.stmt != prev {
				t.Error("running balance moved, want it left as it was")
			} else {
				wantWei(t, "running", &running.amt, 700)
			}
		})
	}

	// both ends read: nothing is skipped
	if unreadable(tbKey(), tbBlock, tbBalances(1000, 1000)) {
		t.Error("unreadable = true for readable balances")
	}
}
