// Copyright 2021 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.

package types

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/config"
)

// shanghai.csv (in the mainnet config folder) lists every transaction of the fall 2016 attack
// whose trace makes the node work for a very long time (#4146). A transaction on the list is
// never traced: chifra shows one placeholder trace for it instead (NewDdosTrace).
//
// The list is read only when a mainnet transaction inside the attack window is about to be
// traced, and at most once per run. The first time, a binary copy (shanghai.bin, in the mainnet
// cache folder) is written; later runs read that copy instead, and rebuild it when the CSV is
// newer or carries a different fingerprint. If neither file can be read, tracing a transaction
// inside the window is an error; nothing outside the window ever needs the list.
//
// TB_READ_DDOS (set to anything) turns the skip off: every listed transaction is traced, which
// can take a very long time. The scraper never consults the list (it asks for rpc.AllTraces),
// so it does not need TB_READ_DDOS; it must not set it, because khedra runs the scraper and the
// API server in one process.

const (
	shanghaiCsv   = "shanghai.csv"
	shanghaiBin   = "shanghai.bin"
	shanghaiMagic = "SHNG"
)

var shanghai struct {
	once sync.Once
	keys []uint64 // blockNumber<<32 | transactionIndex, sorted
	err  error
}

// readAttackTraces is true when TB_READ_DDOS asks for the listed transactions to be traced anyway
func readAttackTraces() bool {
	return os.Getenv("TB_READ_DDOS") != ""
}

func shanghaiKey(bn base.Blknum, txid base.Txnum) uint64 {
	return uint64(bn)<<32 | uint64(txid)
}

// IsListedAttack returns true if the transaction is in shanghai.csv and so must not be traced, nor
// its receipt asked for (except a plain send's, see rpc listedPlainSendReceipt, #4189).
// Outside mainnet's attack window, or with TB_READ_DDOS set, it is always false and the list is
// not read.
func IsListedAttack(chain string, bn base.Blknum, txid base.Txnum) (bool, error) {
	if !InDdosRange(chain, bn) || readAttackTraces() {
		return false, nil
	}
	keys, err := shanghaiKeys(chain)
	if err != nil {
		return false, err
	}
	key := shanghaiKey(bn, txid)
	i := sort.Search(len(keys), func(i int) bool { return keys[i] >= key })
	return i < len(keys) && keys[i] == key, nil
}

// BlockHasListedAttack returns true if any transaction in the block is in shanghai.csv. Such a
// block must not be traced in one request, because that would trace the listed ones too.
func BlockHasListedAttack(chain string, bn base.Blknum) (bool, error) {
	if !InDdosRange(chain, bn) || readAttackTraces() {
		return false, nil
	}
	keys, err := shanghaiKeys(chain)
	if err != nil {
		return false, err
	}
	first := shanghaiKey(bn, 0)
	i := sort.Search(len(keys), func(i int) bool { return keys[i] >= first })
	return i < len(keys) && keys[i]>>32 == uint64(bn), nil
}

func shanghaiKeys(chain string) ([]uint64, error) {
	shanghai.once.Do(func() {
		csvPath := filepath.Join(config.MustGetPathToChainConfig(chain), shanghaiCsv)
		binPath := filepath.Join(config.PathToCache(chain), shanghaiBin)
		shanghai.keys, shanghai.err = loadShanghai(csvPath, binPath)
	})
	return shanghai.keys, shanghai.err
}

// loadShanghai reads the binary copy if it is current, and otherwise reads the CSV and writes a
// new binary copy
func loadShanghai(csvPath, binPath string) ([]uint64, error) {
	csvInfo, csvErr := os.Stat(csvPath)
	if binInfo, err := os.Stat(binPath); err == nil {
		if fp, keys, err := readShanghaiBin(binPath); err == nil {
			if csvErr != nil {
				return keys, nil
			}
			if !csvInfo.ModTime().After(binInfo.ModTime()) {
				if csvFp, err := readShanghaiFingerprint(csvPath); err == nil && csvFp == fp {
					return keys, nil
				}
			}
		}
	}

	if csvErr != nil {
		return nil, fmt.Errorf("the list of fall 2016 attack transactions is missing (%s); reinstall to restore it", csvPath)
	}
	fp, keys, err := readShanghaiCsv(csvPath)
	if err != nil {
		return nil, err
	}
	_ = writeShanghaiBin(binPath, fp, keys) // the list works without its binary copy
	return keys, nil
}

