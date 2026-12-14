package index

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/file"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// writeTestChunk writes a minimal index chunk (header, address table, appearance table) with
// three addresses. Addresses a and b share transaction 10.1; b and c share 12.0.
func writeTestChunk(t *testing.T, path string) map[string]base.Address {
	t.Helper()
	addrs := map[string]base.Address{
		"a": base.HexToAddress("0x1000000000000000000000000000000000000001"),
		"b": base.HexToAddress("0x2000000000000000000000000000000000000002"),
		"c": base.HexToAddress("0x3000000000000000000000000000000000000003"),
	}
	appsA := []types.AppRecord{{BlockNumber: 10, TransactionIndex: 1}, {BlockNumber: 11, TransactionIndex: 4}}
	appsB := []types.AppRecord{{BlockNumber: 10, TransactionIndex: 1}, {BlockNumber: 12, TransactionIndex: 0}}
	appsC := []types.AppRecord{{BlockNumber: 12, TransactionIndex: 0}}

	addrTable := []types.AddrRecord{
		{Address: addrs["a"], Offset: 0, Count: 2},
		{Address: addrs["b"], Offset: 2, Count: 2},
		{Address: addrs["c"], Offset: 4, Count: 1},
	}
	appTable := slices.Concat(appsA, appsB, appsC)
	header := indexHeader{Magic: file.MagicNumber, AddressCount: 3, AppearanceCount: uint32(len(appTable))}

	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for _, v := range []any{&header, addrTable, appTable} {
		if err := binary.Write(f, binary.LittleEndian, v); err != nil {
			t.Fatal(err)
		}
	}
	return addrs
}

func TestReverseChunk(t *testing.T) {
	dir := t.TempDir()
	chunkPath := filepath.Join(dir, "finalized", "000000010-000000012.bin")
	revPath := filepath.Join(dir, "reverse", "000000010-000000012.bin")
	addrs := writeTestChunk(t, chunkPath)

	chunk, err := OpenIndex(chunkPath, false)
	if err != nil {
		t.Fatal(err)
	}
	defer chunk.Close()

	if !IsReverseChunkStale(chunkPath, revPath) {
		t.Fatal("a missing reverse chunk should be stale")
	}
	rev, err := OpenReverseChunk(&chunk, revPath)
	if err != nil {
		t.Fatal(err)
	}
	defer rev.Close()

	info, _ := os.Stat(revPath)
	if info.Size() != ReverseHeaderWidth+5*ReverseRecordWidth {
		t.Errorf("reverse chunk size = %d, want %d", info.Size(), ReverseHeaderWidth+5*ReverseRecordWidth)
	}
	if info.Mode().Perm() != 0644 {
		t.Errorf("reverse chunk permissions = %v, want -rw-r--r--", info.Mode().Perm())
	}
	if h := rev.Header; h.Version != ReverseChunkVersion || h.First != 10 || h.Last != 12 || h.AddressCount != 3 || h.AppearanceCount != 5 {
		t.Errorf("unexpected header %+v", h)
	}
	if IsReverseChunkStale(chunkPath, revPath) {
		t.Error("a freshly built reverse chunk should not be stale")
	}

	neighbors := func(blk, tx uint32) []base.Address {
		positions, err := rev.FindTransaction(blk, tx)
		if err != nil {
			t.Fatal(err)
		}
		ret := []base.Address{}
		for _, p := range positions {
			addr, err := chunk.AddressAtPosition(p)
			if err != nil {
				t.Fatal(err)
			}
			ret = append(ret, addr)
		}
		return ret
	}

	cases := []struct {
		blk, tx uint32
		want    []base.Address
	}{
		{10, 1, []base.Address{addrs["a"], addrs["b"]}},
		{11, 4, []base.Address{addrs["a"]}},
		{12, 0, []base.Address{addrs["b"], addrs["c"]}},
		{11, 0, []base.Address{}},
		{9, 0, []base.Address{}},
		{13, 0, []base.Address{}},
	}
	for _, c := range cases {
		if got := neighbors(c.blk, c.tx); !slices.Equal(got, c.want) {
			t.Errorf("transaction %d.%d: got %v, want %v", c.blk, c.tx, got, c.want)
		}
	}

	if _, err := chunk.AddressAtPosition(5); err == nil {
		t.Error("a position past the last appearance should fail")
	}

	// A chunk modified after its reverse chunk makes the reverse chunk stale.
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(chunkPath, later, later); err != nil {
		t.Fatal(err)
	}
	if !IsReverseChunkStale(chunkPath, revPath) {
		t.Error("a reverse chunk older than its chunk should be stale")
	}
}

func TestReverseChunkVersionRebuild(t *testing.T) {
	dir := t.TempDir()
	chunkPath := filepath.Join(dir, "finalized", "000000010-000000012.bin")
	revPath := filepath.Join(dir, "reverse", "000000010-000000012.bin")
	writeTestChunk(t, chunkPath)

	chunk, err := OpenIndex(chunkPath, false)
	if err != nil {
		t.Fatal(err)
	}
	defer chunk.Close()
	if err := BuildReverseChunk(&chunk, revPath); err != nil {
		t.Fatal(err)
	}

	// Overwrite the version in place; the file stays newer than the chunk.
	f, err := os.OpenFile(revPath, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteAt([]byte{99, 0, 0, 0}, 4); err != nil {
		t.Fatal(err)
	}
	f.Close()

	rev, err := OpenReverseChunk(&chunk, revPath)
	if err != nil {
		t.Fatal(err)
	}
	defer rev.Close()
	if rev.Header.Version != ReverseChunkVersion {
		t.Errorf("a reverse chunk with another version should be rebuilt, got version %d", rev.Header.Version)
	}
}
