package game

import (
	"image"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/ui"
)

// secondRowOf is a units or humans row of the second-game fixture with the
// type id column the game builds an actor from.
func secondRowOf(name string, serverID int32, typeSlot, idSlot, length int, typeID int32) dbEntry {
	p := make([]int32, length)
	p[4] = 80
	p[idSlot] = serverID
	p[typeSlot] = typeID
	return dbEntry{name: name, params: p}
}

// secondHostWithRows is secondHost over a table that holds the units rows
// Goblin_Pike (600), Goblin_Axe (602, not on the map) and Typeless (603, type
// id 0), and the humans rows 2113, 2114 and 2115 (not on the map).
func secondHostWithRows(t *testing.T) (*MapInspector, *mapInspectionEdits) {
	t.Helper()
	x := secondTestInspector(t)
	unit := func(name string, id, typeID int32) dbEntry { return secondRowOf(name, id, 0x1d, 55, 62, typeID) }
	human := func(name string, id, typeID int32) dbEntry { return secondRowOf(name, id, 0x10, 24, 26, typeID) }
	x.table.Units = dbCollection{{}, unit("Goblin_Pike", 600, 1), unit("Goblin_Pike.2", 601, 1), unit("Goblin_Axe", 602, 9), unit("Typeless", 603, 0), unit("Minus", 604, -1)}
	x.table.Humans = dbCollection{{}, human("2F_Knight1", 2113, 1), human("2A_Knight1", 2114, 1), human("2B_Knight3", 2115, 1)}
	d, err := x.inspect(secondFixtureMap(), "second.alm")
	if err != nil {
		t.Fatal(err)
	}
	return x, d.Edits.(*mapInspectionEdits)
}

// secondIdentityOf is the identity choice value of the units or humans row name.
func secondIdentityOf(t *testing.T, x *MapInspector, host *mapInspectionEdits, name string) int64 {
	t.Helper()
	for _, c := range host.NewRecordStep(ui.InspectionNewRecord{Kind: ui.KindUnit}, "identity").Choices {
		id, ok := x.identityOf(c.Value)
		if !ok {
			continue
		}
		if (id.Kind == mapload.UnitCreature && x.table.Units.EntryName(id.Row) == name) || (id.Kind == mapload.UnitPerson && x.table.Humans.EntryName(id.Row) == name) {
			return c.Value
		}
	}
	t.Fatalf("the unit palette lists no %s", name)
	return 0
}

