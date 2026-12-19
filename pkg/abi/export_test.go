package abi

import (
	"os"
	"path/filepath"
)

// LoadTestFile reads an ABI file the way a known file is read. Tests only.
func LoadTestFile(path string, abiMap *SelectorSyncMap) error {
	return loadAbiFromKnownFile(path, abiMap)
}

// RoundTripKnownCache builds known.bin from the files, writes it to disc, reads it back and
// returns a map that answers from it, the way chifra reloads the known set on a later run.
// Tests only.
func RoundTripKnownCache(paths ...string) (*SelectorSyncMap, error) {
	entries, err := collectKnownEntries(paths)
	if err != nil {
		return nil, err
	}
	data, err := buildKnownTable(entries)
	if err != nil {
		return nil, err
	}

	path := filepath.Join(os.TempDir(), "known-roundtrip.bin")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return nil, err
	}
	defer os.Remove(path)
	reread, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	table, err := openKnownTable(reread)
	if err != nil {
		return nil, err
	}
	reloaded := &SelectorSyncMap{}
	reloaded.attachKnown(table)
	return reloaded, nil
}
