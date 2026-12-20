package abi

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/file"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// Guesses are bare signatures (a name and input types, nothing more) for four-bytes and event
// topics that no known definition covers. They are made by dev-tools/freshenKnown (guesses),
// installed as abis/guesses/guesses.tsv, and used only when nothing else decodes a record. A
// record decoded with one is marked as a guess.
//
// guesses.bin is built from guesses.tsv into the ABI cache, the way known.bin is built from the
// known files, and rebuilt when the text file is newer or chifra's version changes. known.bin is
// separate and unchanged. Every number is little-endian.
//
//	header      24 bytes   magic (uint32), file version (uint64, chifra's library version),
//	                       function count, event count, text start (uint32 each)
//	functions   16 bytes   per entry: four-byte, text offset, text length (uint32 each), then
//	                       head slots and variable-size parts (uint16 each), the shape the data
//	                       must have: exactly 32 bytes per head slot if there are no
//	                       variable-size parts, at least that plus 32 per part if there are
//	events      40 bytes   per entry: 32-byte topic, text offset, text length (uint32 each)
//	text        the signatures, back to back
//
// Each table is sorted by code; signatures that share a code sit together.
const (
	guessHeaderSize     = 4 + 8 + 4 + 4 + 4
	guessFuncEntrySize  = 4 + 8 + 4
	guessEventEntrySize = 32 + 8
	guessesText         = "guesses/guesses.tsv"
	guessesBin          = "guesses.bin"
)

var errGuessTable = errors.New("guesses.bin is not a readable guesses table")

type guessEntry struct {
	code      []byte
	sig       string
	head, dyn uint16
}

// GuessTable is guesses.bin read into memory
type GuessTable struct {
	data     []byte
	nFuncs   int
	nEvents  int
	funcsAt  int
	eventsAt int
	textAt   int
}

var guessTables sync.Map // chain -> *GuessTable (nil when there are no guesses)

// LoadGuesses returns the guesses for the chain, building guesses.bin when needed. It returns nil
// when there is no guesses file or it cannot be read: decoding then simply has no guesses.
func LoadGuesses(chain string) *GuessTable {
	if v, ok := guessTables.Load(chain); ok {
		t, _ := v.(*GuessTable)
		return t
	}
	t := loadGuesses(chain)
	guessTables.Store(chain, t)
	return t
}

func loadGuesses(chain string) *GuessTable {
	textPath := PathToKnownAbis(guessesText)
	textInfo, err := os.Stat(textPath)
	if err != nil {
		return nil
	}
	binPath := PathToAbisCache(chain, guessesBin)
	if binInfo, err := os.Stat(binPath); err == nil && binInfo.ModTime().Unix() >= textInfo.ModTime().Unix() {
		if data, err := os.ReadFile(binPath); err == nil {
			if t, err := OpenGuessTable(data); err == nil {
				return t
			}
		}
	}
	text, err := os.ReadFile(textPath)
	if err != nil {
		return nil
	}
	data, err := BuildGuessTable(text)
	if err != nil {
		return nil
	}
	t, err := OpenGuessTable(data)
	if err != nil {
		return nil
	}
	_ = replaceFileContents(binPath, data)
	return t
}

