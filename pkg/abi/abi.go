package abi

import (
	"fmt"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// SelectorSyncMap holds, for each encoding (a four-byte selector or an event topic), every
// distinct definition known for it, in order of preference. Different contracts sometimes use
// one encoding with different outputs or indexed arguments; decoding tries the definitions in
// order and keeps the first that fits the data exactly (see pkg/articulate).
type SelectorSyncMap struct {
	sync.Map
	mu     sync.Mutex  // serializes changes to a list; reads take a copy
	known  *knownTable // the known set (known.bin), asked once per encoding
	pulled sync.Map    // encodings whose known definitions are already in the map
}

// attachKnown makes the known set available. Its definitions for an encoding join the map the
// first time that encoding is asked for or added to, behind any definitions already held.
func (abiMap *SelectorSyncMap) attachKnown(table *knownTable) {
	abiMap.mu.Lock()
	defer abiMap.mu.Unlock()
	abiMap.known = table
}

// pullKnown brings the known definitions for the encoding into the map, once
func (abiMap *SelectorSyncMap) pullKnown(encoding string) {
	if _, done := abiMap.pulled.Load(encoding); done {
		return
	}
	abiMap.mu.Lock()
	defer abiMap.mu.Unlock()
	if abiMap.known == nil {
		return
	}
	if _, done := abiMap.pulled.Load(encoding); done {
		return
	}
	for _, text := range abiMap.known.lookup(encoding) {
		if function := parseAbiEntry(text); function != nil {
			function.MarkKnown()
			abiMap.insertLocked(encoding, function, false)
		}
	}
	abiMap.pulled.Store(encoding, true)
}

// pullAllKnown brings every known definition into the map, for callers that list them all
func (abiMap *SelectorSyncMap) pullAllKnown() {
	abiMap.mu.Lock()
	table := abiMap.known
	abiMap.mu.Unlock()
	if table == nil {
		return
	}
	for _, encoding := range table.encodings() {
		abiMap.pullKnown(encoding)
	}
}

func (abiMap *SelectorSyncMap) loadList(encoding string) []*types.Function {
	if list, ok := abiMap.Load(encoding); ok {
		return list.([]*types.Function)
	}
	return nil
}

// GetValue returns the preferred definition for the encoding, or nil
func (abiMap *SelectorSyncMap) GetValue(encoding string) *types.Function {
	if list := abiMap.GetValues(encoding); len(list) > 0 {
		return list[0]
	}
	return nil
}

// GetValues returns every definition for the encoding, most preferred first
func (abiMap *SelectorSyncMap) GetValues(encoding string) []*types.Function {
	abiMap.pullKnown(encoding)
	return abiMap.loadList(encoding)
}

// SetValue makes the definition the preferred one for its encoding, keeping the others behind it.
// Decoding never uses it: there the known set is frozen and first (see AddValue).
func (abiMap *SelectorSyncMap) SetValue(encoding string, function *types.Function) {
	abiMap.insert(encoding, function, true)
}

// AddValue adds the definition after those already held for its encoding. Decoding uses it for
// every source: the known set comes first and is never overridden, then each contract ABI met
// in the run, in the order met, serving every contract with the same encoding.
func (abiMap *SelectorSyncMap) AddValue(encoding string, function *types.Function) {
	abiMap.insert(encoding, function, false)
}

func (abiMap *SelectorSyncMap) insert(encoding string, function *types.Function, first bool) {
	abiMap.pullKnown(encoding)
	abiMap.mu.Lock()
	defer abiMap.mu.Unlock()
	abiMap.insertLocked(encoding, function, first)
}

func (abiMap *SelectorSyncMap) insertLocked(encoding string, function *types.Function, first bool) {
	key := definitionKey(function)
	old := abiMap.loadList(encoding)
	list := make([]*types.Function, 0, len(old)+1)
	if first {
		list = append(list, function)
	}
	for _, f := range old {
		if definitionKey(f) == key {
			if first {
				continue // the new copy, now at the front, replaces it
			}
			return // already held; keep its place
		}
		list = append(list, f)
	}
	if !first {
		list = append(list, function)
	}
	abiMap.Store(encoding, list) // a new slice, so copies handed out earlier never change
}

// definitionKey identifies a definition by everything that changes how it decodes or reads
func definitionKey(f *types.Function) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "%s %s %s", f.FunctionType, f.Signature, f.StateMutability)
	writeParams(&sb, "(", f.Inputs)
	writeParams(&sb, "->(", f.Outputs)
	return sb.String()
}

func writeParams(sb *strings.Builder, open string, params []types.Parameter) {
	sb.WriteString(open)
	for _, p := range params {
		fmt.Fprintf(sb, "%s %s", p.ParameterType, p.Name)
		if p.Indexed {
			sb.WriteString(" indexed")
		}
		if len(p.Components) > 0 {
			writeParams(sb, "(", p.Components)
		}
		sb.WriteString(",")
	}
	sb.WriteString(")")
}

func (abiMap *SelectorSyncMap) Count() int64 {
	abiMap.pullAllKnown()
	var cnt atomic.Int64
	countFunc := func(k any, b any) bool {
		_ = k
		_ = b
		cnt.Add(1)
		return true
	}
	abiMap.Range(countFunc)
	return cnt.Load()
}

func (abiMap *SelectorSyncMap) Keys() []string {
	ret := make([]string, 0, abiMap.Count())
	visit := func(k any, b any) bool {
		_ = b
		name, _ := k.(string)
		ret = append(ret, name)
		return true
	}
	abiMap.Range(visit)
	return ret
}

// Values returns every definition held, each encoding's in order of preference
func (abiMap *SelectorSyncMap) Values() []types.Function {
	ret := make([]types.Function, 0, abiMap.Count())
	visit := func(k any, b any) bool {
		_ = k
		list, _ := b.([]*types.Function)
		for _, function := range list {
			ret = append(ret, *function)
		}
		return true
	}
	abiMap.Range(visit)
	return ret
}

type AddressSyncMap struct {
	sync.Map
}

func (addrMap *AddressSyncMap) GetValue(addr base.Address) bool {
	if set, ok := addrMap.Load(addr); !ok {
		return false
	} else {
		return set.(bool)
	}
}

func (addrMap *AddressSyncMap) SetValue(addr base.Address, set bool) {
	addrMap.Store(addr, set)
}

func (addrMap *AddressSyncMap) Count() int64 {
	var cnt atomic.Int64
	countFunc := func(k any, b any) bool {
		_ = k
		_ = b
		cnt.Add(1)
		return true
	}
	addrMap.Range(countFunc)
	return cnt.Load()
}

func (addrMap *AddressSyncMap) Keys() []base.Address {
	ret := make([]base.Address, 0, addrMap.Count())
	visit := func(k any, b any) bool {
		_ = b
		addr, _ := k.(base.Address)
		ret = append(ret, addr)
		return true
	}
	addrMap.Range(visit)
	return ret
}

func (addrMap *AddressSyncMap) Values() []bool {
	ret := make([]bool, 0, addrMap.Count())
	visit := func(k any, b any) bool {
		_ = k
		set, _ := b.(bool)
		ret = append(ret, set)
		return true
	}
	addrMap.Range(visit)
	return ret
}
