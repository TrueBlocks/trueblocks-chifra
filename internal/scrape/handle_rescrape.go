package scrapePkg

// Copyright 2026 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/config"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/file"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/index"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/manifest"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/output"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/ranges"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/sigintTrap"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/tslib"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// rescrapedHash replaces the index and bloom hashes of a rescraped chunk in a local
// manifest, so that a deep manifest check fails on that chunk until it is re-pinned.
const rescrapedHash = base.IpfsHash("rescraped")

// HandleRescrape rebuilds, in place, each finalized chunk that contains one of the
// --rescrape blocks. A chunk is replaced only if the rebuilt chunk ends at the same
// block as the old one.
func (opts *ScrapeOptions) HandleRescrape(rCtx *output.RenderCtx) error {
	chain := opts.Globals.Chain
	defer func() {
		_ = os.Remove(opts.getPidFilePath())
	}()

	meta, err := opts.Conn.GetMetaData(opts.Globals.TestMode)
	if err != nil {
		return err
	}

	chunks, err := rescrapeChunks(opts.Rescrape, finalizedRanges(chain), meta.Finalized)
	if err != nil {
		return err
	}

	sigintCtx, cancel := context.WithCancel(context.Background())
	trapChannel := sigintTrap.Enable(sigintCtx, cancel, func() {
		logger.Warn(sigintTrap.TrapMessage)
	})
	defer sigintTrap.Disable(trapChannel)

	fetchData := func(modelChan chan types.Modeler, errorChan chan error) {
		nFailed := 0
		for _, rng := range chunks {
			if sigintCtx.Err() != nil {
				errorChan <- fmt.Errorf("rescrape interrupted before %s", rng)
				return
			}
			msg := fmt.Sprintf("%s replaced", rng)
			if err := opts.rescrapeOne(sigintCtx, meta, rng); err != nil {
				msg = fmt.Sprintf("%s failed: %s", rng, err)
				nFailed++
			}
			modelChan <- &types.Message{Msg: msg}
		}
		if nFailed > 0 {
			errorChan <- fmt.Errorf("%d of %d chunks failed to rescrape", nFailed, len(chunks))
		}
	}

	return output.StreamMany(rCtx, fetchData, opts.Globals.OutputOpts())
}

// rescrapeOne rebuilds one chunk in a temporary folder and, if it ends at the same block
// as the old chunk, replaces the old chunk and its bloom with it.
func (opts *ScrapeOptions) rescrapeOne(ctx context.Context, meta *types.MetaData, rng ranges.FileRange) error {
	chain := opts.Globals.Chain
	tmpFolder := filepath.Join(config.PathToIndex(chain), "rescrape")
	if err := os.RemoveAll(tmpFolder); err != nil {
		return err
	}
	defer os.RemoveAll(tmpFolder)
	for _, sub := range []string{"ripe", "unripe", "staging", "finalized", "blooms"} {
		if err := os.MkdirAll(filepath.Join(tmpFolder, sub), 0755); err != nil {
			return err
		}
	}

	bm := &BlazeManager{
		chain:        chain,
		opts:         opts,
		meta:         meta,
		timestamps:   make(map[base.Blknum]tslib.TimestampRecord, opts.BlockCnt),
		processedMap: make(map[base.Blknum]bool, rng.Last-rng.First+1),
		nChannels:    int(opts.Settings.ChannelCount),
		isHeadless:   os.Getenv("TB_SCRAPE_HEADLESS") == "true",
		indexFolder:  tmpFolder,
		ripeBlock:    meta.ChainHeight() - base.Blknum(opts.Settings.UnripeDist),
	}

	// Scrape the chunk's blocks into the temporary ripe folder, --block_cnt at a time.
	for start := rng.First; start <= rng.Last; start += base.Blknum(opts.BlockCnt) {
		end := min(start+base.Blknum(opts.BlockCnt)-1, rng.Last)
		blocks := make([]base.Blknum, 0, end-start+1)
		for bn := start; bn <= end; bn++ {
			blocks = append(blocks, bn)
		}
		bm.startBlock = start
		bm.blockCount = end - start + 1
		_ = bm.HandleBlaze(ctx, blocks)
		if ctx.Err() != nil {
			return fmt.Errorf("interrupted")
		}
		if len(bm.errors) > 0 {
			return fmt.Errorf("error at block %d: %v", bm.errors[0].block, bm.errors[0].err)
		}
		for _, bn := range blocks {
			if !bm.processedMap[bn] {
				return fmt.Errorf("block %d was not processed", bn)
			}
		}
	}

	appMap, nApps, err := bm.cutChunk(rng)
	if err != nil {
		return err
	}

	tmpIndexFn := filepath.Join(tmpFolder, "finalized", rng.String()+".bin")
	var chunk index.Chunk
	if _, err := chunk.Write(chain, base.ZeroAddr, tmpIndexFn, appMap, nApps); err != nil {
		return err
	}

	indexFn := filepath.Join(config.PathToIndex(chain), "finalized", rng.String()+".bin")
	if err := os.Rename(tmpIndexFn, indexFn); err != nil {
		return err
	}
	if err := os.Rename(index.ToBloomPath(tmpIndexFn), index.ToBloomPath(indexFn)); err != nil {
		return err
	}

	return opts.markManifest(rng)
}

