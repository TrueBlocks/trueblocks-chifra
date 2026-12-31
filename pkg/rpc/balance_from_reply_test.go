package rpc

import (
	"errors"
	"strings"
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc/query"
)

// TestBalanceFromReply feeds balanceFromReply made-up node replies to a balanceOf call, since a
// node error can't be made to happen in a gold test (#4240).
func TestBalanceFromReply(t *testing.T) {
	str := func(s string) *string { return &s }
	word := "0x" + strings.Repeat("0", 58) + "033394" // 209812

	cases := []struct {
		name      string
		reply     *query.BatchResult[string]
		want      string // the balance, or "" for none
		cacheable bool
		wantErr   error // nil, ErrNoBalance, or errAny for any other error
	}{
		{"a 32-byte word", &query.BatchResult[string]{Result: str(word)}, "209812", true, nil},
		{"a word of zero", &query.BatchResult[string]{Result: str("0x" + strings.Repeat("0", 64))}, "0", true, nil},
		{"no code at that block", &query.BatchResult[string]{Result: str("0x")}, "0", true, nil},
		{"a revert, code 3", &query.BatchResult[string]{Err: &query.RpcError{Code: 3, Message: "execution reverted"}}, "", false, ErrNoBalance},
		{"a revert, code -32000", &query.BatchResult[string]{Err: &query.RpcError{Code: -32000, Message: "execution reverted: not supported"}}, "", false, ErrNoBalance},
		{"an invalid opcode", &query.BatchResult[string]{Err: &query.RpcError{Code: -32000, Message: "invalid opcode: INVALID"}}, "", false, ErrNoBalance},
		{"out of gas", &query.BatchResult[string]{Err: &query.RpcError{Code: -32000, Message: "out of gas"}}, "", false, ErrNoBalance},
		{"a node error", &query.BatchResult[string]{Err: &query.RpcError{Code: -32000, Message: "missing trie node"}}, "", false, errAny},
		{"no reply in the batch", &query.BatchResult[string]{Err: query.ErrNoReply}, "", false, errAny},
		{"no entry at all", nil, "", false, errAny},
		{"no result", &query.BatchResult[string]{}, "", false, ErrNoBalance},
		{"an empty result", &query.BatchResult[string]{Result: str("")}, "", false, ErrNoBalance},
		{"shorter than a word", &query.BatchResult[string]{Result: str("0x01")}, "", false, ErrNoBalance},
		{"not hex", &query.BatchResult[string]{Result: str("0x" + strings.Repeat("z", 64))}, "", false, ErrNoBalance},
		{"no 0x prefix", &query.BatchResult[string]{Result: str(strings.Repeat("0", 64))}, "", false, ErrNoBalance},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bal, cacheable, err := balanceFromReply(tc.reply)
			switch {
			case tc.wantErr == nil && err != nil:
				t.Fatalf("want no error, got %v", err)
			case tc.wantErr == ErrNoBalance && !errors.Is(err, ErrNoBalance):
				t.Fatalf("want ErrNoBalance, got %v", err)
			case tc.wantErr == errAny && (err == nil || errors.Is(err, ErrNoBalance)):
				t.Fatalf("want an error other than ErrNoBalance, got %v", err)
			}
			if cacheable != tc.cacheable {
				t.Errorf("cacheable: want %v, got %v", tc.cacheable, cacheable)
			}
			if tc.want == "" {
				if bal != nil {
					t.Errorf("want no balance, got %s", bal.String())
				}
			} else if bal == nil || bal.String() != tc.want {
				t.Errorf("want balance %s, got %v", tc.want, bal)
			}
		})
	}
}

var errAny = errors.New("any error but ErrNoBalance")
