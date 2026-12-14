package scrapePkg

import (
	"context"
	"errors"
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
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/notify"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/ranges"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

const asciiAppearanceSize = 59

// Consolidate calls into the block scraper to (a) call Blaze and (b) consolidate if applicable
func (bm *BlazeManager) Consolidate(ctx context.Context, blocks []base.Blknum) error {
	var err error
	chain := bm.chain

	backup := file.BackupFile{}
	stageFn, _ := file.LatestFileInFolder(bm.StageFolder()) // it may not exist...
	if file.FileExists(stageFn) {
		backup, err = file.MakeBackup(filepath.Join(config.PathToCache(chain), "tmp"), stageFn)
		if err != nil {
			return errors.New("Could not create backup file: " + err.Error())
		}
		defer func() {
			backup.Restore()
		}()
	}

	// After this point if we fail the backup file will replace the original file, so
	// we can safely remove these the stage file (and ripe files) and it will get replaced

	// Some counters...
	nAppsFound := 0
	nAddrsFound := 0

	// Load the stage into the map. The stage starts where its file name says, the block after
	// the last chunk. Its first appearance may come later, after blocks that have none.
	chunkRange := ranges.FileRange{First: bm.meta.Finalized + 1, Last: blocks[0]}
	if file.FileExists(stageFn) {
		chunkRange.First = ranges.RangeFromFilename(stageFn).First
	}
	appMap, nAppearances := bm.AsciiFileToAppearanceMap(stageFn)

	perChunk := int(bm.PerChunk())
	nChunks := 0

	// consolidate writes the chunk chunkRange holds and starts the next one after it.
	consolidate := func(isSnap bool) error {
		// Refuse a chunk that leaves a gap after (or overlaps) the last chunk on disc. This
		// stops the scraper, and the deferred restore puts the stage back as it was.
		if err := chunkFollows(finalizedRanges(chain), chunkRange); err != nil {
			return NewCriticalError(err)
		}
		chunkPath := filepath.Join(config.PathToIndex(chain), "finalized", chunkRange.String()+".bin")
		publisher := base.ZeroAddr
		var chunk index.Chunk
		if report, err := chunk.Write(chain, publisher, chunkPath, appMap, nAppearances); err != nil {
			// Remove file if it exists, because it might not be correct
			_ = os.Remove(index.ToIndexPath(chunkPath))
			return NewCriticalError(err)
		} else if report == nil {
			logger.ShouldNotHappen("write chunk returned empty report")
		} else {
			logger.Info(report.Report(isSnap, file.FileSize(chunkPath)))
		}
		// TODO: THIS IS PART OF THE NOTIFY CODE TO BE USED FOR MONITORING
		if err := bm.opts.NotifyChunkWritten(chunk, chunkPath); err != nil {
			return err
		}

		// reset for next chunk
		bm.meta, _ = bm.opts.Conn.GetMetaData(bm.IsTestMode())
		appMap = make(map[string][]types.AppRecord, 0)
		chunkRange.First = chunkRange.Last + 1
		nAppearances = 0
		nChunks++
		return nil
	}

	// For each block...
	for _, block := range blocks {
		if ctx.Err() != nil {
			// This means the context got cancelled, i.e. we got a SIGINT.
			return nil
		}
		fn := fmt.Sprintf("%09d.txt", block)
		if file.FileExists(filepath.Join(bm.UnripeFolder(), fn)) {
			continue // skip unripe files
		}

		ripeFn := filepath.Join(bm.RipeFolder(), fn)
		if !file.FileExists(ripeFn) {
			if bm.hasNoAddresses(block) {
				// this is okay -- see comment at the function
			} else {
				msg := fmt.Sprintf("ripe file not found for block %d", block) + spaces
				if !bm.AllowMissing() {
					_ = cleanEphemeralIndexFolders(chain)
					return errors.New(msg)
				} else {
					logger.Warn(msg)
				}
			}
		}

		// Read in the ripe file...
		thisMap, thisCount := bm.AsciiFileToAppearanceMap(ripeFn)

		// ...end a full chunk just before it if it has appearances, so the empty blocks
		// after the full chunk stay in that chunk...
		if cutBefore(nAppearances, thisCount, perChunk) {
			chunkRange.Last = block - 1
			if err := consolidate(false); err != nil {
				return err
			}
		}

		// ...add it to the appMap...
		nAppearances += thisCount
		nAppsFound += thisCount
		nAddrsFound += len(thisMap)
		for addr, apps := range thisMap {
			appMap[addr] = append(appMap[addr], apps...)
		}
		chunkRange.Last = block

		// ...and end the chunk here if this is a snap point.
		if bm.IsSnap(block) {
			if err := consolidate(true); err != nil {
				return err
			}
		}
	}

	var newRange ranges.FileRange
	if len(appMap) > 0 { // are there any appearances in this block range?
		newRange = ranges.FileRange{First: chunkRange.First, Last: 0}

		// We need an array because we're going to write it back to disc
		appearances := make([]string, 0, nAppearances)
		for addr, apps := range appMap {
			for _, app := range apps {
				if ctx.Err() != nil {
					// This means the context got cancelled, i.e. we got a SIGINT.
					return nil
				}
				record := fmt.Sprintf("%s\t%09d\t%05d", addr, app.BlockNumber, app.TransactionIndex)
				appearances = append(appearances, record)
				newRange.Last = max(newRange.Last, base.Blknum(app.BlockNumber))
			}
		}

		// The stage needs to be sorted because the end user queries it and we want the search to be fast
		sort.Strings(appearances)

		stageFn = filepath.Join(bm.StageFolder(), fmt.Sprintf("%s.txt", newRange))
		if err := file.LinesToAsciiFile(stageFn, appearances); err != nil {
			os.Remove(stageFn)
			return err
		}
	}

	// Let the user know what happened...
	nAppsNow := int(file.FileSize(stageFn) / asciiAppearanceSize)
	bm.report(len(blocks), int(bm.PerChunk()), nChunks, nAppsNow, nAppsFound, nAddrsFound)

	// TODO: THIS IS PART OF THE NOTIFY CODE TO BE USED FOR MONITORING
	if bm.opts.Notify {
		if err := Notify(notify.Notification[string]{
			Msg:     notify.MessageStageUpdated,
			Meta:    bm.meta,
			Payload: newRange.String(),
		}); err != nil {
			return err
		}
	}

	// Commit the change by deleting the backup file.
	backup.Clear()

	return nil
}

// cutBefore is the appearance limit of the consolidation rule. A chunk ends at a snap point,
// or, once it holds at least perChunk appearances, just before the next block that has
// appearances. Blocks with no appearances after the limit is reached stay in the full chunk,
// so each chunk starts the block after the one before it and no block is left out. It reports
// whether a chunk holding nApps appearances ends before a block with thisCount appearances.
func cutBefore(nApps, thisCount, perChunk int) bool {
	return nApps >= perChunk && thisCount > 0
}

// chunkFollows returns an error unless rng starts the block after the last of the finalized
// chunks (sorted by first block). With no finalized chunks there is nothing to follow.
func chunkFollows(finalized []ranges.FileRange, rng ranges.FileRange) error {
	if len(finalized) == 0 {
		return nil
	}
	last := finalized[len(finalized)-1]
	if rng.First != last.Last+1 {
		return fmt.Errorf("chunk %s does not start the block after the last chunk %s (want first block %d); not writing it", rng, last, last.Last+1)
	}
	return nil
}

// AsciiFileToAppearanceMap reads the appearances from the stage file and returns them as a map
func (bm *BlazeManager) AsciiFileToAppearanceMap(fn string) (map[string][]types.AppRecord, int) {
	appearances := file.AsciiFileToLines(fn)
	os.Remove(fn) // It's okay to remove this. If it fails, we'll just start over.

	appMap := make(map[string][]types.AppRecord, len(appearances))

	if len(appearances) == 0 {
		return appMap, 0
	}

	nAdded := 0
	for _, line := range appearances {
		parts := strings.Split(line, "\t")
		if len(parts) == 3 { // shouldn't be needed, but just in case...
			addr := strings.ToLower(parts[0])
			bn := base.MustParseBlknum(strings.TrimLeft(parts[1], "0"))
			txid := base.MustParseTxnum(strings.TrimLeft(parts[2], "0"))
			// See #3252
			if addr == base.SentinelAddr.Hex() && txid == types.MisconfigReward {
				continue
			}
			appMap[addr] = append(appMap[addr], types.AppRecord{
				BlockNumber:      uint32(bn),
				TransactionIndex: uint32(txid),
			})
			nAdded++
		}
	}

	return appMap, nAdded
}

// hasNoAddresses returns true if (a) the miner is zero, (b) there are no transactions,
// uncles, or withdrawals. (It is truly a block with no addresses -- for example block
// 15537860 on mainnet.)
func (bm *BlazeManager) hasNoAddresses(bn base.Blknum) bool {
	if block, err := bm.opts.Conn.GetBlockHeaderByNumber(bn); err != nil {
		return false
	} else {
		return block.Miner.IsPrecompile() &&
			len(block.Transactions) == 0 &&
			len(block.Uncles) == 0 &&
			len(block.Withdrawals) == 0
	}
}
