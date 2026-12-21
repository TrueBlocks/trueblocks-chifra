package abi

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/colors"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/config"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/file"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/utils"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/walk"
	"github.com/ethereum/go-ethereum/accounts/abi"
)

func CleanAbiCache(chain, path string) error {
	if strings.Contains(path, "/v1/abis/") {
		oldPath := path
		oldPath = strings.Replace(oldPath, "/v1/abis/", "/abis/", 1)
		oldPath = strings.Replace(oldPath, ".bin", ".json", 1)
		if file.FileExists(oldPath) {
			if err := os.Remove(oldPath); err != nil {
				return err
			}
			_ = file.CleanFolderIfEmpty(filepath.Dir(oldPath), PathToAbisCache(chain, ""))
		}
	}

	if !file.FileExists(path) {
		return nil
	}

	if err := os.Remove(path); err != nil {
		return err
	}

	if strings.Contains(path, "0x") {
		addr := strings.Replace(strings.Replace(filepath.Base(path), ".bin", "", 1), ".json", "", 1)
		logger.InfoG("Removed ABI for", addr)
	}

	return file.CleanFolderIfEmpty(filepath.Dir(path), PathToAbisCache(chain, ""))
}

func PathToAbisCache(chain, fileName string) string {
	if strings.HasPrefix(fileName, "0x") {
		fileName += ("." + walk.CacheTypeToExt[walk.Cache_Abis])
	}
	return filepath.Join(walk.GetRootPathFromCacheType(chain, walk.Cache_Abis), fileName)
}

func PathToKnownAbis(fileName string) string {
	return filepath.Join(config.PathToRootConfig(), "abis", fileName)
}

// LoadAbi tries to load ABI from any source (local file, cache, download from 3rd party)
func LoadAbi(conn *rpc.Connection, address base.Address, abiMap *SelectorSyncMap) error {
	err := conn.IsContractAtLatest(address)
	if err != nil {
		if errors.Is(err, rpc.ErrNotAContract) && !utils.IsFuzzing() {
			logger.Progress(logger.IsTerminal(), fmt.Sprintf("Skipping EOA %s", colors.Cyan+address.Hex()+colors.Off))
		}
		return err
	}
	return LoadContractAbi(conn, address, abiMap)
}

// LoadContractAbi loads the ABI of an address already known to be a contract: from the ABI
// cache if it is there, else by download. A saved "no ABI" note that does not name every source
// there is gets the others asked. Callers check that it is (or was) a contract.
func LoadContractAbi(conn *rpc.Connection, address base.Address, abiMap *SelectorSyncMap) (err error) {
	if err = loadAbiFromAddress(conn, address, abiMap); err != nil {
		if !os.IsNotExist(err) && err != io.EOF {
			return fmt.Errorf("while reading %s ABI file: %w", address, err)
		}

		return abiMap.downloadAbi(conn, address, abiSources(), nil)
	}

	if _, err = abiMap.askSourcesNotInNote(conn, address); err != nil {
		return err
	}
	return nil
}

// parseAbiIntoMap reads a contract's own ABI (a local file or a download). Its definitions join
// behind the known set and behind any met earlier in the run, and serve every contract: known is
// never overridden, and the first definition met for an encoding stays ahead of later ones.
func parseAbiIntoMap(reader io.Reader, abiMap *SelectorSyncMap) (err error) {
	return parseAbiWith(reader, abiMap.AddValue)
}

func parseAbiWith(reader io.Reader, put func(string, *types.Function)) (err error) {
	data, err := io.ReadAll(reader)
	if err != nil {
		return
	}
	// Add the definitions in file order. A parsed ABI keeps them in maps, whose order changes
	// from run to run, and order matters: the first definition of an encoding is preferred.
	entries, err := abiFileEntries(data)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if function := parseAbiEntry(entry); function != nil {
			put(function.Encoding, function)
		}
	}
	return nil
}

// loadAbiFromKnownFile loads data from _known_ ABI file, which has encodings and
// signatures.
func loadAbiFromKnownFile(filePath string, abiMap *SelectorSyncMap) (err error) {
	f, err := os.OpenFile(filePath, os.O_RDONLY, 0)
	if err != nil {
		return
	}
	defer f.Close()

	// We still need abi.Method and abi.Event, so will just use fromJson. Known files load in order
	// of preference, so each adds its definitions after those already held.
	return parseAbiWith(f, abiMap.AddValue)
}

// LoadKnownAbiFile loads one file of the known set, given relative to the known ABI folder (for
// example "known-000/uniswap.json"). chifra's own contract calls use it so they never depend on a
// downloaded or cached ABI.
func LoadKnownAbiFile(relPath string, abiMap *SelectorSyncMap) error {
	return loadAbiFromKnownFile(PathToKnownAbis(relPath), abiMap)
}

// replaceFileContents writes data as the whole of the file. It locks the file so two processes
// never write it at once, and empties it first so shorter data never leaves the end of the old
// contents behind.
func replaceFileContents(fullPath string, data []byte) (err error) {
	if err = file.EstablishFolder(filepath.Dir(fullPath)); err != nil {
		return
	}
	f, err := file.WaitOnLock(fullPath, file.DefaultOpenFlags)
	if err != nil {
		return
	}
	defer f.Close()
	if err = file.Empty(f); err != nil {
		return
	}
	_, err = io.Copy(f, bytes.NewReader(data))
	return
}

