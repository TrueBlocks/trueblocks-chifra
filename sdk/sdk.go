package sdk

import (
	"net/url"
	"os"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
)

var sdkTestMode = false

func init() {
	sdkTestMode = base.IsTestMode()
}

// withTestSwitches returns the call's values with testRunner's no_cache switch added when it is on
// (TB_TEST_NO_CACHE=true, in test mode only). testRunner runs the SDK inside its own process, so it
// sets the variable around each no_cache row. The caller's values are not changed.
func withTestSwitches(values url.Values) url.Values {
	if !base.IsTestMode() || os.Getenv("TB_TEST_NO_CACHE") != "true" {
		return values
	}
	ret := url.Values{}
	for key, value := range values {
		ret[key] = value
	}
	ret.Set("noCache", "true")
	return ret
}
