package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/config"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/debug"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/pacer"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/rpc"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/version"
)

const etherscanFirstPage = 1
const etherscanMaxPerPage = 3000

// A failed page is tried up to etherscanMaxAttempts times, waiting etherscanFirstWait before the
// second try and twice as long before each try after that (0.5, 1 and 2 seconds).
const etherscanMaxAttempts = 4

var etherscanFirstWait = 500 * time.Millisecond

var etherscanBaseUrl = "https://api.etherscan.io/v2"

type EtherscanProvider struct {
	printProgress bool
	perPage       int
	baseUrl       string
	conn          *rpc.Connection
	pacer         *pacer.Pacer
	// TODO: BOGUS - clean raw
	convertSlurpType func(address string, requestType string, trans *types.Slurp) (types.Slurp, error)
	apiKey           string
}

func NewEtherscanProvider(conn *rpc.Connection) (p *EtherscanProvider, err error) {
	apiKey := config.GetKey("etherscan").ApiKey
	if apiKey == "" {
		err = errors.New("missing Etherscan API key")
		return
	}

	p = &EtherscanProvider{
		conn:    conn,
		perPage: etherscanMaxPerPage,
		baseUrl: etherscanBaseUrl,
		apiKey:  apiKey,
	}
	p.printProgress = true
	p.pacer = pacer.Etherscan()
	p.convertSlurpType = p.defaultConvertSlurpType

	return
}

func (p *EtherscanProvider) PrintProgress() bool {
	return p.printProgress
}

func (p *EtherscanProvider) SetPrintProgress(print bool) {
	p.printProgress = print
}

func (p *EtherscanProvider) NewPaginator(query *Query) Paginator {
	pageNumber := query.StartPage
	if pageNumber == 0 {
		pageNumber = etherscanFirstPage
	}
	perPageValue := query.PerPage
	if perPageValue == 0 {
		perPageValue = etherscanMaxPerPage
	}
	return NewPageNumberPaginator(pageNumber, pageNumber, int(perPageValue))
}

func (p *EtherscanProvider) TransactionsByAddress(ctx context.Context, query *Query, errorChan chan error) (txChan chan types.Slurp) {
	txChan = make(chan types.Slurp, providerChannelBufferSize)

	slurpedChan := fetchAndFilterData(ctx, p, query, errorChan, p.fetchData)
	go func() {
		defer close(txChan)
		for {
			select {
			case <-ctx.Done():
				return
			case item, ok := <-slurpedChan:
				if !ok {
					return
				}
				txChan <- *item.Transaction
			}
		}
	}()

	return
}

func (p *EtherscanProvider) Appearances(ctx context.Context, query *Query, errorChan chan error) (appChan chan types.Appearance) {
	appChan = make(chan types.Appearance, providerChannelBufferSize)

	slurpedChan := fetchAndFilterData(ctx, p, query, errorChan, p.fetchData)
	go func() {
		defer close(appChan)
		for {
			select {
			case <-ctx.Done():
				return
			case item, ok := <-slurpedChan:
				if !ok {
					return
				}
				appChan <- *item.Appearance
			}
		}
	}()

	return
}

func (p *EtherscanProvider) Count(ctx context.Context, query *Query, errorChan chan error) (monitorChan chan types.Monitor) {
	slurpedChan := fetchAndFilterData(ctx, p, query, errorChan, p.fetchData)
	return countSlurped(ctx, query, slurpedChan)
}

type etherscanResponseBody struct {
	Message string        `json:"message"`
	Result  []types.Slurp `json:"result"`
	Status  string        `json:"status"`
}

func (p *EtherscanProvider) fetchData(ctx context.Context, address base.Address, paginator Paginator, requestType string) (data []SlurpedPageItem, count int, err error) {
	url, err := p.url(address.String(), paginator, requestType)
	if err != nil {
		return []SlurpedPageItem{}, 0, err
	}

	debug.DebugCurlStr(url)
	var results []types.Slurp
	wait := etherscanFirstWait
	for attempt := 1; ; attempt++ {
		// Every try, retries included, waits on the pacer every Etherscan call in the program shares.
		if err = p.pacer.Wait(ctx); err != nil {
			return nil, 0, err
		}
		if results, err = p.fetchPage(url); err == nil {
			break
		}
		if errors.Is(err, pacer.ErrRateLimited) {
			p.pacer.Complained()
		}
		// Never report a failed page as an empty one: that silently shortens the list.
		if attempt == etherscanMaxAttempts {
			return nil, 0, fmt.Errorf("etherscan gave no answer after %d tries: %w", attempt, err)
		}
		select {
		case <-ctx.Done():
			return nil, 0, ctx.Err()
		case <-time.After(wait):
		}
		wait *= 2
	}

	ret := make([]SlurpedPageItem, 0, len(results))
	for _, trans := range results {
		transaction, err := p.convert(address.String(), requestType, &trans)
		if err != nil {
			return nil, 0, err
		}
		ret = append(ret, SlurpedPageItem{
			Appearance: &types.Appearance{
				Address:          address,
				BlockNumber:      uint32(transaction.BlockNumber),
				TransactionIndex: uint32(transaction.TransactionIndex),
			},
			Transaction: &transaction,
		})
	}
	paginator.SetDone(len(ret) < paginator.PerPage())
	return ret, len(ret), nil
}

