package decode

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
	goAbi "github.com/ethereum/go-ethereum/accounts/abi"
)

// TODO: Why can't we just use the call package to call into the token directly? Answer: this code was built before the call package
var AbiStringType goAbi.Type
var abiStringArguments goAbi.Arguments

func init() {
	var err error
	AbiStringType, err = goAbi.NewType("string", "", nil)
	if err != nil {
		logger.Panic(err)
	}
	abiStringArguments = goAbi.Arguments{
		{Type: AbiStringType},
	}
}

// ArticulateString tries to convert hex into a string of printable characters. If it was
// successful, then `success` is true. See articulateBytes for what counts as text.
func ArticulateString(hex string) (strResult string, success bool) {
	if len(hex) < 2 {
		return "", false
	}
	byteValue := base.Hex2Bytes(hex[2:])
	return articulateBytes(byteValue)
}

// articulateBytes reads bytes as text. Printable ASCII is kept (a few characters are swapped so
// no output format breaks: see sanitizeByte); a newline and a tab are shown as [n] and [t]; a
// carriage return is dropped. A space followed by a byte from 0x10 to 0x1f is read as one
// character from U+2010 to U+201F, the dashes and curly quotes word processors put in: some
// software wrote them in two-byte form into otherwise one-byte text. A printable character
// written in UTF-8 (any language, an emoji) is kept whole. Anything else (another control code,
// a zero, bytes that are not valid UTF-8) means the bytes are not text, and nothing is returned.
// At least one character other than a space must be printable.
func articulateBytes(byteValue []byte) (strResult string, success bool) {
	hasPrintableCharacters := false
	result := make([]byte, 0, len(byteValue))
	for i := 0; i < len(byteValue); i++ {
		character := byteValue[i]
		if character == ' ' && i+1 < len(byteValue) && byteValue[i+1] >= 0x10 && byteValue[i+1] <= 0x1f {
			result = append(result, string(rune(0x2000|int(byteValue[i+1])))...)
			hasPrintableCharacters = true
			i++
			continue
		}
		// if any character has been replaced, it was a special character
		if sanitized, replaced := sanitizeByte(character); replaced > 0 {
			result = append(result, sanitized...)
			continue
		}
		if character >= ' ' && character <= '~' {
			result = append(result, character)
			if character != ' ' {
				hasPrintableCharacters = true
			}
			continue
		}
		// a character written in UTF-8 (any language, an emoji): kept whole if it is printable
		if character >= 0x80 {
			if r, size := utf8.DecodeRune(byteValue[i:]); r != utf8.RuneError {
				if unicode.IsPrint(r) {
					result = append(result, byteValue[i:i+size]...)
					hasPrintableCharacters = true
					i += size - 1
					continue
				}
				if unicode.Is(unicode.Cf, r) {
					// an invisible joiner, as in some emoji: kept, but not counted as printable
					result = append(result, byteValue[i:i+size]...)
					i += size - 1
					continue
				}
			}
		}
		// a control code, a zero, or a byte that is not valid UTF-8: not text
		return "", false
	}

	if hasPrintableCharacters {
		return string(result), true
	}

	return
}

func sanitizeByte(character byte) (replacement []byte, replaced int) {
	if character == '\r' {
		return []byte{}, 1
	}
	if character == '"' {
		return []byte{'\''}, 1
	}
	if character == ',' {
		// C++ used `|` to replace commas, but it breaks compressed* fields format
		// (`|` is the delimiter there)
		return []byte{'_'}, 1
	}
	if character == '|' {
		return []byte{';'}, 1
	}
	if character == '\n' {
		return []byte("[n]"), 1
	}
	if character == '\t' {
		return []byte("[t]"), 1
	}
	return []byte{character}, 0
}

func SanitizeString(str string) string {
	var sb strings.Builder
	sb.Grow(len(str))
	for _, character := range str {
		if character < 0x80 {
			replacement, _ := sanitizeByte(byte(character))
			sb.Write(replacement)
		} else {
			// any other character, in any language, is kept whole (it used to be cut to one byte)
			sb.WriteRune(character)
		}
	}
	return sb.String()
}

// articulateEncodedString translates EVM string into Go string
func articulateEncodedString(hexStr string) (result string, err error) {
	if len(hexStr) < 2 {
		result = ""
		return
	}
	byteValue := base.Hex2Bytes(hexStr[2:])
	unpacked, err := abiStringArguments.Unpack(byteValue)
	if err != nil {
		return
	}
	result = fmt.Sprint(unpacked[0])
	return
}

// articulateBytes32String turns bytes32 encoded string into Go string
func articulateBytes32String(hexStr string) (result string) {
	if len(hexStr) < 2 {
		return
	}
	input := base.Hex2Bytes(hexStr[2:])
	if len(input) == 0 {
		return ""
	}
	// Filter out invalid names, four-byte collisions (0x8406d0897da43a33912995c6ffd792f1f2125cd4)
	if input[0] == 0 {
		return ""
	}
	padStart := len(input)
	for i := (len(input) - 1); i >= 0; i-- {
		if input[i] != 0 {
			break
		}
		padStart = i
	}

	byteValue := input[0:padStart]
	result, _ = articulateBytes(byteValue)

	return
}

// ArticulateStringOrBytes tries to read string from either EVM string
// value or bytes32 hex
func ArticulateStringOrBytes(hexStr string) (string, error) {
	if len(hexStr) < 2 {
		return "", nil
	}
	if len(hexStr[2:]) > 64 {
		return articulateEncodedString(hexStr)
	}

	return articulateBytes32String(hexStr), nil
}
