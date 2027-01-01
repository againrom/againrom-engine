package game

import (
	"bytes"
	"cmp"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"unsafe"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// missionField is a field two Worlds of the second game may hold otherwise,
// one as it was played and one as a LOAD of its mission file gives it.
type missionField struct {
	// name is the type and the field, or emptyList.
	name string
	// when limits the entry to two values that say the same. A and b hold the
	// field; done is that both actors around them are bodies past their fall.
	when func(a, b reflect.Value, done bool) bool
	why  string
}

// emptyList is the entry for a list or a map: an empty one for an absent one.
const emptyList = "[]"

// missionFields is every difference the comparison admits. Any other field of
// the World and of what it holds, a new one too, must be equal.
var missionFields = []missionField{
	{emptyList, nil, "the World ranges over its lists and asks their length; a LOAD makes none where a play leaves an empty one"},

	{"World.loadedRecord", nil, "which kind of file the World came from, for the next SAVE"},
	{"World.savedCommands", nil, "the command blocks of the loaded records, for the next SAVE"},
	{"World.cellChain", nil, "the order of the file's cell records, for the next SAVE. Each LOAD and SAVE turns the records of one bucket around, as the original does (R2-ENGINE-2391), so it never settles"},
	{"World.struck", nil, "the victim of the last blow, a word of the next SAVE"},
	{"World.heldSpells", nil, "a link of the loaded records, for the next SAVE"},
	{"Entity.AdmittedBookSpell", nil, "a word of the record: the step writes it and SAVE alone reads it"},
	{"SavedDiaryEntry.Remaining", nil, "the rest of a kill count's record; the count itself is compared"},
	{"SourceBinding.ArchiveIndex", nil, "the number of a record in its file"},
	{"SavedGroupMember.Archive", nil, "the number of a record in its file"},
	{"SavedGroupReference.Archive", nil, "the number of a record in its file"},
	{"OriginalDeadSource.ArchiveIndex", nil, "the number of a record in its file"},
	{"SavedStructure.ArchiveIndex", nil, "the number of a record in its file"},

	{"World.savedObjects", nil, "the numbers of the file's things, with their values a second time; the things themselves are compared. After it a sack can lie in another order, with the same counts, prices and weight (DIV-7969): checkMissionThings"},
	{"ItemInstance.ObjectID", nil, "the number of a thing in savedObjects (DIV-7969)"},
	{"Sack.ObjectID", nil, "the number of a sack in savedObjects (DIV-7969)"},
	{"Sack.runtimeID", otherSackRow, "of a sack with a row in savedObjects the row holds it"},
	{"Sack.Index", otherSackRow, "of a sack with a row in savedObjects the row holds it"},

	{"ScrollCast.Reservation", otherScrollRow, "the handle by which savedObjects keeps a scroll with a number while its cast runs; a scroll without one is kept by the cast alone"},
	{"World.removedNativeBases", basesInRecords, "the record of a body that left the field, for the next SAVE; a LOAD keeps it in originalDead"},

	{"SavedCellRecord.HasEmbeddedKey", sameCellKey, "a SAVE writes the cell's own key for a record without one (sav.ProfileKeeps.CellEmbeddedKeys); the step reads neither"},
	{"SavedCellRecord.EmbeddedKey", sameCellKey, "a SAVE writes the cell's own key for a record without one (sav.ProfileKeeps.CellEmbeddedKeys); the step reads neither"},
	{"World.savedStructureCells", sameBuildings, "a cell without a building is the price of its record, for the next SAVE; the step reads those with one"},
	{"SavedStructure.Class", pointerRecord, "the class of its record, for the next SAVE; the step reads the kind and the action"},
	{"SavedStructure.Pointer6C", pointerRecord, "the word of a Pointer's record; Structure.UseAmount is the action the step runs, and is compared"},
	{"SourceBinding.GroupIndex", nil, "the Group a unit's record stood in, for the next SAVE; Entity.Group is the one that acts"},
	{"SourceBinding.GroupSelector", nil, "the number of that Group"},
	{"SourceBinding.GroupOwnerKey", nil, "the Player of that Group"},
	{"SourceBinding.GroupOwnerSlot", nil, "the slot of that Player"},
	{"SourceBinding.GroupOwnerResolved", nil, "whether the file had that Player"},
	{"SourceBinding.RuntimeID", numberOfBody, "the number of a body; a LOAD keeps it in originalDead, and its readers ask both"},
	{"World.originalDead", sameDead, "the dead of the file; a LOAD puts here those the play kept as units or in the other two lists"},
	{"World.currentTerminalActors", sameDead, "the dead of the play that left the field"},
	{"World.deadBodies", sameDead, "their bodies; the step asks for what they wear and carry and for their cell"},
	{"World.groups", groupsSaved, "the Groups as an entry builds them; the step reads World.savedGroups"},

	{"Decision.Decide", bothBound, "a function of a mod's program, bound to each game; Decision.Digest names the program and is compared"},
	{"Decision.Trace", bothBound, "a function of that program"},
	{"Decision.Reject", bothBound, "a function of that program"},
	{"Table.StartSlots", nil, "how a new mission builds its World; the item table behind the words of scripts keeps it, and only that building reads it"},
	{"Table.DocumentCellPlanes", nil, "how a LOAD builds its World; as Table.StartSlots"},
	{"scriptInputs.acted", nil, "whether the last function asked changed a unit; each question clears it before its answer is read"},
	{"scriptInputs.listens", nil, "whether an event has a function; each step sets it at its start, and it gives the lists room alone"},
	{"scriptWords.creatures", nil, "the creatures scripts have named, each built again from its row when it is absent"},
	{"scriptWords.asked", nil, "the same creatures by the names asked"},
	{"World.activityCache", nil, "counted again when it is absent"},
	{"World.areaCostLive", nil, "whether areaCosts is counted; each step sets it before a walk"},
	{"World.turnSteps", nil, "who has stepped in this part of the tick; its start empties it"},
	{"World.blowMarksRead", nil, "whose marks this tick has read; its start empties it"},
	{"World.engageDrew", nil, "who has drawn in this group pass; its start empties it"},
	{"World.actorTraversal", sameOrder, "absent it is the order of the entities"},
	{"World.autoCastSetting", sameAutoCast, "a Player without a setting has the game's own, which SAVE writes for him"},
	{"SavedActorOrder.Raw", sameOrderWords, "the number of a Spell in savedObjects (DIV-7969): the cast names its spell itself, SAVE writes the number of the record, and no step reads the word"},
	{"ItemInstance.LoadedWord", sameCode, "the mark of a record whose code word is zero, on a thing whose code says no more"},
	{"ActorLoad.InsertIndex", sameInsertIndex, "a new pack's end has a word of each game; both say that the next thing goes last"},
	{"World.reuse", sessionPool, "the units that left the field in this session, whose numbers it gives again; a LOAD begins a session, with none"},
	{"CurrentROM2Policy.CellOrder", nil, "World.cellChain in the policy"},
	{"CurrentROM2Policy.Commands", nil, "World.savedCommands in the policy"},
	{"CurrentROM2Policy.CellExtras", samePolicyCells, "the keys of SavedCellRecord in the policy, where a record is named for its key too"},

	{"Entity.ActionClock", bodyDone, "a body begins no action"},
	{"Entity.SuppressCorpseLoot", bodyDone, "the drop is behind it"},
	{"Entity.GoldChance", bodyDone, "the drop is behind it"},
	{"Entity.TreasureMin", bodyDone, "the drop is behind it"},
	{"Entity.TreasureMax", bodyDone, "the drop is behind it"},
	{"Entity.DeathItem", bodyDone, "the drop is behind it"},
	{"Entity.HasKillCredit", bodyDone, "the kill is paid"},
	{"Entity.KillCreditSource", bodyDone, "the kill is paid"},
	{"Entity.DamageBase", bodyDone, "a body strikes no blow, and what is raised from it takes its template's"},
	{"Entity.DamageSpread", bodyDone, "a body strikes no blow, and what is raised from it takes its template's"},
}

func otherSackRow(a, b reflect.Value, _ bool) bool {
	return a.Addr().Interface().(*sim.Sack).ObjectID != b.Addr().Interface().(*sim.Sack).ObjectID
}

func otherScrollRow(a, b reflect.Value, _ bool) bool {
	return a.Addr().Interface().(*sim.ScrollCast).Item.ObjectID != b.Addr().Interface().(*sim.ScrollCast).Item.ObjectID
}

// basesInRecords: a body with a basis in one World alone has its record in the
// other, and one with a basis in both has the same.
func basesInRecords(a, b reflect.Value, _ bool) bool {
	x, y := a.Addr().Interface().(*sim.World), b.Addr().Interface().(*sim.World)
	covers := func(w, other *sim.World) bool {
		held := map[sim.EntityID]sim.NativeActorBasis{}
		for _, r := range other.RemovedNativeActorBases() {
			held[r.ID] = r.Basis
		}
		dead := other.OriginalDeadActors()
		return !slices.ContainsFunc(w.RemovedNativeActorBases(), func(r sim.NativeActorBasisRecord) bool {
			if basis, both := held[r.ID]; both {
				return basis != r.Basis
			}
			return !slices.ContainsFunc(dead, func(d sim.OriginalDeadRecord) bool { return d.ID == r.ID })
		})
	}
	return covers(x, y) && covers(y, x)
}

// sameOrderWords: the orders differ in the number of the Spell alone, which one
// World has and the other lacks.
func sameOrderWords(a, b reflect.Value, _ bool) bool {
	x, y := a.Addr().Interface().(*sim.SavedActorOrder).Raw, b.Addr().Interface().(*sim.SavedActorOrder).Raw
	var none [4]byte
	if [4]byte(x[0x30:0x34]) != none && [4]byte(y[0x30:0x34]) != none {
		return false
	}
	copy(x[0x30:0x34], none[:])
	copy(y[0x30:0x34], none[:])
	return x == y
}

// sameCellKey: a SAVE writes one key for both records.
func sameCellKey(a, b reflect.Value, _ bool) bool {
	key := func(v reflect.Value) uint16 {
		r := v.Addr().Interface().(*sim.SavedCellRecord)
		if r.HasEmbeddedKey {
			return r.EmbeddedKey
		}
		return r.Cell
	}
	return key(a) == key(b)
}

// bothBound: two decisions of the rules have the same functions.
func bothBound(a, b reflect.Value, _ bool) bool {
	for _, name := range []string{"Decide", "Trace", "Reject"} {
		if a.FieldByName(name).IsNil() != b.FieldByName(name).IsNil() {
			return false
		}
	}
	return true
}

// finishedBody is the stage of a body that is off the map.
const finishedBody = 5

// goneBody is what play can ask of a dead unit that is no actor of the World
// any more: where it lies, what it wears and carries, and, of one still on the
// map, the record it decays and rises by.
type goneBody struct {
	cell    uint16
	worn    [sim.EquipSlots]uint16
	carried []sim.ItemStack
	record  *sim.OriginalDeadRecord
}

func goneBodies(w *sim.World) map[sim.EntityID]goneBody {
	out := map[sim.EntityID]goneBody{}
	for _, r := range w.CurrentTerminalActors() {
		if !r.LeavesNoBody() {
			out[r.ID] = goneBody{cell: r.Cell}
		}
	}
	for _, r := range w.OriginalDeadActors() {
		if _, actor := w.Entity(r.ID); actor {
			continue
		}
		b := goneBody{cell: r.Current.Cell}
		if r.Current.Stage != finishedBody {
			r.Source.ArchiveIndex = 0
			b.record = &r
		}
		out[r.ID] = b
	}
	for _, r := range w.DeadBodies() {
		b, gone := out[r.ID]
		if !gone && !r.HoldsItems() {
			continue
		}
		for slot, item := range r.Worn {
			b.worn[slot] = item.Code
		}
		for _, s := range r.Carried {
			s.NativeRecord, s.LoadedWord = nil, 0
			b.carried = append(b.carried, s)
		}
		out[r.ID] = b
	}
	return out
}

// sameDead: the same bodies lie in the same order, and those that are no actors
// say the same.
func sameDead(a, b reflect.Value, _ bool) bool {
	x, y := a.Addr().Interface().(*sim.World), b.Addr().Interface().(*sim.World)
	return slices.Equal(x.DeadList(), y.DeadList()) && reflect.DeepEqual(goneBodies(x), goneBodies(y))
}

// groupsSaved: both Worlds have the Groups the step reads.
func groupsSaved(a, b reflect.Value, _ bool) bool {
	return !a.FieldByName("savedGroups").IsNil() && !b.FieldByName("savedGroups").IsNil()
}

// sameBuildings: the cells with a building are the same.
func sameBuildings(a, b reflect.Value, _ bool) bool {
	built := func(w reflect.Value) []sim.SavedStructureCell {
		_, cells, _ := w.Addr().Interface().(*sim.World).SavedStructures()
		return slices.DeleteFunc(cells, func(c sim.SavedStructureCell) bool { return !c.HasStructure })
	}
	return slices.Equal(built(a), built(b))
}

// pointerRecord: one building of a Pointer's kind, held as a Building where the
// file had it so and as a Pointer in a file of ours.
func pointerRecord(a, b reflect.Value, _ bool) bool {
	x, y := a.Addr().Interface().(*sim.SavedStructure), b.Addr().Interface().(*sim.SavedStructure)
	return x.Kind == y.Kind && sim.PointerKind(uint16(x.Kind)) &&
		(x.Class == sim.SavedBuilding && y.Class == sim.SavedPointer || x.Class == sim.SavedPointer && y.Class == sim.SavedBuilding)
}

// numberOfBody: of two bodies one has its number in originalDead.
func numberOfBody(a, b reflect.Value, done bool) bool {
	return done && (a.FieldByName("RuntimeID").IsZero() || b.FieldByName("RuntimeID").IsZero())
}

func sameOrder(a, b reflect.Value, _ bool) bool {
	return slices.Equal(a.Addr().Interface().(*sim.World).ActorTraversal(), b.Addr().Interface().(*sim.World).ActorTraversal())
}

func sameAutoCast(a, b reflect.Value, _ bool) bool {
	x, y := a.Addr().Interface().(*sim.World), b.Addr().Interface().(*sim.World)
	for p := range uint32(a.FieldByName("autoCastSetting").Len()) {
		if x.AutoCast(p) != y.AutoCast(p) {
			return false
		}
	}
	return true
}

func sameCode(a, b reflect.Value, _ bool) bool {
	return a.Addr().Interface().(*sim.ItemInstance).LoadedWord.Coded() == b.Addr().Interface().(*sim.ItemInstance).LoadedWord.Coded()
}

func sameInsertIndex(a, b reflect.Value, _ bool) bool {
	return sim.PackIndexOf(a.Addr().Interface().(*sim.ActorLoad).InsertIndex) == sim.PackIndexOf(b.Addr().Interface().(*sim.ActorLoad).InsertIndex)
}

func sessionPool(a, b reflect.Value, _ bool) bool {
	return len(a.Addr().Interface().(*sim.World).ReuseList()) == 0 || len(b.Addr().Interface().(*sim.World).ReuseList()) == 0
}

// samePolicyCells: the rows say the same but for a key that is the cell's own.
func samePolicyCells(a, b reflect.Value, _ bool) bool {
	rows := func(v reflect.Value) (out []sim.CurrentROM2CellExtra) {
		for _, r := range v.Addr().Interface().(*sim.CurrentROM2Policy).CellExtras {
			if r.HasEmbeddedKey && r.EmbeddedKey == r.Cell {
				r.HasEmbeddedKey, r.EmbeddedKey = false, 0
			}
			if r != (sim.CurrentROM2CellExtra{Cell: r.Cell}) {
				out = append(out, r)
			}
		}
		return out
	}
	return slices.Equal(rows(a), rows(b))
}

func bodyDone(_, _ reflect.Value, done bool) bool { return done }

// deadMissionFields are the entries that name no field of a World. The item
// table is behind an interface, sim.ScriptWords, which its type does not show.
func deadMissionFields(entries []missionField) (dead []string) {
	named := map[string]bool{emptyList: true}
	seen := map[reflect.Type]bool{}
	var visit func(reflect.Type)
	visit = func(t reflect.Type) {
		if seen[t] {
			return
		}
		seen[t] = true
		switch t.Kind() {
		case reflect.Map:
			visit(t.Key())
			visit(t.Elem())
		case reflect.Pointer, reflect.Slice, reflect.Array:
			visit(t.Elem())
		case reflect.Struct:
			for i := range t.NumField() {
				named[t.Name()+"."+t.Field(i).Name] = true
				visit(t.Field(i).Type)
			}
		}
	}
	visit(reflect.TypeFor[sim.World]())
	visit(reflect.TypeFor[mapload.Table]())
	visit(reflect.TypeFor[sim.CurrentROM2Policy]())
	visit(reflect.TypeOf(mapload.NewScriptWords(nil)))
	for _, f := range entries {
		if !named[f.name] {
			dead = append(dead, f.name)
		}
	}
	return dead
}

var missionFieldsByName = sync.OnceValue(func() map[string]missionField {
	out := map[string]missionField{}
	for _, f := range missionFields {
		out[f.name] = f
	}
	return out
})

// missionDiff walks two values and keeps the differences by their field, the
// first of each and how many follow.
type missionDiff struct {
	// only are the entries of missionFields that count, nil for all.
	only  []string
	first map[string]string
	count map[string]int
	seen  map[[2]unsafe.Pointer]bool
	done  bool
}

func newMissionDiff(only []string) *missionDiff {
	return &missionDiff{only: only, first: map[string]string{}, count: map[string]int{}, seen: map[[2]unsafe.Pointer]bool{}}
}

// lines are the differences found, one line each.
func (d *missionDiff) lines() (lines []string) {
	for _, path := range slices.Sorted(maps.Keys(d.first)) {
		lines = append(lines, fmt.Sprintf("%s, %d times: %s", path, d.count[path], d.first[path]))
	}
	return lines
}

// admits reports whether missionFields lets the field name of a and b differ.
func (d *missionDiff) admits(name string, a, b reflect.Value) bool {
	entry, ok := missionFieldsByName()[name]
	return ok && (d.only == nil || slices.Contains(d.only, name)) && (entry.when == nil || entry.when(a, b, d.done))
}

func (d *missionDiff) say(path string, a, b any) {
	if d.count[path]++; d.count[path] == 1 {
		d.first[path] = fmt.Sprintf("%v / %v", a, b)
	}
}

// openField is v, a field of an addressable struct, to be read as an exported
// one is.
func openField(v reflect.Value) reflect.Value {
	if v.CanInterface() {
		return v
	}
	return reflect.NewAt(v.Type(), unsafe.Pointer(v.UnsafeAddr())).Elem()
}

func fieldOfWorld(w *sim.World, name string) reflect.Value {
	return openField(reflect.ValueOf(w).Elem().FieldByName(name))
}

// addressed is v, or a copy of it where it has no address.
func addressed(v reflect.Value) reflect.Value {
	if v.CanAddr() {
		return v
	}
	c := reflect.New(v.Type()).Elem()
	c.Set(v)
	return c
}

func (d *missionDiff) walk(path string, a, b reflect.Value) {
	if a.Comparable() && b.Comparable() && a.Equal(b) {
		return
	}
	switch a.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Func:
		if a.IsNil() || b.IsNil() {
			if a.IsNil() != b.IsNil() {
				d.say(path, presence(a), presence(b))
			}
			return
		}
	}
	switch a.Kind() {
	case reflect.Pointer:
		pair := [2]unsafe.Pointer{a.UnsafePointer(), b.UnsafePointer()}
		if pair[0] != pair[1] && !d.seen[pair] {
			d.seen[pair] = true
			d.walk(path, a.Elem(), b.Elem())
		}
	case reflect.Interface:
		if x, y := a.Elem(), b.Elem(); x.Type() != y.Type() {
			d.say(path, x.Type(), y.Type())
		} else {
			d.walk(path, addressed(x), addressed(y))
		}
	case reflect.Func:
		// One function of the engine, bound to each World.
		if a.Pointer() != b.Pointer() {
			d.say(path, "a function", "another")
		}
	case reflect.Struct:
		d.fields(path, a, b)
	case reflect.Slice, reflect.Array:
		if a.Len() != b.Len() {
			d.say(path+".len", a.Len(), b.Len())
			return
		}
		if a.Kind() == reflect.Slice && a.Type().Elem().Kind() == reflect.Uint8 && bytes.Equal(a.Bytes(), b.Bytes()) {
			return
		}
		for i := range a.Len() {
			d.walk(path+"[]", addressed(a.Index(i)), addressed(b.Index(i)))
		}
	case reflect.Map:
		if a.Len() != b.Len() {
			d.say(path+".len", a.Len(), b.Len())
		}
		for _, k := range a.MapKeys() {
			if y := b.MapIndex(k); y.IsValid() {
				d.walk(path+"[]", addressed(a.MapIndex(k)), addressed(y))
			} else {
				d.say(path+"[]", k, "absent")
			}
		}
	default:
		d.say(path, a, b)
	}
}

