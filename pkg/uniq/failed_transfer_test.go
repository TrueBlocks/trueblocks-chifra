package uniq

import (
	"fmt"
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

func TestSkipTo(t *testing.T) {
	tests := []struct {
		name      string
		traceType string
		errMsg    string
		env       string
		want      bool
	}{
		{"failed transfer is skipped", "call", insufficientBalance, "", true},
		{"failed transfer kept when the variable is true", "call", insufficientBalance, "true", false},
		{"successful call kept", "call", "", "", false},
		{"call failing another way kept", "call", "Reverted", "", false},
		{"create with the same error kept", "create", insufficientBalance, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("TB_INDEX_FAILED_TRANSFERS", tt.env)
			trace := types.Trace{TraceType: tt.traceType, Error: tt.errMsg}
			if got := skipTo(&trace); got != tt.want {
				t.Errorf("skipTo() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestUniqFromTracesSkipsFailedTransferTarget(t *testing.T) {
	from := base.HexToAddress("0xdcf59ee4803931a376a0fb6244036e49ebc7dd61")
	to := base.HexToAddress("0x96ee4cc8feb236d6fbdbf8821f4d2873564b9d8f")
	trace := types.Trace{
		BlockNumber:      3097571,
		TransactionIndex: 2,
		TraceType:        "call",
		Error:            insufficientBalance,
		Action:           &types.TraceAction{From: from, To: to},
	}
	key := func(a base.Address) string {
		return fmt.Sprintf(AppearanceFmt, a.Hex(), base.Blknum(3097571), base.Txnum(2))
	}

	for _, env := range []string{"", "true"} {
		t.Setenv("TB_INDEX_FAILED_TRANSFERS", env)
		addrMap := make(AddressBooleanMap)
		if err := UniqFromTraces("mainnet", []types.Trace{trace}, addrMap); err != nil {
			t.Fatal(err)
		}
		if !addrMap[key(from)] {
			t.Errorf("env %q: caller missing", env)
		}
		if got, want := addrMap[key(to)], env == "true"; got != want {
			t.Errorf("env %q: target present = %v, want %v", env, got, want)
		}
	}
}
