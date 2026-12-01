package rpc

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ethereum/go-ethereum/ethclient"
)

// fakeNode is a minimal JSON-RPC server answering eth_blockNumber and eth_getBalance.
type fakeNode struct {
	headResult    string // result for eth_blockNumber; empty means return an error
	balanceResult string // result for eth_getBalance; empty means return balanceError
	balanceError  string // error message for eth_getBalance
	askedBlock    string // the block eth_getBalance was asked for
}

func (f *fakeNode) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params []any           `json:"params"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	reply := func(body string) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,%s}`, req.ID, body)
	}
	fail := func(msg string) { reply(fmt.Sprintf(`"error":{"code":-32000,"message":%q}`, msg)) }

	switch req.Method {
	case "eth_blockNumber":
		if f.headResult == "" {
			fail("node unavailable")
			return
		}
		reply(fmt.Sprintf(`"result":%q`, f.headResult))
	case "eth_getBalance":
		if len(req.Params) > 1 {
			f.askedBlock, _ = req.Params[1].(string)
		}
		if f.balanceResult == "" {
			fail(f.balanceError)
			return
		}
		reply(fmt.Sprintf(`"result":%q`, f.balanceResult))
	default:
		fail("method not found")
	}
}

func TestProbeArchive(t *testing.T) {
	tests := []struct {
		name      string
		node      fakeNode
		want      bool
		wantBlock string
	}{
		{name: "archive node", node: fakeNode{headResult: "0x100", balanceResult: "0x0"}, want: true, wantBlock: "0x1"},
		{name: "pruned node", node: fakeNode{headResult: "0x100", balanceError: "missing trie node"}, want: false, wantBlock: "0x1"},
		{name: "erigon pruned node", node: fakeNode{headResult: "0x100", balanceError: "history not available"}, want: false, wantBlock: "0x1"},
		{name: "new chain at block 0", node: fakeNode{headResult: "0x0", balanceResult: "0x0"}, want: true, wantBlock: "0x0"},
		{name: "block number fails", node: fakeNode{}, want: false, wantBlock: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			node := tt.node
			server := httptest.NewServer(&node)
			defer server.Close()

			ec, err := ethclient.Dial(server.URL)
			if err != nil {
				t.Fatalf("dial: %v", err)
			}
			defer ec.Close()

			if got := probeArchive(context.Background(), ec); got != tt.want {
				t.Errorf("probeArchive() = %v, want %v", got, tt.want)
			}
			if node.askedBlock != tt.wantBlock {
				t.Errorf("asked for block %q, want %q", node.askedBlock, tt.wantBlock)
			}
		})
	}
}
