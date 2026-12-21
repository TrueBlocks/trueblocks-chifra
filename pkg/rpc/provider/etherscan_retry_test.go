package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/pacer"
)

const rateLimited = `{"status":"0","message":"NOTOK","result":"Max rate limit reached"}`
const onePage = `{"status":"1","message":"OK","result":[{"blockNumber":"7","transactionIndex":"1"}]}`

func retryProvider(t *testing.T, url string) (*EtherscanProvider, Paginator) {
	t.Helper()
	saved := etherscanFirstWait
	etherscanFirstWait = time.Millisecond
	t.Cleanup(func() { etherscanFirstWait = saved })

	p := &EtherscanProvider{perPage: 3, baseUrl: url, pacer: pacer.New(1000)}
	p.convertSlurpType = mockConvertSlurpType(t)
	return p, NewPageNumberPaginator(1, 1, 3)
}

var retryAddr = base.HexToAddress("0xf503017d7baf7fbc0fff7492b751025c6a78179b")

// A rate limit that outlasts every try is an error, never an empty last page.
func TestEtherscanFetch_RateLimitIsAnError(t *testing.T) {
	var calls atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte(rateLimited))
	}))
	defer ts.Close()

	p, pg := retryProvider(t, ts.URL)
	data, _, err := p.fetchData(context.TODO(), retryAddr, pg, "int")
	if err == nil {
		t.Fatalf("want an error, got %d items and no error", len(data))
	}
	if n := calls.Load(); n != etherscanMaxAttempts {
		t.Fatalf("want %d tries, got %d", etherscanMaxAttempts, n)
	}
}

// A rate limit that clears up in time gives the page as if nothing happened.
func TestEtherscanFetch_RateLimitThenAnswer(t *testing.T) {
	var calls atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) < 3 {
			_, _ = w.Write([]byte(rateLimited))
			return
		}
		_, _ = w.Write([]byte(onePage))
	}))
	defer ts.Close()

	p, pg := retryProvider(t, ts.URL)
	data, _, err := p.fetchData(context.TODO(), retryAddr, pg, "int")
	if err != nil {
		t.Fatal(err)
	}
	if len(data) != 1 || data[0].Appearance.BlockNumber != 7 {
		t.Fatalf("want block 7, got %+v", data)
	}
	// The complaint slowed the pacer down.
	if got := p.pacer.Pace(); got >= 1000 {
		t.Fatalf("pace %v, want below 1000 after a rate limit", got)
	}
}

// Web status 429 (too many requests) counts as a rate limit too.
func TestEtherscanFetch_TooManyRequestsSlowsDown(t *testing.T) {
	var calls atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) < 2 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write([]byte(onePage))
	}))
	defer ts.Close()

	p, pg := retryProvider(t, ts.URL)
	if _, _, err := p.fetchData(context.TODO(), retryAddr, pg, "int"); err != nil {
		t.Fatal(err)
	}
	if got := p.pacer.Pace(); got >= 1000 {
		t.Fatalf("pace %v, want below 1000 after a 429", got)
	}
}

// No connection at all is an error, not a crash.
func TestEtherscanFetch_NoConnectionIsAnError(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := ts.URL
	ts.Close()

	p, pg := retryProvider(t, url)
	if _, _, err := p.fetchData(context.TODO(), retryAddr, pg, "int"); err == nil {
		t.Fatal("want an error")
	}
}

// "No transactions found" is a good answer: an empty last page, asked for once.
func TestEtherscanFetch_NoTransactions(t *testing.T) {
	var calls atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte(`{"status":"0","message":"No transactions found","result":[]}`))
	}))
	defer ts.Close()

	p, pg := retryProvider(t, ts.URL)
	data, _, err := p.fetchData(context.TODO(), retryAddr, pg, "int")
	if err != nil || len(data) != 0 || !pg.Done() || calls.Load() != 1 {
		t.Fatalf("got %d items, err %v, done %v, %d calls", len(data), err, pg.Done(), calls.Load())
	}
}
