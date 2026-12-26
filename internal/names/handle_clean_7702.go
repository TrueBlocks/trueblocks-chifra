package namesPkg

import (
	"strings"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// marker7702 is added to the name of a personal account that points at borrowed code (EIP-7702).
// It goes inside the name's closing brackets if it has some: "Alice (7702)", "Alice (Gitcoin, 7702)".
const marker7702 = "7702"

// clean7702 marks a row whose address holds only an EIP-7702 pointer: it is a contract on chain, so
// isContract is set, and its name carries the marker. Its tag is left alone (#4164).
func clean7702(name *types.Name) (modified bool) {
	if !name.IsContract {
		name.IsContract = true
		modified = true
	}
	if marked := addMarker7702(name.Name); marked != name.Name {
		name.Name = marked
		modified = true
	}
	return
}

// unmark7702 undoes clean7702 once the pointer is gone: the marker comes off and isContract goes
// back to false. This is the only way a row stops being a contract. A row without the marker is
// left alone (#4164).
func unmark7702(name *types.Name) (modified bool) {
	if !hasMarker7702(name.Name) {
		return false
	}
	name.Name = removeMarker7702(name.Name)
	name.IsContract = false
	return true
}

// hasMarker7702 reports whether a name carries the 7702 marker.
func hasMarker7702(name string) bool {
	return hasMarker(name, marker7702)
}

// addMarker7702 returns the name with the 7702 marker added once.
func addMarker7702(name string) string {
	return addMarker(name, marker7702)
}

// removeMarker7702 returns the name with the 7702 marker taken out.
func removeMarker7702(name string) string {
	return removeMarker(name, marker7702)
}

// Bracket markers note an address's history in its name until names carry notes (#4178).
// A marker goes inside the name's closing brackets if it has some: "Alice (7702)",
// "Alice (Gitcoin, 7702)".

// hasMarker reports whether a name carries the marker in any of the forms addMarker writes.
func hasMarker(name, marker string) bool {
	return strings.Contains(name, "("+marker+")") || strings.Contains(name, ", "+marker+")")
}

// addMarker returns the name with the marker added once.
func addMarker(name, marker string) string {
	if hasMarker(name, marker) {
		return name
	}
	switch {
	case name == "":
		return "(" + marker + ")"
	case strings.HasSuffix(name, ")") && strings.Contains(name, "("):
		return strings.TrimSuffix(name, ")") + ", " + marker + ")"
	default:
		return name + " (" + marker + ")"
	}
}

// removeMarker returns the name with the marker taken out, in any of the forms addMarker writes.
func removeMarker(name, marker string) string {
	name = strings.Replace(name, ", "+marker+")", ")", 1)
	name = strings.Replace(name, " ("+marker+")", "", 1)
	name = strings.Replace(name, "("+marker+")", "", 1)
	return strings.TrimSpace(name)
}
