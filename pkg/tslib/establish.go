package tslib

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"time"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/colors"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/config"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/debug"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/file"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/manifest"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/sigintTrap"
)

func EstablishTimestamps(chain string, publisher base.Address) error {
	tsPath := config.PathToTimestamps(chain)
	if file.FileExists(tsPath) {
		return nil
	}

	database := chain + "-ts"
	cid, err := manifest.ReadUnchainedIndex(chain, publisher, database)
	if err != nil {
		return err
	} else if len(cid) == 0 {
		return fmt.Errorf("no record found in the Unchained Index for database %s from publisher %s", database, publisher.Hex())
	}

	tmpTsPath := tsPath + ".tmp"
	if err, canceled := downloadTimestamps(chain, database, tmpTsPath, cid); err != nil || canceled {
		os.Remove(tmpTsPath)
		return err
	}

	os.Remove(tsPath)
	_ = os.Rename(tmpTsPath, tsPath)

	return err
}

// downloadTimestamps downloads a CID to a binary file
func downloadTimestamps(chain, database, outputFn, cid string) (error, bool) {
	gatewayUrl := config.GetChain(chain).IpfsGateway

	url, err := url.Parse(gatewayUrl)
	if err != nil {
		return err, false
	}
	url.Path = path.Join(url.Path, cid)

	debug.DebugCurlStr(url.String())

	logger.InfoTable("Chain:", chain)
	logger.InfoTable("Database:", database)
	logger.InfoTable("Gateway:", gatewayUrl)
	logger.InfoTable("URL:", url.String())
	logger.InfoTable("CID:", cid)
	logger.Info(fmt.Sprintf("%sDownloading database %s (%s). This may take a moment...%s", colors.Yellow, database, cid, colors.Off))

	header, err := http.Head(url.String())
	if err != nil {
		return err, false
	}
	if header.StatusCode != 200 {
		return fmt.Errorf("CID not found: %d status", header.StatusCode), false
	}

	if header.ContentLength <= file.FileSize(outputFn) {
		// The file on disc is larger than the one we will download which means it has more
		// timestamps in it, so we don't download it.
		return nil, false
	}

	//Get the response bytes from the url
	response, err := http.Get(url.String())
	if err != nil {
		return err, false
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return fmt.Errorf("CID not found: %d status", header.StatusCode), false
	}

	logger.Info(fmt.Sprintf("%sDownloading complete %s (%s). Writing file...%s", colors.Yellow, database, cid, colors.Off))

	userHitCtrlC := false
	ctx, cancel := context.WithCancel(context.Background())
	cleanOnQuit := func() {
		userHitCtrlC = true
		logger.Warn(sigintTrap.TrapMessage)
	}

	// The progress reporter runs until the copy below returns, however it ends.
	copyDone := make(chan struct{})
	defer close(copyDone)
	go reportProgress(copyDone, outputFn, header.ContentLength, &userHitCtrlC, cancel)

	trapChannel := sigintTrap.Enable(ctx, cancel, cleanOnQuit)
	defer sigintTrap.Disable(trapChannel)

	ff, err := os.OpenFile(outputFn, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0666)
	if err != nil {
		return err, userHitCtrlC
	}
	defer ff.Close()

	_, err = io.Copy(ff, response.Body)
	return err, userHitCtrlC
}

// reportProgress shows how much of outputFn has been written until done is
// closed. It reads the file's size, so it must stop when the copy stops: the
// caller renames or removes the file afterward.
func reportProgress(done <-chan struct{}, outputFn string, total int64, userHitCtrlC *bool, cancel context.CancelFunc) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			pct := 0
			if total > 0 {
				pct = int(float64(file.FileSize(outputFn)) / float64(total) * 100)
			}
			msg := colors.Yellow + fmt.Sprintf("Downloading timestamps. Please wait... %d%%", pct) + colors.Off
			if *userHitCtrlC {
				msg = colors.Yellow + fmt.Sprintf("Finishing work. please wait... %d%%                                 ", pct) + colors.Off
				cancel()
			}
			logger.Progress(true, msg)
		}
	}
}
