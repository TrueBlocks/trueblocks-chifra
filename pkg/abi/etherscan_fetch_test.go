package abi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/pacer"
)

const abiRateLimited = `{"status":"0","message":"NOTOK","result":"Max rate limit reached"}`
const abiNotVerified = `{"status":"0","message":"NOTOK","result":"Contract source code not verified"}`
const abiFound = `{"status":"1","message":"OK","result":"[{\"type\":\"function\",\"name\":\"f\"}]"}`

// answers serves the given replies in order, repeating the last, and counts the calls.
func answers(t *testing.T, replies ...string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := int(calls.Add(1))
		if n > len(replies) {
			n = len(replies)
		}
		if replies[n-1] == "429" {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write([]byte(replies[n-1]))
	}))
	t.Cleanup(ts.Close)
	saved := abiFirstWait
	abiFirstWait = time.Millisecond
	t.Cleanup(func() { abiFirstWait = saved })
	return ts, &calls
}

// A short rate limit is waited out: the ABI arrives and the pacer has slowed down.
func TestFetchEtherscanAbi_RateLimitThenAnswer(t *testing.T) {
	ts, calls := answers(t, abiRateLimited, "429", abiFound)
	pace := pacer.New(1000)
	abiText, notVerified, err := fetchEtherscanAbi(context.TODO(), pace, ts.URL)
	if err != nil || notVerified || abiText != `[{"type":"function","name":"f"}]` {
		t.Fatalf("got (%q, %v, %v)", abiText, notVerified, err)
	}
	if calls.Load() != 3 {
		t.Fatalf("want 3 calls, got %d", calls.Load())
	}
	if pace.Pace() >= 1000 {
		t.Fatalf("pace %v, want below 1000", pace.Pace())
	}
}

// A lasting rate limit is an error after every try: never a "no ABI" answer.
func TestFetchEtherscanAbi_LastingRateLimit(t *testing.T) {
	ts, calls := answers(t, abiRateLimited)
	_, notVerified, err := fetchEtherscanAbi(context.TODO(), pacer.New(1000), ts.URL)
	if err == nil || notVerified || !errors.Is(err, pacer.ErrRateLimited) {
		t.Fatalf("got notVerified %v, err %v", notVerified, err)
	}
	if calls.Load() != abiMaxAttempts {
		t.Fatalf("want %d calls, got %d", abiMaxAttempts, calls.Load())
	}
}

// "Not verified" is an answer, asked for once, and does not slow the pacer.
func TestFetchEtherscanAbi_NotVerified(t *testing.T) {
	ts, calls := answers(t, abiNotVerified)
	pace := pacer.New(1000)
	_, notVerified, err := fetchEtherscanAbi(context.TODO(), pace, ts.URL)
	if err != nil || !notVerified || calls.Load() != 1 || pace.Pace() != 1000 {
		t.Fatalf("notVerified %v, err %v, %d calls, pace %v", notVerified, err, calls.Load(), pace.Pace())
	}
}

// Any other failure (here a bad key) is returned at once without retrying.
func TestFetchEtherscanAbi_OtherFailure(t *testing.T) {
	ts, calls := answers(t, `{"status":"0","message":"NOTOK","result":"Invalid API Key"}`)
	_, notVerified, err := fetchEtherscanAbi(context.TODO(), pacer.New(1000), ts.URL)
	if err == nil || notVerified || calls.Load() != 1 {
		t.Fatalf("notVerified %v, err %v, %d calls", notVerified, err, calls.Load())
	}
}
