package tslib

import (
	"fmt"
	"sync"
	"time"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/config"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc"
)

// Lookups past the end of the timestamp file ask the node. Nothing here writes the timestamp
// file; only the scraper and `chifra when --timestamps` do that.

// nodeReader is the node access tslib needs. Every call reports the node's error; a failed
// call is never mistaken for a timestamp of 0.
type nodeReader interface {
	BlockTimestamp(bn base.Blknum) (base.Timestamp, error)
	Newest() (base.Blknum, base.Timestamp, error)
}

type rpcNode struct {
	conn *rpc.Connection
}

func (n *rpcNode) BlockTimestamp(bn base.Blknum) (base.Timestamp, error) {
	block, err := n.conn.GetBlockHeaderByNumber(bn)
	if err != nil {
		return 0, err
	}
	return block.Timestamp, nil
}

func (n *rpcNode) Newest() (base.Blknum, base.Timestamp, error) {
	block, err := n.conn.GetBlockHeaderByNumber(base.NOPOSN) // "latest"
	if err != nil {
		return 0, 0, err
	}
	return block.BlockNumber, block.Timestamp, nil
}

// newNodeReader is a variable so tests can replace the node with a fake chain.
var newNodeReader = func(chain string) nodeReader {
	return &rpcNode{conn: rpc.TempConnection(chain)}
}

const (
	// Blocks this far behind the newest block are not reorganised, so their answers can be kept.
	keepBehindNewest = 64
	// Upper bound on kept answers per chain; the store is discarded when it fills.
	maxKeptAnswers = 100_000
	// Hard cap on node calls for one block-at-time search.
	maxSearchCalls = 64
)

// nodeState is a chain's node-side memory: the newest block (refreshed after one block time)
// and the kept answers. It is used only for lookups past the end of the file, never on the
// file's hot path, so a plain mutex is fine here.
type nodeState struct {
	mu        sync.Mutex
	node      nodeReader
	newestBn  base.Blknum
	newestTs  base.Timestamp
	fetchedAt time.Time
	kept      map[base.Blknum]base.Timestamp
	hintBn    base.Blknum    // the previous search's answer
	hintTs    base.Timestamp // and its time
	nodeCalls int            // for tests and diagnostics
}

var perChainNode sync.Map // chain -> *nodeState

func nodeFor(chain string) *nodeState {
	if s, ok := perChainNode.Load(chain); ok {
		return s.(*nodeState)
	}
	s, _ := perChainNode.LoadOrStore(chain, &nodeState{})
	return s.(*nodeState)
}

// clearNodeState discards the chain's kept answers and newest block (called from ClearCache).
func clearNodeState(chain string) {
	if s, ok := perChainNode.Load(chain); ok {
		st := s.(*nodeState)
		st.mu.Lock()
		st.kept = nil
		st.fetchedAt = time.Time{}
		st.hintBn, st.hintTs = 0, 0
		st.mu.Unlock()
	}
}

// newest returns the chain's newest block and its time. It asks the node at most once per
// block time; the first lookup past the end of the file is the first time it asks at all.
func (s *nodeState) newest(chain string) (base.Blknum, base.Timestamp, error) {
	refresh := time.Duration(config.GetBlockTime(chain) * float64(time.Second))
	if !s.fetchedAt.IsZero() && time.Since(s.fetchedAt) < refresh {
		return s.newestBn, s.newestTs, nil
	}
	return s.refreshNewest(chain)
}

// refreshNewest asks the node for its newest block now. Used when a lookup lands past the
// saved newest block, which may be up to one block time old (or from an earlier daemon request).
func (s *nodeState) refreshNewest(chain string) (base.Blknum, base.Timestamp, error) {
	if s.node == nil {
		s.node = newNodeReader(chain)
	}
	bn, ts, err := s.node.Newest()
	s.nodeCalls++
	if err != nil {
		return 0, 0, fmt.Errorf("could not get the newest block from the node: %w", err)
	}
	s.newestBn, s.newestTs, s.fetchedAt = bn, ts, time.Now()
	return bn, ts, nil
}

// blockTs returns a block's time from the node, using a kept answer when there is one.
func (s *nodeState) blockTs(chain string, bn base.Blknum) (base.Timestamp, error) {
	if ts, ok := s.kept[bn]; ok {
		return ts, nil
	}
	if s.node == nil {
		s.node = newNodeReader(chain)
	}
	ts, err := s.node.BlockTimestamp(bn)
	s.nodeCalls++
	if err != nil {
		return 0, fmt.Errorf("could not get the timestamp of block %d from the node: %w", bn, err)
	}
	if ts == 0 {
		return 0, fmt.Errorf("the node returned no timestamp for block %d", bn)
	}
	if bn+keepBehindNewest <= s.newestBn {
		if s.kept == nil || len(s.kept) >= maxKeptAnswers {
			s.kept = make(map[base.Blknum]base.Timestamp)
		}
		s.kept[bn] = ts
	}
	return ts, nil
}

