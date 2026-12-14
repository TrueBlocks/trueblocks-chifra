// Copyright 2021 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.

package exportPkg

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/config"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/file"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/index"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/manifest"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/monitor"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/output"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/ranges"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/tslib"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/walk"
)

// HandleNeighbors reports, for each appearance of each address, every other address that appears in
// the same block and transaction. The addresses' appearance lists are already up to date; this walks
// each list in order, opens each index chunk it touches once, and looks the appearances up in that
// chunk's reverse chunk (built and cached the first time it is needed). --first_record and
// --max_records count neighbor rows. With --count, it reports the number of neighbors.
func (opts *ExportOptions) HandleNeighbors(rCtx *output.RenderCtx, monitorArray []monitor.Monitor) error {
	chain := opts.Globals.Chain
	testMode := opts.Globals.TestMode

	fetchData := func(modelChan chan types.Modeler, errorChan chan error) {
		chunks, err := finalizedChunks(chain)
		if err != nil {
			errorChan <- err
			rCtx.Cancel()
			return
		}

		// as with --count, test mode looks only up to the test limit, whatever the monitor file holds
		lastBlock := opts.LastBlock
		if testMode {
			lastBlock = min(lastBlock, monitor.MaxTestingBlock())
		}
		filter := types.NewFilter(
			opts.Reversed,
			opts.Reverted,
			opts.Fourbytes,
			ranges.BlockRange{First: opts.FirstBlock, Last: lastBlock},
			ranges.RecordRange{First: opts.FirstRecord, Last: opts.GetMax()},
		)

		for _, mon := range monitorArray {
			if rCtx.WasCanceled() {
				return
			}

			apps, cnt, err := mon.ReadAndFilterAppearances(filter, false /* withCount */)
			if err != nil {
				errorChan <- err
				rCtx.Cancel()
				return
			} else if cnt == 0 {
				errorChan <- fmt.Errorf("no blocks found for the query")
				continue
			}

			bar := logger.NewBar(logger.BarOptions{
				Prefix:  mon.Address.Hex(),
				Enabled: opts.Globals.ShowProgress(),
				Total:   int64(cnt),
			})

			finder := neighborFinder{chain: chain, chunks: chunks}
			nNeighbors, nUnchunked := 0, 0
			finished := false
			for _, app := range apps {
				if finished {
					break
				}
				if rCtx.WasCanceled() {
					finder.close()
					return
				}

				neighbors, inChunk, err := finder.find(mon.Address, &app)
				if err != nil {
					// report the problem, but keep going with the other appearances
					errorChan <- err
				}
				if !inChunk {
					nUnchunked++
				}
				if opts.Globals.Verbose && len(neighbors) > 0 {
					// verbose rows show the transaction's timestamp and date
					ts, _ := tslib.FromBnToTs(chain, base.Blknum(app.BlockNumber))
					for _, n := range neighbors {
						n.Timestamp = ts
					}
					// ...and how each neighbor took part in the transaction (this fetches it, so it is slow)
					if !opts.Count {
						if err := labelNeighbors(opts.Conn, &app, neighbors); err != nil {
							errorChan <- err
						}
					}
				}
				nNeighbors += len(neighbors)
				if !opts.Count {
					// --first_record and --max_records count neighbor rows
					for _, n := range neighbors {
						var passes bool
						if passes, finished = filter.PassesCountFilter(); passes {
							modelChan <- n
						}
						if finished {
							break
						}
					}
				}
				bar.Tick()
			}
			finder.close()
			bar.Finish(true /* newLine */)

			if nUnchunked > 0 {
				logger.Warn(fmt.Sprintf("%d appearance(s) of %s are newer than the last finished index chunk; their neighbors are not shown", nUnchunked, mon.Address.Hex()))
			}

			if opts.Count {
				s := types.Monitor{
					Address:     mon.Address,
					NRecords:    int64(nNeighbors),
					FileSize:    file.FileSize(mon.Path()),
					LastScanned: mon.LastScanned,
					Deleted:     mon.Deleted,
				}
				if testMode {
					s.FileSize = 0xdead
					s.LastScanned = maxTestingBlock
				}
				modelChan <- &s
			}
		}
	}

	extraOpts := map[string]any{
		"uniq":       true,
		"neighborOf": len(monitorArray) > 1, // several export addresses: say whose neighbor each row is
	}

	return output.StreamMany(rCtx, fetchData, opts.Globals.OutputOptsWithExtra(extraOpts))
}

