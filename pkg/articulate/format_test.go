package articulate

import (
	"fmt"
	"math/big"
	"math/rand"
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
)

// #4127 made address and integer formatting cheaper. The output must be exactly what the old
// formatting (go-ethereum checksum, lowered again; fmt.Sprint) gave.
func TestFormatValue_SameAsBefore(t *testing.T) {
	addrType, _ := abi.NewType("address", "", nil)
	uintType, _ := abi.NewType("uint256", "", nil)
	r := rand.New(rand.NewSource(4127))
	addrs := []common.Address{{}, common.HexToAddress("0x1"), common.HexToAddress("0xffffffffffffffffffffffffffffffffffffffff")}
	for i := 0; i < 500; i++ {
		var a common.Address
		r.Read(a[:])
		addrs = append(addrs, a)
	}
	for _, a := range addrs {
		got, _ := formatValue(&addrType, a)
		old := base.HexToAddress(a.Hex())
		if want := old.Hex(); got != want {
			t.Fatalf("address %x: got %v, want %v", a, got, want)
		}
	}

	ints := []any{uint8(0), uint8(255), uint16(65535), uint32(4294967295), uint64(18446744073709551615),
		int8(-128), int16(-32768), int32(-2147483648), int64(-9223372036854775808), int64(42),
		big.NewInt(0), new(big.Int).Neg(new(big.Int).Lsh(big.NewInt(1), 255)), (*big.Int)(nil)}
	for i := 0; i < 500; i++ {
		b := make([]byte, r.Intn(33))
		r.Read(b)
		ints = append(ints, new(big.Int).SetBytes(b))
	}
	for _, v := range ints {
		got, _ := formatValue(&uintType, v)
		if want := fmt.Sprint(v); got != want {
			t.Fatalf("%T %v: got %v, want %v", v, v, got, want)
		}
	}
}