// LoadKnownAbis loads known ABI files into abiMap, refreshing binary cache if needed
func (abiMap *SelectorSyncMap) LoadKnownAbis(chain string) (err error) {
	isUpToDate := func(chain string) (bool, error) {
		testFn := PathToAbisCache(chain, "known.bin")
		testDir := PathToKnownAbis("")
		if cacheFile, err := os.Stat(testFn); os.IsNotExist(err) {
			return false, nil

		} else if err != nil {
			return false, err

		} else {
			if newestFile, err := file.GetNewestInDirectory(testDir); err != nil {
				return false, err
			} else {
				return cacheFile.ModTime().Unix() >= newestFile.ModTime().Unix(), nil
			}
		}
	}

	useCache, err := isUpToDate(chain)
	if err != nil {
		return
	}

	cachePath := PathToAbisCache(chain, "known.bin")
	if useCache {
		// One read of the whole file; a file in an older format or a damaged one is rebuilt
		if data, readErr := os.ReadFile(cachePath); readErr == nil {
			if table, openErr := openKnownTable(data); openErr == nil {
				abiMap.attachKnown(table)
				return nil
			}
		}
	}

	paths, err := getKnownAbiPaths()
	if err != nil {
		return
	}
	entries, err := collectKnownEntries(paths)
	if err != nil {
		return
	}
	data, err := buildKnownTable(entries)
	if err != nil {
		return
	}
	table, err := openKnownTable(data)
	if err != nil {
		return
	}
	abiMap.attachKnown(table)
	return replaceFileContents(cachePath, data)
}

func getKnownAbiPaths() (filePaths []string, err error) {
	knownDirPath := PathToKnownAbis("")
	err = filepath.WalkDir(knownDirPath, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() {
			return nil
		}
		if filepath.Ext(d.Name()) != ".json" {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.Size() == 0 {
			return nil
		}

		filePaths = append(filePaths, path)
		return nil
	})
	return
}

// loadAbiFromAddress loads ABI from local file or cache
func loadAbiFromAddress(conn *rpc.Connection, address base.Address, abiMap *SelectorSyncMap) error {
	var err error
	localFileName := address.Hex() + ".json"
	localFile, err := os.OpenFile(localFileName, os.O_RDONLY, 0)
	if os.IsNotExist(err) {
		chain := conn.Chain
		loadedAbis, err := getAbi(chain, address)
		if err != nil {
			return err
		}

		// A cached contract ABI joins behind known and earlier definitions, as a fresh one does
		for _, function := range loadedAbis {
			function.Normalize()
			abiMap.AddValue(function.Encoding, &function)
		}

		return nil
	}
	if err != nil {
		// There was different error, we may want to report it
		return err
	}
	defer localFile.Close()

	// Local file found
	if err = parseAbiIntoMap(localFile, abiMap); err != nil {
		return err
	}
	// Test runs that use or record the fixed set of ABI files never copy local files into an ABI
	// folder: local files sit next to the tests that use them, and only there.
	if walk.UsesTestAbis() {
		return nil
	}
	// File is correct, cache it. Parsing read the file to its end, so start again from the top.
	if _, err = localFile.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if err = insertAbiNative(conn, address, localFile); err != nil {
		return err
	}

	return err
}

// insertAbiNative caches ABI using the native TrueBlocks caching system
func insertAbiNative(conn *rpc.Connection, address base.Address, inputReader io.Reader) error {
	chain := conn.Chain
	return insertAbi(chain, address, inputReader)
}

// getAbi returns single ABI per address. ABI-per-address are stored as JSON, not binary.
func getAbi(chain string, address base.Address) (simpleAbis []types.Function, err error) {
	fullPath := PathToAbisCache(chain, address.Hex())
	f, err := os.OpenFile(fullPath, os.O_RDONLY, 0)
	if err != nil {
		return
	}
	defer f.Close()

	ethAbi, err := abi.JSON(f)
	if err != nil {
		return
	}
	if err = recordTestAbi(chain, address, fullPath); err != nil {
		return
	}

	functions := make([]types.Function, 0, len(ethAbi.Methods))
	for _, method := range ethAbi.Methods {
		functions = append(functions, *types.FunctionFromAbiMethod(&method))
	}

	events := make([]types.Function, 0, len(ethAbi.Events))
	for _, event := range ethAbi.Events {
		events = append(events, *types.FunctionFromAbiEvent(&event))
	}

	simpleAbis = append(functions, events...)
	return
}

// insertAbi copies file (e.g. opened local file) into cache - DEPRECATED: Use insertAbiNative for new code
func insertAbi(chain string, address base.Address, inputReader io.Reader) error {
	fullPath := PathToAbisCache(chain, address.Hex())
	if err := file.EstablishFolder(filepath.Dir(fullPath)); err != nil {
		return err
	}
	if f, err := os.OpenFile(fullPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0666); err != nil {
		return err
	} else {
		_, err = io.Copy(f, inputReader)
		f.Close()
		if err != nil {
			return err
		}
		return recordTestAbi(chain, address, fullPath)
	}
}

// recordTestAbi copies an ABI file used during a test run into the fixed set of test ABI files,
// when that set is being recorded (see walk.TestAbisFolder).
func recordTestAbi(chain string, address base.Address, fullPath string) error {
	if !walk.IsRecordingTestAbis() || file.FileSize(fullPath) == 0 {
		return nil
	}
	destPath := filepath.Join(os.Getenv("TB_TEST_ABIS"), chain, filepath.Base(fullPath))
	if err := file.EstablishFolder(filepath.Dir(destPath)); err != nil {
		return err
	}
	_ = os.Remove(destPath)
	if _, err := file.Copy(destPath, fullPath); err != nil {
		return fmt.Errorf("recording test ABI for %s: %w", address.Hex(), err)
	}
	return nil
}
