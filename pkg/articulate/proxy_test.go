package articulate

import (
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/abi"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// A pretend chain: proxyAddr hands its calls to implAddr; plainAddr is an ordinary contract.
// The proxy's own ABI has only implementation(); transfer lives in the implementation's ABI.
var (
	proxyAddr = base.HexToAddress("0x00000000000000000000000000000000000000f1")
	implAddr  = base.HexToAddress("0x00000000000000000000000000000000000000f2")
	plainAddr = base.HexToAddress("0x00000000000000000000000000000000000000f3")
)

const proxyOwn = `{"encoding":"0x5c60da1b","name":"implementation","signature":"implementation()","type":"function","stateMutability":"view",
	"inputs":[],"outputs":[{"name":"","type":"address"}]}`

type proxyWorld struct {
	cache   *AbiCache
	lookups map[base.Address]int // proxy lookups asked of the node, per address
}

func newProxyWorld(t *testing.T, strict bool, withKnownTransfer bool) *proxyWorld {
	t.Helper()
	w := &proxyWorld{lookups: map[base.Address]int{}}
	abis := map[base.Address][]string{
		proxyAddr: {proxyOwn},
		implAddr:  {ownTransfer, ownApprove},
		plainAddr: {ownApprove},
	}
	w.cache = &AbiCache{
		AbiMap:    abi.SelectorSyncMap{},
		loadedMap: abi.AddressSyncMap{},
		skipMap:   abi.AddressSyncMap{},
		contracts: &contractCache{hasCode: func(base.Address, base.Blknum) (bool, error) { return true, nil }},
		Strict:    strict,
		proxyOf: func(address base.Address, bn base.Blknum) (base.Address, error) {
			w.lookups[address]++
			if address == proxyAddr {
				return implAddr, nil
			}
			return base.Address{}, nil
		},
		loader: func(address base.Address, m *abi.SelectorSyncMap) error {
			for _, text := range abis[address] {
				f := definition(t, text)
				m.AddValue(f.Encoding, f)
			}
			return nil
		},
	}
	if withKnownTransfer {
		f := definition(t, knownTransfer)
		f.MarkKnown()
		w.cache.AbiMap.AddValue(f.Encoding, f)
	}
	return w
}

func (w *proxyWorld) decode(t *testing.T, to base.Address) *types.Function {
	t.Helper()
	tx := &types.Transaction{Input: transferInput, To: to, BlockNumber: 100}
	if err := w.cache.ArticulateTransaction(tx); err != nil {
		t.Fatal(err)
	}
	return tx.ArticulatedTx
}

func Test_Proxy_FirstCallDecodesAndIsMarked(t *testing.T) {
	w := newProxyWorld(t, false, false)
	for i := 0; i < 2; i++ { // the first call, and every call after it
		got := w.decode(t, proxyAddr)
		if got == nil || got.Name != "transfer" {
			t.Fatalf("call %d to the proxy: want transfer decoded, got %v", i+1, got)
		}
		if got.Source() != types.SourceProxy {
			t.Errorf("call %d to the proxy: want source %q, got %q", i+1, types.SourceProxy, got.Source())
		}
	}
	if w.lookups[proxyAddr] != 1 {
		t.Errorf("the proxy's implementation should be asked once per run, asked %d times", w.lookups[proxyAddr])
	}
}

func Test_Proxy_DirectCallToImplementationIsMarkedAbi(t *testing.T) {
	w := newProxyWorld(t, false, false)
	_ = w.decode(t, proxyAddr) // the implementation's definitions join the shared list
	got := w.decode(t, implAddr)
	if got == nil || got.Name != "transfer" {
		t.Fatalf("direct call: want transfer decoded, got %v", got)
	}
	if got.Source() != types.SourceAbi {
		t.Errorf("direct call to the implementation: want source %q, not proxy, got %q", types.SourceAbi, got.Source())
	}
}

func Test_Proxy_KnownDecodeCostsNoLookup(t *testing.T) {
	w := newProxyWorld(t, false, true)
	got := w.decode(t, proxyAddr)
	if got == nil || got.Inputs[0].Name != "_to" || got.Source() != types.SourceKnown {
		t.Errorf("known should decode it, marked known; got %v source %q", got, got.Source())
	}
	if len(w.lookups) != 0 {
		t.Errorf("a known decode should not ask about proxies, asked %v", w.lookups)
	}
}

func Test_Proxy_NotAProxyIsAskedOnce(t *testing.T) {
	w := newProxyWorld(t, false, false)
	for i := 0; i < 2; i++ {
		if got := w.decode(t, plainAddr); got != nil {
			t.Errorf("nothing should fit a plain contract without transfer, got %v", got.Name)
		}
	}
	if w.lookups[plainAddr] != 1 {
		t.Errorf("a contract that is not a proxy should be asked once per run, asked %d times", w.lookups[plainAddr])
	}
}

func Test_Proxy_Strict(t *testing.T) {
	w := newProxyWorld(t, true, true)
	if got := w.decode(t, proxyAddr); got == nil || got.Source() != "verified-proxy" || got.Inputs[0].Name != "dst" {
		t.Errorf("strict call to the proxy: want the implementation's names, source verified-proxy; got %v", got)
	}
	if got := w.decode(t, implAddr); got == nil || got.Source() != types.SourceVerified {
		t.Errorf("strict direct call to the implementation: want source verified; got %v", got)
	}
}

// A contract with no ABI of its own, decoded with a definition another contract's ABI brought into
// the shared table earlier in the run, is marked borrowed; the lender's own call is marked abi
func Test_Borrowed_AnotherContractsDefinitionIsMarked(t *testing.T) {
	lender := base.HexToAddress("0x00000000000000000000000000000000000000b1")
	cache := &AbiCache{
		AbiMap:    abi.SelectorSyncMap{},
		loadedMap: abi.AddressSyncMap{},
		skipMap:   abi.AddressSyncMap{},
		contracts: &contractCache{hasCode: func(base.Address, base.Blknum) (bool, error) { return true, nil }},
		proxyOf:   func(base.Address, base.Blknum) (base.Address, error) { return base.Address{}, nil },
		loader: func(address base.Address, m *abi.SelectorSyncMap) error {
			if address == lender {
				f := definition(t, ownTransfer)
				m.AddValue(f.Encoding, f)
			}
			return nil // anyone else: a note, no definitions
		},
	}
	decode := func(to base.Address) *types.Function {
		tx := &types.Transaction{Input: transferInput, To: to, BlockNumber: 100}
		_ = cache.ArticulateTransaction(tx)
		return tx.ArticulatedTx
	}
	if got := decode(lender); got == nil || got.Source() != types.SourceAbi {
		t.Fatalf("the lender's own call: want source %q, got %v", types.SourceAbi, got)
	}
	got := decode(base.HexToAddress("0x00000000000000000000000000000000000000b2"))
	if got == nil || got.Inputs[0].Name != "dst" || got.Source() != types.SourceBorrowed {
		t.Errorf("a contract without an ABI: want the lender's definition, source %q; got %v", types.SourceBorrowed, got)
	}
}
