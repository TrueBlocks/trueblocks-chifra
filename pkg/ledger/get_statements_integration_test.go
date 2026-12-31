//go:build integration
// +build integration

package ledger

import (
	"strings"
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/walk"
	"github.com/go-test/deep"
)

// -----------------------------------------------------------------
var testAddr = base.HexToAddress("0x1234")
var testAsset = base.HexToAddress("0x6b175474e89094c44da98b954eedeac495271d0f")

// -----------------------------------------------------------------
// setupTest gives a reconciler on an in-memory cache (the connection asks the node for the latest
// block) and two statements, ETH and DAI, in two transactions of block 100.
func setupTest(t *testing.T, assetFilters []base.Address) (*Reconciler, []types.Statement) {
	_ = t
	conn := rpc.TestConnection("mainnet", true, map[walk.CacheType]bool{walk.Cache_Statements: true})
	r := &Reconciler{
		Opts:       &ReconcilerOptions{AccountFor: testAddr, AssetFilters: assetFilters},
		Connection: conn,
	}

	expectedStmts := []types.Statement{
		{Asset: base.FAKE_ETH_ADDRESS, AmountIn: *base.NewWeiStr("10"), BlockNumber: 100, TransactionIndex: 5},
		{Asset: testAsset, AmountIn: *base.NewWeiStr("20"), BlockNumber: 100, TransactionIndex: 6},
	}

	return r, expectedStmts
}

// -----------------------------------------------------------------
// A block is cached as one file (#4194): every asset and transaction, read back in order.
func TestStatementsCacheByBlock(t *testing.T) {
	t.Run("Cache Hit", func(t *testing.T) {
		r, expectedStmts := setupTest(t, nil)
		if err := r.statementsToCache(100, 1234567890, expectedStmts); err != nil {
			t.Fatalf("failed to cache statements: %v", err)
		}

		stmts, ok := r.statementsFromCache(100)
		if !ok {
			t.Fatal("expected cache hit (ok = true)")
		}
		if diff := deep.Equal(stmts, expectedStmts); diff != nil {
			t.Errorf("statements mismatch:\n%s", strings.Join(diff, "\n"))
		}
	})

	t.Run("Cache Miss", func(t *testing.T) {
		r, _ := setupTest(t, nil)
		stmts, ok := r.statementsFromCache(100)
		if ok {
			t.Error("expected cache miss (ok = false)")
		}
		if stmts != nil {
			t.Errorf("expected nil statements, got: %v", stmts)
		}
	})

	t.Run("A filtered run reads the whole block and keeps its assets", func(t *testing.T) {
		r, expectedStmts := setupTest(t, []base.Address{testAsset})
		if err := r.statementsToCache(100, 1234567890, expectedStmts); err != nil {
			t.Fatalf("failed to cache statements: %v", err)
		}
		stmts, ok := r.statementsFromCache(100)
		if !ok {
			t.Fatal("expected cache hit (ok = true)")
		}
		if got := r.askedFor(stmts); len(got) != 1 || got[0].Asset != testAsset {
			t.Errorf("expected only the asset asked for, got: %v", got)
		}
	})
}
