package game

import (
	"bytes"
	"cmp"
	"encoding/gob"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// sampleFields are the entries of missionFields that a sample of a played game
// and one of the LOAD of its file may hold otherwise: the numbers of things,
// and what the records are kept by for the next SAVE. The list is closed. Every
// other entry of missionFields must be equal in a sample.
var sampleFields = []string{
	"World.savedObjects", "ItemInstance.ObjectID", "Sack.ObjectID", "Sack.runtimeID", "Sack.Index", "ItemInstance.LoadedWord",
	"SavedCellRecord.HasEmbeddedKey", "SavedCellRecord.EmbeddedKey", "World.cellChain", "World.savedCommands", "World.heldSpells",
	"World.loadedRecord", "Table.StartSlots", "Table.DocumentCellPlanes", "World.activityCache", "World.areaCostLive", "World.groups",
	"CurrentROM2Policy.CellOrder", "CurrentROM2Policy.Commands", "CurrentROM2Policy.CellExtras", "World.autoCastSetting",
}

// openedSample is a sample with its World and its party out of their bytes.
type openedSample struct {
	secondSaveSample
	world *sim.World
	party []mapload.PartyMember
}

func openSample(s secondSaveSample) (openedSample, error) {
	o := openedSample{secondSaveSample: s, world: new(sim.World)}
	if err := o.world.UnmarshalBinary(s.World); err != nil {
		return o, fmt.Errorf("World: %w", err)
	}
	for i, raw := range s.Party {
		var p mapload.PartyMember
		if err := gob.NewDecoder(bytes.NewReader(raw)).Decode(&p); err != nil {
			return o, fmt.Errorf("Party: member %d: %w", i, err)
		}
		o.party = append(o.party, p)
	}
	return o, nil
}

// secondSampleDifferences are the differences of want and got, one line each
// that begins with the field: the World, the party and the policy field by
// field but for sampleFields, everything else as it is.
func secondSampleDifferences(want, got secondSaveSample) []string {
	a, err := openSample(want)
	if err != nil {
		return []string{err.Error()}
	}
	b, err := openSample(got)
	if err != nil {
		return []string{err.Error()}
	}
	return a.differences(b)
}

func (a openedSample) differences(b openedSample) []string {
	d := newMissionDiff(sampleFields)
	d.walk("World", reflect.ValueOf(a.world).Elem(), reflect.ValueOf(b.world).Elem())
	d.walk("Party", reflect.ValueOf(a.party), reflect.ValueOf(b.party))
	d.walk("Policy", reflect.ValueOf(a.Policy), reflect.ValueOf(b.Policy))
	lines := d.lines()
	if x, y := sampleThings(a.world), sampleThings(b.world); !maps.Equal(x, y) {
		lines = append(lines, fmt.Sprintf("Things: %v / %v", x, y))
	}
	if bytes.Equal(a.World, b.World) && a.Hash != b.Hash {
		lines = append(lines, fmt.Sprintf("Hash: %x / %x of the same bytes", a.Hash, b.Hash))
	}
	x, y := a.secondSaveSample, b.secondSaveSample
	for _, s := range []*secondSaveSample{&x, &y} {
		s.World, s.Hash, s.Party, s.Policy = nil, 0, nil, nil
	}
	u, v := reflect.ValueOf(x), reflect.ValueOf(y)
	for i := range u.NumField() {
		if p, q := u.Field(i).Interface(), v.Field(i).Interface(); !reflect.DeepEqual(p, q) {
			lines = append(lines, fmt.Sprintf("%s: %s / %s", u.Type().Field(i).Name, shortValue(p), shortValue(q)))
		}
	}
	return lines
}

func shortValue(v any) string {
	s := fmt.Sprint(v)
	if len(s) > 160 {
		return s[:160] + "..."
	}
	return s
}

// sampleThings are the counts of w's things by their place and by what they
// are, and its gold: equal ones may lie in one stack or in two.
func sampleThings(w *sim.World) map[string]int64 {
	out := map[string]int64{}
	add := func(place string, it sim.ItemInstance, n uint32) {
		if !it.Empty() {
			out[fmt.Sprintf("%s %#04x/%d%v price %d", place, it.Code, it.Own, it.Effects, it.Price)] += int64(n)
		}
	}
	for _, e := range w.Entities() {
		place := fmt.Sprint("unit ", e.ID)
		stacks, _ := w.CarriedStacks(e.ID)
		for _, s := range stacks {
			add(place, s.Instance(), s.Count)
		}
		worn, _ := w.EquippedItems(e.ID)
		for _, it := range worn {
			add(place, it, 1)
		}
	}
	for _, s := range w.Sacks() {
		place := fmt.Sprintf("sack %d/%d", s.X, s.Y)
		out[place+" gold"] += s.Gold
		for _, it := range s.ItemInstances {
			add(place, it, 1)
		}
	}
	for slot := range uint32(16) {
		out[fmt.Sprint("purse ", slot)] = w.Balance(slot)
	}
	return out
}

// sampleWorldDifferences are the differences of the Worlds of two samples.
func sampleWorldDifferences(want, got []byte) []string {
	return secondSampleDifferences(secondSaveSample{World: want}, secondSaveSample{World: got})
}

// loadedWorldDifferences are those of a played World and of the LOAD of its
// file. The first game's World must have the same hash.
func loadedWorldDifferences(t *testing.T, played, loaded *sim.World) []string {
	t.Helper()
	if playsSecondGame(played) {
		return sampleWorldDifferences(marshalWorld(t, played), marshalWorld(t, loaded))
	}
	if x, y := played.Hash(), loaded.Hash(); x != y {
		return []string{fmt.Sprintf("Hash: %x / %x", x, y)}
	}
	return nil
}

// secondAssertUnchanged: got is the game of want after what must change
// nothing in it, so nothing may differ, the bytes of the World included.
func secondAssertUnchanged(t *testing.T, want, got secondSaveSample) {
	t.Helper()
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("the game has changed: %s", cmp.Or(strings.Join(secondSampleDifferences(want, got), "\n"), "in a field that a LOAD may change"))
	}
}

