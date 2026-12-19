package rpc

import (
	"testing"

	"github.com/ethereum/go-ethereum/crypto"
)

// The selectors must be the first four bytes of the hash of their signatures
func Test_ImplementationSelectors(t *testing.T) {
	want := []string{"implementation()", "_implementation()"}
	if len(implementationSelectors) != len(want) {
		t.Fatalf("want %d selectors, have %d", len(want), len(implementationSelectors))
	}
	for i, sig := range want {
		hash := crypto.Keccak256([]byte(sig))
		got := "0x" + common4(hash)
		if implementationSelectors[i] != got {
			t.Errorf("%s: selector is %s, want %s", sig, implementationSelectors[i], got)
		}
	}
}

func common4(b []byte) string {
	const hexdigits = "0123456789abcdef"
	out := make([]byte, 0, 8)
	for _, c := range b[:4] {
		out = append(out, hexdigits[c>>4], hexdigits[c&15])
	}
	return string(out)
}
