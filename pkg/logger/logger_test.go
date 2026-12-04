package logger

import (
	"bytes"
	"testing"
	"time"
)

// captureLog runs fn with timing off (so the default prefix is DATE|TIME) and returns what it logged.
func captureLog(t *testing.T, fn func()) string {
	t.Helper()
	var buf bytes.Buffer
	saveWriter, saveTiming := GetLoggerWriter(), timingMode
	SetLoggerWriter(&buf)
	timingMode = false
	defer func() {
		SetLoggerWriter(saveWriter)
		timingMode = saveTiming
		SetPrefixFormatter(nil)
	}()
	fn()
	return buf.String()
}

func TestDefaultPrefix(t *testing.T) {
	got := captureLog(t, func() { Info("hello") })
	if want := "INFO[DATE|TIME] hello\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCustomPrefix(t *testing.T) {
	got := captureLog(t, func() {
		SetPrefixFormatter(func(sev Severity, _ time.Time) string { return "<" + sev.String() + "> " })
		Info("hello")
	})
	if want := "<INFO> hello\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestEmptyPrefix(t *testing.T) {
	got := captureLog(t, func() {
		SetPrefixFormatter(func(Severity, time.Time) string { return "" })
		Info("hello")
	})
	if want := "hello\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestNilRestoresDefault(t *testing.T) {
	got := captureLog(t, func() {
		SetPrefixFormatter(func(Severity, time.Time) string { return "x " })
		SetPrefixFormatter(nil)
		Info("hello")
	})
	if want := "INFO[DATE|TIME] hello\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestDecorationOffWins(t *testing.T) {
	got := captureLog(t, func() {
		SetPrefixFormatter(func(Severity, time.Time) string { return "x " })
		ToggleDecoration()
		defer ToggleDecoration()
		Info("hello")
	})
	if want := "hello\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