func presence(v reflect.Value) string {
	if v.IsNil() {
		return "absent"
	}
	return "present"
}

func (d *missionDiff) fields(path string, a, b reflect.Value) {
	if x, ok := a.Addr().Interface().(*sim.Entity); ok {
		around := d.done
		d.done = x.CorpseDecayed && !x.Alive()
		y := b.Addr().Interface().(*sim.Entity)
		d.done = d.done && y.CorpseDecayed && !y.Alive()
		defer func() { d.done = around }()
	}
	t := a.Type()
	for i := range t.NumField() {
		if d.admits(t.Name()+"."+t.Field(i).Name, a, b) {
			continue
		}
		x, y := openField(a.Field(i)), openField(b.Field(i))
		if k := x.Kind(); (k == reflect.Slice || k == reflect.Map) && x.Len() == 0 && y.Len() == 0 {
			continue // emptyList
		}
		d.walk(path+"."+t.Field(i).Name, x, y)
	}
}

// missionDifferences are the fields of played and loaded that differ and that
// missionFields does not admit, one line each.
func missionDifferences(played, loaded *sim.World) []string {
	d := newMissionDiff(nil)
	d.walk("World", reflect.ValueOf(played).Elem(), reflect.ValueOf(loaded).Elem())
	return d.lines()
}

