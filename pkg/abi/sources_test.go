package abi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/pacer"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/version"
)

var srcAddr = base.HexToAddress("0xd9Db270c1B5E3Bd161E8c8503c55cEABeE709552")

func fastRetries(t *testing.T) {
	t.Helper()
	saved := abiFirstWait
	abiFirstWait = time.Millisecond
	t.Cleanup(func() { abiFirstWait = saved })
}

// ---------------------------------------------------------------------------------------------
// Stand-in sources for the order and the fallback. Each answers per chain and logs its calls.

type standIn struct {
	name    string
	answers map[string]string // chainId -> "found", "notfound", "fail"
	calls   []string
}

func (s *standIn) source() abiSource {
	return abiSource{name: s.name, pace: pacer.New(1000), once: func(chainId string, _ base.Address) (string, bool, error) {
		s.calls = append(s.calls, chainId)
		switch s.answers[chainId] {
		case "found":
			return `[{"from":"` + s.name + `@` + chainId + `"}]`, false, nil
		case "fail":
			return "", false, errors.New("timeout")
		default:
			return "", true, nil
		}
	}}
}

func TestFindAbi_SourcifyWinsWhenBothHaveIt(t *testing.T) {
	sf := &standIn{name: "sourcify", answers: map[string]string{"1": "found"}}
	es := &standIn{name: "etherscan", answers: map[string]string{"1": "found"}}
	text, found, err := findAbi(context.TODO(), []abiSource{sf.source(), es.source()}, "1", srcAddr)
	if err != nil || !found || !strings.Contains(text, "sourcify@1") || len(es.calls) != 0 {
		t.Fatalf("text %q found %v err %v, etherscan calls %v", text, found, err, es.calls)
	}
}

func TestFindAbi_EtherscanOnlyWhenSourcifyHasNothing(t *testing.T) {
	sf := &standIn{name: "sourcify"}
	es := &standIn{name: "etherscan", answers: map[string]string{"1": "found"}}
	text, found, err := findAbi(context.TODO(), []abiSource{sf.source(), es.source()}, "1", srcAddr)
	if err != nil || !found || !strings.Contains(text, "etherscan@1") {
		t.Fatalf("text %q found %v err %v", text, found, err)
	}
}

func TestFindAbi_NotFoundAnywhere(t *testing.T) {
	sf, es := &standIn{name: "sourcify"}, &standIn{name: "etherscan"}
	_, found, err := findAbi(context.TODO(), []abiSource{sf.source(), es.source()}, "1", srcAddr)
	if err != nil || found {
		t.Fatalf("found %v err %v", found, err)
	}
	// On mainnet there is nowhere to fall back to: each source is asked once.
	if len(sf.calls) != 1 || len(es.calls) != 1 {
		t.Fatalf("calls %v %v", sf.calls, es.calls)
	}
}

// A failure is never a "not found", even when the other source says not verified: no note.
func TestFindAbi_FailureIsNotNotFound(t *testing.T) {
	sf := &standIn{name: "sourcify", answers: map[string]string{"1": "fail"}}
	es := &standIn{name: "etherscan"}
	_, found, err := findAbi(context.TODO(), []abiSource{sf.source(), es.source()}, "1", srcAddr)
	if err == nil || found {
		t.Fatalf("found %v err %v", found, err)
	}
}

// A failure of one source does not stop the next from finding it.
func TestFindAbi_FailureThenFound(t *testing.T) {
	sf := &standIn{name: "sourcify", answers: map[string]string{"1": "fail"}}
	es := &standIn{name: "etherscan", answers: map[string]string{"1": "found"}}
	text, found, err := findAbi(context.TODO(), []abiSource{sf.source(), es.source()}, "1", srcAddr)
	if err != nil || !found || !strings.Contains(text, "etherscan@1") {
		t.Fatalf("text %q found %v err %v", text, found, err)
	}
}

