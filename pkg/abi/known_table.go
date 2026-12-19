package abi

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/file"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/version"
	"github.com/ethereum/go-ethereum/accounts/abi"
)

// known.bin holds the known ABI set as two fixed-width tables and a text region. Every number
// is little-endian.
//
//	header      24 bytes   magic (uint32, file.MagicNumber) and file version (uint64, chifra's
//	                       library version), as the caches begin; then function count (uint32),
//	                       event count (uint32) and text start (uint32, from file start)
//	functions   12 bytes   per entry: four-byte selector, text offset (uint32), text length (uint32)
//	events      40 bytes   per entry: 32-byte topic, text offset (uint32), text length (uint32)
//	text        the definitions' original JSON, compacted, back to back
//
// Text offsets count from the start of the text region. Each table is sorted by its code, and
// definitions that share a code sit together in order of preference. chifra reads the whole file
// into memory once; a lookup searches the right table by halves and parses only the definitions
// it finds. Each definition is the JSON entry from a known file, so go-ethereum reads it exactly as
// it reads the file and nothing is lost along the way. A file written by any other version of
// chifra is rebuilt.
const (
	knownHeaderSize     = 4 + 8 + 4 + 4 + 4
	knownFuncEntrySize  = 4 + 8
	knownEventEntrySize = 32 + 8
)

var errKnownTable = errors.New("known.bin is not a readable known ABI table")

// knownHeader begins known.bin. Its first two fields match a cache item's header.
type knownHeader struct {
	Magic       uint32
	FileVersion uint64
	NFuncs      uint32
	NEvents     uint32
	TextAt      uint32
}

var knownFileVersion = func() uint64 {
	ver := version.NewVersion(version.LibraryVersion)
	return ver.Uint64()
}()

// knownEntry is one definition bound for known.bin: its code (4 or 32 bytes) and its JSON text
type knownEntry struct {
	code []byte
	text []byte
}

// knownTable is known.bin read into memory
type knownTable struct {
	data     []byte
	nFuncs   int
	nEvents  int
	funcsAt  int
	eventsAt int
	textAt   int
}

// buildKnownTable lays out the entries as known.bin. Entries arrive in order of preference;
// sorting keeps that order among entries that share a code.
func buildKnownTable(entries []knownEntry) ([]byte, error) {
	funcs := make([]knownEntry, 0, len(entries))
	events := make([]knownEntry, 0, len(entries))
	for _, e := range entries {
		switch len(e.code) {
		case 4:
			funcs = append(funcs, e)
		case 32:
			events = append(events, e)
		default:
			return nil, fmt.Errorf("known ABI code has %d bytes; want 4 or 32", len(e.code))
		}
	}
	byCode := func(list []knownEntry) {
		sort.SliceStable(list, func(i, j int) bool { return bytes.Compare(list[i].code, list[j].code) < 0 })
	}
	byCode(funcs)
	byCode(events)

	textAt := knownHeaderSize + len(funcs)*knownFuncEntrySize + len(events)*knownEventEntrySize
	out := bytes.Buffer{}
	text := bytes.Buffer{}
	header := knownHeader{
		Magic:       file.MagicNumber,
		FileVersion: knownFileVersion,
		NFuncs:      uint32(len(funcs)),
		NEvents:     uint32(len(events)),
		TextAt:      uint32(textAt),
	}
	if err := binary.Write(&out, binary.LittleEndian, &header); err != nil {
		return nil, err
	}
	for _, list := range [][]knownEntry{funcs, events} {
		for _, e := range list {
			out.Write(e.code)
			if err := binary.Write(&out, binary.LittleEndian, []uint32{uint32(text.Len()), uint32(len(e.text))}); err != nil {
				return nil, err
			}
			text.Write(e.text)
		}
	}
	out.Write(text.Bytes())
	return out.Bytes(), nil
}

// openKnownTable checks the bytes of known.bin and wraps them for lookups
func openKnownTable(data []byte) (*knownTable, error) {
	if len(data) < knownHeaderSize {
		return nil, errKnownTable
	}
	header := knownHeader{}
	if err := binary.Read(bytes.NewReader(data[:knownHeaderSize]), binary.LittleEndian, &header); err != nil {
		return nil, errKnownTable
	}
	if header.Magic != file.MagicNumber || header.FileVersion != knownFileVersion {
		return nil, errKnownTable
	}
	t := &knownTable{
		data:    data,
		nFuncs:  int(header.NFuncs),
		nEvents: int(header.NEvents),
		funcsAt: knownHeaderSize,
		textAt:  int(header.TextAt),
	}
	t.eventsAt = t.funcsAt + t.nFuncs*knownFuncEntrySize
	if t.textAt != t.eventsAt+t.nEvents*knownEventEntrySize || t.textAt > len(data) {
		return nil, errKnownTable
	}
	textLen := len(data) - t.textAt
	for i := 0; i < t.nFuncs+t.nEvents; i++ {
		off, n := t.span(i)
		if off+n > textLen {
			return nil, errKnownTable
		}
	}
	return t, nil
}

