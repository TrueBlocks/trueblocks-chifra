package tokenfacts

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
)

var (
	addrA = base.HexToAddress("0x13e10bd44b93d4f9cf6e11a14c9a1386d64ba795")
	addrB = base.HexToAddress("0xa8280309f229a5f177c1cde6a3f53a2a97bbdbac")
	addrC = base.HexToAddress("0xc22bea0be9872d8b7b3933cec70ece4d53a900da")
	punks = base.HexToAddress("0xb47e3cd837ddf8e4c57f05d70ab865de6e193bbb")
	pogs  = base.HexToAddress("0xefabe332d31c3982b76f8630a306c960169bd5b3")
)

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0644); err != nil {
		t.Fatal(err)
	}
}

// The file of rebasing finds is written sorted, without repeats, 20 bytes per address.
func TestWriteBinarySortsAndDedups(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", rebasingName)
	if err := WriteBinary(path, []base.Address{addrC, addrA, addrB, addrA, {}}); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || info.Size() != 3*recordSize {
		t.Fatalf("size %v (%v), want %d", info, err, 3*recordSize)
	}
	got, err := ReadBinary(path)
	if err != nil {
		t.Fatal(err)
	}
	want := []base.Address{addrA, addrB, addrC}
	if len(got) != len(want) {
		t.Fatalf("got %d addresses, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d: got %s, want %s", i, got[i].Hex(), want[i].Hex())
		}
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Error("the temporary file was left behind")
	}
}

func TestReadBinaryMissingAndDamaged(t *testing.T) {
	dir := t.TempDir()
	if got, err := ReadBinary(filepath.Join(dir, "none.bin")); err != nil || len(got) != 0 {
		t.Errorf("a missing file: got %v, %v; want an empty list", got, err)
	}
	bad := filepath.Join(dir, "bad.bin")
	writeFile(t, bad, strings.Repeat("x", 21))
	if _, err := ReadBinary(bad); err == nil {
		t.Error("a file that isn't whole addresses should be an error")
	}
}

func TestReadText(t *testing.T) {
	path := filepath.Join(t.TempDir(), TextName)
	writeFile(t, path, "# a comment\n\n"+
		punks.Hex()+" nft-count # CryptoPunks\n"+
		"  "+pogs.Hex()+"  nft-id\n"+
		addrB.Hex()+" rebasing\n"+
		addrA.Hex()+" nft-count rebasing\n")
	kinds, rebasing, err := ReadText(path)
	if err != nil {
		t.Fatal(err)
	}
	if kinds[punks] != KindNftCount || kinds[pogs] != KindNftId || kinds[addrB] != KindNone || kinds[addrA] != KindNftCount {
		t.Errorf("kinds %v", kinds)
	}
	if !rebasing[addrB] || !rebasing[addrA] || rebasing[punks] {
		t.Errorf("rebasing %v", rebasing)
	}
}

func TestReadTextErrors(t *testing.T) {
	cases := map[string]string{
		"not an address": "vitalik.eth rebasing\n",
		"no facts":       addrA.Hex() + "\n",
		"unknown fact":   addrA.Hex() + " shiny\n",
		"two kinds":      addrA.Hex() + " nft-count nft-id\n",
	}
	for name, text := range cases {
		path := filepath.Join(t.TempDir(), TextName)
		writeFile(t, path, punks.Hex()+" nft-count\n"+text)
		if _, _, err := ReadText(path); err == nil || !strings.Contains(err.Error(), "line 2") {
			t.Errorf("%s: got %v, want an error naming line 2", name, err)
		}
	}
}

// In test mode the facts are only testRunner's (TB_TEST_TOKEN_FACTS), and saving writes nothing.
func TestLoadAndSaveInTestMode(t *testing.T) {
	root := t.TempDir()
	t.Setenv("TEST_MODE", "true")
	t.Setenv(testFolderEnv, root)
	path := TestTextPath(root, "mainnet")
	writeFile(t, path, punks.Hex()+" nft-count\n"+addrA.Hex()+" rebasing\n")
	f := Load("mainnet")
	if f.Kind(punks) != KindNftCount || !f.IsRebasing(addrA) || f.IsRebasing(addrB) {
		t.Fatal("the test facts were not the ones loaded")
	}
	if !f.AddRebasing(addrB) || f.AddRebasing(addrB) {
		t.Error("AddRebasing should say new once")
	}
	if !f.IsRebasing(addrB) {
		t.Error("an added token should be listed for the rest of the export")
	}
	if err := f.Save(); err != nil {
		t.Fatal(err)
	}
	if _, rebasing, _ := ReadText(path); len(rebasing) != 1 {
		t.Errorf("test mode wrote to the facts: %d rebasing", len(rebasing))
	}
}

// With no TB_TEST_TOKEN_FACTS, a test run has no facts.
func TestLoadInTestModeWithoutFacts(t *testing.T) {
	t.Setenv("TEST_MODE", "true")
	t.Setenv(testFolderEnv, "")
	if f := Load("mainnet"); f.IsRebasing(addrA) || f.Kind(punks) != KindNone {
		t.Error("the facts should be empty")
	}
}

// The facts files committed in the core repo parse: a bad line would leave an export with no facts
// at all (#4254). Skipped when chifra is checked out on its own.
func TestCommittedFactsParse(t *testing.T) {
	for _, rel := range []string{
		"../../../src/other/install/per-chain/mainnet/token_facts.txt",
		"../../../dev-tools/testRunner/token_facts/mainnet.txt",
	} {
		if _, err := os.Stat(rel); err != nil {
			t.Skipf("%s not found: chifra is checked out on its own", rel)
		}
		kinds, rebasing, err := ReadText(rel)
		if err != nil {
			t.Fatal(err)
		}
		if len(kinds) == 0 || len(rebasing) == 0 {
			t.Errorf("%s: %d kinds, %d rebasing; want some of each", rel, len(kinds), len(rebasing))
		}
		if kinds[punks] != KindNftCount || kinds[pogs] != KindNftId {
			t.Errorf("%s: CryptoPunks or Cryptogs missing", rel)
		}
	}
}