func TestFindAbi_NotFoundOnChainFallsBackToMainnet(t *testing.T) {
	sf := &standIn{name: "sourcify", answers: map[string]string{"1": "found"}}
	es := &standIn{name: "etherscan"}
	text, found, err := findAbi(context.TODO(), []abiSource{sf.source(), es.source()}, "10", srcAddr)
	if err != nil || !found || !strings.Contains(text, "sourcify@1") {
		t.Fatalf("text %q found %v err %v", text, found, err)
	}
	if !slices.Equal(sf.calls, []string{"10", "1"}) || !slices.Equal(es.calls, []string{"10"}) {
		t.Fatalf("calls %v %v", sf.calls, es.calls)
	}
}

func TestFindAbi_FailureOnChainDoesNotFallBack(t *testing.T) {
	sf := &standIn{name: "sourcify", answers: map[string]string{"10": "fail", "1": "found"}}
	es := &standIn{name: "etherscan"}
	_, found, err := findAbi(context.TODO(), []abiSource{sf.source(), es.source()}, "10", srcAddr)
	if err == nil || found || slices.Contains(sf.calls, "1") {
		t.Fatalf("found %v err %v, sourcify calls %v", found, err, sf.calls)
	}
}

// ---------------------------------------------------------------------------------------------
// The shared retry.

func TestAskSource_RateLimitThenAnswer(t *testing.T) {
	fastRetries(t)
	n := 0
	pace := pacer.New(1000)
	s := abiSource{name: "x", pace: pace, once: func(string, base.Address) (string, bool, error) {
		if n++; n < 3 {
			return "", false, &pacer.RateLimitError{Msg: "x"}
		}
		return "[]", false, nil
	}}
	text, _, err := askSource(context.TODO(), s, "1", srcAddr)
	if err != nil || text != "[]" || n != 3 || pace.Pace() >= 1000 {
		t.Fatalf("text %q err %v tries %d pace %v", text, err, n, pace.Pace())
	}
}

func TestAskSource_LastingRateLimit(t *testing.T) {
	fastRetries(t)
	n := 0
	s := abiSource{name: "x", pace: pacer.New(1000), once: func(string, base.Address) (string, bool, error) {
		n++
		return "", false, &pacer.RateLimitError{Msg: "x"}
	}}
	_, notFound, err := askSource(context.TODO(), s, "1", srcAddr)
	if !errors.Is(err, pacer.ErrRateLimited) || notFound || n != abiMaxAttempts {
		t.Fatalf("err %v notFound %v tries %d", err, notFound, n)
	}
}

func TestAskSource_RetryAfterIsObeyed(t *testing.T) {
	fastRetries(t)
	n := 0
	s := abiSource{name: "x", pace: pacer.New(1000), once: func(string, base.Address) (string, bool, error) {
		if n++; n < 2 {
			return "", false, &pacer.RateLimitError{Msg: "x", RetryAfter: 50 * time.Millisecond}
		}
		return "[]", false, nil
	}}
	start := time.Now()
	if _, _, err := askSource(context.TODO(), s, "1", srcAddr); err != nil {
		t.Fatal(err)
	}
	if waited := time.Since(start); waited < 50*time.Millisecond {
		t.Fatalf("waited %v, want at least the 50ms Retry-After", waited)
	}
}

func TestAskSource_OtherFailureNotRetried(t *testing.T) {
	n := 0
	s := abiSource{name: "x", pace: pacer.New(1000), once: func(string, base.Address) (string, bool, error) {
		n++
		return "", false, errors.New("Invalid API Key")
	}}
	if _, _, err := askSource(context.TODO(), s, "1", srcAddr); err == nil || n != 1 {
		t.Fatalf("err %v tries %d", err, n)
	}
}

// ---------------------------------------------------------------------------------------------
// Sourcify's replies, from a stand-in server.

