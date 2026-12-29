// Copyright 2021 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.

package logger

import (
	"fmt"
	"io"
	"math"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/colors"
	"golang.org/x/term"
)

// Severity is the level of a log line. It is passed to a PrefixFormatter.
type Severity int

const (
	progress Severity = iota
	infoC             // colored table
	info
	test
	warning
	err
)

// The severities a PrefixFormatter may receive.
const (
	SevProgress = progress
	SevInfoC    = infoC
	SevInfo     = info
	SevTest     = test
	SevWarning  = warning
	SevError    = err
)

// String returns the label the default prefix uses for the severity (INFO, WARN, EROR and so on).
func (s Severity) String() string {
	return severityToLabel[s]
}

var severityToLabel = map[Severity]string{
	progress: "PROG",
	infoC:    "INFO",
	info:     "INFO",
	test:     "TEST",
	warning:  "WARN",
	err:      "EROR",
}

var (
	testModeSet = false
	testMode    = false
)

func SetTestMode(onOff bool) {
	testMode = onOff
	testModeSet = true
}

// TestLog is used to print log lines during testing only
var TestLog = func(notDefault bool, a ...interface{}) {
	if !testModeSet {
		testModeSet = true
		testMode = os.Getenv("TEST_MODE") == "true"
	}

	if !testMode {
		return
	}

	if notDefault {
		toLog(test, a...)
	}
}

var (
	isTestMode    = false
	timingModeSet = false
	timingMode    = true
	decorationOff = false
)

func LogTimerOn() bool {
	return timingMode
}

func ToggleDecoration() {
	decorationOff = !decorationOff
}

// PrefixFormatter returns the text written at the start of each log line. Returning "" writes
// no prefix. It is called for every line, possibly from many goroutines at once, so it must be
// fast and safe for concurrent use.
type PrefixFormatter func(sev Severity, t time.Time) string

var prefixFormatter atomic.Pointer[PrefixFormatter]

// SetPrefixFormatter installs a function that writes the start of each log line in place of the
// default ("INFO[02-01|15:04:05.000] "). Passing nil restores the default. ToggleDecoration still
// turns the prefix off entirely, whichever formatter is installed.
func SetPrefixFormatter(f PrefixFormatter) {
	if f == nil {
		prefixFormatter.Store(nil)
		return
	}
	prefixFormatter.Store(&f)
}

// defaultPrefix is the severity label and the time, or DATE|TIME when timing is off (as in test
// mode, so test output does not change from run to run).
func defaultPrefix(sev Severity, t time.Time) string {
	timeDatePart := "DATE|TIME"
	if timingMode {
		timeDatePart = t.Format("02-01|15:04:05.000")
	}
	return fmt.Sprintf("%s[%s] ", severityToLabel[sev], timeDatePart)
}

var loggerWriter io.Writer = nil

func init() {
	if !timingModeSet {
		on := os.Getenv("TB_LOGTIMER_OFF") == ""
		isTestMode = os.Getenv("TEST_MODE") == "true"
		timingMode = on && !isTestMode
		timingModeSet = true
	}
	loggerWriter = os.Stderr
}

// SetLoggerWriter sets the writer to which log messages are written. Do not send
// nil as a writer if you wish to disable logging. Instead, use
//
//	w := logger.GetLoggerWriter()
//	defer logger.SetLoggerWriter(w)
//	logger.SetLoggerWriter(io.Discard)
//
// Setting to `nil` will core dump.
func SetLoggerWriter(w io.Writer) {
	loggerWriter = w
}

func GetLoggerWriter() io.Writer {
	return loggerWriter
}

// toLog prints `a` to stderr with a label corresponding to the Severity level
// prepended (e.g. <INFO>, <EROR>, etc.). A line printed while a progress bar is showing
// is followed at once by the bar, drawn again unchanged, so the bar stays on screen
// between ticks instead of vanishing under the line until the next tick.
func toLog(sev Severity, a ...interface{}) {
	if loggerWriter == nil {
		return
	}
	if sev != progress {
		defer RedrawProgress()
	}

	if !decorationOff {
		prefix := defaultPrefix
		if f := prefixFormatter.Load(); f != nil {
			prefix = *f
		}
		fmt.Fprint(loggerWriter, prefix(sev, time.Now()))
	}
	switch sev {
	case progress:
		for index, aa := range a {
			if index > 0 {
				fmt.Fprint(loggerWriter, " ")
			}
			fmt.Fprint(loggerWriter, aa)
		}
		fmt.Fprint(loggerWriter, "\r")

	case infoC:
		fmt.Fprintf(loggerWriter, "%s%s%s ", colors.Green, a[0], colors.Off)
		for _, aa := range a[1:] {
			fmt.Fprintf(loggerWriter, "%s", aa)
		}
		fmt.Fprintln(loggerWriter, "")

	case warning:
		defer fmt.Fprint(loggerWriter, colors.Off)
		fmt.Fprint(loggerWriter, colors.Yellow)
		fmt.Fprintln(loggerWriter, a...)

	case err:
		defer fmt.Fprint(loggerWriter, colors.Off)
		fmt.Fprint(loggerWriter, colors.Red)
		fmt.Fprintln(loggerWriter, a...)

	default:
		fmt.Fprintln(loggerWriter, a...)
	}
}

func InfoTable(v ...any) {
	toLog(infoC, v...)
}

func Info(v ...any) {
	toLog(info, v...)
}

func Warn(v ...any) {
	toLog(warning, v...)
}

func Error(v ...any) {
	toLog(err, v...)
}

func ShouldNotHappen(v ...any) {
	args := append([]interface{}{"SHOULD NOT HAPPEN ==> IMPLEMENTATION ERROR:"}, v...)
	Panic(args...)
}

func Panicf(format string, v ...any) {
	s := fmt.Sprintf(format, v...)
	toLog(err, s)
	panic(s)
}

func Panic(v ...any) {
	s := fmt.Sprint(v...)
	toLog(err, s)
	panic(s)
}

func Fatalf(format string, v ...any) {
	s := fmt.Sprintf(format, v...)
	toLog(err, s)
	os.Exit(1)
}

func Fatal(v ...any) {
	s := fmt.Sprint(v...)
	toLog(err, s)
	os.Exit(1)
}

func CleanLine() {
	// \033[K is escape sequence meaning "erase to end of line"
	fmt.Print("\r\033[K")
}

func PctProgress(done int32, total int, tick int32) {
	if done%tick != 0 {
		return
	}

	percentage := math.Round(float64(done) / float64(total) * 100)
	toLog(progress, fmt.Sprintf("\r\t\t\t Processing: %.f%% (%d of %d)%s", percentage, done, total, strings.Repeat(" ", 40)))
}

func Progress(tick bool, v ...any) {
	if isTestMode || !tick {
		return
	}
	toLog(progress, v...)
}

func IsTerminal() bool {
	return term.IsTerminal(int(os.Stdout.Fd()))
}