// fetchPage asks Etherscan for one page once. Any failure is an error: no connection, a status
// other than 200, an answer it cannot read, or NOTOK (a rate limit, a bad key, a timeout on
// Etherscan's side). An empty list ("No transactions found") is a good answer.
func (p *EtherscanProvider) fetchPage(url string) ([]types.Slurp, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", version.UserAgent())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, fmt.Errorf("etherscan API error: %s: %w", resp.Status, pacer.ErrRateLimited)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("etherscan API error: %s", resp.Status)
	}

	var body struct {
		Message string          `json:"message"`
		Result  json.RawMessage `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("could not read etherscan's answer: %w", err)
	}
	if body.Message == "NOTOK" {
		var text string
		_ = json.Unmarshal(body.Result, &text)
		if pacer.IsEtherscanRateLimit(text) {
			return nil, fmt.Errorf("etherscan answered: %s: %w", text, pacer.ErrRateLimited)
		}
		return nil, fmt.Errorf("etherscan answered: %s", text)
	}

	var results []types.Slurp
	if len(body.Result) > 0 && string(body.Result) != "null" {
		if err := json.Unmarshal(body.Result, &results); err != nil {
			return nil, fmt.Errorf("could not read etherscan's answer: %w", err)
		}
	}
	return results, nil
}

// convert translate Slurp to Slurp. By default it uses `defaultConvertSlurpType`, but this can be changed, e.g. in tests
func (p *EtherscanProvider) convert(address string, requestType string, trans *types.Slurp) (types.Slurp, error) {
	return p.convertSlurpType(address, requestType, trans)
}

func (p *EtherscanProvider) defaultConvertSlurpType(address string, requestType string, trans *types.Slurp) (types.Slurp, error) {
	s := types.Slurp{
		Hash:             trans.Hash,
		BlockHash:        trans.BlockHash,
		BlockNumber:      trans.BlockNumber,
		TransactionIndex: trans.TransactionIndex,
		Timestamp:        trans.Timestamp,
		From:             trans.From,
		To:               trans.To,
		Gas:              trans.Gas,
		GasPrice:         trans.GasPrice,
		GasUsed:          trans.GasUsed,
		Input:            trans.Input,
		Value:            trans.Value,
		ContractAddress:  trans.ContractAddress,
		HasToken:         requestType == "nfts" || requestType == "token" || requestType == "1155",
	}
	// s.IsError = trans.TxReceiptStatus == "0"

	switch requestType {
	case "int":
		// We use a weird marker here since Etherscan doesn't send the transaction id for internal txs and we don't
		// want to make another RPC call. We tried (see commented code), but EtherScan balks with a weird message
		app, _ := p.conn.GetTransactionAppByHash(s.Hash.Hex())
		s.TransactionIndex = base.Txnum(app.TransactionIndex)
	case "miner":
		s.BlockHash = base.HexToHash("0xdeadbeef")
		s.TransactionIndex = types.BlockReward
		s.From = base.BlockRewardSender
		// TODO: This is only correct for Eth mainnet
		s.Value.SetString("5000000000000000000", 0)
		s.To = base.HexToAddress(address)
	case "uncles":
		s.BlockHash = base.HexToHash("0xdeadbeef")
		s.TransactionIndex = types.UncleReward
		s.From = base.UncleRewardSender
		// TODO: This is only correct for Eth mainnet
		s.Value.SetString("3750000000000000000", 0)
		s.To = base.HexToAddress(address)
	case "withdrawals":
		s.BlockHash = base.HexToHash("0xdeadbeef")
		s.TransactionIndex = types.WithdrawalAmt
		s.From = base.WithdrawalSender
		s.ValidatorIndex = trans.ValidatorIndex
		s.WithdrawalIndex = trans.WithdrawalIndex
		s.Value = trans.Amount
		s.To = base.HexToAddress(address)
	}
	return s, nil
}

func (p *EtherscanProvider) url(value string, paginator Paginator, requestType string) (string, error) {
	var actions = map[string]string{
		"ext":         "txlist",
		"int":         "txlistinternal",
		"token":       "tokentx",
		"nfts":        "tokennfttx",
		"1155":        "token1155tx",
		"miner":       "getminedblocks&blocktype=blocks",
		"uncles":      "getminedblocks&blocktype=uncles",
		"byHash":      "eth_getTransactionByHash",
		"withdrawals": "txsBeaconWithdrawal&startblock=0&endblock=999999999",
	}

	if actions[requestType] == "" {
		return "", fmt.Errorf("cannot find Etherscan action %s", requestType)
	}

	module := "account"
	tt := "address"
	if requestType == "byHash" {
		module = "proxy"
		tt = "txhash"
	}

	const str = "[{BASE_URL}]/api?chainid=1&module=[{MODULE}]&sort=asc&action=[{ACTION}]&[{TT}]=[{VALUE}]&page=[{PAGE}]&offset=[{PER_PAGE}]"
	ret := strings.ReplaceAll(str, "[{BASE_URL}]", p.baseUrl)
	ret = strings.ReplaceAll(ret, "[{MODULE}]", module)
	ret = strings.ReplaceAll(ret, "[{TT}]", tt)
	ret = strings.ReplaceAll(ret, "[{ACTION}]", actions[requestType])
	ret = strings.ReplaceAll(ret, "[{VALUE}]", value)
	ret = strings.ReplaceAll(ret, "[{PAGE}]", fmt.Sprintf("%d", paginator.Page()))
	ret = strings.ReplaceAll(ret, "[{PER_PAGE}]", fmt.Sprintf("%d", paginator.PerPage()))
	ret = ret + "&apikey=" + p.apiKey

	return ret, nil
}
