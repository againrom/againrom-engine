package ui

import (
	"slices"
	"testing"
)

// Every page import_mod_rows copies is a page of rows, each kind once, and
// each kind's add field is one of that page's add fields.
func TestModRowCopiesAreAddsOfTheirPage(t *testing.T) {
	for scope, copies := range modRowCopies {
		p, ok := ModRowPageOf(scope)
		if !ok {
			t.Errorf("%s is no page of rows", scope)
			continue
		}
		var kinds []string
		for _, c := range copies {
			if slices.Contains(kinds, c.Kind) {
				t.Errorf("%s copies kind %s twice", scope, c.Kind)
			}
			kinds = append(kinds, c.Kind)
			if c.Add != "" && !slices.ContainsFunc(p.Adds, func(a ModRowAdd) bool { return a.Name() == c.Add }) {
				t.Errorf("%s kind %s adds by %q, which the page does not offer", scope, c.Kind, c.Add)
			}
			if c.From != "" && c.Add == "" {
				t.Errorf("%s kind %s takes its add value from %s but adds no row", scope, c.Kind, c.From)
			}
			if (c.Off == "") != (c.OffPress == "") || (c.OnPress != "") != (c.Off != "" && c.Add == "") {
				t.Errorf("%s kind %s: a row off by %q is copied by pressing %q and a row in place switched on by %q", scope, c.Kind, c.Off, c.OffPress, c.OnPress)
			}
			for _, f := range c.Carried {
				if slices.Contains(c.Shown, f) || f == c.Off {
					t.Errorf("%s kind %s both carries and skips %s", scope, c.Kind, f)
				}
			}
		}
	}
}
