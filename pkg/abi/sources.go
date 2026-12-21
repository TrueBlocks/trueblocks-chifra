package abi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/config"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/debug"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/pacer"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/version"
)

// An abiSource is one place to download a contract's ABI from. Each source supplies only what
// differs: how to ask once and read the reply. The pacing, retrying, order and what to save are
// shared (askSource, findAbi, downloadAbi).
type abiSource struct {
	name string
	pace *pacer.Pacer
	// once asks one time. It returns the ABI text, or notFound for a real "not verified / not
	// found", or an error for anything else (a rate limit, a timeout, a bad key).
	once func(chainId string, address base.Address) (abiText string, notFound bool, err error)
}

// mainnetChainId is where a contract not found on another chain is looked for next: many
// contracts are deployed identically at the same address on many chains.
const mainnetChainId = "1"

// abiRequestTimeout bounds every request. A request that runs longer is a failure.
const abiRequestTimeout = 20 * time.Second

var abiClient = &http.Client{Timeout: abiRequestTimeout}

var sourcifyBaseUrl = "https://sourcify.dev/server"
var etherscanAbiBaseUrl = "https://api.etherscan.io/v2/api"

// abiSources returns the sources in their fixed order: Sourcify, then Etherscan if there is a key.
func abiSources() []abiSource {
	sources := []abiSource{sourcifySource()}
	if key := config.GetKey("etherscan").ApiKey; key != "" {
		sources = append(sources, etherscanSource(key))
	}
	return sources
}

// findAbi asks the sources, in order, about the address on chainId. It stops at the first that
// has the ABI. Only if every source gives a real "not found" there, and chainId is not mainnet,
// are they asked again on mainnet. If any source fails, nothing is concluded: the error is
// returned (unless a later source has the ABI), and mainnet is not asked.
func findAbi(ctx context.Context, sources []abiSource, chainId string, address base.Address) (abiText string, found bool, err error) {
	chains := []string{chainId}
	if chainId != mainnetChainId {
		chains = append(chains, mainnetChainId)
	}
	for _, chain := range chains {
		var failed error
		for _, s := range sources {
			text, notFound, err := askSource(ctx, s, chain, address)
			if err != nil {
				failed = errors.Join(failed, fmt.Errorf("%s: %w", s.name, err))
				continue
			}
			if !notFound {
				return text, true, nil
			}
		}
		if failed != nil {
			return "", false, failed
		}
	}
	return "", false, nil
}

// A rate-limited request is tried up to abiMaxAttempts times, waiting abiFirstWait before the
// second try and twice as long before each try after that (0.5, 1 and 2 seconds), or longer if
// the service says how long (Retry-After), up to abiMaxWait.
const abiMaxAttempts = 4

var abiFirstWait = 500 * time.Millisecond

const abiMaxWait = 30 * time.Second

// askSource asks one source, waiting on its pacer before every try. A rate limit slows the
// pacer down and is tried again; any other answer or failure is returned at once.
func askSource(ctx context.Context, s abiSource, chainId string, address base.Address) (abiText string, notFound bool, err error) {
	wait := abiFirstWait
	for attempt := 1; ; attempt++ {
		if err = s.pace.Wait(ctx); err != nil {
			return "", false, err
		}
		abiText, notFound, err = s.once(chainId, address)
		if err == nil || !errors.Is(err, pacer.ErrRateLimited) {
			return abiText, notFound, err
		}
		s.pace.Complained()
		if attempt == abiMaxAttempts {
			return "", false, fmt.Errorf("still rate limited after %d tries: %w", attempt, err)
		}
		pause := wait
		var rl *pacer.RateLimitError
		if errors.As(err, &rl) && rl.RetryAfter > pause {
			pause = min(rl.RetryAfter, abiMaxWait)
		}
		select {
		case <-ctx.Done():
			return "", false, ctx.Err()
		case <-time.After(pause):
		}
		wait *= 2
	}
}

// abiGet makes one GET request with chifra's client name.
func abiGet(url string) (*http.Response, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", version.UserAgent())
	return abiClient.Do(req)
}

