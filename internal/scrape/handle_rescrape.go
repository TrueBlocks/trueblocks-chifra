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

// HandleRescrape rebuilds each finalized chunk that contains one of the --rescrape blocks,
// replacing it only if the rebuilt chunk ends at the same block as the old one. For a block
// that no chunk contains, it builds the next chunk after the chunk before that block, as the
// scraper would, failing if that chunk would run into the chunk after it.
func (opts *ScrapeOptions) HandleRescrape(rCtx *output.RenderCtx) error {
	chain := opts.Globals.Chain
	defer func() {
		_ = os.Remove(opts.getPidFilePath())
	}()

	meta, err := opts.Conn.GetMetaData(opts.Globals.TestMode)
	if err != nil {
		return err
	}

	targets, err := rescrapeTargets(opts.Rescrape, finalizedRanges(chain), meta.Finalized)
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
		for _, target := range targets {
			if sigintCtx.Err() != nil {
				errorChan <- fmt.Errorf("rescrape interrupted before %s", target)
				return
			}
			var msg string
			if target.gapBlock == 0 {
				msg = fmt.Sprintf("%s replaced", target.chunk)
				if err := opts.rescrapeOne(sigintCtx, meta, target.chunk); err != nil {
					msg = fmt.Sprintf("%s failed: %s", target.chunk, err)
					nFailed++
				}
			} else {
				var err error
				if msg, err = opts.rescrapeGap(sigintCtx, meta, target.gapBlock); err != nil {
					msg = fmt.Sprintf("block %d failed: %s", target.gapBlock, err)
					nFailed++
				}
			}
			modelChan <- &types.Message{Msg: msg}
		}
		if nFailed > 0 {
			errorChan <- fmt.Errorf("%d of %d rescrapes failed", nFailed, len(targets))
		}
	}

	return output.StreamMany(rCtx, fetchData, opts.Globals.OutputOpts())
}

// rescrapeOne rebuilds one chunk in a temporary folder and, if it ends at the same block
// as the old chunk, replaces the old chunk and its bloom with it.
func (opts *ScrapeOptions) rescrapeOne(ctx context.Context, meta *types.MetaData, rng ranges.FileRange) error {
	bm, cleanup, err := opts.newRescrapeManager(meta)
	if err != nil {
		return err
	}
	defer cleanup()

	for start := rng.First; start <= rng.Last; start += base.Blknum(opts.BlockCnt) {
		if err := bm.scrapeBlocks(ctx, start, min(start+base.Blknum(opts.BlockCnt)-1, rng.Last)); err != nil {
			return err
		}
	}

	appMap, nApps, err := bm.cutChunk(rng)
	if err != nil {
		return err
	}
	if err := bm.writeChunk(rng, appMap, nApps); err != nil {
		return err
	}
	return opts.markManifest(rng)
}

// rescrapeGap builds the chunk that starts one block after the chunk before block (which no
// chunk contains), scraping forward until the scraper's rule cuts it. It fails if the chunk
// would run into the next chunk. If block is already in a chunk (built earlier in this run),
// it does nothing.
func (opts *ScrapeOptions) rescrapeGap(ctx context.Context, meta *types.MetaData, block base.Blknum) (string, error) {
	chunks := finalizedRanges(opts.Globals.Chain)
	var prev, next *ranges.FileRange
	for i := range chunks {
		if chunks[i].IntersectsB(block) {
			return fmt.Sprintf("block %d is already in %s", block, chunks[i]), nil
		}
		if chunks[i].Last < block {
			prev = &chunks[i]
		} else if next == nil {
			next = &chunks[i]
		}
	}
	if prev == nil || next == nil {
		return "", fmt.Errorf("block %d is not between two finalized chunks", block)
	}
	start, limit := prev.Last+1, next.First-1

	bm, cleanup, err := opts.newRescrapeManager(meta)
	if err != nil {
		return "", err
	}
	defer cleanup()

	appMap := make(map[string][]types.AppRecord)
	nApps := 0
	for from := start; from <= limit; from += base.Blknum(opts.BlockCnt) {
		to := min(from+base.Blknum(opts.BlockCnt)-1, limit)
		if err := bm.scrapeBlocks(ctx, from, to); err != nil {
			return "", err
		}
		for bn := from; bn <= to; bn++ {
			thisMap, thisCount, err := bm.readBlock(bn)
			if err != nil {
				return "", err
			}
			if cutBefore(nApps, thisCount, int(bm.PerChunk())) {
				rng := ranges.FileRange{First: start, Last: bn - 1}
				if err := bm.writeChunk(rng, appMap, nApps); err != nil {
					return "", err
				}
				return fmt.Sprintf("%s built", rng), nil
			}
			nApps += thisCount
			for addr, apps := range thisMap {
				appMap[addr] = append(appMap[addr], apps...)
			}
			// A full chunk also ends at limit, because the next chunk starts after it.
			if bm.IsSnap(bn) || (bn == limit && nApps >= int(bm.PerChunk())) {
				rng := ranges.FileRange{First: start, Last: bn}
				if err := bm.writeChunk(rng, appMap, nApps); err != nil {
					return "", err
				}
				return fmt.Sprintf("%s built", rng), nil
			}
		}
	}
	return "", fmt.Errorf("the chunk starting at %d would run past block %d, where %s begins", start, limit, next)
}

