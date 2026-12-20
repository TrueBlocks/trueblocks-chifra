package articulate

import (
	"strconv"
	"strings"
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/abi"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// Benchmarks for the per-record decoding path: choosing a definition and decoding the record with
// it. Exports run this once per transaction, log and trace, so its cost adds up.

const benchTransfer = `{"encoding":"0xa9059cbb","name":"transfer","signature":"transfer(address,uint256)","type":"function","stateMutability":"nonpayable",
	"inputs":[{"name":"to","type":"address"},{"name":"value","type":"uint256"}],"outputs":[{"name":"","type":"bool"}]}`

const benchMulti = `{"encoding":"0x00000000","name":"multi","signature":"multi(address[],uint256[])","type":"function","stateMutability":"nonpayable",
	"inputs":[{"name":"to","type":"address[]"},{"name":"value","type":"uint256[]"}],"outputs":[]}`

const benchTransferEvent = `{"encoding":"0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef","name":"Transfer","signature":"Transfer(address,address,uint256)","type":"event",
	"inputs":[{"name":"from","type":"address","indexed":true},{"name":"to","type":"address","indexed":true},{"name":"value","type":"uint256"}]}`

func benchWord(v int) string {
	h := strconv.FormatInt(int64(v), 16)
	return strings.Repeat("0", 64-len(h)) + h
}

// benchMultiInput is multi(address[],uint256[]) with n items in each list
func benchMultiInput(n int) string {
	var sb strings.Builder
	sb.WriteString("0x00000000")
	sb.WriteString(benchWord(64))
	sb.WriteString(benchWord(64 + 32 + 32*n))
	sb.WriteString(benchWord(n))
	for i := 0; i < n; i++ {
		sb.WriteString(strings.Repeat("0", 24) + strings.Repeat("1", 40))
	}
	sb.WriteString(benchWord(n))
	for i := 0; i < n; i++ {
		sb.WriteString(benchWord(i + 1))
	}
	return sb.String()
}

func benchMap(b *testing.B, texts ...string) *abi.SelectorSyncMap {
	b.Helper()
	m := &abi.SelectorSyncMap{}
	for _, text := range texts {
		// parsed once, as every loaded definition is (known, contract ABIs, guesses)
		f := definition(&testing.T{}, text)
		if f.FunctionType == "event" {
			_, _ = f.GetAbiEvent()
		} else {
			_, _ = f.GetAbiMethod()
		}
		m.AddValue(f.Encoding, f)
	}
	return m
}

func benchTx(b *testing.B, def, input string) {
	m := benchMap(b, def)
	tx := &types.Transaction{Input: input}
	if art, _, err := articulateTx(tx, m); err != nil || art == nil {
		b.Fatalf("does not decode: %v", err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, _ = articulateTx(tx, m)
	}
}

func BenchmarkDecodeTransfer(b *testing.B) {
	benchTx(b, benchTransfer, transferInput)
}

func BenchmarkDecodeTwoLists100(b *testing.B) {
	benchTx(b, benchMulti, benchMultiInput(100))
}

func BenchmarkDecodeTransferLog(b *testing.B) {
	m := benchMap(b, benchTransferEvent)
	one := base.HexToHash("0x01")
	log := &types.Log{
		Topics: []base.Hash{base.HexToHash("0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef"), one, one},
		Data:   "0x" + benchWord(1000),
	}
	if art, err := articulateLogFromMap(log, m); err != nil || art == nil {
		b.Fatalf("does not decode: %v", err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = articulateLogFromMap(log, m)
	}
}
