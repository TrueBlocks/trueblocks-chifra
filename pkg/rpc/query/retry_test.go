package query

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// fastRetries makes the retry waits short for one test (#4215).
func fastRetries(t *testing.T) {
	t.Helper()
	saved := retryWaits
	retryWaits = []time.Duration{time.Millisecond, time.Millisecond, time.Millisecond}
	t.Cleanup(func() { retryWaits = saved })
}

// node is a made-up node: fail decides, for each request (counted from 1), whether to drop the
// connection or answer an HTTP status; otherwise it answers reply.
func node(t *testing.T, fail func(n int32, w http.ResponseWriter) bool, reply string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var count atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := count.Add(1)
		_, _ = io.ReadAll(r.Body) // every try must send the whole request body
		if fail(n, w) {
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, reply)
	}))
	t.Cleanup(server.Close)
	return server, &count
}

// drop closes the connection without an answer, as a node does when it resets it.
func drop(t *testing.T, w http.ResponseWriter) {
	conn, _, err := w.(http.Hijacker).Hijack()
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.Close()
}

const answer = `{"jsonrpc":"2.0","id":1,"result":"0x10"}`

func TestRetryDroppedConnection(t *testing.T) {
	fastRetries(t)
	server, count := node(t, func(n int32, w http.ResponseWriter) bool {
		if n == 1 {
			drop(t, w)
			return true
		}
		return false
	}, answer)
	got, err := QueryUrl[string](server.URL, "eth_blockNumber", Params{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if *got != "0x10" || count.Load() != 2 {
		t.Errorf("got %s after %d requests, want 0x10 after 2", *got, count.Load())
	}
}

// A request that hangs is given up at the timeout and asked again (#4215).
func TestRetryHungRequest(t *testing.T) {
	fastRetries(t)
	saved := NodeClient
	NodeClient = &http.Client{Timeout: 100 * time.Millisecond}
	t.Cleanup(func() { NodeClient = saved })
	release := make(chan struct{})
	server, count := node(t, func(n int32, w http.ResponseWriter) bool {
		if n == 1 {
			<-release // hangs until the test ends
			return true
		}
		return false
	}, answer)
	// registered after node's, so it runs first: the server's Close waits for the hung handler
	t.Cleanup(func() { close(release) })
	got, err := QueryUrl[string](server.URL, "eth_blockNumber", Params{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if *got != "0x10" || count.Load() != 2 {
		t.Errorf("got %s after %d requests, want 0x10 after 2", *got, count.Load())
	}
}

func TestRetryServerBusy(t *testing.T) {
	fastRetries(t)
	server, count := node(t, func(n int32, w http.ResponseWriter) bool {
		switch n {
		case 1:
			w.WriteHeader(http.StatusTooManyRequests)
			return true
		case 2:
			w.WriteHeader(http.StatusBadGateway)
			return true
		}
		return false
	}, answer)
	got, err := QueryUrl[string](server.URL, "eth_blockNumber", Params{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if *got != "0x10" || count.Load() != 3 {
		t.Errorf("got %s after %d requests, want 0x10 after 3", *got, count.Load())
	}
}

func TestRetryGivesUp(t *testing.T) {
	fastRetries(t)
	server, count := node(t, func(n int32, w http.ResponseWriter) bool {
		w.WriteHeader(http.StatusServiceUnavailable)
		return true
	}, answer)
	_, err := QueryUrl[string](server.URL, "eth_blockNumber", Params{})
	if !errors.Is(err, ErrNodeFailed) || !NodeFailed(err) {
		t.Errorf("err = %v, want ErrNodeFailed", err)
	}
	if count.Load() != 4 {
		t.Errorf("%d requests, want 4 (one and three retries)", count.Load())
	}
}

// The node's own answer is never asked again: it would give the same one.
func TestNoRetryOnNodeError(t *testing.T) {
	fastRetries(t)
	server, count := node(t, func(n int32, w http.ResponseWriter) bool { return false },
		`{"jsonrpc":"2.0","id":1,"error":{"code":-32000,"message":"header not found"}}`)
	_, err := QueryUrl[string](server.URL, "eth_getBalance", Params{})
	var rpcErr *RpcError
	if !errors.As(err, &rpcErr) || NodeFailed(err) {
		t.Errorf("err = %v, want the node's RpcError, not a node failure", err)
	}
	if count.Load() != 1 {
		t.Errorf("%d requests, want 1", count.Load())
	}
}

// Another HTTP error is the node's failure, but is not retried: it won't mend by waiting.
func TestNoRetryOnClientError(t *testing.T) {
	fastRetries(t)
	server, count := node(t, func(n int32, w http.ResponseWriter) bool {
		w.WriteHeader(http.StatusUnauthorized)
		return true
	}, answer)
	_, err := QueryUrl[string](server.URL, "eth_blockNumber", Params{})
	if !NodeFailed(err) {
		t.Errorf("err = %v, want a node failure", err)
	}
	if count.Load() != 1 {
		t.Errorf("%d requests, want 1", count.Load())
	}
}

// A node that is off (nothing listening) fails at once, as before the retries.
func TestNoRetryWhenRefused(t *testing.T) {
	fastRetries(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := server.URL
	server.Close()
	retryWaits = []time.Duration{time.Hour} // a retry would hang the test
	_, err := QueryUrl[string](url, "eth_blockNumber", Params{})
	if !NodeFailed(err) {
		t.Errorf("err = %v, want a node failure", err)
	}
}

// A request sent once (QueryWithin's) gives its error as it is.
func TestNoRetryWhenAskedNot(t *testing.T) {
	fastRetries(t)
	var count atomic.Int32
	_, err := post("test", false, false, func() (*http.Response, error) {
		count.Add(1)
		return nil, io.ErrUnexpectedEOF
	})
	if !errors.Is(err, io.ErrUnexpectedEOF) || NodeFailed(err) || count.Load() != 1 {
		t.Errorf("err = %v after %d tries, want the plain error after 1", err, count.Load())
	}
}
