package tslib

import (
	"path/filepath"
	"testing"
	"time"
)

// The progress reporter must stop when the download ends, even though the file
// it watches has been renamed away and reads as empty.
func TestReportProgressStopsWhenDone(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "ts.bin.tmp")
	userHitCtrlC := false
	done := make(chan struct{})
	finished := make(chan struct{})

	go func() {
		reportProgress(done, missing, 1000, &userHitCtrlC, func() {})
		close(finished)
	}()

	time.Sleep(600 * time.Millisecond) // let it report at least once
	close(done)

	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		t.Fatal("reportProgress kept running after the download ended")
	}
}
