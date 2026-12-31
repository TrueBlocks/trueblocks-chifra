// Copyright 2021 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.

package exportPkg

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/monitor"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/output"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/ranges"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/tslib"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/utils"
)

func (opts *ExportOptions) HandleBalances(rCtx *output.RenderCtx, monitorArray []monitor.Monitor) error {
	fetchData := func(modelChan chan types.Modeler, errorChan chan error) {
		chain := opts.Globals.Chain
		testMode := opts.Globals.TestMode
		nErrors := 0

		filter := types.NewFilter(
			opts.Reversed,
			opts.Reverted,
			opts.Fourbytes,
			ranges.BlockRange{First: opts.FirstBlock, Last: opts.LastBlock},
			ranges.RecordRange{First: opts.FirstRecord, Last: opts.GetMax()},
		)

		currentBn := base.Blknum(0)
		prevBalance := base.NewWei(0)

		for _, mon := range monitorArray {
			for _, assetStr := range opts.Asset {
				asset := base.HexToAddress(assetStr)
				if sliceOfMaps, cnt, err := monitor.AsSliceOfItemMaps[types.Token](&mon, filter, filter.Reversed); err != nil {
					errorChan <- err
					rCtx.Cancel()

				} else if cnt == 0 {
					errorChan <- fmt.Errorf("no blocks found for the query")
					continue

				} else {
					// an unread starting balance is an error, never a nil that the first row reads (#4240)
					if prevBalance, err = opts.Conn.GetBalanceAtToken(asset, mon.Address, filter.GetOuterBounds().First); err != nil {
						errorChan <- fmt.Errorf("balance of %s in %s at block %d: %w", mon.Address.Hex(), asset.Hex(), filter.GetOuterBounds().First, err)
						continue
					}
					decimals, decErr := assetDecimals(opts.Conn, asset)
					if decErr != nil {
						errorChan <- decErr
						continue
					}

					showProgress := opts.Globals.ShowProgress()
					bar := logger.NewBar(logger.BarOptions{
						Prefix:  mon.Address.Hex(),
						Enabled: showProgress,
						Total:   int64(cnt),
					})

					finished := false
					for _, thisMap := range sliceOfMaps {
						if rCtx.WasCanceled() {
							return
						}

						if finished {
							continue
						}

						for app := range thisMap {
							thisMap[app] = new(types.Token)
						}

						iterFunc := func(app types.Appearance, value *types.Token) error {
							var balance *base.Wei
							if balance, err = opts.Conn.GetBalanceAtToken(asset, mon.Address, base.Blknum(app.BlockNumber)); err != nil {
								return err
							}
							value.Address = asset
							value.Holder = mon.Address
							value.BlockNumber = base.Blknum(app.BlockNumber)
							value.TransactionIndex = base.Txnum(app.TransactionIndex)
							value.Balance = *balance
							value.Decimals = decimals
							value.Timestamp = app.Timestamp
							bar.Tick()
							return nil
						}

						iterErrorChan := make(chan error)
						iterCtx, iterCancel := context.WithCancel(context.Background())
						defer iterCancel()
						go utils.IterateOverMap(iterCtx, iterErrorChan, thisMap, iterFunc)
						for err := range iterErrorChan {
							if !testMode || nErrors == 0 {
								errorChan <- err
								nErrors++
							}
						}

						items := make([]*types.Token, 0, len(thisMap))
						for _, tx := range thisMap {
							items = append(items, tx)
						}

						sort.Slice(items, func(i, j int) bool {
							if opts.Reversed {
								i, j = j, i
							}
							return items[i].BlockNumber < items[j].BlockNumber
						})

						for idx, item := range items {
							visitToken := func(idx int, item *types.Token) error {
								item.PriorBalance = *prevBalance
								if item.BlockNumber == 0 || item.BlockNumber != currentBn || item.Timestamp == 0xdeadbeef {
									item.Timestamp, _ = tslib.FromBnToTs(chain, item.BlockNumber)
								}
								currentBn = item.BlockNumber
								if idx == 0 || item.PriorBalance.Cmp(&item.Balance) != 0 || opts.Globals.Verbose {
									var passes bool
									passes, finished = filter.PassesCountFilter()
									if passes {
										modelChan <- item
									}
								}
								prevBalance = &item.Balance
								return nil
							}
							if err := visitToken(idx, item); err != nil {
								errorChan <- err
								return
							}
							if finished {
								break
							}
						}
					}
					bar.Finish(true /* newLine */)
				}
				prevBalance = base.NewWei(0)
			}
		}
	}

	extraOpts := map[string]any{
		"export": true,
		"parts":  []string{"blockNumber", "date", "address", "holder", "balance", "diff", "balanceDec"},
	}

	return output.StreamMany(rCtx, fetchData, opts.Globals.OutputOptsWithExtra(extraOpts))
}

// assetDecimals is the asset's decimals for its balance rows: 18 for ETH, else the token's own
// from the chain, or 0 if it has none. The rows no longer get a made-up 18 when the names (which
// --balances doesn't load) don't say (#4240).
func assetDecimals(conn *rpc.Connection, asset base.Address) (uint64, error) {
	if asset == base.FAKE_ETH_ADDRESS {
		return 18, nil
	}
	state, err := conn.GetTokenState(asset, "latest")
	if errors.Is(err, rpc.ErrNotAToken) {
		return 0, nil
	} else if err != nil {
		return 0, fmt.Errorf("decimals of %s: %w", asset.Hex(), err)
	}
	return state.Decimals, nil
}