// newRescrapeManager returns a scraper whose ripe files go to a temporary folder in the
// chain's index, and a function that removes that folder.
func (opts *ScrapeOptions) newRescrapeManager(meta *types.MetaData) (*BlazeManager, func(), error) {
	tmpFolder := filepath.Join(config.PathToIndex(opts.Globals.Chain), "rescrape")
	cleanup := func() { _ = os.RemoveAll(tmpFolder) }
	cleanup()
	for _, sub := range []string{"ripe", "unripe", "staging", "finalized", "blooms"} {
		if err := os.MkdirAll(filepath.Join(tmpFolder, sub), 0755); err != nil {
			cleanup()
			return nil, nil, err
		}
	}
	return &BlazeManager{
		chain:        opts.Globals.Chain,
		opts:         opts,
		meta:         meta,
		timestamps:   make(map[base.Blknum]tslib.TimestampRecord, opts.BlockCnt),
		processedMap: make(map[base.Blknum]bool, opts.BlockCnt),
		nChannels:    int(opts.Settings.ChannelCount),
		isHeadless:   os.Getenv("TB_SCRAPE_HEADLESS") == "true",
		indexFolder:  tmpFolder,
		ripeBlock:    meta.ChainHeight() - base.Blknum(opts.Settings.UnripeDist),
	}, cleanup, nil
}

// scrapeBlocks scrapes blocks from through to into the temporary ripe folder.
func (bm *BlazeManager) scrapeBlocks(ctx context.Context, from, to base.Blknum) error {
	blocks := make([]base.Blknum, 0, to-from+1)
	for bn := from; bn <= to; bn++ {
		blocks = append(blocks, bn)
	}
	bm.startBlock = from
	bm.blockCount = to - from + 1
	// Restart the per-batch counts, as the scraper does with a new manager each round, so its
	// progress reads "X of Y" within this batch.
	bm.nRipe, bm.nUnripe, bm.nTimestamps = 0, 0, 0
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
	return nil
}

// readBlock reads (and removes) one block's ripe file. A missing file is an error unless the
// block has no addresses or the chain allows missing blocks, as in the scraper.
func (bm *BlazeManager) readBlock(bn base.Blknum) (map[string][]types.AppRecord, int, error) {
	ripeFn := filepath.Join(bm.RipeFolder(), fmt.Sprintf("%09d.txt", bn))
	if !file.FileExists(ripeFn) && !bm.AllowMissing() && !bm.hasNoAddresses(bn) {
		return nil, 0, fmt.Errorf("ripe file not found for block %d", bn)
	}
	thisMap, thisCount := bm.AsciiFileToAppearanceMap(ripeFn)
	return thisMap, thisCount, nil
}

