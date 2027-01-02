// Copyright 2021 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.

package exportPkg

import (
	"context"
	"fmt"
	"sort"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/ledger"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/monitor"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/output"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/ranges"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/tokenfacts"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/utils"
)

func (opts *ExportOptions) HandleStatements(rCtx *output.RenderCtx, monitorArray []monitor.Monitor) error {
	// one line per address on how many statements needed a correction (#4203), printed after all
	// output is written so it never falls inside it
	summaries := make([]string, 0, len(monitorArray))
	// accounts whose export stopped at an error (#4215): the command fails once all are done
	stopped := 0
	fetchData := func(modelChan chan types.Modeler, errorChan chan error) {
		filter := types.NewFilter(
			opts.Reversed,
			opts.Reverted,
			opts.Fourbytes,
			ranges.BlockRange{First: opts.FirstBlock, Last: opts.LastBlock},
			ranges.RecordRange{First: opts.FirstRecord, Last: opts.GetMax()},
		)
		assetFilters := make([]base.Address, 0, len(opts.Asset))
		for _, asset := range opts.Asset {
			assetFilters = append(assetFilters, base.HexToAddress(asset))
		}

		// what the chain can't tell about tokens (old NFTs, rebasing tokens), shared by this export's
		// accounts; rebasing tokens an account's gaps turn up are saved when it is done (#4249, #4254)
		facts := tokenfacts.Load(opts.Globals.Chain)

		for _, mon := range monitorArray {
			startsPartway, err := mon.AppearsBefore(opts.FirstBlock)
			if err != nil {
				errorChan <- err
				continue
			}
			appearanceBlocks, err := mon.AppearanceBlocks()
			if err != nil {
				errorChan <- err
				continue
			}
			ledgerOpts := &ledger.ReconcilerOptions{
				AccountFor:       mon.Address,
				FirstBlock:       opts.FirstBlock,
				LastBlock:        opts.LastBlock,
				AsEther:          opts.Globals.Ether,
				UseTraces:        opts.Traces,
				Reversed:         opts.Reversed,
				AssetFilters:     assetFilters,
				AppFilters:       filter,
				NoCacheWrite:     len(opts.Fourbytes) > 0 || opts.Reverted, // either leaves transactions out
				StartsPartway:    startsPartway,
				AppearanceBlocks: appearanceBlocks,
				Facts:            facts,
			}
			recon := ledger.NewReconciler(opts.Conn, ledgerOpts)

			if sliceOfMaps, cnt, err := monitor.AsSliceOfItemMaps[types.Transaction](&mon, filter, filter.Reversed); err != nil {
				errorChan <- err
				rCtx.Cancel()
			} else if cnt == 0 {
				errorChan <- fmt.Errorf("no blocks found for the query")
				continue
			} else {
				showProgress := opts.Globals.ShowProgress()
				bar := logger.NewBar(logger.BarOptions{
					Prefix:  mon.Address.Hex(),
					Enabled: showProgress,
					Total:   int64(cnt),
				})

				var tally correctionTally
				finished := false
				// An error that survives the node retries stops this account at the block it hit
				// (#4215): the statements before it are output (and cached, as always); nothing
				// from that block on is output or cached, so no gap is made up from a block that
				// was never read. The next account goes on.
				halted := false
				stop := func(err error) {
					errorChan <- fmt.Errorf("export of %s stopped at %w", mon.Address.Hex(), err)
					halted = true
					stopped++
				}
				for _, thisMap := range sliceOfMaps {
					if rCtx.WasCanceled() {
						return
					}

					if finished || halted {
						continue
					}

					for app := range thisMap {
						thisMap[app] = new(types.Transaction)
					}

					iterFunc := func(app types.Appearance, value *types.Transaction) error {
						if tx, err := opts.Conn.GetTransactionByAppearance(&app); err != nil {
							return err
						} else {
							passes := filter.PassesTxFilter(tx)
							if passes {
								*value = *tx
							}
							if bar != nil {
								bar.Tick()
							}
							return nil
						}
					}

					iterCtx, iterCancel := context.WithCancel(context.Background())
					defer iterCancel()
					errChan := make(chan error)
					go utils.IterateOverMap(iterCtx, errChan, thisMap, iterFunc)
					if stepErr := <-errChan; stepErr != nil {
						iterCancel() // batches not yet started are not fetched
						stop(fmt.Errorf("reading its transactions: %w", stepErr))
						continue
					}

					txArray := make([]*types.Transaction, 0, len(thisMap))
					for _, tx := range thisMap {
						txArray = append(txArray, tx)
					}

					sort.Slice(txArray, func(i, j int) bool {
						if txArray[i].BlockNumber == txArray[j].BlockNumber {
							return txArray[i].TransactionIndex < txArray[j].TransactionIndex
						}
						return txArray[i].BlockNumber < txArray[j].BlockNumber
					})

					apps := make([]types.Appearance, 0, len(thisMap))
					for _, tx := range txArray {
						app := types.Appearance{
							BlockNumber:      uint32(tx.BlockNumber),
							TransactionIndex: uint32(tx.TransactionIndex),
						}
						logger.TestLog(true, fmt.Sprintf("%d:", len(apps)), app.BlockNumber, app.TransactionIndex)
						apps = append(apps, app)
					}

					items := make([]types.Statement, 0, len(thisMap))
					list, err := types.NewAppListFromApps(apps, txArray)
					if err != nil {
						errorChan <- err
					}
					i := -1
					for node := list.Head; node != nil; node = node.Next() {
						i++
						if statements, err := recon.GetStatements(node); err != nil {
							// the statements of the blocks before this one are still sent below
							stop(err)
							break
						} else if len(statements) > 0 {
							items = append(items, statements...)
						}
					}

					sort.Slice(items, func(i, j int) bool {
						if opts.Reversed {
							i, j = j, i
						}
						if items[i].BlockNumber == items[j].BlockNumber {
							if items[i].TransactionIndex == items[j].TransactionIndex {
								return items[i].LogIndex < items[j].LogIndex
							}
							return items[i].TransactionIndex < items[j].TransactionIndex
						}
						return items[i].BlockNumber < items[j].BlockNumber
					})

					for _, item := range items {
						var passes bool
						passes, finished = filter.PassesCountFilter()
						if passes {
							if opts.Globals.Ether {
								item.Symbol = "ETH"
							}
							tally.add(&item)
							modelChan <- &item
						}
						if finished {
							break
						}
					}
				}
				bar.Finish(true /* newLine */)
				summaries = append(summaries, tally.summary(mon.Address))
				if err := facts.Save(); err != nil {
					logger.Warn("could not save the token facts:", err)
				}
			}
		}
	}

	extraOpts := map[string]any{
		"articulate": opts.Articulate,
		"export":     true,
		"loadNames":  true,
	}

	err := output.StreamMany(rCtx, fetchData, opts.Globals.OutputOptsWithExtra(extraOpts))
	if err == nil && stopped > 0 {
		// the command fails, so a script sees it (#4215); the JSON is then left unclosed
		err = fmt.Errorf("the export stopped early for %d account(s): see the error above", stopped)
	}
	logSummaries := func() {
		for _, summary := range summaries {
			logger.Info(summary)
		}
	}
	// JSON is closed after this returns, and only on success (the command's post-run, or the
	// API server), so the summaries wait for the closing bracket; otherwise they go out now.
	if jw, ok := opts.Globals.Writer.(*output.JsonWriter); ok && err == nil {
		jw.AfterClose(logSummaries)
	} else {
		logSummaries()
	}
	return err
}