// chunkFile is one finalized index chunk, found through its bloom filter.
type chunkFile struct {
	rng  ranges.FileRange
	path string // the chunk's path in the finalized folder (it may not be downloaded yet)
}

// finalizedChunks lists the chain's index chunks from its bloom filters, sorted by block range.
func finalizedChunks(chain string) ([]chunkFile, error) {
	bloomPath := filepath.Join(config.PathToIndex(chain), "blooms")
	entries, err := os.ReadDir(bloomPath)
	if err != nil {
		return nil, err
	}
	chunks := make([]chunkFile, 0, len(entries))
	for _, e := range entries {
		fileName := filepath.Join(bloomPath, e.Name())
		if e.IsDir() || !walk.IsCacheType(fileName, walk.Index_Bloom, true /* checkExt */) {
			continue
		}
		rng, err := ranges.RangeFromFilenameE(fileName)
		if err != nil {
			continue // foreign files may be in the folder
		}
		chunks = append(chunks, chunkFile{rng: rng, path: index.ToIndexPath(fileName)})
	}
	sort.Slice(chunks, func(i, j int) bool { return chunks[i].rng.First < chunks[j].rng.First })
	return chunks, nil
}

// neighborFinder keeps one index chunk and its reverse chunk open while consecutive appearances
// fall inside it, and moves to the next chunk when they don't.
type neighborFinder struct {
	chain  string
	chunks []chunkFile
	cur    *chunkFile
	chunk  *index.Index
	rev    *index.ReverseChunk
}

// chunkFor returns the chunk whose range holds the block, or nil if no finished chunk does.
func (f *neighborFinder) chunkFor(bn base.Blknum) *chunkFile {
	i := sort.Search(len(f.chunks), func(i int) bool { return f.chunks[i].rng.Last >= bn })
	if i < len(f.chunks) && f.chunks[i].rng.First <= bn {
		return &f.chunks[i]
	}
	return nil
}

func (f *neighborFinder) open(c *chunkFile) error {
	f.close()
	if !file.FileExists(c.path) {
		man, err := manifest.LoadManifest(f.chain, base.Address{}, manifest.LocalCache)
		if err != nil {
			return err
		}
		if err = index.DownloadOneChunk(f.chain, man, c.rng); err != nil {
			return err
		}
	}

	chunk, err := index.OpenIndex(c.path, true /* check */)
	if err != nil {
		return err
	}
	rev, err := index.OpenReverseChunk(&chunk, index.ToReversePath(f.chain, c.path))
	if err != nil {
		chunk.Close()
		return err
	}
	f.cur, f.chunk, f.rev = c, &chunk, rev
	return nil
}

func (f *neighborFinder) close() {
	if f.rev != nil {
		f.rev.Close()
		f.rev = nil
	}
	if f.chunk != nil {
		f.chunk.Close()
		f.chunk = nil
	}
	f.cur = nil
}

