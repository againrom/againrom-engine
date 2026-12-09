package game

import (
	"encoding/binary"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/ui"
)

// A group number two owners' units carry names, in a script slot, the group
// of the owner with the later type-5 record, which the game takes
// (R2-ENGINE-3534); the choice counts that owner's units and says another
// owner holds the number.
func TestSecondGroupChoiceNamesTheLaterOwnersGroup(t *testing.T) {
	x := secondTestInspector(t)
	b := secondFixtureMap()
	binary.LittleEndian.PutUint32(b[secondPayloads(b)(6)+alm.SecondUnitSize+alm.SecondUnitGroup:], 5)
	d, err := x.inspect(b, "second.alm")
	if err != nil {
		t.Fatal(err)
	}
	later := slices.IndexFunc(d.Records, func(r ui.InspectionRecord) bool { return r.Kind == ui.KindUnit && r.Index == 1 })
	for _, g := range d.Script.Targets[mapload.ScriptGroup] {
		if g.Value != 5 {
			continue
		}
		if g.Members != 1 || !slices.Equal(g.Held, []int{later}) || !strings.Contains(g.Name, x.word("editor.param.groupshared")) {
			t.Fatalf("group 5 choice %+v, want one unit, record %d held and the shared note", g, later)
		}
		return
	}
	t.Fatal("no choice for group 5")
}