// samplePartyBytes is the party of f's mission with what its units have now.
func samplePartyBytes(t *testing.T, f *FrontEnd) (out [][]byte) {
	t.Helper()
	for _, p := range mapload.CarryParty(f.live.mission.party, f.live.world, f.live.mission.ids) {
		var raw bytes.Buffer
		if err := gob.NewEncoder(&raw).Encode(p); err != nil {
			t.Fatal(err)
		}
		out = append(out, raw.Bytes())
	}
	return out
}

// checkSampleComparison: the comparison of two samples names one changed field
// of a game, admits the number of a thing, and admits no entry of missionFields
// outside its list.
func checkSampleComparison(t *testing.T) {
	t.Helper()
	for _, name := range sampleFields {
		if _, ok := missionFieldsByName()[name]; !ok {
			t.Errorf("%s of the samples is no entry of missionFields", name)
		}
	}
	f, app, screen, _ := secondBagFrontOf(t, secondBagSample(), secondGuardMission())
	secondBagEnter(t, f, app, screen)
	for range 4 {
		f.live.tick()
	}
	sample := secondSaveSample{World: marshalWorld(t, f.live.world), Hash: f.live.world.Hash(), Gold: f.Town.gold,
		Party: samplePartyBytes(t, f), PartyIDs: slices.Clone(f.live.mission.ids), Policy: f.live.world.CurrentPolicy().ROM2}
	if len(sample.Party) < 2 || len(sample.PartyIDs) < 2 || sample.Policy == nil {
		t.Fatalf("the sample has %d members, %d numbers and the policy %v", len(sample.Party), len(sample.PartyIDs), sample.Policy != nil)
	}
	open := func() openedSample {
		t.Helper()
		o, err := openSample(sample)
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	field := func(o *openedSample, name string) reflect.Value { return fieldOfWorld(o.world, name) }
	unit := func(o *openedSample) *sim.Entity {
		return field(o, "entities").Index(0).Addr().Interface().(*sim.Entity)
	}
	stack := func(o *openedSample) *sim.ItemStack {
		for _, pack := range field(o, "carried").Interface().([][]sim.ItemStack) {
			if len(pack) != 0 {
				return &pack[0]
			}
		}
		t.Fatal("nobody carries a thing")
		return nil
	}
	for _, spoiled := range []struct {
		what, name string
		change     func(*openedSample)
	}{
		{"nothing", "", func(*openedSample) {}},
		{"the number of a thing", "", func(o *openedSample) { stack(o).ObjectID++ }},
		{"a unit that is gone", "World.entities.len", func(o *openedSample) { u := field(o, "entities"); u.SetLen(u.Len() - 1) }},
		{"the X of a unit", "World.entities[].X", func(o *openedSample) { unit(o).X++ }},
		{"the target of a unit", "World.entities[].TargetX", func(o *openedSample) { unit(o).TargetX++ }},
		{"the order of a unit", "World.entities[].HeldOrder.Kind", func(o *openedSample) { unit(o).HeldOrder.Kind++ }},
		{"the health of a unit", "World.entities[].HP", func(o *openedSample) { unit(o).HP-- }},
		{"the last step of a unit", "World.entities[].TransitTotal", func(o *openedSample) { unit(o).TransitTotal++ }},
		{"the count of a stack", "World.carried[][].Count", func(o *openedSample) { stack(o).Count++ }},
		{"the sum of the things", "Things", func(o *openedSample) { stack(o).Count++ }},
		{"the gold of a Player", "World.purses[]", func(o *openedSample) { p := field(o, "purses").Index(0); p.SetInt(p.Int() + 1) }},
		{"the victim of the last blow", "World.struck", func(o *openedSample) {
			if !changeValue(field(o, "struck")) {
				t.Error("no other value is known of World.struck")
			}
		}},
		{"the gold of the campaign", "Gold", func(o *openedSample) { o.Gold++ }},
		{"the ID of a member", "Party[].ID", func(o *openedSample) { o.party[1].ID += " other" }},
		{"a place in the numbers of the party", "PartyIDs", func(o *openedSample) {
			o.PartyIDs = []sim.EntityID{sample.PartyIDs[1], sample.PartyIDs[0]}
		}},
		{"the hash of the same bytes", "Hash", func(o *openedSample) { o.Hash++ }},
	} {
		other := open()
		spoiled.change(&other)
		lines := open().differences(other)
		if spoiled.name == "" && len(lines) != 0 {
			t.Errorf("%s: %s", spoiled.what, strings.Join(lines, "\n"))
		}
		if spoiled.name != "" && !slices.ContainsFunc(lines, func(l string) bool { return strings.HasPrefix(l, spoiled.name) }) {
			t.Errorf("%s: %s is not named: %s", spoiled.what, spoiled.name, cmp.Or(strings.Join(lines, "\n"), "no difference"))
		}
	}
	hurt := open()
	if err := hurt.world.HeadlessDamage(sample.PartyIDs[0], 1); err != nil {
		t.Fatal(err)
	}
	other := sample
	other.World, other.Hash = marshalWorld(t, hurt.world), hurt.world.Hash()
	if lines := secondSampleDifferences(sample, other); !slices.ContainsFunc(lines, func(l string) bool { return strings.HasPrefix(l, "World.entities[].HP") }) {
		t.Errorf("the health in the bytes of a World is not named: %v", lines)
	}
}
