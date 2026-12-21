package version

import "strings"

// UserAgent is the client name chifra sends to outside services such as Sourcify and Etherscan,
// as Sourcify's fair-use rules ask: the tool, its version, and where to find its makers.
func UserAgent() string {
	return "chifra/" + strings.TrimPrefix(LibraryVersion, "GHC-TrueBlocks//") + " (+https://trueblocks.io)"
}