// retryAfter reads a Retry-After header given in seconds.
func retryAfter(resp *http.Response) time.Duration {
	if secs, err := strconv.Atoi(strings.TrimSpace(resp.Header.Get("Retry-After"))); err == nil && secs > 0 {
		return time.Duration(secs) * time.Second
	}
	return 0
}

// ---------------------------------------------------------------------------------------------
// Sourcify: GET {base}/v2/contract/{chainId}/{address}?fields=abi. 200 has the ABI in "abi"
// (whatever the match grade); 404 is not verified; 400 "unsupported_chain" means Sourcify does
// not know the chain, so it cannot have the contract there; 429 is too many requests.

func sourcifySource() abiSource {
	return abiSource{name: sourceSourcify, pace: pacer.Sourcify(), once: askSourcifyOnce}
}

func askSourcifyOnce(chainId string, address base.Address) (abiText string, notFound bool, err error) {
	url := fmt.Sprintf("%s/v2/contract/%s/%s?fields=abi", sourcifyBaseUrl, chainId, address.Hex())
	debug.DebugCurlStr(url)
	resp, err := abiGet(url)
	if err != nil {
		return "", false, err
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
		var body struct {
			Abi json.RawMessage `json:"abi"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			return "", false, fmt.Errorf("could not read sourcify's answer: %w", err)
		}
		if len(body.Abi) == 0 || string(body.Abi) == "null" {
			return "", false, errors.New("sourcify's answer has no ABI")
		}
		return string(body.Abi), false, nil
	case http.StatusNotFound:
		return "", true, nil
	case http.StatusTooManyRequests:
		return "", false, &pacer.RateLimitError{Msg: "sourcify: " + resp.Status, RetryAfter: retryAfter(resp)}
	case http.StatusBadRequest:
		var body struct {
			CustomCode string `json:"customCode"`
			Message    string `json:"message"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&body)
		if body.CustomCode == "unsupported_chain" {
			return "", true, nil
		}
		return "", false, fmt.Errorf("sourcify answered: %s %s", body.CustomCode, body.Message)
	default:
		return "", false, fmt.Errorf("sourcify API error: %s", resp.Status)
	}
}

// ---------------------------------------------------------------------------------------------
// Etherscan: getabi. It answers 200 even for errors, with message NOTOK and the reason as text.

func etherscanSource(key string) abiSource {
	return abiSource{
		name: sourceEtherscan,
		pace: pacer.Etherscan(),
		once: func(chainId string, address base.Address) (string, bool, error) {
			return askEtherscanOnce(chainId, address, key)
		},
	}
}

func askEtherscanOnce(chainId string, address base.Address, key string) (abiText string, notFound bool, err error) {
	url := fmt.Sprintf("%s?chainid=%s&module=contract&action=getabi&address=%s&apikey=%s", etherscanAbiBaseUrl, chainId, address.Hex(), key)
	debug.DebugCurlStr(url)
	resp, err := abiGet(url)
	if err != nil {
		return "", false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusTooManyRequests {
		return "", false, &pacer.RateLimitError{Msg: "etherscan: " + resp.Status, RetryAfter: retryAfter(resp)}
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

// readEtherscanAnswer reads Etherscan's getabi answer. It returns the ABI text, or notFound when
// Etherscan says the contract's source is not verified, or that it does not serve the chain.
// Etherscan answers NOTOK both for those and for failures such as a rate limit; only the first
// earn a "no ABI" note. Any other NOTOK is an error, so nothing is saved and the contract is
// asked about again on the next run.
func readEtherscanAnswer(data map[string]string) (abiText string, notFound bool, err error) {
	if data["message"] != "NOTOK" {
		return data["result"], false, nil
	}
	text := strings.ToLower(data["result"])
	if strings.Contains(text, "not verified") || strings.Contains(text, "unsupported chainid") {
		return "", true, nil
	}
	if pacer.IsEtherscanRateLimit(data["result"]) {
		return "", false, fmt.Errorf("etherscan answered: %s: %w", data["result"], pacer.ErrRateLimited)
	}
	return "", false, fmt.Errorf("etherscan answered: %s", data["result"])
}
