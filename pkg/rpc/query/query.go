package query

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/config"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/debug"
)

// Params are used during calls to the RPC.
type Params []interface{}

// Payload is used to make calls to the RPC.
type Payload struct {
	Headers map[string]string `json:"headers,omitempty"`
	Method  string            `json:"method"`
	Params  `json:"params"`
}

type rpcResponse[T any] struct {
	ID     json.RawMessage `json:"id"`
	Result T               `json:"result"`
	Error  *RpcError       `json:"error"`
}

// RpcError is the error a node sends back for one call instead of a result (EIP-1474).
type RpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *RpcError) Error() string {
	return fmt.Sprintf("%d: %s", e.Code, e.Message)
}

// evmFailures are the messages geth-family nodes (geth, erigon) send, with code -32000, when the
// call ran and the EVM stopped it: core/vm's errors, plus "execution reverted" (some nodes send
// a revert as -32000, not 3). An old contract with no supportsInterface, for example, answers
// "invalid opcode: INVALID". Each is the contract's own answer for that block: asking again gives
// the same one.
var evmFailures = []string{
	"execution reverted",
	"invalid opcode",
	"invalid jump destination",
	"out of gas",
	"stack underflow",
	"stack limit reached",
	"stack overflow",
	"write protection",
	"return data out of bounds",
	"gas uint64 overflow",
	"max call depth exceeded",
	"insufficient balance for transfer",
	"contract address collision",
	"max code size exceeded",
	"max initcode size exceeded",
	"invalid code: must not begin with 0xef",
	"nonce uint64 overflow",
}

// IsContractFailure says the call ran and the contract failed: a revert (code 3), or an EVM error
// such as an invalid opcode (see evmFailures). Asking again gives the same answer. Any other error
// is the node's: the question wasn't answered (#4240).
func (e *RpcError) IsContractFailure() bool {
	if e.Code == 3 {
		return true
	}
	msg := strings.ToLower(e.Message)
	for _, failure := range evmFailures {
		if strings.Contains(msg, failure) {
			return true
		}
	}
	return false
}

// IsContractFailure says err is a node's answer that the contract failed (see
// RpcError.IsContractFailure).
func IsContractFailure(err error) bool {
	var rpcErr *RpcError
	return errors.As(err, &rpcErr) && rpcErr.IsContractFailure()
}

// ErrNoReply means a batch reply had no answer for one of its requests.
var ErrNoReply = errors.New("the node sent no reply for this request")

// BatchResult is one request's answer in a batch: its result, or the error the node sent for it
// (an *RpcError), or ErrNoReply. Result is nil when Err is set.
type BatchResult[T any] struct {
	Result *T
	Err    error
}

var rpcCounter uint32

type rpcPayload struct {
	Jsonrpc string `json:"jsonrpc"`
	Method  string `json:"method"`
	Params  `json:"params"`
	ID      int `json:"id"`
}

// BatchPayload is a wrapper around Payload type that allows us
// to associate a name (Key) to given request.
type BatchPayload struct {
	Key string
	*Payload
}

// Query returns a single result for given method and params.
func Query[T any](chain string, method string, params Params) (*T, error) {
	url := config.GetChain(chain).GetRpcProvider()
	return QueryUrl[T](url, method, params)
}

// QueryUrl is just like Query, but it does not resolve chain to RPC provider URL
func QueryUrl[T any](url string, method string, params Params) (*T, error) {
	return QueryWithHeaders[T](url, map[string]string{}, method, params)
}

// QueryWithHeaders returns a single result for a given method and params.
func QueryWithHeaders[T any](url string, headers map[string]string, method string, params Params) (*T, error) {
	return queryWithClient[T](&http.Client{}, url, headers, method, params)
}

// QueryWithin is like Query, but gives up with an error if the node has not answered within
// the timeout
func QueryWithin[T any](chain string, method string, params Params, timeout time.Duration) (*T, error) {
	url := config.GetChain(chain).GetRpcProvider()
	return queryWithClient[T](&http.Client{Timeout: timeout}, url, map[string]string{}, method, params)
}

func queryWithClient[T any](client *http.Client, url string, headers map[string]string, method string, params Params) (*T, error) {
	payloadToSend := rpcPayload{
		Jsonrpc: "2.0",
		Method:  method,
		Params:  params,
		ID:      int(uint32(atomic.AddUint32(&rpcCounter, 1))),
	}

	debug.DebugCurl(rpcDebug{url: url, payload: payloadToSend, headers: headers})

	if plBytes, err := json.Marshal(payloadToSend); err != nil {
		return nil, err
	} else {
		body := bytes.NewReader(plBytes)
		if request, err := http.NewRequest("POST", url, body); err != nil {
			return nil, err
		} else {
			request.Header.Set("Content-Type", "application/json")
			for key, value := range headers {
				request.Header.Set(key, value)
			}

			if response, err := client.Do(request); err != nil {
				return nil, err
			} else if response.StatusCode != 200 {
				return nil, fmt.Errorf("%s: %d", response.Status, response.StatusCode)
			} else {
				defer response.Body.Close()

				if theBytes, err := io.ReadAll(response.Body); err != nil {
					return nil, err
				} else {
					var result rpcResponse[T]
					if err = json.Unmarshal(theBytes, &result); err != nil {
						return nil, err
					} else {
						if result.Error != nil {
							return nil, result.Error
						}
						return &result.Result, nil
					}
				}
			}
		}
	}
}

