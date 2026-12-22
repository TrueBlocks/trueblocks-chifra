package abi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/config"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/utils"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/walk"
)

var perfTiming bool

func init() {
	perfTiming = os.Getenv("TB_TIMER_ON") == "true"
}

// AbiNotFound is the older "no ABI" note, which names no sources (see note.go). Test runs still
// write it. Its length is 42 bytes.
var AbiNotFound = `[{"name":"AbiNotFound","type":"function"}]`

// downloadAbi downloads the ABI for the given address from the given sources (in order) and
// saves it to the cache. alreadyNo names sources an earlier note says have no ABI for it.
//
//   - Found: the ABI is saved.
//   - Every source asked said "not found": a note is saved naming them, and alreadyNo.
//   - Anything failed: nothing is saved, and the contract is asked about again next run.
func (abiMap *SelectorSyncMap) downloadAbi(conn *rpc.Connection, address base.Address, sources []abiSource, alreadyNo []string) error {
	if address.IsZero() {
		return errors.New("address is 0x0 in downloadAbi")
	}

	// C++ code used do check if the address is contract in 2 places: here and in handle_addresses. We
	// check only in handle_addresses.

	// Tests that use the fixed set of ABI files never download. A contract missing from that set
	// is treated exactly as if the provider had no ABI for it.
	if _, ok := walk.TestAbisFolder(conn.Chain); ok {
		return abiMap.saveNote(conn, address, AbiNotFound)
	}

	abiText, found, err := findAbi(context.Background(), sources, chainIdOf(conn.Chain), address)
	if err != nil {
		return fmt.Errorf("no ABI for %s this run: %w", address.Hex(), err)
	}
	if !found {
		saidNo := append([]string{}, alreadyNo...)
		for _, s := range sources {
			saidNo = append(saidNo, s.name)
		}
		// Save a "no ABI" note so we don't keep asking for the same address. The user may later
		// remove the notes with chifra abis --decache.
		if !perfTiming && !base.IsTestMode() && !utils.IsFuzzing() {
			logger.Warn("no verified ABI:", address.Hex(), strings.Join(saidNo, ", "), ss)
			// While articulating an export, put the progress line back under the warning.
			logger.RedrawProgress()
		}
		return abiMap.saveNote(conn, address, noteText(saidNo))
	}

	reader := strings.NewReader(abiText)
	_ = parseAbiIntoMap(reader, abiMap)
	if _, err = reader.Seek(0, io.SeekStart); err != nil {
		return err
	}

	// Write the body to file using native caching
	return insertAbiNative(conn, address, reader)
}

// askSourcesNotInNote asks the sources a saved note does not name, if any. It returns false when
// there is no note at the address, or the note names every source there is.
func (abiMap *SelectorSyncMap) askSourcesNotInNote(conn *rpc.Connection, address base.Address) (bool, error) {
	if walk.UsesTestAbis() {
		return false, nil
	}
	isNote, saidNo := readNoteFile(PathToAbisCache(conn.Chain, address.Hex()))
	if !isNote {
		return false, nil
	}
	missing := notYetAsked(abiSources(), saidNo)
	if len(missing) == 0 {
		return false, nil
	}
	return true, abiMap.downloadAbi(conn, address, missing, saidNo)
}

// chainIdOf returns the chain's id from the configuration, or mainnet's if it has none.
func chainIdOf(chain string) string {
	if id := config.GetChain(chain).ChainId; id != "" {
		return id
	}
	return mainnetChainId
}

// saveNote records that no ABI exists for the address, so it is not asked for again.
func (abiMap *SelectorSyncMap) saveNote(conn *rpc.Connection, address base.Address, note string) error {
	reader := strings.NewReader(note)
	_ = parseAbiIntoMap(reader, abiMap)
	if _, err := reader.Seek(0, io.SeekStart); err != nil {
		return err
	}
	return insertAbiNative(conn, address, reader)
}

var ss = strings.Repeat(" ", 40)
