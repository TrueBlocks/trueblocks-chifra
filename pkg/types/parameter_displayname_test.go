package types

import "testing"

// A parameter with no real name prints as val_ plus its position. Some known ABI files spell out
// ret_N or val_N as the name; those are treated as no name, so one label is used everywhere.
func Test_Parameter_DisplayName_PlaceholdersAreUnnamed(t *testing.T) {
	cases := []struct {
		name  string
		index int
		want  string
	}{
		{"", 0, "val_0"},
		{"", 3, "val_3"},
		{"ret_0", 0, "val_0"},
		{"ret_1", 1, "val_1"},
		{"ret_0", 2, "val_2"},
		{"val_2", 2, "val_2"},
		{"val_7", 0, "val_0"},
		{"_owner", 0, "_owner"},
		{"ret", 0, "ret"},
		{"ret_", 0, "ret_"},
		{"ret_x", 0, "ret_x"},
		{"return_0", 0, "return_0"},
		{"val_0a", 0, "val_0a"},
		{"_ret_0", 0, "_ret_0"},
	}
	for _, c := range cases {
		p := Parameter{Name: c.name}
		if got := p.DisplayName(c.index); got != c.want {
			t.Errorf("DisplayName(%q, %d) = %q, want %q", c.name, c.index, got, c.want)
		}
	}
}