// nodeBnToTs returns the time of a block past the end of the timestamp file. A block after the
// chain's newest block is an error, as it is today.
func nodeBnToTs(chain string, bn base.Blknum) (base.Timestamp, error) {
	s := nodeFor(chain)
	s.mu.Lock()
	defer s.mu.Unlock()

	newestBn, newestTs, err := s.newest(chain)
	if err != nil {
		return 0, err
	}
	if bn > newestBn {
		// The saved newest block may be stale; ask once more before refusing.
		if newestBn, newestTs, err = s.refreshNewest(chain); err != nil {
			return 0, err
		}
		if bn > newestBn {
			return 0, fmt.Errorf("block %d is after the newest block %d", bn, newestBn)
		}
	}
	if bn == newestBn {
		return newestTs, nil
	}
	return s.blockTs(chain, bn)
}

// nodeTsToBn returns the last block at or before ts, for a ts after the last record in the
// timestamp file (fileLast). This is the same rule the file uses, so answers from the node and
// from the file never differ.
//
//   - Before the newest block: guess, then correct against the node.
//   - At or after the newest block: estimate, counting forward from the newest block.
func nodeTsToBn(chain string, ts base.Timestamp, fileLast TimestampRecord) (base.Blknum, error) {
	s := nodeFor(chain)
	s.mu.Lock()
	defer s.mu.Unlock()

	newestBn, newestTs, err := s.newest(chain)
	if err != nil {
		return 0, err
	}

	if ts >= newestTs {
		// The saved newest block may be stale; ask once more before estimating.
		if newestBn, newestTs, err = s.refreshNewest(chain); err != nil {
			return 0, err
		}
	}

	if ts >= newestTs {
		secs := float64(ts - newestTs)
		return newestBn + base.Blknum(secs/config.GetBlockTime(chain)), nil
	}

	// Invariant: time(lo) <= ts < time(hi). The answer is the largest such lo.
	lo, loTs := base.Blknum(fileLast.Bn), base.Timestamp(fileLast.Ts)
	hi := newestBn
	if lo >= hi || loTs > ts {
		return 0, fmt.Errorf("cannot search for timestamp %d between blocks %d and %d", ts, lo, hi)
	}

	// Start from the previous answer when it is closer: a period walk moves forward, so each
	// search begins right behind its target.
	if s.hintBn > lo && s.hintBn < hi && s.hintTs <= ts {
		lo, loTs = s.hintBn, s.hintTs
	}

	answer, err := s.searchAtOrBefore(chain, ts, lo, loTs, hi)
	if err != nil {
		return 0, err
	}
	if ts, err := s.blockTs(chain, answer); err == nil {
		s.hintBn, s.hintTs = answer, ts
	}
	return answer, nil
}

// searchAtOrBefore finds the largest block b in [lo, hi) with time(b) <= ts, given
// time(lo) <= ts < time(hi).
//
// Guess, then correct: from each probed block, step by (time difference / block time). Near the
// target this lands on the answer or a block away, so a lookup usually takes 2–4 node calls. If
// two steps in a row fail to halve the range (irregular block times, a wrong configured block
// time), halve it instead, so the worst case stays near log2 of the range.
func (s *nodeState) searchAtOrBefore(chain string, ts base.Timestamp, lo base.Blknum, loTs base.Timestamp, hi base.Blknum) (base.Blknum, error) {
	blockTime := config.GetBlockTime(chain)
	if blockTime <= 0 {
		blockTime = config.DefaultBlockTime
	}

	// Seconds per block. Starts at the configured block time; after two probes it is measured
	// from them, so it adapts to the chain's real rate (missed slots, older eras).
	secsPerBlock := blockTime
	prevBn, prevTs := lo, loTs

	g := lo + base.Blknum(float64(ts-loTs)/secsPerBlock)
	slow := 0
	for calls := 0; hi-lo > 1; calls++ {
		if calls >= maxSearchCalls {
			return 0, fmt.Errorf("could not find the block at timestamp %d after %d node calls", ts, calls)
		}

		g = max(lo+1, min(g, hi-1))
		width := hi - lo

		gTs, err := s.blockTs(chain, g)
		if err != nil {
			return 0, err
		}

		if g != prevBn && gTs != prevTs {
			measured := float64(int64(gTs)-int64(prevTs)) / float64(int64(g)-int64(prevBn))
			if measured > 0 {
				secsPerBlock = measured
			}
		}
		prevBn, prevTs = g, gTs

		var next base.Blknum
		if gTs <= ts {
			lo = g
			next = g + max(1, base.Blknum(float64(ts-gTs)/secsPerBlock))
		} else {
			hi = g
			step := max(1, base.Blknum(float64(gTs-ts)/secsPerBlock+0.999))
			if step < g {
				next = g - step
			}
		}

		if hi-lo > width/2 {
			slow++
		} else {
			slow = 0
		}
		if next <= lo || next >= hi || slow >= 2 {
			next = lo + (hi-lo)/2
			slow = 0
		}
		g = next
	}

	return lo, nil
}
