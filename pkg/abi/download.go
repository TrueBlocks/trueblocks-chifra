package abi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/config"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/debug"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/pacer"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/utils"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/walk"
)

var perfTiming bool

func init() {
	perfTiming = os.Getenv("TB_TIMER_ON") == "true"
}

// DO NOT CHANGE THIS VALUE. It is used to cache the error response from Etherscan.
// It's length is 42 bytes and is used to test for this case

var AbiNotFound = `[{"name":"AbiNotFound","type":"function"}]`

// downloadAbi downloads the ABI for the given address and saves it to the cache.
// TODO: This function should be easy to replace with "ABI providers" (different services like
// Sourcify or custom ones configured by the user)
func (abiMap *SelectorSyncMap) downloadAbi(conn *rpc.Connection, address base.Address) error {
	if address.IsZero() {
		return errors.New("address is 0x0 in downloadAbi")
	}

	// C++ code used do check if the address is contract in 2 places: here and in handle_addresses. We
	// check only in handle_addresses.

	// Tests that use the fixed set of ABI files never download. A contract missing from that set
	// is treated exactly as if the provider had no ABI for it.
	if _, ok := walk.TestAbisFolder(conn.Chain); ok {
		return abiMap.markAbiNotFound(conn, address)
	}

	key := config.GetKey("etherscan").ApiKey
	if key == "" {
		return errors.New("cannot read Etherscan API key")
	}
	url := fmt.Sprintf(
		"https://api.etherscan.io/v2/api?chainid=1&module=contract&action=getabi&address=%s&apikey=%s",
		address.Hex(),
		key,
	)

	debug.DebugCurlStr(url)
	abiText, notVerified, err := fetchEtherscanAbi(context.Background(), pacer.Etherscan(), url)
	if err != nil {
		return fmt.Errorf("no ABI for %s this run: %w", address.Hex(), err)
	}
	if notVerified {
		// Save a "no ABI" note so we don't keep asking Etherscan for the same address. The user
		// may later remove the notes with chifra abis --decache.
		if !perfTiming && !base.IsTestMode() && !utils.IsFuzzing() {
			logger.Warn("provider responded with:", address.Hex(), "Contract source code not verified", ss)
		}
		return abiMap.markAbiNotFound(conn, address)
	}

	reader := strings.NewReader(abiText)
	_ = parseAbiIntoMap(reader, abiMap)
	if _, err = reader.Seek(0, io.SeekStart); err != nil {
		return err
	}

	// Write the body to file using native caching
	if err = insertAbiNative(conn, address, reader); err != nil {
		return err
	}

	return nil
}

// A rate-limited ABI download is tried up to abiMaxAttempts times, waiting abiFirstWait before
// the second try and twice as long before each try after that (0.5, 1 and 2 seconds).
const abiMaxAttempts = 4

var abiFirstWait = 500 * time.Millisecond

// fetchEtherscanAbi asks Etherscan for one contract's ABI. Every try waits on the pacer that all
// Etherscan calls in the program share. A rate limit slows that pacer down and is tried again;
// any other failure is returned at once. Either way a failure saves nothing.
func fetchEtherscanAbi(ctx context.Context, pace *pacer.Pacer, url string) (abiText string, notVerified bool, err error) {
	wait := abiFirstWait
	for attempt := 1; ; attempt++ {
		if err = pace.Wait(ctx); err != nil {
			return "", false, err
		}
		abiText, notVerified, err = askEtherscanOnce(url)
		if err == nil || !errors.Is(err, pacer.ErrRateLimited) {
			return abiText, notVerified, err
		}
		pace.Complained()
		if attempt == abiMaxAttempts {
			return "", false, fmt.Errorf("still rate limited after %d tries: %w", attempt, err)
		}
		select {
		case <-ctx.Done():
			return "", false, ctx.Err()
		case <-time.After(wait):
		}
		wait *= 2
	}
}

// askEtherscanOnce makes one getabi request and reads the answer.
func askEtherscanOnce(url string) (abiText string, notVerified bool, err error) {
	resp, err := http.Get(url)
	if err != nil {
		return "", false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusTooManyRequests {
		return "", false, fmt.Errorf("etherscan API error: %s: %w", resp.Status, pacer.ErrRateLimited)
	}
	if resp.StatusCode != http.StatusOK {
		return "", false, fmt.Errorf("etherscan API error: %s", resp.Status)
	}

	data := map[string]string{}
	if err = json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return "", false, err
	}
	return readEtherscanAnswer(data)
}

// readEtherscanAnswer reads Etherscan's getabi answer. It returns the ABI text, or notVerified
// when Etherscan says the contract's source is not verified. Etherscan answers NOTOK both for an
// unverified contract and for a failure such as a rate limit; only the first earns a "no ABI"
// note. Any other NOTOK is an error, so nothing is saved and the contract is asked about again
// on the next run.
func readEtherscanAnswer(data map[string]string) (abiText string, notVerified bool, err error) {
	if data["message"] != "NOTOK" {
		return data["result"], false, nil
	}
	if strings.Contains(strings.ToLower(data["result"]), "not verified") {
		return "", true, nil
	}
	if pacer.IsEtherscanRateLimit(data["result"]) {
		return "", false, fmt.Errorf("etherscan answered: %s: %w", data["result"], pacer.ErrRateLimited)
	}
	return "", false, fmt.Errorf("etherscan answered: %s", data["result"])
}

// markAbiNotFound records that no ABI exists for the address, so it is not asked for again.
func (abiMap *SelectorSyncMap) markAbiNotFound(conn *rpc.Connection, address base.Address) error {
	reader := strings.NewReader(AbiNotFound)
	_ = parseAbiIntoMap(reader, abiMap)
	if _, err := reader.Seek(0, io.SeekStart); err != nil {
		return err
	}
	return insertAbiNative(conn, address, reader)
}

var ss = strings.Repeat(" ", 40)
