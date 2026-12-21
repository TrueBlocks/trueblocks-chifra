package abi

import "testing"

// Only Etherscan's "not verified" answer may leave a "no ABI" note. A rate limit or any other
// failure must not, or a busy run marks verified contracts as having no ABI for good.
func TestReadEtherscanAnswer(t *testing.T) {
	cases := []struct {
		name        string
		data        map[string]string
		abi         string
		notVerified bool
		wantErr     bool
	}{
		{"abi", map[string]string{"status": "1", "message": "OK", "result": `[{"type":"function"}]`}, `[{"type":"function"}]`, false, false},
		{"not verified", map[string]string{"status": "0", "message": "NOTOK", "result": "Contract source code not verified"}, "", true, false},
		{"rate limit", map[string]string{"status": "0", "message": "NOTOK", "result": "Max rate limit reached"}, "", false, true},
		{"rate limit per second", map[string]string{"status": "0", "message": "NOTOK", "result": "Max calls per sec rate limit reached (5/sec)"}, "", false, true},
		{"unsupported chain", map[string]string{"status": "0", "message": "NOTOK", "result": "Missing or unsupported chainid parameter (required for v2 api)"}, "", true, false},
		{"bad key", map[string]string{"status": "0", "message": "NOTOK", "result": "Invalid API Key"}, "", false, true},
		{"empty", map[string]string{"status": "0", "message": "NOTOK", "result": ""}, "", false, true},
	}
	for _, c := range cases {
		abiText, notVerified, err := readEtherscanAnswer(c.data)
		if abiText != c.abi || notVerified != c.notVerified || (err != nil) != c.wantErr {
			t.Errorf("%s: got (%q, %v, %v), want (%q, %v, error=%v)", c.name, abiText, notVerified, err, c.abi, c.notVerified, c.wantErr)
		}
	}
}
