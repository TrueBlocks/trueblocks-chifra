package pricing

import (
	"testing"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/types"
)

func Test_OutputAt(t *testing.T) {
	result := &types.Result{ArticulatedOut: &types.Function{Outputs: []types.Parameter{
		{Name: "_reserve0", Value: "100"},
		{Name: "", Value: "200"},
		{Name: "unset"},
	}}}
	cases := []struct {
		i    int
		want string
	}{
		{0, "100"}, // named output, read by position
		{1, "200"}, // unnamed output
		{2, ""},    // no value
		{3, ""},    // past the end
	}
	for _, c := range cases {
		if got := outputAt(result, c.i); got != c.want {
			t.Errorf("outputAt(%d) = %q, want %q", c.i, got, c.want)
		}
	}
	if outputAt(nil, 0) != "" || outputAt(&types.Result{}, 0) != "" {
		t.Error("a missing result should give an empty string")
	}
}