func sourcifyServer(t *testing.T, status int, body string, header map[string]string) *atomic.Value {
	t.Helper()
	var seen atomic.Value
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen.Store(r.URL.Path + " " + r.Header.Get("User-Agent"))
		for k, v := range header {
			w.Header().Set(k, v)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(ts.Close)
	saved := sourcifyBaseUrl
	sourcifyBaseUrl = ts.URL
	t.Cleanup(func() { sourcifyBaseUrl = saved })
	return &seen
}

func TestSourcify_Found(t *testing.T) {
	seen := sourcifyServer(t, 200, `{"abi":[{"type":"function","name":"f"}],"match":"exact_match","chainId":"1"}`, nil)
	text, notFound, err := askSourcifyOnce("137", srcAddr)
	if err != nil || notFound || text != `[{"type":"function","name":"f"}]` {
		t.Fatalf("text %q notFound %v err %v", text, notFound, err)
	}
	want := "/v2/contract/137/" + srcAddr.Hex() + " " + version.UserAgent()
	if got := seen.Load().(string); got != want {
		t.Fatalf("request %q, want %q", got, want)
	}
	if !strings.HasPrefix(version.UserAgent(), "chifra/") || !strings.HasSuffix(version.UserAgent(), "(+https://trueblocks.io)") {
		t.Fatalf("user agent %q", version.UserAgent())
	}
}

func TestSourcify_Answers(t *testing.T) {
	cases := []struct {
		name      string
		status    int
		body      string
		notFound  bool
		wantErr   bool
		rateLimit bool
	}{
		{"not verified", 404, `{"match":null}`, true, false, false},
		{"unknown chain", 400, `{"customCode":"unsupported_chain","message":"Chain 123 not found"}`, true, false, false},
		{"bad address", 400, `{"customCode":"invalid_parameter","message":"bad"}`, false, true, false},
		{"too many", 429, `{"customCode":"too_many_requests"}`, false, true, true},
		{"server error", 500, ``, false, true, false},
		{"found without abi", 200, `{"match":"match"}`, false, true, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sourcifyServer(t, c.status, c.body, map[string]string{"Retry-After": "7"})
			_, notFound, err := askSourcifyOnce("1", srcAddr)
			if notFound != c.notFound || (err != nil) != c.wantErr || errors.Is(err, pacer.ErrRateLimited) != c.rateLimit {
				t.Fatalf("notFound %v err %v", notFound, err)
			}
			var rl *pacer.RateLimitError
			if c.rateLimit && (!errors.As(err, &rl) || rl.RetryAfter != 7*time.Second) {
				t.Fatalf("want Retry-After of 7s, got %v", err)
			}
		})
	}
}

// ---------------------------------------------------------------------------------------------
// Notes.

func TestNotes(t *testing.T) {
	isNote, saidNo := readNote([]byte(AbiNotFound))
	if !isNote || !slices.Equal(saidNo, []string{"etherscan"}) {
		t.Fatalf("old note: %v %v", isNote, saidNo)
	}

	text := noteText([]string{"sourcify", "etherscan", "sourcify"})
	if text != `[{"name":"AbiNotFound","type":"function","sources":["etherscan","sourcify"]}]` {
		t.Fatalf("note text %s", text)
	}
	isNote, saidNo = readNote([]byte(text))
	if !isNote || !slices.Equal(saidNo, []string{"etherscan", "sourcify"}) {
		t.Fatalf("new note: %v %v", isNote, saidNo)
	}

	if isNote, _ := readNote([]byte(`[{"name":"transfer","type":"function"}]`)); isNote {
		t.Fatal("an ABI read as a note")
	}

	// The new note still parses as an ABI, as the old one does.
	m := &SelectorSyncMap{}
	if err := parseAbiIntoMap(strings.NewReader(text), m); err != nil {
		t.Fatal(err)
	}
}

func TestNotYetAsked(t *testing.T) {
	sources := []abiSource{{name: "sourcify"}, {name: "etherscan"}}
	names := func(ss []abiSource) (ret []string) {
		for _, s := range ss {
			ret = append(ret, s.name)
		}
		return
	}
	_, oldNote := readNote([]byte(AbiNotFound))
	if got := names(notYetAsked(sources, oldNote)); !slices.Equal(got, []string{"sourcify"}) {
		t.Fatalf("old note: ask %v", got)
	}
	if got := names(notYetAsked(sources[:1], []string{"sourcify"})); len(got) != 0 {
		t.Fatalf("keyless, Sourcify said no: ask %v", got)
	}
	if got := names(notYetAsked(sources, []string{"sourcify"})); !slices.Equal(got, []string{"etherscan"}) {
		t.Fatalf("key added later: ask %v", got)
	}
}
