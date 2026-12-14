// Copyright 2021 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.

package exportPkg

import (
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
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/manifest"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/monitor"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/output"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/ranges"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/tslib"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/walk"
)

// HandleNeighbors reports, for each appearance of each address, every other address that appears in
// the same block and transaction. The addresses' appearance lists are already up to date; this walks
// each list in order, opens each index chunk it touches once, and looks the appearances up in that
// chunk's reverse chunk (built and cached the first time it is needed). --first_record and
// --max_records count neighbor rows. With --count, it reports the number of neighbors.
func (opts *ExportOptions) HandleNeighbors(rCtx *output.RenderCtx, monitorArray []monitor.Monitor) error {
	chain := opts.Globals.Chain
	testMode := opts.Globals.TestMode

	fetchData := func(modelChan chan types.Modeler, errorChan chan error) {
		chunks, err := finalizedChunks(chain)
		if err != nil {
			errorChan <- err
			rCtx.Cancel()
			return
		}

		// as with --count, test mode looks only up to the test limit, whatever the monitor file holds
		lastBlock := opts.LastBlock
		if testMode {
			lastBlock = min(lastBlock, monitor.MaxTestingBlock())
		}
		filter := types.NewFilter(
			opts.Reversed,
			opts.Reverted,
			opts.Fourbytes,
			ranges.BlockRange{First: opts.FirstBlock, Last: lastBlock},
			ranges.RecordRange{First: opts.FirstRecord, Last: opts.GetMax()},
		)

		for _, mon := range monitorArray {
			if rCtx.WasCanceled() {
				return
			}

			apps, cnt, err := mon.ReadAndFilterAppearances(filter, false /* withCount */)
			if err != nil {
				errorChan <- err
				rCtx.Cancel()
				return
			} else if cnt == 0 {
				errorChan <- fmt.Errorf("no blocks found for the query")
				continue
			}

			bar := logger.NewBar(logger.BarOptions{
				Prefix:  mon.Address.Hex(),
				Enabled: opts.Globals.ShowProgress(),
				Total:   int64(cnt),
			})

			finder := neighborFinder{chain: chain, chunks: chunks}
			nNeighbors, nUnchunked := 0, 0
			finished := false
			for _, app := range apps {
				if finished {
					break
				}
				if rCtx.WasCanceled() {
					finder.close()
					return
				}

				neighbors, inChunk, err := finder.find(mon.Address, &app)
				if err != nil {
					// report the problem, but keep going with the other appearances
					errorChan <- err
				}
				if !inChunk {
					nUnchunked++
				}
				if opts.Globals.Verbose && len(neighbors) > 0 {
					// verbose rows show the transaction's timestamp and date
					ts, _ := tslib.FromBnToTs(chain, base.Blknum(app.BlockNumber))
					for _, n := range neighbors {
						n.Timestamp = ts
					}
					// ...and how each neighbor took part in the transaction (this fetches it, so it is slow)
					if !opts.Count {
						if err := labelNeighbors(opts.Conn, &app, neighbors); err != nil {
							errorChan <- err
						}
					}
				}
				nNeighbors += len(neighbors)
				if !opts.Count {
					// --first_record and --max_records count neighbor rows
					for _, n := range neighbors {
						var passes bool
						if passes, finished = filter.PassesCountFilter(); passes {
							modelChan <- n
						}
						if finished {
							break
						}
					}
				}
				bar.Tick()
			}
			finder.close()
			bar.Finish(true /* newLine */)

			if nUnchunked > 0 {
				logger.Warn(fmt.Sprintf("%d appearance(s) of %s are newer than the last finished index chunk; their neighbors are not shown", nUnchunked, mon.Address.Hex()))
			}

			if opts.Count {
				s := types.Monitor{
					Address:     mon.Address,
					NRecords:    int64(nNeighbors),
					FileSize:    file.FileSize(mon.Path()),
					LastScanned: mon.LastScanned,
					Deleted:     mon.Deleted,
				}
				if testMode {
					s.FileSize = 0xdead
					s.LastScanned = maxTestingBlock
				}
				modelChan <- &s
			}
		}
	}

	extraOpts := map[string]any{
		"uniq": true,
	}

	return output.StreamMany(rCtx, fetchData, opts.Globals.OutputOptsWithExtra(extraOpts))
}

