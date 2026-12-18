package articulate

import (
	"errors"
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
)

// A pretend node. "dead" is created in block 100 and destroys itself in block 200, so it holds
// code at the end of blocks 100 to 199. "alive" holds code now. "broken" makes history fail.
func lifeStory(calls *int) codeChecker {
	dead := base.HexToAddress("0x00000000000000000000000000000000000000d1")
	alive := base.HexToAddress("0x00000000000000000000000000000000000000a1")
	broken := base.HexToAddress("0x00000000000000000000000000000000000000b1")
	return func(address base.Address, bn base.Blknum) (bool, error) {
		*calls++
		switch address {
		case alive:
			return true, nil
		case dead:
			return bn != base.NOPOSN && bn >= 100 && bn < 200, nil
		case broken:
			if bn != base.NOPOSN {
				return false, errors.New("missing trie node")
			}
		}
		return false, nil
	}
}

func Test_WasContract(t *testing.T) {
	dead := base.HexToAddress("0x00000000000000000000000000000000000000d1")
	alive := base.HexToAddress("0x00000000000000000000000000000000000000a1")
	broken := base.HexToAddress("0x00000000000000000000000000000000000000b1")
	eoa := base.HexToAddress("0x00000000000000000000000000000000000000e1")
	cases := []struct {
		what        string
		address     base.Address
		bn          base.Blknum
		hasSelector bool
		want        bool
	}{
		{"alive now", alive, 5, true, true},
		{"before it was created", dead, 99, true, false},
		{"in the block that created it", dead, 100, true, true},
		{"while it lived", dead, 150, true, true},
		{"in the block it destroyed itself", dead, 200, true, true},
		{"after it destroyed itself", dead, 201, true, false},
		{"nothing to decode", dead, 150, false, false},
		{"a plain account", eoa, 150, true, false},
		{"the zero address", base.ZeroAddr, 150, true, false},
		{"history unavailable", broken, 150, true, false},
	}
	for _, c := range cases {
		calls := 0
		cache := contractCache{hasCode: lifeStory(&calls)}
		got, err := cache.wasContract(c.address, c.bn, c.hasSelector)
		if err != nil || got != c.want {
			t.Errorf("%s: got %v (%v), want %v", c.what, got, err, c.want)
		}
	}
}

func Test_WasContract_AsksOnce(t *testing.T) {
	dead := base.HexToAddress("0x00000000000000000000000000000000000000d1")
	calls := 0
	cache := contractCache{hasCode: lifeStory(&calls)}
	for i := 0; i < 3; i++ {
		if ok, _ := cache.wasContract(dead, 200, true); !ok {
			t.Fatal("block 200 should count as a contract")
		}
	}
	if calls != 3 { // latest, block 200, block 199; then remembered
		t.Errorf("asked the node %d times, want 3", calls)
	}
}