// find returns every address other than addr that appears in the same block and transaction as
// app. inChunk is false if no finished chunk holds the appearance's block yet. If the chunk holds
// the transaction but not addr in it, the index and the address's appearance list disagree: the
// other neighbors are still returned, along with an error that names the problem.
func (f *neighborFinder) find(addr base.Address, app *types.Appearance) ([]*types.Appearance, bool, error) {
	c := f.chunkFor(base.Blknum(app.BlockNumber))
	if c == nil {
		return nil, false, nil
	}
	if f.cur != c {
		if err := f.open(c); err != nil {
			return nil, true, err
		}
	}

	positions, err := f.rev.FindTransaction(app.BlockNumber, app.TransactionIndex)
	if err != nil {
		return nil, true, err
	}

	neighbors := make([]*types.Appearance, 0, len(positions))
	foundSelf := false
	for _, pos := range positions {
		a, err := f.chunk.AddressAtPosition(pos)
		if err != nil {
			return neighbors, true, err
		}
		if a == addr {
			foundSelf = true
			continue
		}
		neighbors = append(neighbors, &types.Appearance{
			Address:          a,
			NeighborOf:       addr,
			BlockNumber:      app.BlockNumber,
			TransactionIndex: app.TransactionIndex,
		})
	}

	if !foundSelf {
		return neighbors, true, fmt.Errorf("appearance %d.%d of %s is missing from index chunk %s", app.BlockNumber, app.TransactionIndex, addr.Hex(), c.rng)
	}
	return neighbors, true, nil
}

// labelNeighbors sets each neighbor's reason: how it took part in the appearance's transaction.
// Rewards, withdrawals and genesis prefunds are not real transactions, so they are labelled from
// their transaction number alone and nothing is fetched. Anything else fetches the transaction and
// its receipt (from the cache if it is there).
func labelNeighbors(conn *rpc.Connection, app *types.Appearance, neighbors []*types.Appearance) error {
	reason := ""
	switch txid := base.Txnum(app.TransactionIndex); {
	case app.BlockNumber == 0:
		reason = "prefund"
	case txid == types.BlockReward, txid == types.UncleReward, txid == types.MisconfigReward:
		reason = "miner"
	case txid == types.ExternalReward:
		reason = "external"
	case txid == types.WithdrawalAmt:
		reason = "withdrawal"
	case txid >= types.TxFeeReward:
		reason = "reward" // any other made-up transaction number
	}
	if reason != "" {
		for _, n := range neighbors {
			n.Reason = reason
		}
		return nil
	}

	tx, err := conn.GetTransactionByAppearance(&types.Appearance{
		BlockNumber:      app.BlockNumber,
		TransactionIndex: app.TransactionIndex,
	}, false /* fetchTraces */)
	if err != nil {
		return fmt.Errorf("labelling the neighbors of %d.%d: %w", app.BlockNumber, app.TransactionIndex, err)
	}
	for _, n := range neighbors {
		n.Reason = neighborReason(n.Address, tx)
	}
	return nil
}

// neighborReason decides how a neighbor took part in a transaction. The checks run in a fixed order and the first strong
// match wins: from, to, contract creation, then each log's emitter or first topic. Finding the
// address inside the call data, a later log topic, or log data is a weak match (any 20 bytes can
// look like an address): the address is still a neighbor, and keeps the last weak match found
// unless a strong one turns up. "trace" means nothing matched at all; traces are not fetched.
func neighborReason(addr base.Address, tx *types.Transaction) string {
	if addr == tx.From {
		return "from"
	}
	if addr == tx.To {
		return "to"
	}
	if tx.Receipt != nil && addr == tx.Receipt.ContractAddress {
		return "creation"
	}

	needle := strings.ToLower(strings.TrimPrefix(addr.Hex(), "0x"))
	weak := ""
	if strings.Contains(strings.ToLower(tx.Input), needle) {
		weak = "input"
	}

	if tx.Receipt != nil {
		for i, log := range tx.Receipt.Logs {
			if log.Address == addr {
				return fmt.Sprintf("log_%d_generator", i)
			}
			for j, topic := range log.Topics {
				if strings.Contains(strings.ToLower(topic.Hex()), needle) {
					if j == 0 {
						return fmt.Sprintf("log_%d_topic_0", i)
					}
					weak = fmt.Sprintf("log_%d_topic_%d", i, j)
				}
			}
			if strings.Contains(strings.ToLower(log.Data), needle) {
				weak = fmt.Sprintf("log_%d_data", i)
			}
		}
	}

	if weak != "" {
		return weak
	}
	return "trace"
}