// entry returns where entry i (functions first, then events) starts and how wide its code is
func (t *knownTable) entry(i int) (at, codeLen int) {
	if i < t.nFuncs {
		return t.funcsAt + i*knownFuncEntrySize, 4
	}
	return t.eventsAt + (i-t.nFuncs)*knownEventEntrySize, 32
}

func (t *knownTable) code(i int) []byte {
	at, codeLen := t.entry(i)
	return t.data[at : at+codeLen]
}

func (t *knownTable) span(i int) (off, n int) {
	at, codeLen := t.entry(i)
	off = int(binary.LittleEndian.Uint32(t.data[at+codeLen:]))
	n = int(binary.LittleEndian.Uint32(t.data[at+codeLen+4:]))
	return
}

func (t *knownTable) text(i int) []byte {
	off, n := t.span(i)
	return t.data[t.textAt+off : t.textAt+off+n]
}

// lookup returns the JSON text of every definition for the encoding, most preferred first
func (t *knownTable) lookup(encoding string) [][]byte {
	code, err := hex.DecodeString(strings.TrimPrefix(encoding, "0x"))
	if err != nil {
		return nil
	}
	first, count := 0, 0
	switch len(code) {
	case 4:
		first, count = 0, t.nFuncs
	case 32:
		first, count = t.nFuncs, t.nEvents
	default:
		return nil
	}
	i := first + sort.Search(count, func(k int) bool { return bytes.Compare(t.code(first+k), code) >= 0 })
	var texts [][]byte
	for ; i < first+count && bytes.Equal(t.code(i), code); i++ {
		texts = append(texts, t.text(i))
	}
	return texts
}

// encodings returns every code in the table, once each, as chifra writes encodings
func (t *knownTable) encodings() []string {
	ret := make([]string, 0, t.nFuncs+t.nEvents)
	for i := 0; i < t.nFuncs+t.nEvents; i++ {
		if i > 0 && bytes.Equal(t.code(i), t.code(i-1)) {
			continue
		}
		ret = append(ret, "0x"+hex.EncodeToString(t.code(i)))
	}
	return ret
}

// parseAbiEntry reads one JSON entry of an ABI file. It returns nil for an entry chifra does
// not use (a constructor, an error, ...) or cannot read.
func parseAbiEntry(entry []byte) *types.Function {
	one, err := abi.JSON(bytes.NewReader(append(append([]byte{'['}, entry...), ']')))
	if err != nil {
		return nil
	}
	for _, method := range one.Methods {
		return types.FunctionFromAbiMethod(&method)
	}
	for _, ethEvent := range one.Events {
		return types.FunctionFromAbiEvent(&ethEvent)
	}
	return nil
}

// abiFileEntries returns the entries of an ABI file in file order. The whole file must parse,
// as before; a broken file adds nothing.
func abiFileEntries(data []byte) ([]json.RawMessage, error) {
	if _, err := abi.JSON(bytes.NewReader(data)); err != nil {
		return nil, err
	}
	var entries []json.RawMessage
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, err
	}
	return entries, nil
}

// collectKnownEntries reads the known files in order of preference and returns each distinct
// definition once, in that order, with its compacted JSON
func collectKnownEntries(paths []string) ([]knownEntry, error) {
	var ret []knownEntry
	seen := map[string]bool{}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		entries, err := abiFileEntries(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		for _, entry := range entries {
			function := parseAbiEntry(entry)
			if function == nil {
				continue
			}
			key := function.Encoding + " " + definitionKey(function)
			if seen[key] {
				continue
			}
			seen[key] = true
			code, err := hex.DecodeString(strings.TrimPrefix(function.Encoding, "0x"))
			if err != nil {
				return nil, fmt.Errorf("%s: %w", path, err)
			}
			text := bytes.Buffer{}
			if err := json.Compact(&text, entry); err != nil {
				return nil, fmt.Errorf("%s: %w", path, err)
			}
			ret = append(ret, knownEntry{code: code, text: text.Bytes()})
		}
	}
	return ret, nil
}
