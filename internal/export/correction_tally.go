// Copyright 2021 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.

package exportPkg

import (
	"fmt"
	"strings"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// correctionKinds are the groups the summary line reports, in the order it reports them. Each
// correcting reason recorded on a statement falls into one group.
var correctionKinds = []struct {
	name    string
	reasons []string
}{
	{"begBal", []string{"begBalIn", "begBalOut"}},
	{"endBal", []string{"endBalIn", "endBalOut"}},
	{"nullTransfer", []string{"nullTransfer"}},
	{"attackTracingOff", []string{"attackTracingOff"}},
}

// correctionTally counts, for one address, the statements written out and those that carry a
// correction (#4203). It reads only the reasons recorded on each statement, which are cached
// with it, so a run from the cache counts the same as a run worked out fresh.
type correctionTally struct {
	statements int
	corrected  int
	byKind     map[string]int
}

// add counts one statement that was written out.
func (t *correctionTally) add(stmt *types.Statement) {
	t.statements++
	reasons := strings.Trim(stmt.CorrectingReasons, ",")
	if reasons == "" {
		return
	}
	t.corrected++
	if t.byKind == nil {
		t.byKind = make(map[string]int)
	}
	seen := make(map[string]bool)
	for _, reason := range strings.Split(reasons, ",") {
		for _, kind := range correctionKinds {
			for _, r := range kind.reasons {
				if r == reason && !seen[kind.name] {
					seen[kind.name] = true
					t.byKind[kind.name]++
				}
			}
		}
	}
}

// summary is the one line reported at the end of an address's statements, for example
// "0x…: 2485 statements, 42 with corrections (begBal: 30, endBal: 9, nullTransfer: 3)".
// A statement with corrections of two kinds counts once in the total and once in each kind.
func (t *correctionTally) summary(addr base.Address) string {
	msg := fmt.Sprintf("%s: %d statements, %d with corrections", addr.Hex(), t.statements, t.corrected)
	parts := make([]string, 0, len(correctionKinds))
	for _, kind := range correctionKinds {
		if n := t.byKind[kind.name]; n > 0 {
			parts = append(parts, fmt.Sprintf("%s: %d", kind.name, n))
		}
	}
	if len(parts) > 0 {
		msg += " (" + strings.Join(parts, ", ") + ")"
	}
	return msg
}
