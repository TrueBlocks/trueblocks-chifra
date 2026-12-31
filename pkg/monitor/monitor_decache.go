package monitor

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/abi"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/cache"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/cache/locations"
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

// DecacheKinds are the kinds of cached item a decache of an address clears, in the order its
// message lists them. Transactions hold their receipts and logs. Payouts are the files of the
// blocks that paid the address a reward or a withdrawal (shared with every address they paid).
var DecacheKinds = []walk.CacheType{
	walk.Cache_Transactions,
	walk.Cache_Traces,
	walk.Cache_Statements,
	walk.Cache_Payouts,
	walk.Cache_Approvals,
	walk.Cache_State,
	walk.Cache_Tokens,
}

// kindNames is how a decache prompt names each kind.
var kindNames = map[walk.CacheType]string{
	walk.Cache_Transactions: "transactions",
	walk.Cache_Traces:       "traces",
	walk.Cache_Statements:   "statements",
	walk.Cache_Payouts:      "payouts",
	walk.Cache_Approvals:    "approvals",
	walk.Cache_State:        "balances",
	walk.Cache_Tokens:       "token balances",
}

// fileNames is how a decache message names the files of each kind. A file can hold more than
// one item (one statement file holds every statement of a transaction), and files are removed
// without being opened, so the message counts files, not items.
var fileNames = map[walk.CacheType]string{
	walk.Cache_Transactions: "transaction",
	walk.Cache_Traces:       "trace",
	walk.Cache_Statements:   "statement",
	walk.Cache_Payouts:      "payouts",
	walk.Cache_Approvals:    "approval",
	walk.Cache_State:        "balance",
	walk.Cache_Tokens:       "token balance",
}

// filesText says how many files of kind k were removed, e.g. "1 statement file" or "4 trace files".
func filesText(k walk.CacheType, n int) string {
	if n == 1 {
		return fmt.Sprintf("1 %s file", fileNames[k])
	}
	return fmt.Sprintf("%d %s files", n, fileNames[k])
}

// Decache removes the address's cached items of the given kinds whose block is in br. With no
// kinds it removes every kind in DecacheKinds and, with the full range, the ABI file and the
// monitor too; with kinds named, or a narrower range, both stay. The message counts the files
// removed of each kind, not the items in them.
func (mon *Monitor) Decache(conn *rpc.Connection, br ranges.BlockRange, kinds []walk.CacheType, showProgress bool) (string, error) {
	all := len(kinds) == 0
	if all {
		kinds = DecacheKinds
	}
	asked := make(map[walk.CacheType]bool, len(kinds))
	for _, k := range kinds {
		asked[k] = true
	}

	filter := types.NewFilter(false, false, []string{}, br, ranges.RecordRange{First: 0, Last: base.NOPOS})
	apps, cnt, err := mon.ReadAndFilterAppearances(filter, true /* withCount */)
	if err != nil {
		return "", err
	}

	counts := make(map[walk.CacheType]int, len(kinds))
	for _, k := range DecacheKinds {
		if !asked[k] {
			continue
		}
		switch k {
		case walk.Cache_Transactions, walk.Cache_Traces:
			// These are found from the address's appearances.
			if cnt == 0 {
				continue
			}
			locs, err := decache.LocationsFromAddressAndAppearances(mon.Address, apps, k)
			if err != nil {
				return "", err
			}
			if counts[k], err = removeLocations(conn, locs); err != nil {
				return "", err
			}
		case walk.Cache_Payouts:
			// Found from the address's reward and withdrawal appearances. The only data option
			// that names payouts is --withdrawals, which keeps to the withdrawal blocks.
			if cnt == 0 {
				continue
			}
			locs, err := decache.LocationsFromAddressAndAppearances(mon.Address, payoutApps(apps, !all), k)
			if err != nil {
				return "", err
			}
			if counts[k], err = removeLocations(conn, locs); err != nil {
				return "", err
			}
		default:
			// These carry the address at the front of their file names.
			if counts[k], err = mon.removeByPrefix(k, br, len(apps), showProgress); err != nil {
				return "", err
			}
		}
	}

	parts := make([]string, 0, len(kinds))
	for _, k := range DecacheKinds {
		if asked[k] && counts[k] > 0 {
			parts = append(parts, filesText(k, counts[k]))
		}
	}
	where := mon.Address.Hex()
	if !IsFullRange(br) {
		where += " in " + rangeText(br)
	}
	msg := ""
	if len(parts) > 0 {
		msg = fmt.Sprintf("Removed from the cache for %s: %s.", where, strings.Join(parts, ", "))
	}

	if !all || !IsFullRange(br) {
		mon.Close()
		if msg == "" {
			msg = fmt.Sprintf("Nothing in the cache to remove for %s.", where)
		}
		return msg, nil
	}

	abiPath := abi.PathToAbisCache(conn.Chain, mon.Address.Hex())
	if file.FileExists(abiPath) {
		os.Remove(abiPath)
		logger.Progress(showProgress, "Abi "+abiPath+" file removed.")
	}

	if msg == "" {
		return mon.RemoveMonitor(), nil
	}
	return msg + " " + mon.RemoveMonitor(), nil
}

