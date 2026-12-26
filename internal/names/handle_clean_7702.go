package namesPkg

import (
	"strings"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

// note7702 is noted on a personal account that points at borrowed code (EIP-7702).
const note7702 = "7702"

// noteSelfDestructed is noted on a contract whose code is gone. Unlike the 7702 note it never
// comes off: a self-destructed contract does not come back.
const noteSelfDestructed = "self-destructed"

// clean7702 marks a row whose address holds only an EIP-7702 pointer: it is a contract on chain, so
// isContract is set, and its notes say 7702. Its tag is left alone (#4164, #4178).
func clean7702(name *types.Name) (modified bool) {
	if !name.IsContract {
		name.IsContract = true
		modified = true
	}
	if noted := addNote(name.Notes, note7702); noted != name.Notes {
		name.Notes = noted
		modified = true
	}
	return
}

// unmark7702 undoes clean7702 once the pointer is gone: the note comes off and isContract goes
// back to false. This is the only way a row stops being a contract. A row without the note is
// left alone (#4164).
func unmark7702(name *types.Name) (modified bool) {
	if !hasNote(name.Notes, note7702) {
		return false
	}
	name.Notes = removeNote(name.Notes, note7702)
	name.IsContract = false
	return true
}

// Notes are free text (#4178): nothing checks what they hold. The clean writes its own notes as
// plain words separated by commas, and finds them again by splitting on the commas.

func splitNotes(notes string) []string {
	ret := []string{}
	for _, part := range strings.Split(notes, ",") {
		if part = strings.TrimSpace(part); part != "" {
			ret = append(ret, part)
		}
	}
	return ret
}

// hasNote reports whether one of the comma-separated notes is exactly the given word.
func hasNote(notes, word string) bool {
	for _, part := range splitNotes(notes) {
		if part == word {
			return true
		}
	}
	return false
}

// addNote returns the notes with the word added once, at the end.
func addNote(notes, word string) string {
	if hasNote(notes, word) {
		return notes
	}
	if strings.TrimSpace(notes) == "" {
		return word
	}
	return strings.TrimSpace(notes) + ", " + word
}

// removeNote returns the notes without the word. If the word was not there, the notes come back
// unchanged.
func removeNote(notes, word string) string {
	if !hasNote(notes, word) {
		return notes
	}
	kept := []string{}
	for _, part := range splitNotes(notes) {
		if part != word {
			kept = append(kept, part)
		}
	}
	return strings.Join(kept, ", ")
}
