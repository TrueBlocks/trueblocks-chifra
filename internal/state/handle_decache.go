// Copyright 2021 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.

package statePkg

import (
	"fmt"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/cache"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/call"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/decache"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/output"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/walk"
)

func (opts *StateOptions) HandleDecache(rCtx *output.RenderCtx) error {
	itemsToRemove, err := opts.getItemsToRemove()
	if err != nil {
		return err
	}

	fetchData := func(modelChan chan types.Modeler, errorChan chan error) {
		showProgress := opts.Globals.ShowProgress()
		monitorCacheTypes := []walk.CacheType{
			walk.Cache_State,
			walk.Cache_Results,
		}
		for _, cacheType := range monitorCacheTypes {
			// Each kind gets only its own files, so each file is reported under its own cache.
			if msg, err := decache.Decache(opts.Conn, itemsToRemove[cacheType], showProgress, cacheType); err != nil {
				errorChan <- err
			} else {
				s := types.Message{
					Msg: msg,
				}
				modelChan <- &s
			}
		}
	}

	opts.Globals.NoHeader = true
	return output.StreamMany(rCtx, fetchData, opts.Globals.OutputOpts())
}

// getItemsToRemove returns the files to remove, by cache kind: the state of each address and,
// with --call, each call's result file (under its hashed name and its old name). The call is
// cached under the typed address; --proxy_for only names where its ABI comes from.
func (opts *StateOptions) getItemsToRemove() (map[walk.CacheType][]cache.Locator, error) {
	allItems := map[walk.CacheType][]cache.Locator{
		walk.Cache_State:   {},
		walk.Cache_Results: {},
	}
	for _, addr := range opts.Addrs {
		address := base.HexToAddress(addr)
		itemsToRemove, err := decache.LocationsFromState(opts.Conn, address, opts.BlockIds)
		if err != nil {
			return nil, err
		}
		allItems[walk.Cache_State] = append(allItems[walk.Cache_State], itemsToRemove...)

		for _, c := range opts.Calls {
			if len(c) > 0 {
				if contractCall, _, err := call.NewContractCall(opts.Conn, opts.getAbiAddress(), c); err != nil {
					wrapped := fmt.Errorf("the --calldata value provided (%s) was not found: %s", c, err)
					return nil, wrapped

				} else if encodedArguments, err := contractCall.EncodedArguments(); err != nil {
					return nil, err

				} else {
					itemsToRemove, err := decache.LocationsFromAddressAndEncodings(opts.Conn, address, contractCall.Method.Encoding, encodedArguments, opts.BlockIds)
					if err != nil {
						return nil, err
					}
					allItems[walk.Cache_Results] = append(allItems[walk.Cache_Results], itemsToRemove...)
				}
			}
		}
	}
	return allItems, nil
}