// cutChunk reads the ripe files for the chunk's blocks in order, applying the same
// consolidation rule as the scraper (a snap point or the appearance limit). It fails
// unless that rule cuts the chunk exactly at its old last block.
func (bm *BlazeManager) cutChunk(rng ranges.FileRange) (map[string][]types.AppRecord, int, error) {
	appMap := make(map[string][]types.AppRecord)
	nApps := 0
	for bn := rng.First; bn <= rng.Last; bn++ {
		ripeFn := filepath.Join(bm.RipeFolder(), fmt.Sprintf("%09d.txt", bn))
		if !file.FileExists(ripeFn) && !bm.AllowMissing() && !bm.hasNoAddresses(bn) {
			return nil, 0, fmt.Errorf("ripe file not found for block %d", bn)
		}
		thisMap, _, thisCount := bm.AsciiFileToAppearanceMap(ripeFn)
		nApps += thisCount
		for addr, apps := range thisMap {
			appMap[addr] = append(appMap[addr], apps...)
		}
		if done, err := chunkEnds(bn, rng.Last, nApps, int(bm.PerChunk()), bm.IsSnap(bn)); err != nil {
			return nil, 0, err
		} else if done {
			return appMap, nApps, nil
		}
	}
	return nil, 0, fmt.Errorf("the rebuilt chunk would not end at block %d (%d appearances, not a snap point)", rng.Last, nApps)
}

// chunkEnds applies the scraper's consolidation rule at block bn (a snap point, or at least
// perChunk appearances). It reports whether the chunk ends at bn, and fails if it would end
// anywhere but last, the old chunk's last block.
func chunkEnds(bn, last base.Blknum, nApps, perChunk int, isSnap bool) (bool, error) {
	if !isSnap && nApps < perChunk {
		return false, nil
	}
	if bn != last {
		return false, fmt.Errorf("the rebuilt chunk would end at block %d, not %d", bn, last)
	}
	return true, nil
}

// markManifest sets the index and bloom hashes of the rescraped chunk to a sentinel in the
// local manifest, if there is one and it lists the chunk.
func (opts *ScrapeOptions) markManifest(rng ranges.FileRange) error {
	chain := opts.Globals.Chain
	manifestFn := config.PathToManifestFile(chain)
	if !file.FileExists(manifestFn) {
		return nil
	}
	man, err := manifest.LoadManifest(chain, opts.PublisherAddr, manifest.LocalCache)
	if err != nil {
		return err
	}
	found := false
	for i := range man.Chunks {
		if man.Chunks[i].Range == rng.String() {
			man.Chunks[i].IndexHash = rescrapedHash
			man.Chunks[i].BloomHash = rescrapedHash
			found = true
		}
	}
	if !found {
		return nil
	}
	return man.SaveManifest(chain, manifestFn)
}

// finalizedRanges returns the ranges of the chain's finalized chunks, in order.
func finalizedRanges(chain string) []ranges.FileRange {
	folder := filepath.Join(config.PathToIndex(chain), "finalized")
	entries, _ := os.ReadDir(folder)
	ret := make([]ranges.FileRange, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".bin") {
			if rng, err := ranges.RangeFromFilenameE(e.Name()); err == nil {
				ret = append(ret, rng)
			}
		}
	}
	sort.Slice(ret, func(i, j int) bool { return ret[i].First < ret[j].First })
	return ret
}

// rescrapeChunks maps each block to the finalized chunk containing it and returns the
// de-duplicated chunks in order. Every block must be a number inside a finalized chunk
// past the genesis chunk; otherwise it returns an error.
func rescrapeChunks(blocks []string, chunks []ranges.FileRange, finalized base.Blknum) ([]ranges.FileRange, error) {
	seen := make(map[string]bool)
	ret := make([]ranges.FileRange, 0, len(blocks))
	for _, s := range blocks {
		s = strings.TrimSpace(s)
		bn, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("--rescrape: %q is not a block number", s)
		}
		block := base.Blknum(bn)
		if block == 0 {
			return nil, fmt.Errorf("--rescrape: block 0 is in the genesis chunk, which is built from the allocations, not scraped")
		}
		if block > finalized {
			return nil, fmt.Errorf("--rescrape: block %d is past the last finalized block (%d)", block, finalized)
		}
		var hit *ranges.FileRange
		for i := range chunks {
			if chunks[i].IntersectsB(block) {
				hit = &chunks[i]
				break
			}
		}
		if hit == nil {
			return nil, fmt.Errorf("--rescrape: no finalized chunk contains block %d", block)
		}
		if !seen[hit.String()] {
			seen[hit.String()] = true
			ret = append(ret, *hit)
		}
	}
	sort.Slice(ret, func(i, j int) bool { return ret[i].First < ret[j].First })
	return ret, nil
}
