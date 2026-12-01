package tslib

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"sort"
	"sync"
	"sync/atomic"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/config"
)

type TimestampRecord struct {
	Bn uint32 `json:"bn"`
	Ts uint32 `json:"ts"`
}

// tsData is one chain's in-memory view of the timestamp file. Once published through
// the chain's atomic pointer it is never changed in place: every change builds a new
// tsData and swaps it in, so readers never take a lock and never see a half-built copy.
// When memory is non-nil, count == len(memory).
type tsData struct {
	count  uint64            // number of records in the file when it was last counted
	memory []TimestampRecord // nil until loaded
}

// perChain maps a chain name to an *atomic.Pointer[tsData]. A chain is added once, on first use.
var perChain sync.Map

func chainData(chain string) *atomic.Pointer[tsData] {
	if p, ok := perChain.Load(chain); ok {
		return p.(*atomic.Pointer[tsData])
	}
	p, _ := perChain.LoadOrStore(chain, new(atomic.Pointer[tsData]))
	return p.(*atomic.Pointer[tsData])
}

// NTimestamps returns the number of records in the timestamp file. Because the file has no
// gaps, this is also one more than the last block in the file. The count is computed from the
// file's size on first use (and after ClearCache) and saved; later calls return the saved count.
func NTimestamps(chain string) (base.Blknum, error) {
	ptr := chainData(chain)
	cur := ptr.Load()
	if cur != nil && cur.count > 0 {
		return base.Blknum(cur.count), nil
	}

	tsPath := config.PathToTimestamps(chain)

	fileStat, err := os.Stat(tsPath)
	if err != nil {
		return 0, err
	}

	next := &tsData{count: uint64(fileStat.Size()) / 8}
	if !ptr.CompareAndSwap(cur, next) {
		// Someone else published first (a load or another count); use theirs if it has a count.
		if other := ptr.Load(); other != nil && other.count > 0 {
			return base.Blknum(other.count), nil
		}
	}
	return base.Blknum(next.count), nil
}

// loadTimestamps returns the chain's timestamp data with the file loaded into memory. If it is
// already loaded, it returns immediately.
func loadTimestamps(chain string) (*tsData, error) {
	ptr := chainData(chain)
	cur := ptr.Load()
	if cur != nil && cur.memory != nil {
		return cur, nil
	}

	cnt, err := NTimestamps(chain)
	if err != nil {
		return nil, err
	}

	tsPath := config.PathToTimestamps(chain)
	tsFile, err := os.OpenFile(tsPath, os.O_RDONLY, 0)
	if err != nil {
		return nil, err
	}
	defer tsFile.Close()

	memory := make([]TimestampRecord, cnt)
	err = binary.Read(tsFile, binary.LittleEndian, memory)
	if err != nil {
		return nil, err
	}

	loaded := &tsData{count: uint64(cnt), memory: memory}

	// Publish only if nothing changed while we were reading (for example, a ClearCache after the
	// file was written). Either way this call uses what it read.
	latest := ptr.Load()
	if latest == nil || latest.memory == nil {
		ptr.CompareAndSwap(latest, loaded)
	}

	return loaded, nil
}

var ErrInTheFuture = errors.New("timestamp in the future")

// FromTs is a local function that returns a Timestamp record given a Unix timestamp. It
// loads the timestamp file into memory if it isn't already. If the timestamp requested
// is past the end of the timestamp file, it estimates the block number and returns and error
func FromTs(chain string, ts base.Timestamp) (*TimestampRecord, error) {
	d, err := loadTimestamps(chain)
	if err != nil {
		return &TimestampRecord{}, err
	}

	cnt := len(d.memory)
	if cnt == 0 {
		return &TimestampRecord{}, errors.New("the timestamp file is empty")
	}

	if ts > base.Timestamp(d.memory[cnt-1].Ts) {
		last := d.memory[cnt-1]
		secs := ts - base.Timestamp(last.Ts)
		blockTime := config.GetBlockTime(chain)
		blks := uint32(float64(secs) / blockTime)
		last.Bn = last.Bn + blks
		last.Ts = uint32(ts)
		return &last, ErrInTheFuture
	}

	// Go docs: Search uses binary search to find and return the smallest index i in [0, n) at which f(i) is true,
	index := sort.Search(cnt, func(i int) bool {
		return base.Timestamp(d.memory[i].Ts) > ts
	})

	// ts should not be before the first block
	if index == 0 {
		return nil, errors.New("timestamp is before the first block")
	}

	// The index is one past where we want to be because it's the first block larger
	index--

	return &d.memory[index], nil
}

// ClearCache discards the chain's in-memory copy of the timestamp file (and its saved count).
// The next lookup re-reads the file.
func ClearCache(chain string) {
	chainData(chain).Store(nil)
	clearNodeState(chain)
}

// lastRecord returns the last record in the timestamp file.
func lastRecord(chain string) (TimestampRecord, error) {
	d, err := loadTimestamps(chain)
	if err != nil {
		return TimestampRecord{}, err
	}
	if len(d.memory) == 0 {
		return TimestampRecord{}, errors.New("the timestamp file is empty")
	}
	return d.memory[len(d.memory)-1], nil
}

// FromBn is a local function that returns a Timestamp record given a blockNum. It
// loads the timestamp file into memory if it isn't already loaded
func FromBn(chain string, bn base.Blknum) (*TimestampRecord, error) {
	cnt, err := NTimestamps(chain)
	if err != nil {
		return &TimestampRecord{}, err
	}

	if bn >= base.Blknum(cnt) {
		return &TimestampRecord{}, errors.New("invalid block number " + fmt.Sprintf("%d of %d", bn, cnt))
	}

	d, err := loadTimestamps(chain)
	if err != nil {
		return &TimestampRecord{}, err
	}

	if bn >= base.Blknum(len(d.memory)) {
		return &TimestampRecord{}, errors.New("invalid block number " + fmt.Sprintf("%d of %d", bn, len(d.memory)))
	}

	return &d.memory[bn], nil
}
