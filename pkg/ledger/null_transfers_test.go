package ledger

import (
	"slices"
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
)

// The cases follow the worked examples in the #4193 report.

func TestMatchingSets(t *testing.T) {
	values := []*base.Wei{base.NewWei(5), base.NewWei(5), base.NewWei(-3)}
	cases := []struct {
		target int64
		want   []uint32
	}{
		{5, []uint32{0b001, 0b010}}, // either 5 alone
		{10, []uint32{0b011}},       // both 5s
		{2, []uint32{0b101, 0b110}}, // a 5 and the -3
		{7, []uint32{0b111}},        // all three
		{4, []uint32{}},             // nothing adds up to 4
	}
	for _, tc := range cases {
		if got := matchingSets(values, base.NewWei(tc.target)); !slices.Equal(got, tc.want) {
			t.Errorf("target %d: got %b, want %b", tc.target, got, tc.want)
		}
	}
}

func TestPickWinner(t *testing.T) {
	cases := []struct {
		name    string
		spam    []bool
		matches []uint32
		want    uint32
		ok      bool
	}{
		{"one match, no spam needed", []bool{false}, []uint32{0b1}, 0b1, true},
		{"no match", []bool{false}, []uint32{}, 0, false},
		{"tie, only the second is spam", []bool{false, true}, []uint32{0b01, 0b10}, 0b10, true},
		{"tie, both spam", []bool{true, true}, []uint32{0b01, 0b10}, 0, false},
		{"tie, neither spam", []bool{false, false}, []uint32{0b01, 0b10}, 0, false},
		{"tie, a set is all spam only if every member is", []bool{true, false, true}, []uint32{0b011, 0b100}, 0b100, true},
	}
	for _, tc := range cases {
		got, ok := pickWinner(tc.spam, tc.matches)
		if got != tc.want || ok != tc.ok {
			t.Errorf("%s: got %b %v, want %b %v", tc.name, got, ok, tc.want, tc.ok)
		}
	}
}

// Test H: one incoming spam transfer of 2017 that moved nothing. It becomes a null transfer, with
// no correction and no reason, and is still material.
func TestNullTransferIncoming(t *testing.T) {
	r := tbReconciler()
	stmt := tbStatement(1, 2017, 0)
	if err := r.settleGroup(tbKey(), tbGroup(stmt), tbBalances(100, 100)); err != nil {
		t.Fatal(err)
	}
	wantWei(t, "nullTransfer", &stmt.NullTransfer, 2017)
	wantWei(t, "amountIn", &stmt.AmountIn, 0)
	wantWei(t, "endBal", &stmt.EndBal, 100)
	wantReasons(t, "stmt", stmt, "")
	if !stmt.Reconciled() || !stmt.IsMaterial() {
		t.Errorf("want reconciled and material, got %v %v", stmt.Reconciled(), stmt.IsMaterial())
	}
}

// The fake pair: two transfers "out" of an account holding none. Only both together explain the
// difference, so both are null, and no balance goes negative.
func TestNullTransferFakePair(t *testing.T) {
	r := tbReconciler()
	a, b := tbStatement(1, 0, 648), tbStatement(2, 0, 907)
	if err := r.settleGroup(tbKey(), tbGroup(a, b), tbBalances(0, 0)); err != nil {
		t.Fatal(err)
	}
	wantWei(t, "a nullTransfer", &a.NullTransfer, 648)
	wantWei(t, "b nullTransfer", &b.NullTransfer, 907)
	wantWei(t, "a endBal", &a.EndBal, 0)
	wantWei(t, "b endBal", &b.EndBal, 0)
	wantReasons(t, "b", b, "")
}

// A null transfer in the middle of a group: the real transfers around it still settle.
func TestNullTransferInTheMiddle(t *testing.T) {
	r := tbReconciler()
	a, b, c := tbStatement(1, 30, 0), tbStatement(2, 999, 0), tbStatement(3, 0, 10)
	if err := r.settleGroup(tbKey(), tbGroup(a, b, c), tbBalances(100, 120)); err != nil {
		t.Fatal(err)
	}
	wantWei(t, "b nullTransfer", &b.NullTransfer, 999)
	wantWei(t, "a endBal", &a.EndBal, 130)
	wantWei(t, "b endBal", &b.EndBal, 130)
	wantWei(t, "c endBal", &c.EndBal, 120)
	wantReasons(t, "c", c, "")
	if !a.NullTransfer.IsZero() || !c.NullTransfer.IsZero() {
		t.Error("only b is a null transfer")
	}
}

// A tie: two incoming transfers of 5 and the chain moved 5. The one with spam signs wins; with
// spam signs on both or neither there is no null transfer and the ending-balance correction stays.
func TestNullTransferTie(t *testing.T) {
	for _, tc := range []struct {
		name       string
		spamA      bool
		spamB      bool
		wantNullA  int64
		wantNullB  int64
		wantReason string
	}{
		{"second is spam", false, true, 0, 5, ""},
		{"both spam", true, true, 0, 0, "endBalOut,"},
		{"neither spam", false, false, 0, 0, "endBalOut,"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := tbReconciler()
			a, b := tbStatement(1, 5, 0), tbStatement(2, 5, 0)
			group := tbGroup(a, b)
			group[0].spam, group[1].spam = tc.spamA, tc.spamB
			if err := r.settleGroup(tbKey(), group, tbBalances(0, 5)); err != nil {
				t.Fatal(err)
			}
			wantWei(t, "a nullTransfer", &a.NullTransfer, tc.wantNullA)
			wantWei(t, "b nullTransfer", &b.NullTransfer, tc.wantNullB)
			wantReasons(t, "b", b, tc.wantReason)
			if !b.Reconciled() {
				t.Error("want reconciled")
			}
		})
	}
}

// Fee-on-transfer: 100 announced, 98 arrived. No set of transfers adds up to 2, so the ending-
// balance correction stays, as before.
func TestNullTransferFeeOnTransfer(t *testing.T) {
	r := tbReconciler()
	stmt := tbStatement(1, 100, 0)
	if err := r.settleGroup(tbKey(), tbGroup(stmt), tbBalances(0, 98)); err != nil {
		t.Fatal(err)
	}
	wantWei(t, "nullTransfer", &stmt.NullTransfer, 0)
	wantWei(t, "correctEndBalOut", &stmt.CorrectEndBalOut, 2)
	wantReasons(t, "stmt", stmt, "endBalOut,")
}

// More than 16 candidates: not searched, so the ending-balance correction stays.
func TestNullTransferTooManyCandidates(t *testing.T) {
	r := tbReconciler()
	stmts := tbGroup()
	for i := range maxNullCandidates + 1 {
		stmts = append(stmts, tbGroup(tbStatement(base.Txnum(i+1), 1, 0))...)
	}
	if err := r.settleGroup(tbKey(), stmts, tbBalances(0, 0)); err != nil {
		t.Fatal(err)
	}
	for _, it := range stmts {
		if !it.stmt.NullTransfer.IsZero() {
			t.Fatal("want no null transfers past the limit")
		}
	}
	wantReasons(t, "last", stmts[len(stmts)-1].stmt, "endBalOut,")
}

// A self-transfer moves nothing and is never a candidate.
func TestTransferValue(t *testing.T) {
	if _, ok := transferValue(tbStatement(1, 5, 5)); ok {
		t.Error("self-transfer is a candidate")
	}
	if v, ok := transferValue(tbStatement(1, 0, 7)); !ok || v.Cmp(base.NewWei(-7)) != 0 {
		t.Errorf("outgoing: got %v %v, want -7", v, ok)
	}
}
