package validate

import "testing"

// The monitors rules, as goMaker writes them.
func monitorsRelations() ([]string, []Relation) {
	cruds := []string{"delete", "undelete", "remove"}
	relations := []Relation{
		{Rule: "one-of", Option: "", Group: "job", Others: []string{"decache"}},
		{Rule: "excludes", Option: "addrs", Others: []string{"list", "count"}},
		{Rule: "one-of", Option: "delete", Group: "job", Others: []string{}},
		{Rule: "one-of", Option: "undelete", Group: "job", Others: []string{}},
		{Rule: "excludes", Option: "undelete", Others: []string{"delete", "remove"}},
		{Rule: "one-of", Option: "remove", Group: "job", Others: []string{}},
		{Rule: "one-of", Option: "clean", Group: "job", Others: []string{}},
		{Rule: "one-of", Option: "list", Group: "job", Others: []string{}},
		{Rule: "one-of", Option: "count", Group: "job", Others: []string{}},
	}
	return cruds, relations
}

func TestCheckRelations(t *testing.T) {
	display := map[string]string{"addrs": "addrs"}
	cruds, relations := monitorsRelations()

	tests := []struct {
		given []string
		want  string
	}{
		{nil, ""},
		{[]string{"addrs", "clean"}, ""},
		{[]string{"count"}, ""},
		{[]string{"addrs", "delete", "remove"}, ""},
		{[]string{"count", "clean"}, "Please choose only one of --clean, --count."},
		{[]string{"decache", "list"}, "Please choose only one of --decache, --list."},
		{[]string{"delete", "clean"}, "Please choose only one of --delete, --clean."},
		{[]string{"undelete", "remove"}, "The --undelete and --remove options may not be used together."},
		{[]string{"addrs", "list"}, "The addrs and --list options may not be used together."},
	}
	for _, tt := range tests {
		given := map[string]bool{}
		for _, g := range tt.given {
			given[g] = true
		}
		got := ""
		if err := CheckRelations(given, display, cruds, relations); err != nil {
			got = err.Error()
		}
		if got != tt.want {
			t.Errorf("%v: got %q, want %q", tt.given, got, tt.want)
		}
	}
}

func TestCheckRelationsRequiresAny(t *testing.T) {
	relations := []Relation{
		{Rule: "requires-any", Option: "rewrite", Others: []string{"pin", "remote"}},
	}
	tests := []struct {
		given []string
		want  string
	}{
		{nil, ""},
		{[]string{"pin"}, ""},
		{[]string{"rewrite", "pin"}, ""},
		{[]string{"rewrite", "remote"}, ""},
		{[]string{"rewrite", "pin", "remote"}, ""},
		{[]string{"rewrite"}, "The --rewrite option is only available with --pin or --remote."},
	}
	for _, tt := range tests {
		given := map[string]bool{}
		for _, g := range tt.given {
			given[g] = true
		}
		got := ""
		if err := CheckRelations(given, map[string]string{}, nil, relations); err != nil {
			got = err.Error()
		}
		if got != tt.want {
			t.Errorf("%v: got %q, want %q", tt.given, got, tt.want)
		}
	}
}

func TestCheckRelationsRequires(t *testing.T) {
	relations := []Relation{
		{Rule: "requires", Option: "dry_run", Others: []string{"truncate"}},
		{Rule: "required-unless", Option: "addrs", Others: []string{"all"}},
	}
	display := map[string]string{"addrs": "addrs"}

	tests := []struct {
		given []string
		want  string
	}{
		{[]string{"addrs"}, ""},
		{[]string{"all"}, ""},
		{[]string{"addrs", "dry_run", "truncate"}, ""},
		{[]string{"addrs", "dry_run"}, "The --dry_run option is only available with the --truncate option."},
		{[]string{}, "Please provide addrs or --all."},
	}
	for _, tt := range tests {
		given := map[string]bool{}
		for _, g := range tt.given {
			given[g] = true
		}
		got := ""
		if err := CheckRelations(given, display, nil, relations); err != nil {
			got = err.Error()
		}
		if got != tt.want {
			t.Errorf("%v: got %q, want %q", tt.given, got, tt.want)
		}
	}
}
