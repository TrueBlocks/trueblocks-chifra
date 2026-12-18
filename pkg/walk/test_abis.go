// Copyright 2021 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.

package walk

import (
	"os"
	"path/filepath"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
)

// The test runner gives chifra a fixed set of ABI files so test results do not depend on what a
// machine happens to have downloaded. Two environment variables control this, and both apply only
// when TEST_MODE=true:
//
//   - TB_TEST_ABIS names a folder holding one subfolder of ABI files per chain. chifra reads and
//     writes per-address ABI files only there and never downloads one. A contract with no file
//     there has no ABI.
//   - TB_TEST_ABIS_RECORD=true as well turns that off: chifra uses its regular ABI folder and
//     downloads as usual, but copies every per-address ABI file it uses into the TB_TEST_ABIS
//     folder. This is how the fixed set is built.
//
// With TB_TEST_ABIS unset, chifra behaves as it always has.

// TestAbisFolder returns the folder that holds the fixed ABI files for the given chain, and
// whether one is in use. It is in use only in test mode with TB_TEST_ABIS set and recording off.
func TestAbisFolder(chain string) (string, bool) {
	if !base.IsTestMode() || IsRecordingTestAbis() {
		return "", false
	}
	root := os.Getenv("TB_TEST_ABIS")
	if root == "" {
		return "", false
	}
	return filepath.Join(root, chain), true
}

// UsesTestAbis reports whether this is a test run that uses or records the fixed set of ABI files.
func UsesTestAbis() bool {
	return base.IsTestMode() && os.Getenv("TB_TEST_ABIS") != ""
}

// IsRecordingTestAbis reports whether ABI files used during a test run are being copied into the
// TB_TEST_ABIS folder.
func IsRecordingTestAbis() bool {
	return base.IsTestMode() && os.Getenv("TB_TEST_ABIS") != "" && os.Getenv("TB_TEST_ABIS_RECORD") == "true"
}