// QueryBatch batches requests to the node. Each request's answer is stored in the map under the
// request's Key: its result, or the error the node sent for that one request. The error returned
// beside the map means the batch as a whole failed (#4240).
func QueryBatch[T any](chain string, batchPayload []BatchPayload) (map[string]*BatchResult[T], error) {
	return QueryBatchWithHeaders[T](chain, map[string]string{}, batchPayload)
}

func QueryBatchWithHeaders[T any](chain string, headers map[string]string, batchPayload []BatchPayload) (map[string]*BatchResult[T], error) {
	keys := make([]string, 0, len(batchPayload))
	payloads := make([]Payload, 0, len(batchPayload))
	for _, bpl := range batchPayload {
		keys = append(keys, bpl.Key)
		payloads = append(payloads, *bpl.Payload)
	}

	url := config.GetChain(chain).GetRpcProvider()
	payloadToSend := make([]rpcPayload, 0, len(payloads))
	ids := make([]int, 0, len(payloads))

	for _, payload := range payloads {
		theLoad := rpcPayload{
			Jsonrpc: "2.0",
			Method:  payload.Method,
			Params:  payload.Params,
			ID:      int(atomic.AddUint32(&rpcCounter, 1)),
		}
		debug.DebugCurl(rpcDebug{
			url:     url,
			payload: theLoad,
			headers: headers,
		})
		payloadToSend = append(payloadToSend, theLoad)
		ids = append(ids, theLoad.ID)
	}

	plBytes, err := json.Marshal(payloadToSend)
	if err != nil {
		return nil, err
	}

	body := bytes.NewReader(plBytes)
	if response, err := http.Post(url, "application/json", body); err != nil {
		return nil, err
	} else {
		defer response.Body.Close()
		if theBytes, err := io.ReadAll(response.Body); err != nil {
			return nil, err
		} else {
			return matchReplies[T](keys, ids, theBytes)
		}
	}
}

// matchReplies pairs a batch reply with its requests by id, as JSON-RPC asks, since a node may
// answer a batch in any order. keys[i] is the name of the request sent with ids[i]. Every key gets
// an entry: its result, the error the node sent for it, or ErrNoReply if the reply left it out
// (some providers drop calls from a large batch). A reply that is one error object instead of a
// list means the whole batch was refused, and that error is returned (#4240).
func matchReplies[T any](keys []string, ids []int, body []byte) (map[string]*BatchResult[T], error) {
	var replies []rpcResponse[T]
	if err := json.Unmarshal(body, &replies); err != nil {
		var single rpcResponse[T]
		if json.Unmarshal(body, &single) == nil && single.Error != nil {
			return nil, single.Error
		}
		return nil, err
	}

	byId := make(map[string]int, len(replies))
	for i := range replies {
		byId[strings.Trim(string(replies[i].ID), `"`)] = i
	}

	results := make(map[string]*BatchResult[T], len(keys))
	for i, key := range keys {
		index, found := byId[strconv.Itoa(ids[i])]
		switch {
		case !found:
			results[key] = &BatchResult[T]{Err: fmt.Errorf("%w (id %d, %s)", ErrNoReply, ids[i], key)}
		case replies[index].Error != nil:
			results[key] = &BatchResult[T]{Err: replies[index].Error}
		default:
			results[key] = &BatchResult[T]{Result: &replies[index].Result}
		}
	}
	return results, nil
}

func init() {
	// We need to increase MaxIdleConnsPerHost, otherwise chifra will keep trying to open too
	// many ports. It can lead to bind errors.
	// The default value is too low, so Go closes ports too fast. In the meantime, chifra tries
	// to get new ones and so it can run out of available ports.
	//
	// We change DefaultTransport as the whole codebase uses it.
	http.DefaultTransport.(*http.Transport).MaxIdleConnsPerHost = runtime.GOMAXPROCS(0) * 4
}

type rpcDebug struct {
	payload rpcPayload
	url     string
	headers map[string]string
}

func (c rpcDebug) Url() string {
	return c.url
}

func (c rpcDebug) Body() string {
	return `curl -X POST [{headers}] --data '[{payload}]' [{url}]`
}

func (c rpcDebug) Headers() string {
	ret := `-H "Content-Type: application/json"`
	for key, value := range c.headers {
		ret += fmt.Sprintf(` -H "%s: %s"`, key, value)
	}
	return ret
}

func (c rpcDebug) Method() string {
	return c.payload.Method
}

func (c rpcDebug) Payload() string {
	bytes, _ := json.MarshalIndent(c.payload, "", "")
	payloadStr := strings.ReplaceAll(string(bytes), "\n", " ")
	return payloadStr
}