// payoutApps keeps the appearances whose block's payouts hold them: rewards and withdrawals
// (99999 ... 99995), or with withdrawalsOnly just the withdrawals (99995).
func payoutApps(apps []types.Appearance, withdrawalsOnly bool) []types.Appearance {
	ret := make([]types.Appearance, 0)
	for _, app := range apps {
		txid := base.Txnum(app.TransactionIndex)
		if txid == types.WithdrawalAmt || (!withdrawalsOnly && txid > types.WithdrawalAmt && txid <= types.BlockReward) {
			ret = append(ret, app)
		}
	}
	return ret
}

// removeLocations removes the cache files at locs that exist and returns how many it removed.
func removeLocations(conn *rpc.Connection, locs []cache.Locator) (int, error) {
	removed := 0
	procFunc := func(info *locations.ItemInfo) bool {
		_ = info
		removed++
		return true
	}
	skipFunc := func(info *locations.ItemInfo) bool {
		_ = info
		return true
	}
	if err := conn.Store.Decache(locs, procFunc, skipFunc); err != nil {
		return removed, err
	}
	return removed, nil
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

// GetRemoveWarning asks before a decache. With kinds named it names them; note, if not empty,
// is added in parentheses (e.g. that receipts are removed with their transactions).
func (mon *Monitor) GetRemoveWarning(br ranges.BlockRange, kinds []walk.CacheType, note string) string {
	addr := mon.Address.Hex()
	if len(kinds) > 0 {
		names := make([]string, 0, len(kinds))
		for _, k := range DecacheKinds {
			for _, kk := range kinds {
				if k == kk {
					names = append(names, kindNames[k])
					break
				}
			}
		}
		addr = "the " + strings.Join(names, ", ") + " of " + addr
	}
	if !IsFullRange(br) {
		addr += " in " + rangeText(br)
	}
	if note != "" {
		addr += " (" + note + ")"
	}
	// The count is of the whole monitor, so it is only said when the whole monitor is read.
	count := mon.Count()
	var warning = strings.ReplaceAll("Are you sure you want to decache {0}{1} (Yn)?", "{0}", addr)
	if count > 5000 && IsFullRange(br) {
		return strings.ReplaceAll(strings.ReplaceAll(warning, "{1}", ". It may take a long time to process {2} records."), "{2}", fmt.Sprintf("%d", count))
	}
	return strings.ReplaceAll(warning, "{1}", "")
}

// removeByPrefix removes the address's cache files of kind ct whose block is in br and returns
// how many it removed. These kinds name their files with the address first, so only the folder
// for the address's first six hex digits is read. l, the number of appearances, sizes the bar.
func (mon *Monitor) removeByPrefix(ct walk.CacheType, br ranges.BlockRange, l int, showProgress bool) (int, error) {
	removedCount := 0

	bar := logger.NewBar(logger.BarOptions{
		Prefix:  "Removing " + kindNames[ct] + " cache files",
		Enabled: showProgress,
		Type:    logger.Expanding,
		Total:   int64(l), // Initial estimate based on appearances
	})

	// Address f503017d... has its files in e.g. statements/f5/03/01/
	addrHex := strings.ToLower(mon.Address.Hex()[2:]) // Remove 0x prefix
	targetDir := filepath.Join(walk.GetRootPathFromCacheType(mon.Chain, ct), addrHex[:2], addrHex[2:4], addrHex[4:6])
	if !file.FolderExists(targetDir) {
		bar.Finish(true)
		return 0, nil
	}

	visitFunc := func(path string, vP any) (bool, error) {
		_ = vP
		// The folder holds every address that shares the first six digits; check the name.
		filename := filepath.Base(path)
		if strings.HasPrefix(filename, addrHex) && strings.HasSuffix(filename, ".bin") && fileInRange(ct, filename, br) {
			if err := os.Remove(path); err == nil {
				removedCount++
			}
		}
		bar.Tick()
		return true, nil
	}

	if err := walk.ForEveryFileInFolder(targetDir, visitFunc, nil); err != nil {
		bar.Finish(true)
		return removedCount, err
	}
	bar.Finish(true)
	logger.Progress(showProgress, fmt.Sprintf("%d %s files removed for %s", removedCount, kindNames[ct], mon.Address.Hex()))
	return removedCount, nil
}

// blockPart says, for each kind, where the block number sits in a file name (split on '-'), by
// the number of parts the name has:
//
//	statements  <holder>-<block>                 (old names: <holder>-<asset>-<block>-<txid>, #4194)
//	approvals   <owner>-<token>-<spender>-<block>
//	balances    <address>-<block>
//	tokens      <holder>-<token>-<block>
var blockPart = map[walk.CacheType]map[int]int{
	walk.Cache_Statements: {2: 1, 4: 2},
	walk.Cache_Approvals:  {4: 3},
	walk.Cache_State:      {2: 1},
	walk.Cache_Tokens:     {3: 2},
}

// fileInRange reports whether a cache file's block is in br. A name that can't be read is kept
// unless the range is full.
func fileInRange(ct walk.CacheType, filename string, br ranges.BlockRange) bool {
	if IsFullRange(br) {
		return true
	}
	parts := strings.Split(strings.TrimSuffix(filename, ".bin"), "-")
	index, ok := blockPart[ct][len(parts)]
	if !ok {
		return false
	}
	bn, err := strconv.ParseUint(parts[index], 10, 64)
	if err != nil {
		return false
	}
	return base.Blknum(bn) >= br.First && base.Blknum(bn) <= br.Last
}
