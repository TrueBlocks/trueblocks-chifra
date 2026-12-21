package abi

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
)

// A "no ABI" note is saved in the ABI cache in place of an ABI when every source asked said the
// contract is not verified. It names the sources that said no, so a source added later (or an
// Etherscan key added later) is asked, and the others are not asked again:
//
//	[{"name":"AbiNotFound","type":"function","sources":["etherscan","sourcify"]}]
//
// The older note, AbiNotFound, names no sources. Etherscan was the only source then, so it
// counts as Etherscan having said no.

// noteMaxSize: a file bigger than this is an ABI, never a note.
const noteMaxSize = 256

const (
	sourceSourcify  = "sourcify"
	sourceEtherscan = "etherscan"
)

type noteEntry struct {
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	Sources []string `json:"sources,omitempty"`
}

// noteText returns the note for the sources that said no, sorted and without repeats.
func noteText(saidNo []string) string {
	sources := slices.Clone(saidNo)
	slices.Sort(sources)
	sources = slices.Compact(sources)
	b, _ := json.Marshal([]noteEntry{{Name: "AbiNotFound", Type: "function", Sources: sources}})
	return string(b)
}

// readNote says whether data is a "no ABI" note and, if so, which sources said no.
func readNote(data []byte) (isNote bool, saidNo []string) {
	if len(data) > noteMaxSize {
		return false, nil
	}
	var entries []noteEntry
	if err := json.Unmarshal(data, &entries); err != nil || len(entries) != 1 || entries[0].Name != "AbiNotFound" {
		return false, nil
	}
	if len(entries[0].Sources) == 0 {
		return true, []string{sourceEtherscan}
	}
	return true, entries[0].Sources
}

// readNoteFile is readNote for a file. A missing or large file is not a note.
func readNoteFile(path string) (isNote bool, saidNo []string) {
	info, err := os.Stat(path)
	if err != nil || info.Size() > noteMaxSize {
		return false, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false, nil
	}
	return readNote(data)
}

// IsNoteOrEmpty says whether the ABI file at path is a "no ABI" note, old or new, or empty.
func IsNoteOrEmpty(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.Size() > noteMaxSize {
		return false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return true
	}
	isNote, _ := readNote(data)
	return isNote
}

// notYetAsked returns the sources that a note does not name.
func notYetAsked(sources []abiSource, saidNo []string) []abiSource {
	var ret []abiSource
	for _, s := range sources {
		if !slices.Contains(saidNo, s.name) {
			ret = append(ret, s)
		}
	}
	return ret
}
