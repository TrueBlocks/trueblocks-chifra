package ledger

import (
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
	return &Reconciler{
		Opts:    &ReconcilerOptions{AccountFor: tbHolder},
		Running: make(map[assetHolder]runningBalance),
	}
}

// tbNode is a transaction that is the last appearance in its block (there is no next node).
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

// Case 4 (last statement in a block that has an earlier one): the ending balance must be the
// chain's, so a gap is corrected visibly instead of being reported as reconciled.
func TestCase4UsesChainEndBalance(t *testing.T) {
	// An earlier statement in this block left a running balance of 100.
	prior := tbStatement(1, 0, 0)
	setup := func() *Reconciler {
		r := tbReconciler()
		r.Running[tbKey()] = runningBalance{amt: *base.NewWei(100), stmt: prior}
		return r
	}

	t.Run("gap is corrected when correcting", func(t *testing.T) {
		r := setup()
		stmt := tbStatement(2, 50, 0) // 100 + 50 = 150, but the chain says 170
		ok, err := r.trialBalance("traces", stmt, tbNode(2), true, tbBalances(0, 170))
		if err != nil {
			t.Fatal(err)
		}
		if !ok || !stmt.Reconciled() {
			t.Errorf("expected reconciled after correction, got ok=%v reconciled=%v", ok, stmt.Reconciled())
		}
		wantWei(t, "begBal", &stmt.BegBal, 100)
		wantWei(t, "endBal", &stmt.EndBal, 170)
		wantWei(t, "correctEndBalIn", &stmt.CorrectEndBalIn, 20)
		if stmt.CorrectingReasons != "endBalIn," {
			t.Errorf("correctingReasons = %q, want %q", stmt.CorrectingReasons, "endBalIn,")
		}
		running := r.Running[tbKey()]
		wantWei(t, "running balance", &running.amt, 170)
	})

	t.Run("gap is reported when not correcting", func(t *testing.T) {
		r := setup()
		stmt := tbStatement(2, 50, 0)
		ok, err := r.trialBalance("top-level", stmt, tbNode(2), false, tbBalances(0, 170))
		if err != nil {
			t.Fatal(err)
		}
		if ok || stmt.Reconciled() {
			t.Errorf("expected not reconciled, got ok=%v reconciled=%v", ok, stmt.Reconciled())
		}
		wantWei(t, "endBal", &stmt.EndBal, 170)
		if stmt.CorrectingReasons != "" {
			t.Errorf("no correction expected, got %q", stmt.CorrectingReasons)
		}
	})

	t.Run("no gap, no correction", func(t *testing.T) {
		r := setup()
		stmt := tbStatement(2, 50, 0)
		ok, err := r.trialBalance("traces", stmt, tbNode(2), true, tbBalances(0, 150))
		if err != nil {
			t.Fatal(err)
		}
		if !ok || !stmt.Reconciled() || stmt.CorrectingReasons != "" {
			t.Errorf("expected clean reconcile, got ok=%v reconciled=%v reasons=%q", ok, stmt.Reconciled(), stmt.CorrectingReasons)
		}
		wantWei(t, "endBal", &stmt.EndBal, 150)
	})
}

// A failed top-level try must leave the running balance as it found it, so the trace try that
// follows starts from the chain (case 1) and not from the failed try's own calculation.
func TestTopLevelFailureIsUndone(t *testing.T) {
	t.Run("no running balance before", func(t *testing.T) {
		r := tbReconciler()
		balances := tbBalances(1000, 1300) // the account gained 300; the top level sees only 100 of it

		ok, err := r.trialBalanceUndoOnFail("top-level", tbStatement(5, 100, 0), tbNode(5), balances)
		if err != nil {
			t.Fatal(err)
		}
		if ok {
			t.Fatal("top-level try should fail")
		}
		if _, found := r.Running[tbKey()]; found {
			t.Fatal("failed top-level try left a running balance")
		}

		// The trace try sees all 300 and must start from the chain's beginning balance.
		traceStmt := tbStatement(5, 300, 0)
		ok, err = r.trialBalance("traces", traceStmt, tbNode(5), true, balances)
		if err != nil {
			t.Fatal(err)
		}
		if !ok || !traceStmt.Reconciled() || traceStmt.CorrectingReasons != "" {
			t.Errorf("trace try: ok=%v reconciled=%v reasons=%q", ok, traceStmt.Reconciled(), traceStmt.CorrectingReasons)
		}
		wantWei(t, "trace begBal", &traceStmt.BegBal, 1000)
		wantWei(t, "trace endBal", &traceStmt.EndBal, 1300)
	})

	t.Run("running balance from an earlier block is put back", func(t *testing.T) {
		r := tbReconciler()
		earlier := tbStatement(0, 0, 0)
		earlier.BlockNumber = tbBlock - 5
		r.Running[tbKey()] = runningBalance{amt: *base.NewWei(1000), stmt: earlier}

		ok, err := r.trialBalanceUndoOnFail("top-level", tbStatement(5, 100, 0), tbNode(5), tbBalances(1000, 1300))
		if err != nil {
			t.Fatal(err)
		}
		if ok {
			t.Fatal("top-level try should fail")
		}
		got, found := r.Running[tbKey()]
		if !found || got.stmt != earlier {
			t.Fatal("running balance was not restored")
		}
		wantWei(t, "running balance", &got.amt, 1000)
	})

	t.Run("a successful try is kept", func(t *testing.T) {
		r := tbReconciler()
		stmt := tbStatement(5, 300, 0)
		ok, err := r.trialBalanceUndoOnFail("top-level", stmt, tbNode(5), tbBalances(1000, 1300))
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			t.Fatal("top-level try should succeed")
		}
		got := r.Running[tbKey()]
		if got.stmt != stmt {
			t.Fatal("successful try's running balance was not kept")
		}
		wantWei(t, "running balance", &got.amt, 1300)
	})
}
