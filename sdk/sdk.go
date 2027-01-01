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

// withTestSwitches returns the call's values with testRunner's cache switch added when a row names
// one (TB_TEST_CACHE, in test mode only), as the key testCache carrying the row's word unchanged.
// testRunner runs the SDK inside its own process, so it sets the variable around each such row. The
// caller's values are not changed.
func withTestSwitches(values url.Values) url.Values {
	testCache := os.Getenv("TB_TEST_CACHE")
	if !base.IsTestMode() || testCache == "" {
		return values
	}
	ret := url.Values{}
	for key, value := range values {
		ret[key] = value
	}
	ret.Set("testCache", testCache)
	return ret
}
