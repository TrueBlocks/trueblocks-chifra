// Package tokenfacts keeps the facts about tokens that the chain can't be asked for reliably, keyed
// by address (#4249, #4254):
//
//   - a kind, at most one per token:
//     nft-count  an NFT from before ERC-721 whose amounts count items (CryptoPunks, MoonCats, Curio
//     Cards). It is reconciled as a token with 0 decimals, so one item reads 1.
//     nft-id     an early ERC-721 draft whose Transfer carries an item's id where an ERC-20 carries
//     the amount (Cryptogs). It is an NFT: its transfers are not read as amounts.
//   - behaviours, any number:
//     rebasing   the token changes its holders' balances on its own, with no transfer and no event
//     naming the holder (reflection tokens, tokens that pay interest by raising balances).
//     A gap in a holder's statements for it is the token's doing, so it isn't searched.
//
// Such contracts answer the usual token questions (name, symbol, balanceOf) and don't implement
// ERC-165, so no question put to them tells them apart: every kind is listed by hand. A token is
// found to be rebasing by the export itself, on the strongest evidence only: its balance for a
// holder changed in two blocks in a row, neither of them one of the holder's appearances.
//
// The facts come from two files, read at the start of each export:
//   - <config>/<chain>/token_facts.txt, shipped with chifra (installed by make): one token per line,
//     its address, then its kind and behaviours as words; # starts a comment;
//   - <cache>/<chain>/token_facts/rebasing.bin, the rebasing tokens this machine's exports have
//     found: 20 bytes per address, sorted, no repeats. New finds are merged in after each account.
//
// In test mode neither is read and nothing is written: the facts are testRunner's own text file,
// copied for each run into the folder TB_TEST_TOKEN_FACTS names, so results don't depend on what
// earlier runs found.
package tokenfacts

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/config"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/file"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
)

// Kind is what sort of token a contract is, where the chain can't say.
type Kind int

const (
	KindNone     Kind = iota // not listed: whatever the chain says
	KindNftCount             // amounts count items: a token with 0 decimals
	KindNftId                // Transfer carries an item id: an NFT
)

const (
	TextName      = "token_facts.txt"
	rebasingName  = "rebasing.bin"
	recordSize    = 20 // one address
	wordNftCount  = "nft-count"
	wordNftId     = "nft-id"
	wordRebasing  = "rebasing"
	testFolderEnv = "TB_TEST_TOKEN_FACTS"
)

// Facts are the token facts for one export. Rebasing tokens found during the export are added (so
// the export searches each at most once) and saved after each account.
type Facts struct {
	mu       sync.Mutex
	chain    string
	kinds    map[base.Address]Kind
	rebasing map[base.Address]bool
	found    map[base.Address]bool // rebasing, found during this export and not saved yet
}

// New returns empty facts, as tests use.
func New() *Facts {
	return &Facts{kinds: map[base.Address]Kind{}, rebasing: map[base.Address]bool{}, found: map[base.Address]bool{}}
}

// Load reads the facts for an export on chain (see the package comment for the files). A file that
// can't be read is warned about and left out.
func Load(chain string) *Facts {
	f := New()
	f.chain = chain
	if base.IsTestMode() {
		if root := os.Getenv(testFolderEnv); root != "" {
			f.addText(TestTextPath(root, chain))
		}
		return f
	}
	f.addText(filepath.Join(config.MustGetPathToChainConfig(chain), TextName))
	addrs, err := ReadBinary(rebasingPath(chain))
	if err != nil {
		logger.Warn("token facts:", err)
	}
	for _, a := range addrs {
		f.rebasing[a] = true
	}
	return f
}

func (f *Facts) addText(path string) {
	kinds, rebasing, err := ReadText(path)
	if err != nil {
		logger.Warn("token facts:", err)
	}
	for a, k := range kinds {
		f.kinds[a] = k
	}
	for a := range rebasing {
		f.rebasing[a] = true
	}
}

// Kind says what sort of token addr is, if it is listed.
func (f *Facts) Kind(addr base.Address) Kind {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.kinds[addr]
}

// SetKind lists addr as kind, as tests use.
func (f *Facts) SetKind(addr base.Address, kind Kind) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.kinds[addr] = kind
}

// IsRebasing says whether addr is listed as rebasing.
func (f *Facts) IsRebasing(addr base.Address) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.rebasing[addr]
}

