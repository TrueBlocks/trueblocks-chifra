// Copyright 2021 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.

package chunksPkg

import (
	"fmt"
	"strings"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/config"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/manifest"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/version"
)

type CompareState struct {
	arrayA   []string
	arrayB   []string
	nameA    string // the name of arrayA in messages, such as "disc files"
	nameB    string
	fail     int
	testMode bool
	details  bool
}

// maxListed is how many messages a report lists before it only counts the rest (unless verbose).
const maxListed = 4

// CheckManifest takes two arrays (either onDisc vs. LocalManifest, onDisc vs. RemoteManifest,
// or LocalManifest vs. RemoteManifest) and compares them for equality. If everything is up
// to date, all three arrays should be identical. Only the block ranges are in the arrays.
// The report's Reason names the arrays in order ("Disc files to cached manifest").
func (opts *ChunksOptions) CheckManifest(arrayA, arrayB []string, report *types.ReportCheck) error {
	parts := strings.Split(report.Reason, " to ")
	comp := CompareState{
		testMode: opts.Globals.TestMode,
		details:  opts.Globals.Verbose,
		fail:     3,
		arrayA:   arrayA,
		arrayB:   arrayB,
		nameA:    strings.ToLower(parts[0]),
		nameB:    strings.ToLower(parts[1]),
	}

	if err := comp.checkArrays(report); err != nil {
		return err
	}

	// The arrays and their names swap together, so each message names the array the
	// chunk is in first.
	comp.arrayA, comp.arrayB = comp.arrayB, comp.arrayA
	comp.nameA, comp.nameB = comp.nameB, comp.nameA
	comp.fail = 4

	return comp.checkArrays(report)
}

func (comp *CompareState) checkArrays(report *types.ReportCheck) error {
	marker := ""
	if comp.testMode {
		marker = " (testing)"
	}

	if !comp.testMode && len(comp.arrayA) != len(comp.arrayB) {
		alreadyReported := false
		for _, e := range report.MsgStrings {
			if strings.Contains(e, "array lengths are different") {
				alreadyReported = true
			}
		}
		if !alreadyReported {
			parts := strings.Split(report.Reason, " to ")
			msg := fmt.Sprintf("array lengths are different: %s(%d) %s(%d)", parts[0], len(comp.arrayA), parts[1], len(comp.arrayB))
			report.MsgStrings = append(report.MsgStrings, msg)
		}
	}

	theMap := make(map[string]bool, len(comp.arrayA))
	for _, item := range comp.arrayA {
		theMap[item] = true
	}

	// Every item of arrayB that arrayA lacks fails: it is in arrayB but not in arrayA.
	nUnlisted := 0
	for testId, item := range comp.arrayB {
		if comp.testMode {
			if testId > len(comp.arrayA)-1 {
				continue
			}
		} else {
			testId = -1
		}
		report.VisitedCnt++
		report.CheckedCnt++
		if !theMap[item] || testId == comp.fail {
			if len(report.MsgStrings) < maxListed || comp.details {
				msg := fmt.Sprintf("%s: The chunk is in the %s array but not the %s array%s", item, comp.nameB, comp.nameA, marker)
				report.MsgStrings = append(report.MsgStrings, msg)
			} else {
				nUnlisted++
			}
		} else {
			report.PassedCnt++
		}
	}

	if nUnlisted > 0 {
		msg := fmt.Sprintf("%d more chunks are in the %s array but not the %s array (--verbose lists them all)", nUnlisted, comp.nameB, comp.nameA)
		report.MsgStrings = append(report.MsgStrings, msg)
	}

	return nil
}

// CheckManContents spins through the manifest and makes sure all the
// bloom and index CIDs are present. It does not check that the CIDs are available.
func (opts *ChunksOptions) CheckManContents(man *manifest.Manifest, report *types.ReportCheck) error {
	errs := []string{}

	report.VisitedCnt += 3
	report.CheckedCnt += 3

	if !version.IsValidVersion(man.Version) {
		errs = append(errs, "invalid version string "+opts.Tag)
	} else {
		report.PassedCnt++
	}

	if opts.Globals.Chain != man.Chain {
		errs = append(errs, "different chains: globals("+opts.Globals.Chain+") manifest ("+man.Chain+")")
	} else {
		report.PassedCnt++
	}

	expectedSpec := config.SpecTags["trueblocks-core@v2.0.0-release"]
	if expectedSpec != man.Specification.String() {
		errs = append(errs, "invalid spec "+man.Specification.String())
	} else {
		report.PassedCnt++
	}

	for _, chunk := range man.Chunks {
		report.VisitedCnt++
		report.CheckedCnt++
		if len(chunk.Range) == 0 {
			errs = append(errs, "empty range")
		} else {
			report.PassedCnt++
		}

		report.VisitedCnt++
		report.CheckedCnt++
		hasBloom := len(chunk.BloomHash) > 0
		hasIndex := len(chunk.IndexHash) > 0
		bloomSize := chunk.BloomSize > 0
		indexSize := chunk.IndexSize > 0
		if hasBloom && hasIndex && bloomSize && indexSize {
			report.PassedCnt++
		} else {
			if !hasBloom {
				errs = append(errs, chunk.Range+" - missing bloom hash")
			}
			if !hasIndex {
				errs = append(errs, chunk.Range+" - missing index hash")
			}
			if !bloomSize {
				errs = append(errs, chunk.Range+" - missing bloom size")
			}
			if !indexSize {
				errs = append(errs, chunk.Range+" - missing index size")
			}
		}
	}

	if len(errs) > 0 {
		report.MsgStrings = append(report.MsgStrings, errs...)
	}

	return nil
}
