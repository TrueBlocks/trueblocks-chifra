// Copyright 2016, 2026 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.

package validate

import "strings"

// Relation is one rule about which options may be used together. goMaker writes these from the
// relations column of the option definitions into each command's generated checkRelations.
type Relation struct {
	Rule   string   // one-of, requires, excludes, required-unless, or requires-any
	Option string   // the option the rule is on, or "" for the command's own row
	Group  string   // for one-of only: the group's name
	Others []string // the options the rule names
}

// CheckRelations checks the rules in order and returns the first one broken. given says which
// options were used; display is how each appears in a message; cruds lists the command's crud
// options, which together count as a single member of any one-of group.
func CheckRelations(given map[string]bool, display map[string]string, cruds []string, relations []Relation) error {
	isCrud := map[string]bool{}
	for _, c := range cruds {
		isCrud[c] = true
	}
	show := func(name string) string {
		if d, ok := display[name]; ok {
			return d
		}
		return "--" + name
	}

	checked := map[string]bool{}
	for _, r := range relations {
		switch r.Rule {
		case "one-of":
			if checked[r.Group] {
				continue
			}
			checked[r.Group] = true
			if used := usedInGroup(r.Group, given, relations); countJobs(used, isCrud) > 1 {
				names := make([]string, 0, len(used))
				for _, n := range used {
					names = append(names, show(n))
				}
				return Usage("Please choose only one of {0}.", strings.Join(names, ", "))
			}

		case "requires":
			if given[r.Option] {
				for _, o := range r.Others {
					if !given[o] {
						return Usage("The {0} option is only available with the {1} option.", show(r.Option), show(o))
					}
				}
			}

		case "excludes":
			if given[r.Option] {
				for _, o := range r.Others {
					if given[o] {
						return Usage("The {0} and {1} options may not be used together.", show(r.Option), show(o))
					}
				}
			}

		case "requires-any":
			if given[r.Option] {
				found := false
				for _, o := range r.Others {
					found = found || given[o]
				}
				if !found {
					names := make([]string, 0, len(r.Others))
					for _, o := range r.Others {
						names = append(names, show(o))
					}
					return Usage("The {0} option is only available with {1}.", show(r.Option), strings.Join(names, " or "))
				}
			}

		case "required-unless":
			if !given[r.Option] {
				found := false
				for _, o := range r.Others {
					found = found || given[o]
				}
				if !found {
					names := []string{show(r.Option)}
					for _, o := range r.Others {
						names = append(names, show(o))
					}
					return Usage("Please provide {0}.", strings.Join(names, " or "))
				}
			}
		}
	}
	return nil
}

// usedInGroup returns the members of the group that were given, in the order the rules list them.
func usedInGroup(group string, given map[string]bool, relations []Relation) []string {
	seen := map[string]bool{}
	ret := []string{}
	add := func(name string) {
		if name != "" && given[name] && !seen[name] {
			seen[name] = true
			ret = append(ret, name)
		}
	}
	for _, r := range relations {
		if r.Rule == "one-of" && r.Group == group {
			add(r.Option)
			for _, o := range r.Others {
				add(o)
			}
		}
	}
	return ret
}

// countJobs counts the members given, with all the crud options counted as one.
func countJobs(used []string, isCrud map[string]bool) int {
	n, crud := 0, false
	for _, name := range used {
		if isCrud[name] {
			crud = true
		} else {
			n++
		}
	}
	if crud {
		n++
	}
	return n
}