// chunkFile is one finalized index chunk, found through its bloom filter.
type chunkFile struct {
	rng  ranges.FileRange
	path string // the chunk's path in the finalized folder (it may not be downloaded yet)
}

// finalizedChunks lists the chain's index chunks from its bloom filters, sorted by block range.
func finalizedChunks(chain string) ([]chunkFile, error) {
	bloomPath := filepath.Join(config.PathToIndex(chain), "blooms")
	entries, err := os.ReadDir(bloomPath)
	if err != nil {
		return nil, err
	}
	chunks := make([]chunkFile, 0, len(entries))
	for _, e := range entries {
		fileName := filepath.Join(bloomPath, e.Name())
		if e.IsDir() || !walk.IsCacheType(fileName, walk.Index_Bloom, true /* checkExt */) {
			continue
		}
		rng, err := ranges.RangeFromFilenameE(fileName)
		if err != nil {
			continue // foreign files may be in the folder
		}
		chunks = append(chunks, chunkFile{rng: rng, path: index.ToIndexPath(fileName)})
	}
	sort.Slice(chunks, func(i, j int) bool { return chunks[i].rng.First < chunks[j].rng.First })
	return chunks, nil
}

// neighborFinder keeps one index chunk and its reverse chunk open while consecutive appearances
// fall inside it, and moves to the next chunk when they don't.
type neighborFinder struct {
	chain  string
	chunks []chunkFile
	cur    *chunkFile
	chunk  *index.Index
	rev    *index.ReverseChunk
}

// chunkFor returns the chunk whose range holds the block, or nil if no finished chunk does.
func (f *neighborFinder) chunkFor(bn base.Blknum) *chunkFile {
	i := sort.Search(len(f.chunks), func(i int) bool { return f.chunks[i].rng.Last >= bn })
	if i < len(f.chunks) && f.chunks[i].rng.First <= bn {
		return &f.chunks[i]
	}
	return nil
}

func (f *neighborFinder) open(c *chunkFile) error {
	f.close()
	if !file.FileExists(c.path) {
		man, err := manifest.LoadManifest(f.chain, base.Address{}, manifest.LocalCache)
		if err != nil {
			return err
		}
		if err = index.DownloadOneChunk(f.chain, man, c.rng); err != nil {
			return err
		}
	}

	chunk, err := index.OpenIndex(c.path, true /* check */)
	if err != nil {
		return err
	}
	rev, err := index.OpenReverseChunk(&chunk, index.ToReversePath(f.chain, c.path))
	if err != nil {
		chunk.Close()
		return err
	}
	f.cur, f.chunk, f.rev = c, &chunk, rev
	return nil
}

func (f *neighborFinder) close() {
	if f.rev != nil {
		f.rev.Close()
		f.rev = nil
	}
	if f.chunk != nil {
		f.chunk.Close()
		f.chunk = nil
	}
	f.cur = nil
}

// find returns every address other than addr that appears in the same block and transaction as
// app. inChunk is false if no finished chunk holds the appearance's block yet. If the chunk holds
// the transaction but not addr in it, the index and the address's appearance list disagree: the
// other neighbors are still returned, along with an error that names the problem.
func (f *neighborFinder) find(addr base.Address, app *types.Appearance) ([]*types.Appearance, bool, error) {
	c := f.chunkFor(base.Blknum(app.BlockNumber))
	if c == nil {
		return nil, false, nil
	}
	if f.cur != c {
		if err := f.open(c); err != nil {
			return nil, true, err
		}
	}

	positions, err := f.rev.FindTransaction(app.BlockNumber, app.TransactionIndex)
	if err != nil {
		return nil, true, err
	}

	neighbors := make([]*types.Appearance, 0, len(positions))
	foundSelf := false
	for _, pos := range positions {
		a, err := f.chunk.AddressAtPosition(pos)
		if err != nil {
			return neighbors, true, err
		}
		if a == addr {
			foundSelf = true
			continue
		}
		neighbors = append(neighbors, &types.Appearance{
			Address:          a,
			BlockNumber:      app.BlockNumber,
			TransactionIndex: app.TransactionIndex,
		})
	}

	if !foundSelf {
		return neighbors, true, fmt.Errorf("appearance %d.%d of %s is missing from index chunk %s", app.BlockNumber, app.TransactionIndex, addr.Hex(), c.rng)
	}
	return neighbors, true, nil
}

