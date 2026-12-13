// Copyright 2021 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.

package initPkg

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/config"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/file"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/history"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/manifest"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/output"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/utils"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/walk"
)

// HandleInit initializes local copy of UnchainedIndex by downloading manifests and chunks
func (opts *InitOptions) HandleInit(rCtx *output.RenderCtx) error {
	_ = rCtx
	// Make the code below cleaner...
	chain := opts.Globals.Chain

	// Init empties the scraper's working folders, so it refuses to run while khedra (and its
	// scraper) is running. Not checked in test mode, so a running khedra does not break the tests.
	if !opts.Globals.TestMode && isKhedraRunning() {
		return errors.New("khedra is running. Stop khedra before running chifra init")
	}

	// TODO: BOGUS - IF THE SCRAPER IS RUNNING, THIS WILL CAUSE PROBLEMS
	// Make sure that the temporary scraper folders are empty, so that, when the
	// scraper starts, it starts on the correct block.
	cleanList := []string{"ripe", "unripe", "maps", "staging"}
	isHeadless := os.Getenv("TB_SCRAPE_HEADLESS") == "true"
	if isHeadless {
		cleanList = []string{"ripe", "unripe"}
	}
	_ = file.CleanFolder(chain, config.PathToIndex(chain), cleanList)

	existing, err := manifest.LoadManifest(chain, opts.PublisherAddr, manifest.LocalCache)
	if err != nil {
		return err
	}

	remote, err := manifest.LoadManifest(chain, opts.PublisherAddr, manifest.FromContract)
	if err != nil {
		return err
	}

	if err = opts.updateLocalManifest(existing, remote); err != nil {
		return err
	}

	// Get the list of things we need to download
	chunksToDownload, nToDownload, nDeleted, err := opts.prepareDownloadList(chain, remote, []base.Blknum{})
	if err != nil {
		return err
	}

	// Tell the user what we're doing
	logger.InfoTable("Unchained Index:", config.GetUnchained().SmartContract)
	logger.InfoTable("PreferredPublisher:", opts.Publisher)
	logger.InfoTable("Specification:", manifest.Specification())
	logger.InfoTable("Config Folder:", config.MustGetPathToChainConfig(chain))
	logger.InfoTable("Index Folder:", config.PathToIndex(chain))
	logger.InfoTable("Chunks in manifest:", fmt.Sprintf("%d", len(remote.Chunks)))
	logger.InfoTable("Files deleted:", fmt.Sprintf("%d", nDeleted))
	logger.InfoTable("Files downloaded:", fmt.Sprintf("%d", nToDownload))

	historyFile := filepath.Join(config.PathToCache(chain), "tmp/history.txt")
	if opts.All && !history.FromHistoryBool(historyFile, "init") {
		_ = history.ToHistory(historyFile, "init", "true")
	}

	// Open a channel to receive a message when all the blooms have been downloaded...
	bloomsDoneChannel := make(chan bool)
	defer close(bloomsDoneChannel)

	// Open a channel to receive a message when all the indexes have been downloaded (if we're downloading them)
	indexDoneChannel := make(chan bool)
	defer close(indexDoneChannel)

	// getChunks downloads one kind of file and returns how many still failed after the retries.
	getChunks := func(chunkType walk.CacheType) int {
		failedChunks, cancelled := opts.downloadAndReportProgress(chunksToDownload, chunkType, nToDownload)
		if cancelled {
			// The user hit the control+c, we don't want to continue...
			return len(failedChunks)
		}

		// The download finished...
		if len(failedChunks) > 0 {
			// ...if there were failed downloads, try them again (3 times if necessary)...
			return retry(failedChunks, 3, func(items []types.ChunkRecord) ([]types.ChunkRecord, bool) {
				logger.Info("Retrying", len(items), "bloom(s)")
				return opts.downloadAndReportProgress(items, chunkType, nToDownload)
			})
		}
		return 0
	}

	// Each goroutine writes only its own count, and both are read after the channels below.
	nFailedBlooms, nFailedIndexes := 0, 0

	// Set up a go routine to download the bloom filters...
	go func() {
		nFailedBlooms = getChunks(walk.Index_Bloom)
		bloomsDoneChannel <- true
	}()

	// TODO: WHY DOES THERE NEED TO BE TWO OF THESE?
	// Set up another go routine to download the index chunks if the user told us to...
	go func() {
		nFailedIndexes = getChunks(walk.Index_Final)
		indexDoneChannel <- true
	}()

	// Wait for the index to download. This will block until getChunks for index chunks returns
	<-indexDoneChannel

	// Wait for the bloom filters to download. This will block until getChunks for blooms returns
	<-bloomsDoneChannel

	if nDeleted+nToDownload > 0 {
		logger.Warn("The on-disk index has changed. You must invalidate your monitor cache by removing it.")
	}

	// Some downloads may still have failed after the retries. Say so and fail, rather than
	// finishing as if the index were complete. Running chifra init again fetches only what is missing.
	if nFailedBlooms+nFailedIndexes > 0 {
		return fmt.Errorf("%d bloom filter(s) and %d index chunk(s) failed to download; the index is incomplete. Run chifra init again to fetch them", nFailedBlooms, nFailedIndexes)
	}

	return nil
}

// isKhedraRunning reports whether khedra is running, the way khedra itself checks before it
// starts: by pinging the ports its services use (see khedra's app/app.go).
func isKhedraRunning() bool {
	ports := []string{"8338", "8337", "8336", "8335"}
	for _, port := range ports {
		if utils.PingServer("http://localhost:" + port) {
			return true
		}
	}
	return false
}

// HandleShow initializes local copy of UnchainedIndex by downloading manifests and chunks
func (opts *InitOptions) HandleShow(rCtx *output.RenderCtx) error {
	return opts.HandleInit(rCtx)
}