// writeChunk writes the chunk and its bloom in the temporary folder, then renames each
// into the chain's index.
func (bm *BlazeManager) writeChunk(rng ranges.FileRange, appMap map[string][]types.AppRecord, nApps int) error {
	tmpIndexFn := filepath.Join(bm.indexFolder, "finalized", rng.String()+".bin")
	var chunk index.Chunk
	if _, err := chunk.Write(bm.chain, base.ZeroAddr, tmpIndexFn, appMap, nApps); err != nil {
		return err
	}
	indexFn := filepath.Join(config.PathToIndex(bm.chain), "finalized", rng.String()+".bin")
	if err := os.Rename(tmpIndexFn, indexFn); err != nil {
		return err
	}
	return os.Rename(index.ToBloomPath(tmpIndexFn), index.ToBloomPath(indexFn))
}

// cutChunk reads the ripe files for the chunk's blocks in order, applying the same
// consolidation rule as the scraper (see cutBefore). It fails unless that rule ends the
// chunk exactly at its old last block.
func (bm *BlazeManager) cutChunk(rng ranges.FileRange) (map[string][]types.AppRecord, int, error) {
	appMap := make(map[string][]types.AppRecord)
	nApps := 0
	for bn := rng.First; bn <= rng.Last; bn++ {
		thisMap, thisCount, err := bm.readBlock(bn)
		if err != nil {
			return nil, 0, err
		}
		done, err := chunkEnds(bn, rng.Last, nApps, thisCount, int(bm.PerChunk()), bm.IsSnap(bn))
		if err != nil {
			return nil, 0, err
		}
		nApps += thisCount
		for addr, apps := range thisMap {
			appMap[addr] = append(appMap[addr], apps...)
		}
		if done {
			return appMap, nApps, nil
		}
	}
	return nil, 0, fmt.Errorf("the rebuilt chunk would not end at block %d (%d appearances, not a snap point)", rng.Last, nApps)
}

// chunkEnds applies the scraper's consolidation rule at block bn of a chunk that ended at
// last. nBefore is the chunk's appearances before bn and thisCount is bn's own. A full
// chunk ends before the next block with appearances; it ends at last only if the next
// chunk starts after it. A snap point ends the chunk at that block. It reports whether the
// chunk ends at bn, and fails if the rule would end it anywhere but last.
func chunkEnds(bn, last base.Blknum, nBefore, thisCount, perChunk int, isSnap bool) (bool, error) {
	if cutBefore(nBefore, thisCount, perChunk) {
		return false, fmt.Errorf("the rebuilt chunk would end at block %d, not %d", bn-1, last)
	}
	if isSnap {
		if bn != last {
			return false, fmt.Errorf("the rebuilt chunk would end at block %d, not %d", bn, last)
		}
		return true, nil
	}
	return bn == last && nBefore+thisCount >= perChunk, nil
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

// rescrapeTarget is an existing finalized chunk to rebuild in place, or (when gapBlock is
// set) a block that no chunk contains.
type rescrapeTarget struct {
	chunk    ranges.FileRange
	gapBlock base.Blknum
}

func (t rescrapeTarget) String() string {
	if t.gapBlock != 0 {
		return fmt.Sprintf("block %d", t.gapBlock)
	}
	return t.chunk.String()
}

func (t rescrapeTarget) first() base.Blknum {
	if t.gapBlock != 0 {
		return t.gapBlock
	}
	return t.chunk.First
}

// rescrapeTargets maps each block to the finalized chunk containing it, or, for a block no
// chunk contains, to that block. It returns the de-duplicated targets in block order. Every
// block must be a number past the genesis chunk and no later than the last finalized block;
// otherwise it returns an error.
func rescrapeTargets(blocks []string, chunks []ranges.FileRange, finalized base.Blknum) ([]rescrapeTarget, error) {
	seen := make(map[string]bool)
	ret := make([]rescrapeTarget, 0, len(blocks))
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
		target := rescrapeTarget{gapBlock: block}
		for i := range chunks {
			if chunks[i].IntersectsB(block) {
				target = rescrapeTarget{chunk: chunks[i]}
				break
			}
		}
		if !seen[target.String()] {
			seen[target.String()] = true
			ret = append(ret, target)
		}
	}
	sort.Slice(ret, func(i, j int) bool { return ret[i].first() < ret[j].first() })
	return ret, nil
}
