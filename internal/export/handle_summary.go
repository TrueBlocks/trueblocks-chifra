// Copyright 2021 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.

package exportPkg

import (
	"fmt"
	"regexp"
	"sort"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/monitor"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/output"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/ranges"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// HandleSummary answers "who does this address mostly deal with?" It finds the neighbors exactly as
// --neighbors does, but instead of listing them it counts how often each one appears and reports
// one row per neighbor, busiest first, with its name if it has one. With --verbose, each neighbor's
// role is found (which fetches every transaction, so it is slow) and the counts are kept per role,
// grouped by role. --first_record and --max_records count summary rows. When several addresses are
// given, each one's neighbors are counted separately, in a neighborOf column.
func (opts *ExportOptions) HandleSummary(rCtx *output.RenderCtx, monitorArray []monitor.Monitor) error {
	chain := opts.Globals.Chain
	testMode := opts.Globals.TestMode
	verbose := opts.Globals.Verbose

	fetchData := func(modelChan chan types.Modeler, errorChan chan error) {
		chunks, err := finalizedChunks(chain)
		if err != nil {
			errorChan <- err
			rCtx.Cancel()
			return
		}

		// as with --neighbors, test mode looks only up to the test limit, whatever the monitor file holds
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

		multi := len(monitorArray) > 1
		type key struct {
			of   base.Address // the export address, when there are several
			role string
			addr base.Address
		}
		position := map[base.Address]int{} // the order the export addresses were given in
		for i, mon := range monitorArray {
			position[mon.Address] = i
		}
		counts := map[key]uint64{}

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
			nUnchunked := 0
			for _, app := range apps {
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
				if verbose && len(neighbors) > 0 {
					if err := labelNeighbors(opts.Conn, &app, neighbors); err != nil {
						errorChan <- err
					}
				}
				for _, n := range neighbors {
					k := key{addr: n.Address}
					if multi {
						k.of = mon.Address
					}
					if verbose {
						k.role = summaryRole(n.Reason)
					}
					counts[k]++
				}
				bar.Tick()
			}
			finder.close()
			bar.Finish(true /* newLine */)

			if nUnchunked > 0 {
				logger.Warn(fmt.Sprintf("%d appearance(s) of %s are newer than the last finished index chunk; their neighbors are not counted", nUnchunked, mon.Address.Hex()))
			}
		}

		rows := make([]types.NeighborCount, 0, len(counts))
		for k, c := range counts {
			rows = append(rows, types.NeighborCount{NeighborOf: k.of, Role: k.role, Address: k.addr, Count: c})
		}
		// grouped by export address (in the order given, when there are several), then by role (with
		// --verbose), then busiest first, then by address so the order is stable
		sort.Slice(rows, func(i, j int) bool {
			if rows[i].NeighborOf != rows[j].NeighborOf {
				return position[rows[i].NeighborOf] < position[rows[j].NeighborOf]
			}
			if rows[i].Role != rows[j].Role {
				return rows[i].Role < rows[j].Role
			}
			if rows[i].Count != rows[j].Count {
				return rows[i].Count > rows[j].Count
			}
			return rows[i].Address.Hex() < rows[j].Address.Hex()
		})

		for i := range rows {
			passes, finished := filter.PassesCountFilter()
			if passes {
				modelChan <- &rows[i]
			}
			if finished {
				break
			}
		}
	}

	extraOpts := map[string]any{
		"loadNames":  true, // the summary is about who the neighbors are, so always show names
		"neighborOf": len(monitorArray) > 1,
	}

	return output.StreamMany(rCtx, fetchData, opts.Globals.OutputOptsWithExtra(extraOpts))
}

// logIndex matches the log number in a role such as log_12_topic_2.
var logIndex = regexp.MustCompile(`^log_[0-9]+_`)

// summaryRole drops the log number from a role (log_12_topic_2 becomes log_topic_2), so the summary
// counts a neighbor that shows up in the same kind of place in different logs together.
func summaryRole(reason string) string {
	return logIndex.ReplaceAllString(reason, "log_")
}
