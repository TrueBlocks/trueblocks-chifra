// Copyright 2021 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.

package types

import (
	"bufio"
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// TestShanghaiFingerprint checks that shanghai.csv (the transactions of the fall 2016 attack,
// built by scripts/build-shanghai.sh) still matches the addresses tagged 80-Malicious:Shanghai
// in names.tab and chifra's attack window. If it fails, run scripts/build-shanghai.sh.
func TestShanghaiFingerprint(t *testing.T) {
	install := filepath.Join("..", "..", "..", "src", "other", "install")
	namesPath := filepath.Join(install, "names", "names.tab")
	csvPath := filepath.Join(install, "per-chain", "mainnet", "shanghai.csv")
	if _, err := os.Stat(namesPath); err != nil {
		t.Skip("names.tab not found; chifra is not inside the trueblocks-core repo")
	}

	names, err := os.ReadFile(namesPath)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, line := range strings.Split(string(names), "\n") {
		cols := strings.Split(line, "\t")
		if len(cols) > 1 && strings.HasPrefix(cols[0], "80-Malicious:Shanghai") {
			seen[strings.ToLower(cols[1])] = true
		}
	}
	addrs := make([]string, 0, len(seen))
	for a := range seen {
		addrs = append(addrs, a)
	}
	sort.Strings(addrs)

	text := strings.Join(addrs, "\n") + "\n" + fmt.Sprintf("%d\n%d\n", ddosFirstBlock, ddosLastBlock)
	want := fmt.Sprintf("# window=%d-%d addresses=%d fingerprint=%08x",
		ddosFirstBlock, ddosLastBlock, len(addrs), crc32.ChecksumIEEE([]byte(text)))

	f, err := os.Open(csvPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	if !scanner.Scan() {
		t.Fatalf("%s is empty", csvPath)
	}
	if got := scanner.Text(); got != want {
		t.Errorf("shanghai.csv does not match names.tab and the attack window; run scripts/build-shanghai.sh\n got: %s\nwant: %s", got, want)
	}
}
