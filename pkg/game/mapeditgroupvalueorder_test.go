package game

import (
	"image"
	"strconv"
	"strings"
	"testing"

	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/ui"
)

// A group command is carried out through the Group record that holds a unit,
// and neither reserved value is such a Group: the editor refuses to write
// either as the group of action 6, whatever the command, and takes an
// authored group and the other group nodes as before.
func TestEditorRefusesAnOrderThroughTheReservedGroupValues(t *testing.T) {
	order := scriptNode{label: "order", opcode: 6, id: 4, tags: []uint32{mapload.ScriptConst, mapload.ScriptGroup}, values: []uint32{4, 0}}
	e := parameterEditorOf(t, parameterMapWith(t, order))
	targets := e.Document().Script.Targets[mapload.ScriptGroup]
	prof := e.Document().Script.Profile()
	var authored []ui.InspectionScriptTarget
	for _, tg := range targets {
		if !prof.ReservedGroup(tg.Value) {
			authored = append(authored, tg)
		}
	}
	if len(authored) == 0 || len(targets) < 2 {
		t.Fatalf("the group choices are %+v", targets)
	}
	if err := scriptWindowTry(t, e, "Action", 3, "value1", strconv.FormatUint(uint64(scriptprofile.PartyHeroesGroup), 10)); err != nil {
		t.Errorf("the editor refused an order to Main Heroes: %v", err)
	}
	for _, value := range []uint32{targets[1].Value} {
		if !prof.ReservedGroup(value) || value == scriptprofile.PartyHeroesGroup {
			t.Fatalf("choice %d is not a Player's group value", value)
		}
		err := scriptWindowTry(t, e, "Action", 3, "value1", strconv.FormatUint(uint64(value), 10))
		if err == nil {
			t.Errorf("the editor wrote an order to group %d", value)
		}
	}
	if err := scriptWindowTry(t, e, "Action", 3, "value1", strconv.FormatUint(uint64(authored[0].Value), 10)); err != nil {
		t.Errorf("the editor refused the authored group %d: %v", authored[0].Value, err)
	}
	// The other group node of the map still takes both values.
	for _, value := range []uint32{scriptprofile.PartyHeroesGroup, targets[1].Value} {
		scriptWindowSet(t, e, "Action", 0, "value1", strconv.FormatUint(uint64(value), 10))
	}
}

// The check itself, in both games' rows: only the group command row is held,
// and only on a reserved value.
func TestGroupOrderAllowedHoldsOnlyTheGroupCommandRow(t *testing.T) {
	for _, ops := range []scriptprofile.Ops{scriptprofile.OpsFirst, scriptprofile.OpsSecond} {
		row, ok := scriptprofile.GroupRow(ops)
		if !ok {
			t.Fatalf("ops %v have no group command row", ops)
		}
		types := [10]uint32{mapload.ScriptConst, mapload.ScriptGroup}
		for _, c := range []struct {
			opcode    uint32
			condition bool
			value     uint32
			refused   bool
		}{
			{row.ID, false, scriptprofile.PartyHeroesGroup, false},
			{row.ID, false, scriptprofile.PlayerGroupValue(1), true},
			{row.ID, false, scriptprofile.PlayerGroupValue(scriptprofile.FirstPlayers - 1), true},
			{row.ID, false, scriptprofile.PlayerGroupValue(scriptprofile.FirstPlayers), ops == scriptprofile.OpsSecond},
			{row.ID, false, scriptprofile.PlayerGroupValue(scriptprofile.MaxPlayers - 1), ops == scriptprofile.OpsSecond},
			{row.ID, false, scriptprofile.PlayerGroupValue(scriptprofile.MaxPlayers), false},
			{row.ID, false, 21, false},
			{row.ID, false, scriptprofile.PlayerGroupBase, false},
			{row.ID, true, scriptprofile.PartyHeroesGroup, false},
			{row.ID + 1, false, scriptprofile.PartyHeroesGroup, false},
		} {
			err := scriptGroupOrderAllowed(scriptprofile.For(ops, false), c.condition, c.opcode, types, [10]uint32{4, c.value})
			if (err != nil) != c.refused {
				t.Errorf("ops %v %+v: error %v", ops, c, err)
			}
		}
	}
}

// A paste into another map renumbers the clip's groups from the target's
// highest group id; when that id is the last one below the reserved values the
// paste is refused, and no pasted unit holds a reserved value.
func TestPasteGroupAllocatorNeverHandsOutAReservedValue(t *testing.T) {
	const scripted = 5
	src, _ := mapedit.New(groupMap(t, 2))
	if _, err := src.CloneRecord(mapedit.KindUnit, 0, 13*256+128, 13*256+128); err != nil {
		t.Fatal(err)
	}
	for _, f := range []struct{ i, g int64 }{{0, scripted}, {1, 0}, {2, scripted}} {
		if err := src.SetField(mapedit.KindUnit, int(f.i), "group", f.g); err != nil {
			t.Fatal(err)
		}
	}
	target, _ := mapedit.New(groupMap(t, 2))
	for target.Count(mapedit.KindUnit) > 1 {
		_ = target.Delete(mapedit.KindUnit, 1)
	}
	if err := target.SetField(mapedit.KindUnit, 0, "group", int64(scriptprofile.PlayerGroupBase)); err != nil {
		t.Fatal(err)
	}
	second := target.Bytes()

	e := groupEditor(t, src.Bytes())
	selectArea(e, image.Pt(11, 11), image.Pt(21, 21))
	_ = e.Key("copy")
	openSelectionMap(t, e, "second.alm", second)
	pasteAt(t, e, image.Pt(10, 10))
	got, _ := editedMap(t, e)
	for _, u := range got.Units {
		if target.Profile().ReservedGroup(u.GroupID) {
			t.Errorf("a pasted unit holds the reserved group %d", u.GroupID)
		}
	}
	if s := e.Message(); !strings.Contains(s, "no free group id") {
		t.Errorf("message %q: the paste was not refused for want of a group id", s)
	}
}
