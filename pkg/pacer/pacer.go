// Package pacer spaces out calls to an outside service so chifra stays under the service's
// limit. One pacer serves every caller of a service in a run, because the service counts every
// call made with the key, whoever makes it.
//
// A pacer never goes above its ceiling on purpose. When the service complains anyway (another
// program, or a second chifra run, using the same key), the pace halves, down to a floor. After
// each quiet stretch with no complaint, it creeps back up by a tenth of the ceiling, never above
// the ceiling.
package pacer

import (
	"context"
	"errors"
	"math"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// quietStretch is how long the pace must go without a complaint before it creeps back up.
const quietStretch = 10 * time.Second

// dropGap keeps one burst of complaints (several callers refused in the same moment) from
// halving the pace more than once.
const dropGap = time.Second

type Pacer struct {
	mu         sync.Mutex
	limiter    *rate.Limiter
	ceiling    float64
	floor      float64
	current    float64
	lastChange time.Time
	lastDrop   time.Time
	now        func() time.Time
}

// New returns a pacer that allows at most ceiling calls a second, one at a time.
func New(ceiling float64) *Pacer {
	return newWithClock(ceiling, time.Now)
}

func newWithClock(ceiling float64, now func() time.Time) *Pacer {
	return &Pacer{
		limiter:    rate.NewLimiter(rate.Limit(ceiling), 1),
		ceiling:    ceiling,
		floor:      ceiling / 10,
		current:    ceiling,
		lastChange: now(),
		now:        now,
	}
}

// Wait blocks until the caller may make its call, or ctx ends.
func (p *Pacer) Wait(ctx context.Context) error {
	p.creepUp()
	return p.limiter.Wait(ctx)
}

// Complained tells the pacer the service refused a call for asking too fast.
func (p *Pacer) Complained() {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	if !p.lastDrop.IsZero() && now.Sub(p.lastDrop) < dropGap {
		return
	}
	p.lastDrop = now
	p.lastChange = now
	p.setPace(math.Max(p.floor, p.current/2))
}

// Pace returns the calls a second the pacer currently allows.
func (p *Pacer) Pace() float64 {
	p.creepUp()
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.current
}

func (p *Pacer) creepUp() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.current >= p.ceiling {
		return
	}
	steps := int(p.now().Sub(p.lastChange) / quietStretch)
	if steps == 0 {
		return
	}
	p.lastChange = p.lastChange.Add(time.Duration(steps) * quietStretch)
	p.setPace(math.Min(p.ceiling, p.current+float64(steps)*p.ceiling/10))
}

func (p *Pacer) setPace(pace float64) {
	p.current = pace
	p.limiter.SetLimit(rate.Limit(pace))
}

// etherscanCeiling is Etherscan's limit for a free API key: 5 calls a second.
const etherscanCeiling = 5

var etherscan = New(etherscanCeiling)

// Etherscan returns the one pacer every Etherscan call in the program waits on.
func Etherscan() *Pacer {
	return etherscan
}

// sourcifyCeiling is our own ceiling for Sourcify, which publishes no number. 50 different
// contracts, 10 at a time, ran at 43 a second without a complaint (December 2026).
const sourcifyCeiling = 10

var sourcify = New(sourcifyCeiling)

// Sourcify returns the one pacer every Sourcify call in the program waits on.
func Sourcify() *Pacer {
	return sourcify
}

// ErrRateLimited marks an answer that refused a call for asking too fast.
var ErrRateLimited = errors.New("rate limited")

// RateLimitError is a refusal for asking too fast that says how long to wait (a Retry-After
// header). errors.Is(err, ErrRateLimited) is true for it.
type RateLimitError struct {
	Msg        string
	RetryAfter time.Duration
}

func (e *RateLimitError) Error() string        { return e.Msg + ": " + ErrRateLimited.Error() }
func (e *RateLimitError) Is(target error) bool { return target == ErrRateLimited }

// IsEtherscanRateLimit says whether the text of an Etherscan NOTOK answer is a rate limit, as in
// "Max rate limit reached" or "Max calls per sec rate limit reached (5/sec)".
func IsEtherscanRateLimit(text string) bool {
	return strings.Contains(strings.ToLower(text), "rate limit")
}
