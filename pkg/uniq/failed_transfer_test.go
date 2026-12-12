package uniq

import (
	"fmt"
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

func TestSkipTrace(t *testing.T) {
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
			if got := skipTrace(&trace); got != tt.want {
				t.Errorf("skipTrace() = %v, want %v", got, tt.want)
			}
		})
	}
}

// Block 978,856 tx 0: the failed call's input names 0x4e49a9d8..., which the published index lacks.
func TestUniqFromTracesSkipsFailedTransfer(t *testing.T) {
	from := base.HexToAddress("0xaf235cb48696a164780b39ae569f6993556bfebd")
	to := base.HexToAddress("0xa46fcc88d1e03f79e264ec48bcf05094401a6962")
	inInput := base.HexToAddress("0x4e49a9d8d470a8dd4ebd2136f69d98f116d3e71c")
	trace := types.Trace{
		BlockNumber:      978856,
		TransactionIndex: 0,
		TraceType:        "call",
		Error:            insufficientBalance,
		Action: &types.TraceAction{
			From:  from,
			To:    to,
			Input: "0x79c650680000000000000000000000004e49a9d8d470a8dd4ebd2136f69d98f116d3e71c00000000000000000000000000000000000000000000000000000000000003e7",
		},
	}
	key := func(a base.Address) string {
		return fmt.Sprintf(AppearanceFmt, a.Hex(), base.Blknum(978856), base.Txnum(0))
	}

	for _, env := range []string{"", "true"} {
		t.Setenv("TB_INDEX_FAILED_TRANSFERS", env)
		addrMap := make(AddressBooleanMap)
		if err := UniqFromTraces("mainnet", []types.Trace{trace}, addrMap); err != nil {
			t.Fatal(err)
		}
		want := env == "true"
		for name, a := range map[string]base.Address{"from": from, "to": to, "input": inInput} {
			if got := addrMap[key(a)]; got != want {
				t.Errorf("env %q: %s present = %v, want %v", env, name, got, want)
			}
		}
	}
}