// A second-game group is the pair of its owner and its number: the group step
// is on, offers the lowest number the unit's owner does not hold, and two
// owners may hold one number.
func TestSecondGroupStepIsScopedToTheOwner(t *testing.T) {
	x, host := secondHostWithRows(t)
	// Unit 1 (owner 2) takes group 1, a number owner 1 does not hold.
	if _, err := host.SetUnitsGroup([]ui.RecordRef{{Kind: ui.KindUnit, Index: 1}}, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := host.SetUnitsGroup([]ui.RecordRef{{Kind: ui.KindUnit, Index: 0}}, 1); err != nil {
		t.Fatalf("two owners could not hold group 1: %v", err)
	}
	identity := secondIdentityOf(t, x, host, "Goblin_Pike")
	r := ui.InspectionNewRecord{Kind: ui.KindUnit, Values: []ui.InspectionFieldValue{{Key: "identity", Value: identity}, {Key: "owner", Value: 1}}}
	if step := host.NewRecordStep(r, "group"); step.Absent {
		t.Fatal("the group step is off for a second-game unit")
	}
	if host.FreeGroup() != 2 || host.FreeGroupOf(1) != 2 {
		t.Fatalf("both owners hold group 1: map %d, owner 1 %d, want 2 and 2", host.FreeGroup(), host.FreeGroupOf(1))
	}
	if _, err := host.SetUnitsGroup([]ui.RecordRef{{Kind: ui.KindUnit, Index: 0}}, 5); err != nil {
		t.Fatal(err)
	}
	if got := host.NewRecordStep(r, "group").Value; got != 1 {
		t.Fatalf("the group step offers %d for owner 1, want 1: owner 1 holds 5 and owner 2 holds 1", got)
	}
	r.Values[1].Value = 2
	if got := host.NewRecordStep(r, "group").Value; got != 2 {
		t.Fatalf("the group step offers %d for owner 2, want 2: it holds 1", got)
	}
	r.Values[1].Value = 1
	r.Cell, r.HasCell = image.Pt(20, 20), true
	r.Values = append(r.Values, ui.InspectionFieldValue{Key: "group", Value: 1})
	before := host.model.Count(mapedit.KindUnit)
	if _, err := host.AddRecord(r); err != nil {
		t.Fatal(err)
	}
	if g, err := host.model.FieldValue(mapedit.KindUnit, before, "group"); err != nil || g != 1 {
		t.Fatalf("the new unit's group is %d, %v; want 1", g, err)
	}
}

// A unit of a definition the map holds no unit of is placed with the owner,
// group and definition the player gave, an empty flags word and the
// definition's health; a person carries the person bit; a definition row whose
// type id is 0 is refused. The saved map resolves the new unit.
func TestSecondNewUnitOfADefinitionTheMapLacks(t *testing.T) {
	x, host := secondHostWithRows(t)
	count := host.model.Count(mapedit.KindUnit)
	want := map[string]int64{"definition": 602, "owner": 2, "group": 0, "hp": -1, "hpmax": -1, "flags": 0, "field10": 0, "person": 0}
	if _, err := host.AddUnitIdentity(image.Pt(20, 20), secondIdentityOf(t, x, host, "Goblin_Axe")); err != nil {
		t.Fatal(err)
	}
	for key, w := range want {
		if got, err := host.model.FieldValue(mapedit.KindUnit, count, key); err != nil || got != w {
			t.Errorf("new creature %s = %d, %v; want %d", key, got, err, w)
		}
	}
	view, err := host.model.Map()
	if err != nil {
		t.Fatal(err)
	}
	if got := view.Units[count]; got.ClassID != 9 || got.ClassSubID != 0 {
		t.Errorf("new creature class %d, sub %d; want the definition's type id 9 and sub 0", got.ClassID, got.ClassSubID)
	}
	// A person carries the person bit and its Humans row's keys
	// (R2-ENGINE-2654); a type id of 0 or below is refused and writes nothing.
	if _, err := host.AddUnitIdentity(image.Pt(22, 20), secondIdentityOf(t, x, host, "2B_Knight3")); err != nil {
		t.Fatal(err)
	}
	count++
	for key, w := range map[string]int64{"definition": 2115, "field08": 1, "person": 1, "flags": 0x10, "hp": -1} {
		if got, err := host.model.FieldValue(mapedit.KindUnit, count, key); err != nil || got != w {
			t.Errorf("new person %s = %d, %v; want %d", key, got, err, w)
		}
	}
	for _, name := range []string{"Typeless", "Minus"} {
		_, err := host.AddUnitIdentity(image.Pt(20, 22), secondIdentityOf(t, x, host, name))
		if err == nil || host.model.Count(mapedit.KindUnit) != count+1 {
			t.Fatalf("%s was placed: %v", name, err)
		}
	}
	saved, err := host.model.SaveBytes()
	if err != nil {
		t.Fatal(err)
	}
	d, err := x.inspect(saved, "saved.alm")
	if err != nil {
		t.Fatal(err)
	}
	// The fixture has no art, so a resolved unit reads back with the art
	// warning of the units the map held before.
	var held, added []ui.InspectionRecord
	for _, r := range d.Records {
		switch {
		case r.Kind == ui.KindUnit && r.Index < count-1:
			held = append(held, r)
		case r.Kind == ui.KindUnit:
			added = append(added, r)
		}
	}
	if len(added) != 2 || added[0].Warning != held[0].Warning || added[1].Warning != held[0].Warning {
		t.Fatalf("the saved map's new units read back as %+v, the held ones as %+v", added, held)
	}
}

// The switches name bit 0x10 of the word at 0x0c and bits 1, 2, 4 and 8 of the
// word at 0x10: setting one changes that bit alone, and the window says what
// the bit does.
func TestSecondUnitSwitchesChangeOneBit(t *testing.T) {
	_, host := secondHost(t)
	if _, err := host.SetFields(ui.KindUnit, 0, []ui.InspectionFieldValue{{Key: "field10", Value: 0x30}}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		key  string
		word string
		want int64
	}{{"offer1", "field10", 0x31}, {"offer2", "field10", 0x33}, {"offer4", "field10", 0x37}, {"nodrop", "field10", 0x3f}, {"person", "flags", 0x10}} {
		before, _ := host.model.FieldValue(mapedit.KindUnit, 0, "field10")
		other, _ := host.model.FieldValue(mapedit.KindUnit, 0, "flags")
		if _, err := host.SetFields(ui.KindUnit, 0, []ui.InspectionFieldValue{{Key: c.key, Value: 1}}); err != nil {
			t.Fatal(err)
		}
		if got, _ := host.model.FieldValue(mapedit.KindUnit, 0, c.word); got != c.want {
			t.Errorf("%s on: %s = %#x, want %#x (field10 was %#x, flags %#x)", c.key, c.word, got, c.want, before, other)
		}
	}
	fields := host.Fields(ui.KindUnit, 0)
	i := slices.IndexFunc(fields, func(f ui.InspectionField) bool { return f.Key == "nodrop" })
	if i < 0 || len(fields[i].Choices) != 2 || !strings.Contains(fields[i].Meaning, "drops no bag or gold") {
		t.Fatalf("the no-drop switch is %+v", fields[max(i, 0)])
	}
	if _, err := host.SetFields(ui.KindUnit, 0, []ui.InspectionFieldValue{{Key: "nodrop", Value: 0}}); err != nil {
		t.Fatal(err)
	}
	if got, _ := host.model.FieldValue(mapedit.KindUnit, 0, "field10"); got != 0x37 {
		t.Errorf("no-drop off leaves field10 at %#x, want 0x37", got)
	}
}

// The second game's unit window says what the definition gives and that the
// record replaces only the health, not the first game's scaling statement.
func TestSecondUnitWindowSaysWhatTheDefinitionGives(t *testing.T) {
	x, _ := secondHost(t)
	d, err := x.inspect(secondFixtureMap(), "second.alm")
	if err != nil {
		t.Fatal(err)
	}
	var text []string
	for _, r := range d.Records {
		if r.Kind == ui.KindUnit && r.Index == 0 {
			for _, l := range r.Lines {
				text = append(text, l.Text)
			}
		}
	}
	all := strings.Join(text, "\n")
	if !strings.Contains(all, "What the definition gives") || !strings.Contains(all, "The record holds the owner, group, flags and health") || strings.Contains(all, "Normal applies no scaling") {
		t.Fatalf("the unit window reads %q", all)
	}
}

// The paste note counts a group by its owner and number on a second-game map,
// and by number alone on a first-game map.
func TestSecondPastedGroupsCountOwnersApart(t *testing.T) {
	_, host := secondHostWithRows(t)
	for i := 0; i < 2; i++ {
		if _, err := host.SetUnitsGroup([]ui.RecordRef{{Kind: ui.KindUnit, Index: i}}, 77); err != nil {
			t.Fatal(err)
		}
	}
	clip, _, err := host.CopyRecords([]ui.RecordRef{{Kind: ui.KindUnit, Index: 0}, {Kind: ui.KindUnit, Index: 1}})
	if err != nil {
		t.Fatal(err)
	}
	allocated, err := host.pasteGroups(clip.(*selectionClip), false)
	if err != nil || len(allocated) != 2 {
		t.Fatalf("two owners need separate group numbers on paste: %v, %v", allocated, err)
	}
	fresh := map[[2]int64]int64{{1, 5}: 77}
	if got := pastedGroups(host.model, fresh, rowFor(host.model)); got != 2 {
		t.Errorf("two owners' groups of number 77 counted %d by owner, want 2", got)
	}
	byNumber := *rowFor(host.model)
	byNumber.groups = groupsOfMap
	if got := pastedGroups(host.model, fresh, &byNumber); got != 1 {
		t.Errorf("counted %d by number, want 1", got)
	}
}