// labelNeighbors sets each neighbor's reason: how it took part in the appearance's transaction.
// Rewards, withdrawals and genesis prefunds are not real transactions, so they are labelled from
// their transaction number alone and nothing is fetched. Anything else fetches the transaction and
// its receipt (from the cache if it is there).
func labelNeighbors(conn *rpc.Connection, app *types.Appearance, neighbors []*types.Appearance) error {
	reason := ""
	switch txid := base.Txnum(app.TransactionIndex); {
	case app.BlockNumber == 0:
		reason = "prefund"
	case txid == types.BlockReward, txid == types.UncleReward, txid == types.MisconfigReward:
		reason = "miner"
	case txid == types.ExternalReward:
		reason = "external"
	case txid == types.WithdrawalAmt:
		reason = "withdrawal"
	case txid >= types.TxFeeReward:
		reason = "reward" // any other made-up transaction number
	}
	if reason != "" {
		for _, n := range neighbors {
			n.Reason = reason
		}
		return nil
	}

	tx, err := conn.GetTransactionByAppearance(&types.Appearance{
		BlockNumber:      app.BlockNumber,
		TransactionIndex: app.TransactionIndex,
	}, false /* fetchTraces */)
	if err != nil {
		return fmt.Errorf("labelling the neighbors of %d.%d: %w", app.BlockNumber, app.TransactionIndex, err)
	}
	for _, n := range neighbors {
		n.Reason = neighborReason(n.Address, tx)
	}
	return nil
}

// neighborReason ports the C++ assignReason. The checks run in a fixed order and the first strong
// match wins: from, to, contract creation, then each log's emitter or first topic. Finding the
// address inside the call data, a later log topic, or log data is a weak match (any 20 bytes can
// look like an address): the address is still a neighbor, and keeps the last weak match found
// unless a strong one turns up. "trace" means nothing matched at all; traces are not fetched.
func neighborReason(addr base.Address, tx *types.Transaction) string {
	if addr == tx.From {
		return "from"
	}
	if addr == tx.To {
		return "to"
	}
	if tx.Receipt != nil && addr == tx.Receipt.ContractAddress {
		return "creation"
	}

	needle := strings.ToLower(strings.TrimPrefix(addr.Hex(), "0x"))
	weak := ""
	if strings.Contains(strings.ToLower(tx.Input), needle) {
		weak = "input"
	}

	if tx.Receipt != nil {
		for i, log := range tx.Receipt.Logs {
			if log.Address == addr {
				return fmt.Sprintf("log_%d_generator", i)
			}
			for j, topic := range log.Topics {
				if strings.Contains(strings.ToLower(topic.Hex()), needle) {
					if j == 0 {
						return fmt.Sprintf("log_%d_topic_0", i)
					}
					weak = fmt.Sprintf("log_%d_topic_%d", i, j)
				}
			}
			if strings.Contains(strings.ToLower(log.Data), needle) {
				weak = fmt.Sprintf("log_%d_data", i)
			}
		}
	}

	if weak != "" {
		return weak
	}
	return "trace"
}

