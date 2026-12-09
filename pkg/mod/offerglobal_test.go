package mod

import (
	"strings"
	"testing"

	"againrom/pkg/town"
)

// offerGlobalSource holds one row of each offer table with a global
// condition, and a tavern row without one.
const offerGlobalSource = `[[tavern]]
town    = 1
chapter = 30
npc     = 41
mission = 31
global  = { id = 7, cmp = 4, value = 2 }
[[shop]]
town    = 1
chapter = 30
mission = 32
global  = { id = 8, value = -5 }
[[school]]
town    = 1
from    = 30
mission = 33
global  = { id = 7, cmp = 1, value = 0 }
[[inn]]
topic   = 31
npc     = 2108
kind    = 3
global  = { id = 1024, cmp = 5, value = 2147483647 }
[[tavern]]
town    = 1
chapter = 40
npc     = 42
mission = 41
`

// Every offer table reads a global condition, its mod taken from the mod
// that writes the row, and writes it back byte for byte; a row without one
// reads no condition and writes no global line, as an older mod's row does.
func TestOfferRowGlobalReadsAndWritesBack(t *testing.T) {
	_, rows, err := ParseTowns("fame", TownsFile, []byte(offerGlobalSource))
	if err != nil {
		t.Fatal(err)
	}
	want := []town.OfferGlobal{
		{Mod: "fame", ID: 7, Cmp: 4, Value: 2},
		{Mod: "fame", ID: 8, Cmp: 0, Value: -5},
		{Mod: "fame", ID: 7, Cmp: 1, Value: 0},
		{Mod: "fame", ID: 1024, Cmp: 5, Value: 2147483647},
		{},
	}
	if len(rows) != len(want) {
		t.Fatalf("%d rows, want %d", len(rows), len(want))
	}
	for i, r := range rows {
		if r.Row.Global() != want[i] {
			t.Fatalf("row %d (%s %v): global %+v, want %+v", i, r.Table, r.Key(), r.Row.Global(), want[i])
		}
	}
	var fresh []OfferRecord
	for _, r := range rows {
		fresh = append(fresh, OfferRecordOf(r.Table, r.Row, false))
	}
	got, err := WriteOfferRows(nil, nil, fresh)
	if err != nil {
		t.Fatal(err)
	}
	lines := []string{"global  = { id = 7, cmp = 4, value = 2 }\n", "global  = { id = 8, cmp = 0, value = -5 }\n",
		"global  = { id = 7, cmp = 1, value = 0 }\n", "global  = { id = 1024, cmp = 5, value = 2147483647 }\n"}
	for _, l := range lines {
		if !strings.Contains(string(got), l) {
			t.Fatalf("the rows write\n%s\nwithout %q", got, l)
		}
	}
	if n := strings.Count(string(got), "global"); n != len(lines) {
		t.Fatalf("the rows write %d global lines, want %d:\n%s", n, len(lines), got)
	}
	_, back, err := ParseTowns("fame", TownsFile, got)
	if err != nil {
		t.Fatal(err)
	}
	for i := range back {
		if !back[i].Row.Equal(rows[i].Row) {
			t.Fatalf("row %d reads back as %+v, want %+v", i, back[i].Row, rows[i].Row)
		}
	}
}

// A bad global condition is refused naming the file and the line.
func TestOfferRowGlobalRefusals(t *testing.T) {
	head := "[[tavern]]\ntown = 1\nchapter = 30\nnpc = 41\nmission = 31\n"
	for name, tc := range map[string]struct{ global, want string }{
		"not a table": {"global = 7", "global must be an inline table"},
		"no id":       {"global = { cmp = 1, value = 2 }", "global has no id"},
		"id 0":        {"global = { id = 0 }", "global: global must be an integer from 1 to 1024"},
		"bad cmp":     {"global = { id = 1, cmp = 6 }", "global: cmp must be an integer from 0 to 5"},
		"big value":   {"global = { id = 1, value = 2147483648 }", "global: value must be an integer from -2147483648 to 2147483647"},
		"unknown key": {"global = { id = 1, name = 2 }", `global: unknown key "name" in a global condition`},
	} {
		_, _, err := ParseTowns("fame", TownsFile, []byte(head+tc.global+"\n"))
		if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), TownsFile+":6") {
			t.Errorf("%s: %v, want %q at line 6", name, err, tc.want)
		}
	}
}