// AddRebasing lists addr as rebasing and says whether that is new.
func (f *Facts) AddRebasing(addr base.Address) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.rebasing[addr] {
		return false
	}
	f.rebasing[addr] = true
	f.found[addr] = true
	return true
}

// Save merges the rebasing tokens found since the last save into this machine's file. It does
// nothing in test mode, or if nothing was found.
func (f *Facts) Save() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.found) == 0 || base.IsTestMode() || f.chain == "" {
		return nil
	}
	path := rebasingPath(f.chain)
	// another export may have added to the file since it was read
	addrs, err := ReadBinary(path)
	if err != nil {
		return err
	}
	for a := range f.found {
		addrs = append(addrs, a)
	}
	if err := WriteBinary(path, addrs); err != nil {
		return err
	}
	f.found = map[base.Address]bool{}
	return nil
}

func rebasingPath(chain string) string {
	return filepath.Join(config.PathToCache(chain), "token_facts", rebasingName)
}

// TestTextPath is where a test run's facts are: copied by testRunner from its own text file.
func TestTextPath(root, chain string) string {
	return filepath.Join(root, chain, TextName)
}

// ReadBinary reads a file of rebasing tokens. A missing file is an empty list.
func ReadBinary(path string) ([]base.Address, error) {
	if !file.FileExists(path) {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(data)%recordSize != 0 {
		return nil, fmt.Errorf("%s is %d bytes, not a whole number of %d-byte addresses: left out", path, len(data), recordSize)
	}
	addrs := make([]base.Address, 0, len(data)/recordSize)
	for i := 0; i < len(data); i += recordSize {
		addrs = append(addrs, base.BytesToAddress(data[i:i+recordSize]))
	}
	return addrs, nil
}

// WriteBinary writes addrs to path sorted and without repeats. It writes a temporary file and
// renames it over the old one, so a reader never sees half a file.
func WriteBinary(path string, addrs []base.Address) error {
	seen := make(map[base.Address]bool, len(addrs))
	unique := make([]base.Address, 0, len(addrs))
	for _, a := range addrs {
		if !seen[a] && !a.IsZero() {
			seen[a] = true
			unique = append(unique, a)
		}
	}
	sort.Slice(unique, func(i, j int) bool { return bytes.Compare(unique[i].Bytes(), unique[j].Bytes()) < 0 })
	var buf bytes.Buffer
	for _, a := range unique {
		buf.Write(a.Bytes())
	}
	if err := file.EstablishFolder(filepath.Dir(path)); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// ReadText reads a facts file: on each line an address, then its kind and behaviours as words
// (nft-count, nft-id, rebasing); anything after # is a comment; blank lines are skipped. A missing
// file is empty. A line that isn't an address, an unknown word, or two kinds for one token is an
// error, and the file is read no further.
func ReadText(path string) (map[base.Address]Kind, map[base.Address]bool, error) {
	kinds := map[base.Address]Kind{}
	rebasing := map[base.Address]bool{}
	if !file.FileExists(path) {
		return kinds, rebasing, nil
	}
	fh, err := os.Open(path)
	if err != nil {
		return kinds, rebasing, err
	}
	defer fh.Close()
	scanner := bufio.NewScanner(fh)
	for n := 1; scanner.Scan(); n++ {
		line := scanner.Text()
		if i := strings.Index(line, "#"); i >= 0 {
			line = line[:i]
		}
		words := strings.Fields(line)
		if len(words) == 0 {
			continue
		}
		where := fmt.Sprintf("%s line %d", path, n)
		if !strings.HasPrefix(words[0], "0x") || !base.IsValidAddress(words[0]) {
			return kinds, rebasing, fmt.Errorf("%s: %q is not an address", where, words[0])
		}
		addr := base.HexToAddress(words[0])
		if len(words) == 1 {
			return kinds, rebasing, fmt.Errorf("%s: %s has no facts", where, words[0])
		}
		for _, word := range words[1:] {
			kind := KindNone
			switch word {
			case wordNftCount:
				kind = KindNftCount
			case wordNftId:
				kind = KindNftId
			case wordRebasing:
				rebasing[addr] = true
				continue
			default:
				return kinds, rebasing, fmt.Errorf("%s: unknown fact %q (want %s, %s or %s)", where, word, wordNftCount, wordNftId, wordRebasing)
			}
			if old, ok := kinds[addr]; ok && old != kind {
				return kinds, rebasing, fmt.Errorf("%s: %s has two kinds", where, words[0])
			}
			kinds[addr] = kind
		}
	}
	return kinds, rebasing, scanner.Err()
}