// readShanghaiFingerprint reads the fingerprint from the CSV's first line:
// # window=2283416-2718436 addresses=84 fingerprint=308a1b47
func readShanghaiFingerprint(csvPath string) (uint32, error) {
	f, err := os.Open(csvPath)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	line, err := bufio.NewReader(f).ReadString('\n')
	if err != nil {
		return 0, err
	}
	return parseShanghaiFingerprint(line)
}

func parseShanghaiFingerprint(line string) (uint32, error) {
	for _, field := range strings.Fields(strings.TrimPrefix(strings.TrimSpace(line), "#")) {
		if v, ok := strings.CutPrefix(field, "fingerprint="); ok {
			fp, err := strconv.ParseUint(v, 16, 32)
			return uint32(fp), err
		}
	}
	return 0, errors.New("shanghai.csv has no fingerprint on its first line")
}

func readShanghaiCsv(csvPath string) (uint32, []uint64, error) {
	f, err := os.Open(csvPath)
	if err != nil {
		return 0, nil, err
	}
	defer f.Close()

	var fp uint32
	keys := make([]uint64, 0, 150000)
	scanner := bufio.NewScanner(f)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		switch {
		case lineNo == 1:
			if fp, err = parseShanghaiFingerprint(line); err != nil {
				return 0, nil, fmt.Errorf("%s: %w", csvPath, err)
			}
		case line == "" || line[0] < '0' || line[0] > '9':
			continue // the column names, or a blank line
		default:
			bnStr, txStr, ok := strings.Cut(line, ",")
			bn, err1 := strconv.ParseUint(bnStr, 10, 32)
			txid, err2 := strconv.ParseUint(txStr, 10, 32)
			if !ok || err1 != nil || err2 != nil {
				return 0, nil, fmt.Errorf("%s line %d is not blockNumber,transactionIndex: %q", csvPath, lineNo, line)
			}
			keys = append(keys, shanghaiKey(base.Blknum(bn), base.Txnum(txid)))
		}
	}
	if err := scanner.Err(); err != nil {
		return 0, nil, err
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	return fp, keys, nil
}

// The binary copy is "SHNG", the fingerprint and the count (uint32 each), then one uint64 key
// per transaction, sorted, all little-endian.
func writeShanghaiBin(binPath string, fp uint32, keys []uint64) error {
	buf := make([]byte, 12+8*len(keys))
	copy(buf, shanghaiMagic)
	binary.LittleEndian.PutUint32(buf[4:], fp)
	binary.LittleEndian.PutUint32(buf[8:], uint32(len(keys)))
	for i, k := range keys {
		binary.LittleEndian.PutUint64(buf[12+8*i:], k)
	}
	if err := os.MkdirAll(filepath.Dir(binPath), 0755); err != nil {
		return err
	}
	tmp := binPath + ".tmp"
	if err := os.WriteFile(tmp, buf, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, binPath)
}

func readShanghaiBin(binPath string) (uint32, []uint64, error) {
	buf, err := os.ReadFile(binPath)
	if err != nil {
		return 0, nil, err
	}
	if len(buf) < 12 || string(buf[:4]) != shanghaiMagic {
		return 0, nil, errors.New("shanghai.bin is not a binary copy of shanghai.csv")
	}
	fp := binary.LittleEndian.Uint32(buf[4:])
	n := int(binary.LittleEndian.Uint32(buf[8:]))
	if len(buf) != 12+8*n {
		return 0, nil, errors.New("shanghai.bin has the wrong size")
	}
	keys := make([]uint64, n)
	for i := range keys {
		keys[i] = binary.LittleEndian.Uint64(buf[12+8*i:])
	}
	return fp, keys, nil
}
