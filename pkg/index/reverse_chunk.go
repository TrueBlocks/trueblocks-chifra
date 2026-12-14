// Copyright 2021 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.

package index

import (
	"cmp"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/config"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/file"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// A reverse chunk is a copy of an index chunk's appearance table sorted by block number and
// transaction index instead of by address. Each record keeps the appearance's position in the
// chunk, so the chunk's address table can turn it back into an address. It answers "which
// addresses appear in this transaction?", which the chunk itself can only answer by reading
// every appearance. A reverse chunk is built the first time it is needed and kept in the cache
// under the same file name as its chunk. It is stale when its chunk was modified after it.

const (
	// ReverseChunkVersion is the layout version written in every reverse chunk's header. Change it
	// whenever the layout changes; a reverse chunk with any other version is rebuilt.
	ReverseChunkVersion = uint32(1)
	// ReverseHeaderWidth is the size of a reverse chunk's header
	ReverseHeaderWidth = 56
	// ReverseRecordWidth is the size of one reverse chunk record
	ReverseRecordWidth = 12
)

// ReverseHeader starts every reverse chunk. It describes the chunk the file was built from.
type ReverseHeader struct {
	Magic           uint32
	Version         uint32
	IndexHash       base.Hash // the index chunk's own header hash (its spec version)
	First           uint32    // the chunk's first block
	Last            uint32    // the chunk's last block
	AddressCount    uint32
	AppearanceCount uint32
}

// ReverseRecord is one appearance in a reverse chunk: where it sits in the chunk's appearance
// table, and its block and transaction.
type ReverseRecord struct {
	Position         uint32
	BlockNumber      uint32
	TransactionIndex uint32
}

// ReverseChunk is an opened reverse chunk. Callers must Close it.
type ReverseChunk struct {
	File   *os.File
	Header ReverseHeader
}

// ToReversePath returns the cache path of the reverse chunk for the given index chunk path.
func ToReversePath(chain, chunkPath string) string {
	return filepath.Join(config.PathToCache(chain), "reverse", filepath.Base(ToIndexPath(chunkPath)))
}

// IsReverseChunkStale reports whether the reverse chunk at revPath must be (re)built for the index
// chunk at chunkPath: it is missing, or the chunk was modified after it was written.
func IsReverseChunkStale(chunkPath, revPath string) bool {
	if !file.FileExists(revPath) {
		return true
	}
	later, err := file.IsLaterThan(ToIndexPath(chunkPath), revPath)
	return err != nil || later
}

// OpenReverseChunk opens the reverse chunk at revPath for an already-opened index chunk, building
// it first if it is missing, stale, or written with another layout version.
func OpenReverseChunk(chunk *Index, revPath string) (*ReverseChunk, error) {
	if IsReverseChunkStale(chunk.File.Name(), revPath) {
		if err := BuildReverseChunk(chunk, revPath); err != nil {
			return nil, err
		}
	}

	rev, err := openReverseFile(revPath)
	if err == errReverseVersion {
		if err = BuildReverseChunk(chunk, revPath); err != nil {
			return nil, err
		}
		rev, err = openReverseFile(revPath)
	}
	return rev, err
}

var errReverseVersion = fmt.Errorf("reverse chunk has another layout version")

func openReverseFile(revPath string) (*ReverseChunk, error) {
	f, err := os.Open(revPath)
	if err != nil {
		return nil, err
	}
	rev := &ReverseChunk{File: f}
	if err := binary.Read(f, binary.LittleEndian, &rev.Header); err != nil {
		f.Close()
		return nil, fmt.Errorf("reading reverse chunk header %s: %w", revPath, err)
	}
	if rev.Header.Magic != file.MagicNumber {
		f.Close()
		return nil, fmt.Errorf("reverse chunk %s: %w %x %x", revPath, ErrIncorrectMagic, rev.Header.Magic, file.MagicNumber)
	}
	if rev.Header.Version != ReverseChunkVersion {
		f.Close()
		return nil, errReverseVersion
	}
	return rev, nil
}

// Close closes the reverse chunk's file.
func (rev *ReverseChunk) Close() error {
	if rev.File != nil {
		rev.File.Close()
		rev.File = nil
	}
	return nil
}

// BuildReverseChunk reads the chunk's whole appearance table, sorts it by block, transaction and
// position, and writes it to revPath. It writes under a temporary name and renames the file into
// place, so two runs building the same reverse chunk cannot leave a half-written file.
func BuildReverseChunk(chunk *Index, revPath string) error {
	nApps := chunk.Header.AppearanceCount
	if _, err := chunk.File.Seek(chunk.AppTableStart, io.SeekStart); err != nil {
		return err
	}
	apps := make([]types.AppRecord, nApps)
	if err := binary.Read(chunk.File, binary.LittleEndian, &apps); err != nil {
		return fmt.Errorf("reading appearances of %s: %w", chunk.File.Name(), err)
	}

	records := make([]ReverseRecord, nApps)
	for i, app := range apps {
		records[i] = ReverseRecord{Position: uint32(i), BlockNumber: app.BlockNumber, TransactionIndex: app.TransactionIndex}
	}
	slices.SortFunc(records, func(a, b ReverseRecord) int {
		return cmp.Or(
			cmp.Compare(a.BlockNumber, b.BlockNumber),
			cmp.Compare(a.TransactionIndex, b.TransactionIndex),
			cmp.Compare(a.Position, b.Position),
		)
	})

	header := ReverseHeader{
		Magic:           file.MagicNumber,
		Version:         ReverseChunkVersion,
		IndexHash:       chunk.Header.Hash,
		First:           uint32(chunk.Range.First),
		Last:            uint32(chunk.Range.Last),
		AddressCount:    chunk.Header.AddressCount,
		AppearanceCount: nApps,
	}

	folder := filepath.Dir(revPath)
	if err := os.MkdirAll(folder, 0755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(folder, filepath.Base(revPath)+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // a no-op once the rename succeeds

	if err = binary.Write(tmp, binary.LittleEndian, &header); err == nil {
		err = binary.Write(tmp, binary.LittleEndian, records)
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		// temporary files are created private; give it the same permissions as other cache files
		err = os.Chmod(tmp.Name(), 0644)
	}
	if err != nil {
		return fmt.Errorf("writing reverse chunk %s: %w", revPath, err)
	}
	return os.Rename(tmp.Name(), revPath)
}

// FindTransaction returns the chunk positions of every appearance in the given block and
// transaction, in position order. It is a binary search on the reverse chunk.
func (rev *ReverseChunk) FindTransaction(blockNumber, txIndex uint32) ([]uint32, error) {
	n := int(rev.Header.AppearanceCount)
	var readErr error
	readAt := func(i int) ReverseRecord {
		var rec ReverseRecord
		if readErr != nil {
			return rec
		}
		if _, err := rev.File.Seek(int64(ReverseHeaderWidth+i*ReverseRecordWidth), io.SeekStart); err != nil {
			readErr = err
			return rec
		}
		readErr = binary.Read(rev.File, binary.LittleEndian, &rec)
		return rec
	}

	start := sort.Search(n, func(i int) bool {
		rec := readAt(i)
		if rec.BlockNumber != blockNumber {
			return rec.BlockNumber > blockNumber
		}
		return rec.TransactionIndex >= txIndex
	})

	positions := []uint32{}
	for i := start; i < n; i++ {
		rec := readAt(i)
		if readErr != nil || rec.BlockNumber != blockNumber || rec.TransactionIndex != txIndex {
			break
		}
		positions = append(positions, rec.Position)
	}
	return positions, readErr
}

// AddressAtPosition returns the address that owns the appearance at the given position in the
// chunk's appearance table. Appearances are laid out in address order, so the owner is the last
// address record whose offset is at or before the position: a binary search on the address table.
func (chunk *Index) AddressAtPosition(position uint32) (base.Address, error) {
	n := int(chunk.Header.AddressCount)
	var readErr error
	readAt := func(i int) types.AddrRecord {
		var rec types.AddrRecord
		if readErr != nil {
			return rec
		}
		if _, err := chunk.File.Seek(int64(HeaderWidth+i*AddrRecordWidth), io.SeekStart); err != nil {
			readErr = err
			return rec
		}
		readErr = binary.Read(chunk.File, binary.LittleEndian, &rec)
		return rec
	}

	// the first address whose offset is past the position; its predecessor owns the position
	i := sort.Search(n, func(i int) bool { return readAt(i).Offset > position }) - 1
	if readErr != nil {
		return base.Address{}, readErr
	}
	if i < 0 {
		return base.Address{}, fmt.Errorf("position %d is before the first address in %s", position, chunk.File.Name())
	}
	rec := readAt(i)
	if readErr != nil {
		return base.Address{}, readErr
	}
	if position >= rec.Offset+rec.Count {
		return base.Address{}, fmt.Errorf("position %d is past the appearances of %s in %s", position, rec.Address.Hex(), chunk.File.Name())
	}
	return rec.Address, nil
}
