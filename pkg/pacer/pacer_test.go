package pacer

import (
	"testing"
	"time"
)

type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time       { return c.t }
func (c *fakeClock) pass(d time.Duration) { c.t = c.t.Add(d) }
func newFake(ceiling float64) (*Pacer, *fakeClock) {
	c := &fakeClock{t: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	return newWithClock(ceiling, c.now), c
}

func TestPacer_StartsAtTheCeiling(t *testing.T) {
	p, _ := newFake(5)
	if got := p.Pace(); got != 5 {
		t.Fatalf("pace %v, want 5", got)
	}
}

func TestPacer_ComplaintHalvesThePace(t *testing.T) {
	p, c := newFake(5)
	p.Complained()
	if got := p.Pace(); got != 2.5 {
		t.Fatalf("pace %v, want 2.5", got)
	}
	c.pass(2 * time.Second)
	p.Complained()
	if got := p.Pace(); got != 1.25 {
		t.Fatalf("pace %v, want 1.25", got)
	}
}

func TestPacer_OneBurstOfComplaintsDropsOnce(t *testing.T) {
	p, c := newFake(5)
	p.Complained()
	c.pass(100 * time.Millisecond)
	p.Complained()
	p.Complained()
	if got := p.Pace(); got != 2.5 {
		t.Fatalf("pace %v, want 2.5", got)
	}
}

func TestPacer_NeverBelowTheFloor(t *testing.T) {
	p, c := newFake(5)
	for range 20 {
		p.Complained()
		c.pass(2 * time.Second)
	}
	if got := p.Pace(); got != 0.5 {
		t.Fatalf("pace %v, want the floor 0.5", got)
	}
}

func TestPacer_CreepsBackUpAfterQuiet(t *testing.T) {
	p, c := newFake(5)
	p.Complained() // 2.5
	c.pass(quietStretch - time.Millisecond)
	if got := p.Pace(); got != 2.5 {
		t.Fatalf("pace %v before a full quiet stretch, want 2.5", got)
	}
	c.pass(time.Millisecond)
	if got := p.Pace(); got != 3 {
		t.Fatalf("pace %v after one quiet stretch, want 3", got)
	}
	c.pass(2 * quietStretch)
	if got := p.Pace(); got != 4 {
		t.Fatalf("pace %v after three quiet stretches, want 4", got)
	}
}

func TestPacer_NeverAboveTheCeiling(t *testing.T) {
	p, c := newFake(5)
	p.Complained()
	c.pass(time.Hour)
	if got := p.Pace(); got != 5 {
		t.Fatalf("pace %v, want the ceiling 5", got)
	}
}

func TestPacer_ComplaintRestartsTheQuietStretch(t *testing.T) {
	p, c := newFake(5)
	p.Complained() // 2.5
	c.pass(quietStretch - time.Second)
	p.Complained() // 1.25, quiet stretch starts over
	c.pass(quietStretch - time.Second)
	if got := p.Pace(); got != 1.25 {
		t.Fatalf("pace %v, want 1.25", got)
	}
}

// Every Etherscan caller shares one pacer, so a complaint seen by one slows them all.
func TestPacer_EtherscanIsShared(t *testing.T) {
	if a, b := Etherscan(), Etherscan(); a != b {
		t.Fatal("Etherscan() returned two pacers")
	}
	if got := Etherscan().ceiling; got != 5 {
		t.Fatalf("Etherscan ceiling %v, want 5", got)
	}
}

func TestIsEtherscanRateLimit(t *testing.T) {
	for text, want := range map[string]bool{
		"Max rate limit reached":                       true,
		"Max calls per sec rate limit reached (5/sec)": true,
		"Contract source code not verified":            false,
		"Invalid API Key":                              false,
		"":                                             false,
	} {
		if got := IsEtherscanRateLimit(text); got != want {
			t.Errorf("%q: got %v, want %v", text, got, want)
		}
	}
}
