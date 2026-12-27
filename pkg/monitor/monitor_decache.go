package monitor

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/abi"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/decache"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/file"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/ranges"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/walk"
)

// IsFullRange is true when br covers every block, i.e. no --first_block or --last_block was given.
func IsFullRange(br ranges.BlockRange) bool {
	return br.First == 0 && br.Last == base.NOPOSN
}

// Decache removes the address's cached items for its appearances in br. With the full
// range it also removes the ABI file and the monitor; with a narrower range both stay.
func (mon *Monitor) Decache(conn *rpc.Connection, br ranges.BlockRange, showProgress bool) (string, error) {
	filter := types.NewFilter(false, false, []string{}, br, ranges.RecordRange{First: 0, Last: base.NOPOS})
	if apps, cnt, err := mon.ReadAndFilterAppearances(filter, true /* withCount */); err != nil {
		return "", err
	} else {
		if cnt > 0 {
			monitorCacheTypes := []walk.CacheType{
				// walk.Cache_Statements, see  below
				walk.Cache_Traces,
				walk.Cache_Transactions,
				walk.Cache_Receipts,
				walk.Cache_Withdrawals,
			}
			for _, cacheType := range monitorCacheTypes {
				itemsToRemove, err := decache.LocationsFromAddressAndAppearances(mon.Address, apps, cacheType)
				if err != nil {
					return "", err
				}

				if msg, err := decache.Decache(conn, itemsToRemove, showProgress, cacheType); err != nil {
					return "", err

				} else {
					logger.Progress(showProgress, msg)
				}
			}
		}

		if err := mon.RemoveStatements(len(apps), br, showProgress); err != nil {
			return "", err
		}

		if !IsFullRange(br) {
			mon.Close()
			return fmt.Sprintf("Cache items for %s in %s were removed.", mon.Address.Hex(), rangeText(br)), nil
		}

		abiPath := abi.PathToAbisCache(conn.Chain, mon.Address.Hex())
		if file.FileExists(abiPath) {
			os.Remove(abiPath)
			logger.Progress(showProgress, "Abi "+abiPath+" file removed.")
		}

		return mon.RemoveMonitor(), nil
	}
}

func (mon *Monitor) RemoveMonitor() string {
	clear := strings.Repeat(" ", 30)
	unlockMonitors, err := LockMonitors(mon.Chain, []string{mon.Address.Hex()})
	if err != nil {
		return fmt.Sprintf("Monitor for %s was not removed (%s).%s", mon.Address.Hex(), err.Error(), clear)
	}
	defer unlockMonitors()
	mon.Close()
	mon.Delete()
	if wasRemoved, err := mon.Remove(); !wasRemoved || err != nil {
		return fmt.Sprintf("Monitor for %s was not removed (%s).%s", mon.Address.Hex(), err.Error(), clear)
	} else {
		return fmt.Sprintf("Monitor for %s was permanently removed.%s", mon.Address.Hex(), clear)
	}
}

// rangeText describes a block range for messages, e.g. "blocks 100 to 200" or "blocks 100 to latest".
func rangeText(br ranges.BlockRange) string {
	last := "latest"
	if br.Last != base.NOPOSN {
		last = fmt.Sprintf("%d", br.Last)
	}
	return fmt.Sprintf("blocks %d to %s", br.First, last)
}

func (mon *Monitor) GetRemoveWarning(br ranges.BlockRange) string {
	addr := mon.Address.Hex()
	if !IsFullRange(br) {
		addr += " in " + rangeText(br)
	}
	count := mon.Count()
	var warning = strings.ReplaceAll("Are sure you want to decache {0}{1} (Yn)?", "{0}", addr)
	if count > 5000 {
		return strings.ReplaceAll(strings.ReplaceAll(warning, "{1}", ". It may take a long time to process {2} records."), "{2}", fmt.Sprintf("%d", count))
	}
	return strings.ReplaceAll(warning, "{1}", "")
}

// RemoveStatements removes the address's statement cache files whose block is in br.
func (mon *Monitor) RemoveStatements(l int, br ranges.BlockRange, showProgress bool) error {
	removedCount := 0

	bar := logger.NewBar(logger.BarOptions{
		Prefix:  "Removing statements cache files",
		Enabled: showProgress,
		Type:    logger.Expanding,
		Total:   int64(l), // Initial estimate based on appearances
	})

	// Use the hierarchical directory structure to optimize scanning
	// Address f503017d... creates directories like statements/f5/03/01/
	addrHex := strings.ToLower(mon.Address.Hex()[2:]) // Remove 0x prefix
	targetDirs := []string{
		filepath.Join(walk.GetRootPathFromCacheType(mon.Chain, walk.Cache_Statements), addrHex[:2], addrHex[2:4], addrHex[4:6]),
	}

	for _, targetDir := range targetDirs {
		if !file.FolderExists(targetDir) {
			continue
		}

		visitFunc := func(path string, vP any) (bool, error) {
			_ = vP
			// Since we're only walking directories that match our address prefix,
			// we still need to check the filename starts with our address
			filename := filepath.Base(path)
			if strings.HasPrefix(filename, addrHex) && strings.HasSuffix(filename, ".bin") && statementInRange(filename, br) {
				if err := os.Remove(path); err == nil {
					removedCount++
				}
				// TODO: Clean empty folders here
			}
			bar.Tick()
			return true, nil
		}

		err := walk.ForEveryFileInFolder(targetDir, visitFunc, nil)
		if err != nil {
			bar.Finish(true)
			return err
		}
	}

	bar.Finish(true)

	// Log the actual number of files removed
	logger.Progress(showProgress, fmt.Sprintf("%d statement files removed for %s", removedCount, mon.Address.Hex()))

	return nil
}

// statementInRange reports whether a statement cache file's block is in br. The file is
// named <holder>-<asset>-<block>-<txid>.bin; a name that can't be read is kept unless
// the range is full.
func statementInRange(filename string, br ranges.BlockRange) bool {
	if IsFullRange(br) {
		return true
	}
	parts := strings.Split(strings.TrimSuffix(filename, ".bin"), "-")
	if len(parts) != 4 {
		return false
	}
	bn, err := strconv.ParseUint(parts[2], 10, 64)
	if err != nil {
		return false
	}
	return base.Blknum(bn) >= br.First && base.Blknum(bn) <= br.Last
}
