package archtest

import (
	"strings"
	"testing"
)

// The offer editor serves its tables from one row each (offerTableRows): the
// editor's files never branch on a table's identity.
func TestOfferEditorBranchesOnTheTableRow(t *testing.T) {
	for _, f := range []string{"mapeditorhandout.go", "mapeditormodtowns.go"} {
		b, err := readSource("../../pkg/game/" + f)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"town.TavernTable", "town.InnTable", "town.HireTable"} {
			if strings.Contains(string(b), name) {
				t.Fatalf("%s names %s; add the difference to its offerTableRow", f, name)
			}
		}
	}
}