// BuildGuessTable lays out the lines of guesses.tsv (kind, code, signature, count) as guesses.bin
func BuildGuessTable(text []byte) ([]byte, error) {
	var funcs, events []guessEntry
	scanner := bufio.NewScanner(bytes.NewReader(text))
	scanner.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) < 3 {
			continue
		}
		code, err := hex.DecodeString(strings.TrimPrefix(f[1], "0x"))
		if err != nil {
			continue
		}
		switch {
		case f[0] == "function" && len(code) == 4:
			_, types, ok := splitSignature(f[2])
			if !ok {
				continue
			}
			head, dyn := shapeOf(types)
			funcs = append(funcs, guessEntry{code: code, sig: f[2], head: uint16(head), dyn: uint16(dyn)})
		case f[0] == "event" && len(code) == 32:
			if _, _, ok := splitSignature(f[2]); ok {
				events = append(events, guessEntry{code: code, sig: f[2]})
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	byCode := func(list []guessEntry) {
		sort.SliceStable(list, func(i, j int) bool { return bytes.Compare(list[i].code, list[j].code) < 0 })
	}
	byCode(funcs)
	byCode(events)

	var out, text2 bytes.Buffer
	textAt := guessHeaderSize + len(funcs)*guessFuncEntrySize + len(events)*guessEventEntrySize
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
	for _, e := range funcs {
		out.Write(e.code)
		_ = binary.Write(&out, binary.LittleEndian, []uint32{uint32(text2.Len()), uint32(len(e.sig))})
		_ = binary.Write(&out, binary.LittleEndian, []uint16{e.head, e.dyn})
		text2.WriteString(e.sig)
	}
	for _, e := range events {
		out.Write(e.code)
		_ = binary.Write(&out, binary.LittleEndian, []uint32{uint32(text2.Len()), uint32(len(e.sig))})
		text2.WriteString(e.sig)
	}
	out.Write(text2.Bytes())
	return out.Bytes(), nil
}

// OpenGuessTable checks the bytes of guesses.bin and wraps them for lookups
func OpenGuessTable(data []byte) (*GuessTable, error) {
	if len(data) < guessHeaderSize {
		return nil, errGuessTable
	}
	header := knownHeader{}
	if err := binary.Read(bytes.NewReader(data[:guessHeaderSize]), binary.LittleEndian, &header); err != nil {
		return nil, errGuessTable
	}
	if header.Magic != file.MagicNumber || header.FileVersion != knownFileVersion {
		return nil, errGuessTable
	}
	t := &GuessTable{data: data, nFuncs: int(header.NFuncs), nEvents: int(header.NEvents), funcsAt: guessHeaderSize, textAt: int(header.TextAt)}
	t.eventsAt = t.funcsAt + t.nFuncs*guessFuncEntrySize
	if t.textAt != t.eventsAt+t.nEvents*guessEventEntrySize || t.textAt > len(data) {
		return nil, errGuessTable
	}
	for i := 0; i < t.nFuncs+t.nEvents; i++ {
		off, n := t.span(i)
		if t.textAt+off+n > len(data) {
			return nil, errGuessTable
		}
	}
	return t, nil
}

func (t *GuessTable) entry(i int) (at, codeLen int) {
	if i < t.nFuncs {
		return t.funcsAt + i*guessFuncEntrySize, 4
	}
	return t.eventsAt + (i-t.nFuncs)*guessEventEntrySize, 32
}

func (t *GuessTable) code(i int) []byte {
	at, n := t.entry(i)
	return t.data[at : at+n]
}

func (t *GuessTable) span(i int) (off, n int) {
	at, codeLen := t.entry(i)
	return int(binary.LittleEndian.Uint32(t.data[at+codeLen:])), int(binary.LittleEndian.Uint32(t.data[at+codeLen+4:]))
}

func (t *GuessTable) sig(i int) string {
	off, n := t.span(i)
	return string(t.data[t.textAt+off : t.textAt+off+n])
}

// shape returns a function entry's head slots and variable-size parts
func (t *GuessTable) shape(i int) (int, int) {
	at, _ := t.entry(i)
	return int(binary.LittleEndian.Uint16(t.data[at+12:])), int(binary.LittleEndian.Uint16(t.data[at+14:]))
}

// matches returns the indexes of the entries for a code
func (t *GuessTable) matches(code []byte) []int {
	first, count := 0, t.nFuncs
	if len(code) == 32 {
		first, count = t.nFuncs, t.nEvents
	} else if len(code) != 4 {
		return nil
	}
	i := first + sort.Search(count, func(k int) bool { return bytes.Compare(t.code(first+k), code) >= 0 })
	var ret []int
	for ; i < first+count && bytes.Equal(t.code(i), code); i++ {
		ret = append(ret, i)
	}
	return ret
}

// Functions returns a definition for each guessed signature of the four-byte whose shape fits
// nBytes of input data (after the four-byte), or with allowExtra could hold it with bytes to
// spare. The caller still checks how each fits.
func (t *GuessTable) Functions(selector string, nBytes int, allowExtra bool) []*types.Function {
	if t == nil {
		return nil
	}
	code, err := hex.DecodeString(strings.TrimPrefix(selector, "0x"))
	if err != nil || len(code) != 4 {
		return nil
	}
	var ret []*types.Function
	for _, i := range t.matches(code) {
		head, dyn := t.shape(i)
		if !shapeFits(head, dyn, nBytes, allowExtra) {
			continue
		}
		if f := guessDefinition("function", t.sig(i), nil); f != nil {
			ret = append(ret, f)
		}
	}
	return ret
}

// Events returns a definition for each guessed signature of the topic and each way of choosing
// nIndexed of its inputs as indexed whose remaining inputs fit nBytes of data. A bare signature
// does not say which inputs are indexed; the caller keeps a guess only if exactly one fits.
func (t *GuessTable) Events(topic string, nIndexed, nBytes int, allowExtra bool) []*types.Function {
	if t == nil {
		return nil
	}
	code, err := hex.DecodeString(strings.TrimPrefix(topic, "0x"))
	if err != nil || len(code) != 32 {
		return nil
	}
	var ret []*types.Function
	for _, i := range t.matches(code) {
		sig := t.sig(i)
		_, types, ok := splitSignature(sig)
		if !ok || nIndexed > len(types) {
			continue
		}
		indexed := make([]bool, len(types))
		var choose func(at, left int)
		choose = func(at, left int) {
			if at == len(types) {
				if left != 0 {
					return
				}
				rest := []string{}
				for k, ix := range indexed {
					if !ix {
						rest = append(rest, types[k])
					}
				}
				head, dyn := shapeOf(rest)
				if shapeFits(head, dyn, nBytes, allowExtra) {
					if f := guessDefinition("event", sig, append([]bool{}, indexed...)); f != nil {
						ret = append(ret, f)
					}
				}
				return
			}
			if left > 0 {
				indexed[at] = true
				choose(at+1, left-1)
				indexed[at] = false
			}
			choose(at+1, left)
		}
		choose(0, nIndexed)
	}
	return ret
}

// ---------------------------------------------------------------- signatures and shapes

// splitSignature splits name(type,type) into its name and top-level types
func splitSignature(sig string) (string, []string, bool) {
	open := strings.Index(sig, "(")
	if open <= 0 || !strings.HasSuffix(sig, ")") {
		return "", nil, false
	}
	return sig[:open], splitTypes(sig[open+1 : len(sig)-1]), true
}

// splitTypes splits a type list on its top-level commas
func splitTypes(s string) []string {
	if s == "" {
		return nil
	}
	var out []string
	depth, start := 0, 0
	for i, c := range s {
		switch c {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	return append(out, s[start:])
}

// typeSlots is how many 32-byte head slots a type takes, and whether it is variable-size
func typeSlots(t string) (int, bool) {
	if strings.HasSuffix(t, "]") {
		i := strings.LastIndex(t, "[")
		inner, n := t[:i], t[i+1:len(t)-1]
		if n == "" {
			return 1, true
		}
		k, err := strconv.Atoi(n)
		if err != nil {
			return 1, true
		}
		s, dyn := typeSlots(inner)
		if dyn {
			return 1, true
		}
		return k * s, false
	}
	if strings.HasPrefix(t, "(") && strings.HasSuffix(t, ")") {
		total, dyn := 0, false
		for _, p := range splitTypes(t[1 : len(t)-1]) {
			s, d := typeSlots(p)
			total += s
			dyn = dyn || d
		}
		if dyn {
			return 1, true
		}
		return total, false
	}
	if t == "bytes" || t == "string" {
		return 1, true
	}
	return 1, false
}

func shapeOf(types []string) (head, dyn int) {
	for _, t := range types {
		s, d := typeSlots(t)
		head += s
		if d {
			dyn++
		}
	}
	return
}

// shapeFits says whether n bytes of data can hold a shape; with allowExtra, extra bytes may follow
func shapeFits(head, dyn, n int, allowExtra bool) bool {
	if allowExtra {
		return n >= 32*(head+dyn)
	}
	if n < 0 || n%32 != 0 {
		return false
	}
	if dyn == 0 {
		return n == 32*head
	}
	return n >= 32*(head+dyn)
}

// guessDefinition turns a bare signature into a definition with unnamed inputs and no outputs
func guessDefinition(kind, sig string, indexed []bool) *types.Function {
	name, typeList, ok := splitSignature(sig)
	if !ok {
		return nil
	}
	inputs := make([]map[string]any, 0, len(typeList))
	for k, t := range typeList {
		arg := argumentJSON(t)
		if kind == "event" {
			arg["indexed"] = k < len(indexed) && indexed[k]
		}
		inputs = append(inputs, arg)
	}
	entry := map[string]any{"type": kind, "name": name, "inputs": inputs}
	if kind == "function" {
		entry["outputs"] = []any{}
		entry["stateMutability"] = "nonpayable"
	} else {
		entry["anonymous"] = false
	}
	b, err := json.Marshal(entry)
	if err != nil {
		return nil
	}
	return parseAbiEntry(b)
}

// argumentJSON writes one type as an ABI argument, spelling tuples out as components
func argumentJSON(t string) map[string]any {
	if strings.HasPrefix(t, "(") {
		depth, end := 0, -1
		for i, c := range t {
			if c == '(' {
				depth++
			} else if c == ')' {
				depth--
				if depth == 0 {
					end = i
					break
				}
			}
		}
		if end > 0 {
			// go-ethereum needs every part of a tuple named; they get the labels unnamed inputs print with
			comps := []map[string]any{}
			for k, p := range splitTypes(t[1:end]) {
				comp := argumentJSON(p)
				comp["name"] = "val_" + strconv.Itoa(k)
				comps = append(comps, comp)
			}
			return map[string]any{"name": "", "type": "tuple" + t[end+1:], "components": comps}
		}
	}
	return map[string]any{"name": "", "type": t}
}
