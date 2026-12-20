package types

import (
	"bytes"
	"encoding/hex"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/decode"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/utils"
)

// addExtraBytes puts a loose fit's leftover bytes into a printed model: as text if, once trailing
// zero bytes are dropped, they read as text (cleaned as a transaction's message is: a newline
// becomes [n], a tab [t], a comma _ and so on, so no output format breaks); otherwise as hex,
// shortened in JSON output unless verbose, as creation code is
func addExtraBytes(model map[string]any, f *Function, verbose bool) {
	if len(f.extraBytes) > 0 {
		model["extraBytes"] = formatExtraBytes(f.extraBytes, verbose)
	}
	if len(f.extraOutputBytes) > 0 {
		model["extraOutputBytes"] = formatExtraBytes(f.extraOutputBytes, verbose)
	}
}

func formatExtraBytes(extra []byte, verbose bool) string {
	if trimmed := bytes.TrimRight(extra, "\x00"); len(trimmed) > 0 {
		if text, ok := decode.ArticulateString("0x" + hex.EncodeToString(trimmed)); ok {
			return text
		}
	}
	return utils.FormattedCode(verbose, "0x"+hex.EncodeToString(extra))
}