/*
#include "options.h"

//----------------------------------------------------------------
bool showApp(const CAppearance& item, void* data) {
    COptions* opt = reinterpret_cast<COptions*>(data);
    cout << ((isJson() && !opt->firstOut) ? ", " : "");
    cout << item;
    opt->firstOut = false;
    return !shouldQuit();
}

extern bool getChunkRanges(CBlockRangeArray& ranges);

//-----------------------------------------------------------------------
int compareEntry(const CReverseAppMapEntry* a, const CReverseAppMapEntry* b) {
    int ret = int(a->blk) - int(b->blk);
    if (ret)
        return ret;
    ret = int(a->tx) - int(b->tx);
    if (ret)
        return ret;
    return 0;
}

//----------------------------------------------------------------
int findRevMapEntry(const void* v1, const void* v2) {
    const CReverseAppMapEntry* at1 = (CReverseAppMapEntry*)v1;  // NOLINT
    const CReverseAppMapEntry* at2 = (CReverseAppMapEntry*)v2;  // NOLINT
    return compareEntry(at1, at2);
}

//----------------------------------------------------------------
bool isSame(const CReverseAppMapEntry* a, const CReverseAppMapEntry* b) {
    return !compareEntry(a, b);
}

//-----------------------------------------------------------------------
bool assignReason(const CName& accountedFor, CAppearance& app, const CTransaction& trans) {
    if (app.transactionIndex > types.ExternalReward) {  // leave this here for searching: types.BlockReward
        app.reason = "miner";
        return true;
    }
    if (app.address == trans.from) {
        app.reason = "from";
        return true;
    }
    if (app.address == trans.to) {
        app.reason = "to";
        return true;
    }
    if (app.address == trans.receipt.contractAddress) {
        app.reason = "creation";
        return true;
    }
    bool junk = false;
    string_q ss = substitute(app.address, "0x", "");
    if (contains(trans.input, ss)) {
        app.reason = "input";
        if (accountedFor.address == app.address) {
            return true;
        }
        junk = true;
    }

    for (size_t i = 0; i < trans.receipt.logs.size(); i++) {
        const CLog* l = &trans.receipt.logs[i];
        if (l->address == app.address) {
            app.reason = "log_" + uint_2_Str(i) + "_generator";
            return true;
        }
        if (contains(l->topics[0], ss)) {
            app.reason = "log_" + uint_2_Str(i) + "_topic_" + uint_2_Str(0);
            return true;
        }
        for (size_t j = 1; j < l->topics.size(); j++) {
            if (contains(l->topics[j], ss)) {
                app.reason = "log_" + uint_2_Str(i) + "_topic_" + uint_2_Str(j);
                if (accountedFor.address == app.address) {
                    return true;
                }
                junk = true;
            }
        }
        if (contains(l->data, ss)) {
            app.reason = "log_" + uint_2_Str(i) + "_data";
            if (accountedFor.address == app.address) {
                return true;
            }
            junk = true;
        }
    }

    if (!junk) {
        app.reason = "trace";
    }
    return true;  // !junk;
}

//-----------------------------------------------------------------------
CIndexArchiveWithNeighborMaps::~CIndexArchiveWithNeighborMaps() {
    clean();
}

//-----------------------------------------------------------------------
int sortRecords(const void* i1, const void* i2) {
    int32_t* p1 = (int32_t*)i1;
    int32_t* p2 = (int32_t*)i2;
    if (p1[1] == p2[1]) {
        if (p1[2] == p2[2]) {
            return (p1[0] - p2[0]);
        }
        return p1[2] - p2[2];
    }
    return p1[1] - p2[1];
}

//-----------------------------------------------------------------------
bool CIndexArchiveWithNeighborMaps::LoadReverseMaps(const blkrange_t& range) {
    if (reverseAppMap) {
        delete[] reverseAppMap;
        reverseAddrRanges.clear();
        reverseAppMap = nullptr;
    }

    uint32_t nAppsHere = header.nApps;

    string_q mapFile = substitute(getFilename(), indexFolder_finalized, indexFolder_map);
    if (fileExists(mapFile)) {
        CArchive archive(READING_ARCHIVE);
        if (!archive.Lock(mapFile, modeReadOnly, LOCK_NOWAIT)) {
            LOG_ERR("Could not open file ", mapFile);
            return false;
        }
        size_t nRecords = fileSize(mapFile) / sizeof(CReverseAppMapEntry);
        ASSERT(nRecords == nAppsHere);
        // Cleaned up on destruction of the chunk
        reverseAppMap = new CReverseAppMapEntry[nRecords];
        if (!reverseAppMap) {
            LOG_ERR("Could not allocate memory for CReverseAppMapEntry");
            return false;
        }
        archive.Read((char*)reverseAppMap, sizeof(char), nRecords * sizeof(CReverseAppMapEntry));
        archive.Release();
        for (uint32_t i = 0; i < header.nAddrs; i++) {
            reverseAddrRanges.push_back(getAppRangeForAddrAt(i));
        }
        return true;
    }

    // Cleaned up on destruction of the chunk
    reverseAppMap = new CReverseAppMapEntry[nAppsHere];
    if (!reverseAppMap) {
        LOG_ERR("Could not allocate memory for CReverseAppMapEntry");
        return false;
    }
    for (uint32_t i = 0; i < nAppsHere; i++) {
        reverseAppMap[i].n = i;
        CIndexedAppearance* app = getAppearanceAt(i);
        reverseAppMap[i].blk = app->blk;
        reverseAppMap[i].tx = app->txid;
    }

    for (uint32_t i = 0; i < header.nAddrs; i++) {
        reverseAddrRanges.push_back(getAppRangeForAddrAt(i));
    }

    qsort(reverseAppMap, nAppsHere, sizeof(CReverseAppMapEntry), sortRecords);

    CArchive archive(WRITING_ARCHIVE);
    if (!archive.Lock(mapFile, modeWriteCreate, LOCK_WAIT)) {
        LOG_ERR("Could not open file ", mapFile);
        return false;
    }
    archive.Write(reverseAppMap, sizeof(char), nAppsHere * sizeof(CReverseAppMapEntry));
    archive.Release();

    return true;
}

//-----------------------------------------------------------------------
bool COptions::showAddrsInTx(CTraverser* trav, const blkrange_t& range, const CAppearance_mon& app) {
    string_q fn = range_2_Str(range);
    string_q chunkPath = indexFolder_finalized + fn + ".bin";

    if (!theIndex || theIndex->getFilename() != chunkPath) {
        if (theIndex) {
            delete theIndex;
            theIndex = nullptr;
        }
        theIndex = new CIndexArchiveWithNeighborMaps(READING_ARCHIVE);
        if (theIndex->ReadIndexFromBinary(chunkPath, IP_ALL)) {
            theIndex->LoadReverseMaps(range);
            if (!theIndex->reverseAppMap) {
                LOG_ERR("Could not allocate reverseAppMap");
                return false;
            }
        } else {
            LOG_WARN("Cannot open index file ", chunkPath);
        }
    }

    CReverseAppMapEntry search;
    search.blk = app.blk;
    search.tx = app.txid;
    CReverseAppMapEntry* found = (CReverseAppMapEntry*)bsearch(&search, theIndex->reverseAppMap, theIndex->header.nApps,
                                                               sizeof(CReverseAppMapEntry), findRevMapEntry);

    if (found) {
        trav->app = &app;
        loadTx_Func(trav, this);

        while (found > theIndex->reverseAppMap) {
            found--;
            if (!isSame(found, &search)) {
                found++;
                break;
            }
        }

        size_t start = 0;
        CReverseAppMapEntry* endOfRevMap =
            theIndex->reverseAppMap + (theIndex->header.nApps * sizeof(CReverseAppMapEntry));
        while (found < endOfRevMap && isSame(found, &search)) {
            for (size_t i = start; i < theIndex->reverseAddrRanges.size(); i++) {
                blkrange_t* r = &theIndex->reverseAddrRanges[i];
                if (inRange(found->n, *r)) {
                    CAppearance appHere;
                    appHere.blockNumber = found->blk;
                    appHere.transactionIndex = found->tx;
                    appHere.address = bytes_2_Addr(theIndex->getAddressAt(i)->bytes);
                    if (assignReason(ledgerManager.name, appHere, trav->trans)) {
                        trav->n Processed++;
                        if (!prog_Log(trav, this))
                            return false;
                        showApp(appHere, this);
                    }
                    start = i;
                    break;
                }
            }
            found++;
        }
    } else {
        LOG_ERR("Appearance (", app.blk, ".", app.txid, ") for address \"", ledgerManager.accountedFor,
                "\" not found in ", chunkPath);
    }

    return prog_Log(trav, this);
}

//-----------------------------------------------------------------------
// For neighbors we handle the entire production of data in the _Pre
// because what we actually want to do is scan across the index chunks
bool neighbors_Pre(CTraverser* trav, void* data) {
    COptions* opt = reinterpret_cast<COptions*>(data);

    CBlockRangeArray ranges;
    getChunkRanges(ranges);

    uint64_t curRange = 0;
    for (size_t i = 0; i < opt->ledgerManager.appArray.size() && !shouldQuit(); i++) {
        CAppearance_mon app = opt->ledgerManager.appArray[i];
        while (curRange < ranges.size() && !inRange(blknum_t(app.blk), ranges[curRange])) {
            curRange++;
        }
        if (curRange < ranges.size()) {
            trav->index = i;
            if (!opt->showAddrsInTx(trav, ranges[curRange], app))
                return false;
            if (curRange > 0) {
                curRange--;  // back up one in case the next appearances is in the same range
            }
        }
    }

    if (opt->theIndex) {
        // LOG_INFO(bYellow, "Clearing the reverse map for ", opt->theIndex->getFilename(), cOff);
        delete opt->theIndex;
        opt->theIndex = nullptr;
    } else {
        LOG_INFO(bYellow, "Clearing the reverse map", cOff);
    }

    post_Func(trav, data);
    // LOG_INFO("   Done...");
    return false;  // !shouldQuit();
}

// //-----------------------------------------------------------------------
// bool neighbors_Display(CTraverser* trav, void* data) {
//     Note that we do all the processing in the 'neighbors_Pre' function
// }

//-----------------------------------------------------------------------
size_t neighbors_Count(CTraverser* trav, void* data) {
    COptions* opt = reinterpret_cast<COptions*>(data);
    return opt->neighborCount;
}

extern bool visitBloom(const string_q& path, void* data);
//-----------------------------------------------------------------------
bool getChunkRanges(CBlockRangeArray& ranges) {
    forEveryFileInFolder(indexFolder_blooms + "*", visitBloom, &ranges);
    // LOG_INFO("Found ", ranges.size(), " chunks");
    return true;
}

//-----------------------------------------------------------------------
bool visitBloom(const string_q& path, void* data) {
    if (endsWith(path, ".bloom")) {
        CBlockRangeArray* ranges = (CBlockRangeArray*)data;
        blkrange_t range = str_2_Range(substitute(path, indexFolder_blooms, ""));
        ranges->push_back(range);
    }
    return true;
}

//-----------------------------------------------------------------------
void COptions::addNeighbor(CAddressUintMap& map, const address_t& addr) {
    if ((addr == ledgerManager.accountedFor || isZeroAddr(addr)))
        return;
    map[addr]++;
}

//-----------------------------------------------------------------------
void COptions::markNeighbors(const CTransaction& trans) {
    addNeighbor(fromAddrMap, trans.from);
    addNeighbor(toAddrMap, trans.to);
    for (auto log : trans.receipt.logs) {
        if (logFilter.emitters.size())
            emitterAddrMap[log.address]++;
    }
    for (auto trace : trans.traces) {
        fromTraceAddrMap[trace.action.from]++;
        toTraceAddrMap[trace.action.to]++;
        if (factory)
            creationMap[trace.result.address]++;
    }
}

//-----------------------------------------------------------------------
class CNameStats {
  public:
    address_t address;
    string_q tags;
    string_q name;
    uint64_t count;
    bool isCustom;
    bool isContract;
    bool isErc20;
    bool isErc721;
    explicit CNameStats(const CName& acct, uint64_t c = 0) {
        address = acct.address;
        tags = acct.tags;
        name = acct.name;
        isCustom = acct.isCustom;
        isContract = acct.isContract;
        isErc20 = acct.isErc20;
        isErc721 = acct.isErc721;
        count = c;
    }

  private:
    CNameStats() {
    }
};
typedef vector<CNameStats> CNameStatsArray;

//-------------------------------------------------------------------------
inline bool operator<(const CNameStats& v1, const CNameStats& v2) {
    if (v1.count != v2.count)
        return v1.count > v2.count;  // We want to sort reverse by count
    return v1.address < v2.address;
}

//-------------------------------------------------------------------------
bool doOne(COptions* options, const CAddressUintMap& theMap, const string_q& type) {
    if (theMap.size() == 0)
        return false;

    if (get EnvStr("HIDE_NAMES") == "true") {
        return false;
    }

    CNameStatsArray unnamed;
    CNameStatsArray named;
    for (auto addr : theMap) {
        CName acct;
        acct.address = addr.first;
        findName(addr.first, acct);
        if (acct.name.empty()) {
            CNameStats stats(acct, addr.second);
            unnamed.push_back(stats);
        } else {
            CNameStats stats(acct, addr.second);
            named.push_back(stats);
        }
    }

    {
        sort(named.begin(), named.end());
        ostringstream os;
        bool frst = true;
        os << ", \"named" << type << "\": {";
        for (auto stats : named) {
            if (!frst)
                os << ",";
            os << "\"" << stats.address << "\": { ";
            os << "\"tags\": \"" << stats.tags << "\", ";
            os << "\"name\": \"" << stats.name << "\", ";
            if (stats.isContract)
                os << "\"isContract\": true, ";
            if (stats.isErc20)
                os << "\"isErc20\": true, ";
            if (stats.isErc721)
                os << "\"isErc721\": true, ";
            os << "\"count\": " << stats.count << " }";
            frst = false;
        }
        os << "}\n";
        expContext().fmtMap["meta"] += os.str();
    }

    {
        sort(unnamed.begin(), unnamed.end());
        ostringstream os;
        os << ", \"unNamed" << type << "\": {";
        bool frst = true;
        for (auto stats : unnamed) {
            if (!frst)
                os << ",";
            os << "\"" << stats.address << "\": " << stats.count;
            frst = false;
        }
        os << "}";
        expContext().fmtMap["meta"] += os.str();
    }
    return true;
}

//-----------------------------------------------------------------------
bool COptions::reportNeighbors(void) {
    if (isTestMode()) {
        return true;
    }

    doOne(this, fromAddrMap, "From");
    doOne(this, toAddrMap, "To");
    if (logFilter.emitters.size() > 0)
        doOne(this, emitterAddrMap, "Emitters");
    if (factory)
        doOne(this, creationMap, "Creations");
    if (traces) {
        doOne(this, fromTraceAddrMap, "TraceFrom");
        doOne(this, toTraceAddrMap, "TraceTo");
    }
    return true;
}

typedef struct CReverseAppMapEntry {
  public:
    uint32_t n;
    uint32_t blk;
    uint32_t tx;
} CReverseAppMapEntry;

//---------------------------------------------------------------------------
class CIndexArchiveWithNeighborMaps : public CIndexArchive {
  public:
    CBlockRangeArray reverseAddrRanges;
    CReverseAppMapEntry* reverseAppMap{nullptr};
    explicit CIndexArchiveWithNeighborMaps(bool mode) : CIndexArchive(mode) {
        reverseAppMap = nullptr;
    }
    ~CIndexArchiveWithNeighborMaps();
    bool LoadReverseMaps(const blkrange_t& range);

  private:
    void clean(void) {
        if (reverseAppMap) {
            delete[] reverseAppMap;
            reverseAppMap = nullptr;
        }
        reverseAddrRanges.clear();
    }
};

*/
