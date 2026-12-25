// Copyright 2021 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.

package monitor

import (
	"sync"
	"testing"
	"time"
)

// finishesWithin fails the test if fn does not return in time: a hang here is the bug.
func finishesWithin(t *testing.T, d time.Duration, fn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		fn()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(d):
		t.Fatal("did not finish: the address locks are waiting on each other")
	}
}

// A list that holds the same address twice, once in another case, must not wait on itself (#4175).
func TestLockAddresses_RepeatedAddress(t *testing.T) {
	a := "0x5e44c3e467a49c9ca0296a9f130fc433041aaa28"
	A := "0x5E44C3E467A49C9CA0296A9F130FC433041AAA28"
	finishesWithin(t, 5*time.Second, func() {
		unlock := lockAddresses([]string{a, a, A})
		unlock()
	})
}

// Two tasks in one process locking overlapping lists in opposite orders must both finish (#4175).
// Run with -race to also catch unguarded reads of the map of locks.
func TestLockAddresses_OppositeOrders(t *testing.T) {
	x := "0x1111111111111111111111111111111111111111"
	y := "0x2222222222222222222222222222222222222222"
	z := "0x3333333333333333333333333333333333333333"
	lists := [][]string{{x, y, z}, {z, y, x}, {y, x}, {z, x}}

	finishesWithin(t, 10*time.Second, func() {
		var wg sync.WaitGroup
		for _, list := range lists {
			wg.Add(1)
			go func(list []string) {
				defer wg.Done()
				for i := 0; i < 2000; i++ {
					unlock := lockAddresses(list)
					unlock()
				}
			}(list)
		}
		wg.Wait()
	})
}

// While one task holds an address, another task asking for it must wait.
func TestLockAddresses_Excludes(t *testing.T) {
	x := "0x4444444444444444444444444444444444444444"
	unlock := lockAddresses([]string{x})
	got := make(chan struct{})
	go func() {
		u := lockAddresses([]string{x})
		close(got)
		u()
	}()
	select {
	case <-got:
		t.Fatal("a second task got an address that was already locked")
	case <-time.After(100 * time.Millisecond):
	}
	unlock()
	select {
	case <-got:
	case <-time.After(5 * time.Second):
		t.Fatal("the second task never got the address after it was unlocked")
	}
}