// assertMissionWorldEqual: loaded, the LOAD of a mission file of the second
// game, holds every field as played does, but for missionFields.
func assertMissionWorldEqual(t testing.TB, played, loaded *sim.World, cut string) {
	t.Helper()
	if dead := deadMissionFields(missionFields); len(dead) != 0 {
		t.Fatalf("missionFields names what no World has: %v", dead)
	}
	if lines := missionDifferences(played, loaded); len(lines) != 0 {
		t.Fatalf("%s: %d fields differ, played / loaded:\n%s", cut, len(lines), strings.Join(lines, "\n"))
	}
}

// assertMissionActorsEqual is assertMissionWorldEqual for the actors alone.
func assertMissionActorsEqual(t testing.TB, played, loaded *sim.World, cut string) {
	t.Helper()
	lines := slices.DeleteFunc(missionDifferences(played, loaded), func(l string) bool { return !strings.HasPrefix(l, "World.entities") })
	if len(lines) != 0 {
		t.Fatalf("%s: %d fields of the actors differ, played / loaded:\n%s", cut, len(lines), strings.Join(lines, "\n"))
	}
}

// checkMissionComparison: the comparison names each field of a World, of a
// unit, of a thing and of a sack that alone is changed, unless missionFields
// has it, and an entry without its field is found.
func checkMissionComparison(t *testing.T) {
	t.Helper()
	if dead := deadMissionFields(append(slices.Clone(missionFields), missionField{name: "World.noSuchField"})); !slices.Equal(dead, []string{"World.noSuchField"}) {
		t.Errorf("entries without a field: %v", dead)
	}
	holds := map[string]func(*sim.World) reflect.Value{
		"World": func(w *sim.World) reflect.Value { return reflect.ValueOf(w).Elem() },
	}
	for list, elem := range map[string]any{"entities": sim.Entity{}, "sacks": sim.Sack{}, "equipment": [sim.EquipSlots]sim.ItemInstance{}} {
		holds["World."+list+"[]"] = func(w *sim.World) reflect.Value {
			field := openField(reflect.ValueOf(w).Elem().FieldByName(list))
			field.Set(reflect.Append(field, addressed(reflect.ValueOf(elem))))
			return field.Index(0)
		}
	}
	for path, of := range holds {
		probe := of(new(sim.World))
		if probe.Kind() == reflect.Array {
			probe, path = probe.Index(0), path+"[]"
		}
		for i := range probe.NumField() {
			name := probe.Type().Field(i).Name
			if _, named := missionFieldsByName()[probe.Type().Name()+"."+name]; named {
				continue
			}
			played, loaded := new(sim.World), new(sim.World)
			of(played)
			v := of(loaded)
			if v.Kind() == reflect.Array {
				v = v.Index(0)
			}
			if !changeValue(openField(v.Field(i))) {
				t.Errorf("%s.%s: no other value is known of a %s", path, name, probe.Type().Field(i).Type)
				continue
			}
			lines := missionDifferences(played, loaded)
			if !slices.ContainsFunc(lines, func(l string) bool { return strings.HasPrefix(l, path+"."+name) }) {
				t.Errorf("%s.%s: a changed value is not found: %v", path, name, cmp.Or(strings.Join(lines, "; "), "no difference"))
			}
		}
	}
}

// changeValue gives v, a zero value, another one outside missionFields.
func changeValue(v reflect.Value) bool {
	switch t := v.Type(); t.Kind() {
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		v.SetInt(1)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		v.SetUint(1)
	case reflect.Float32, reflect.Float64:
		v.SetFloat(1)
	case reflect.String:
		v.SetString("other")
	case reflect.Slice:
		v.Set(reflect.MakeSlice(t, 1, 1))
	case reflect.Map:
		v.Set(reflect.MakeMap(t))
		v.SetMapIndex(reflect.New(t.Key()).Elem(), reflect.New(t.Elem()).Elem())
	case reflect.Pointer:
		v.Set(reflect.New(t.Elem()))
	case reflect.Func:
		v.Set(reflect.MakeFunc(t, func([]reflect.Value) []reflect.Value { panic("not called") }))
	case reflect.Array:
		return v.Len() != 0 && changeValue(v.Index(0))
	case reflect.Struct:
		for i := range t.NumField() {
			if _, named := missionFieldsByName()[t.Name()+"."+t.Field(i).Name]; !named && changeValue(openField(v.Field(i))) {
				return true
			}
		}
		return false
	default:
		return false
	}
	return true
}
