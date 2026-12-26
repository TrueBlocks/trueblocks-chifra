// Copyright 2021 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.

package namesPkg

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/config"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/file"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/names"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/output"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// HandleCount handles the chifra names --count command.
func (opts *NamesOptions) HandleCount(rCtx *output.RenderCtx) error {
	testMode := opts.Globals.TestMode
	chain := opts.Globals.Chain

	if opts.Tags {
		return opts.handleTagsCount(rCtx)
	}

	// With search terms, count the rows the same search lists (#4182)
	if len(opts.Terms) > 0 {
		namesArray, err := loadNamesArray(chain, opts.getType(), types.SortByAddress, opts.Terms)
		if err != nil {
			return err
		}
		fetchData := func(modelChan chan types.Modeler, errorChan chan error) {
			_ = errorChan
			modelChan <- &types.Count{Count: uint64(len(namesArray))}
		}
		return output.StreamMany(rCtx, fetchData, opts.Globals.OutputOpts())
	}

	fetchData := func(modelChan chan types.Modeler, errorChan chan error) {
		s := types.Count{}
		if testMode {
			s.Count = 199
		} else {
			configPath := config.MustGetPathToChainConfig(chain)
			t := opts.getType()
			if t&types.Custom != 0 {
				if n, err := file.WordCount(filepath.Join(configPath, "names_custom.tab"), true); err != nil {
					errorChan <- err
					return
				} else {
					s.Count += uint64(n)
				}
			}
			if t&types.Prefund != 0 {
				if n, err := file.WordCount(filepath.Join(configPath, "allocs.csv"), true); err != nil {
					errorChan <- err
					return
				} else {
					s.Count += uint64(n)
				}
			}
			if t&types.Regular != 0 {
				if n, err := file.WordCount(filepath.Join(configPath, "names.tab"), true); err != nil {
					errorChan <- err
					return
				} else {
					s.Count += uint64(n)
				}
			}
			if t&types.Baddress != 0 {
				s.Count += uint64(names.BaddressCount())
			}
		}
		modelChan <- &s
	}

	return output.StreamMany(rCtx, fetchData, opts.Globals.OutputOpts())
}

// handleTagsCount emits each tag with the number of names carrying it (#4181). A name with
// several comma-separated tags counts once under each. The type flags and any search terms
// narrow the names counted, as they narrow --tags.
func (opts *NamesOptions) handleTagsCount(rCtx *output.RenderCtx) error {
	namesArray, err := loadNamesArray(opts.Globals.Chain, opts.getType(), types.SortByTags, opts.Terms)
	if err != nil {
		return err
	}

	if len(namesArray) == 0 {
		logger.Warn("No results for", os.Args)
		return nil
	}

	counts := map[string]uint64{}
	for _, name := range namesArray {
		for _, tag := range strings.Split(name.Tags, ",") {
			if len(tag) > 0 {
				counts[tag]++
			}
		}
	}
	tags := make([]string, 0, len(counts))
	for tag := range counts {
		tags = append(tags, tag)
	}
	sort.Strings(tags)

	fetchData := func(modelChan chan types.Modeler, errorChan chan error) {
		_ = errorChan
		for _, tag := range tags {
			modelChan <- &types.Name{Tags: tag, Count: counts[tag]}
		}
	}

	extraOpts := map[string]any{
		"single": "tagsCount",
	}
	return output.StreamMany(rCtx, fetchData, opts.Globals.OutputOptsWithExtra(extraOpts))
}
