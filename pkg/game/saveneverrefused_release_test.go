package game

import (
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unsafe"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// brokenValues are every settable number and flag under v by its path, each
// with a write that sets it to value k of an impossible or a left-over one.
func brokenValues(path string, v reflect.Value, k int, out map[string]func()) {
	switch v.Kind() {
	case reflect.Struct:
		for i := range v.NumField() {
			f := v.Field(i)
			brokenValues(path+"."+v.Type().Field(i).Name, reflect.NewAt(f.Type(), unsafe.Pointer(f.UnsafeAddr())).Elem(), k, out)
		}
	case reflect.Array:
		if v.Len() > 0 {
			brokenValues(path+"[0]", v.Index(0), k, out)
		}
	case reflect.Bool:
		out[path] = func() { v.SetBool(!v.Bool()) }
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		out[path] = func() { v.SetInt([]int64{math.MaxInt64 >> (64 - v.Type().Bits()), -1, 1}[k]) }
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		out[path] = func() { v.SetUint([]uint64{math.MaxUint64 >> (64 - v.Type().Bits()), 7, 1}[k]) }
	}
}

// hidden is field name of the World, to write what no rule of play writes.
func hidden(w *sim.World, name string) reflect.Value {
	f := reflect.ValueOf(w).Elem().FieldByName(name)
	return reflect.NewAt(f.Type(), unsafe.Pointer(f.UnsafeAddr())).Elem()
}

// The owner's first rule: no state of the running game refuses a SAVE, what a
// SAVE writes a LOAD opens, and the game that opened saves again. Every field
// of a unit gets an impossible value and a left-over one, a unit apiece, and
// every list of the World a second row of one it holds; the running World
// itself stays as it was.
func TestReleaseSAVIsNeverRefused(t *testing.T) {
	f := releaseFront(t)
	f.SetDeterministicFrames(true)
	f.Options = OptionsStore{}
	var app *ui.App
	if f.campaign().continuations.bank {
		f, app = settleSecondMission(t, f, 10)
	} else {
		app = f.App("save never refused")
		app.Layout(1024, 768)
		if err := app.OpenMission(f.MissionOpener(10)); err != nil {
			t.Fatal(err)
		}
	}
	for range 50 {
		f.live.tick()
	}
	onMap := true
	spoil := func(*Snapshot) {}
	save := func(what string) []byte {
		t.Helper()
		var before []sim.Entity
		if onMap {
			before = f.live.world.Entities()
		}
		var raw []byte
		if err := f.captureSave(captureTimer, onMap, func(s Snapshot, label string) (err error) {
			spoil(&s)
			raw, _, err = f.playerMissionSave(s, label)
			return err
		}); err != nil {
			t.Errorf("%s: SAVE refused: %v", what, err)
			return nil
		}
		if onMap && !reflect.DeepEqual(before, f.live.world.Entities()) {
			t.Errorf("%s: SAVE changed the running World", what)
		}
		return raw
	}
	load := func(what string, raw []byte) bool {
		t.Helper()
		if raw == nil {
			return false
		}
		open, town, err := f.loadSaveFile("game0001.sav", func(string) ([]byte, error) { return raw, nil })
		if err == nil && !town {
			err = app.OpenMission(open)
		}
		if err != nil || town == onMap {
			t.Errorf("%s: the SAV does not open: town %t, %v", what, town, err)
			return false
		}
		return true
	}
	// Every round breaks the same game: the one good holds.
	var good []byte
	round := func(what string) {
		t.Helper()
		if load(what, save(what)) {
			save(what + ", saved again")
		}
		if good != nil && !load("the game without "+what, good) {
			t.FailNow()
		}
	}
	round("the mission as it runs")
	good = save("the game to break")

	hero := func() *sim.Entity {
		all := hidden(f.live.world, "entities").Interface().([]sim.Entity)
		return &all[slices.IndexFunc(all, func(e sim.Entity) bool { return e.ID == f.live.mission.ids[0] })]
	}
	e := hero()
	e.ActorState, e.PatrolHeadX, e.PatrolHeadY, e.PatrolTailX, e.PatrolTailY, e.PatrolLeg = 12, 95, 119, 95, 84, 1
	round("the ring of a patrol that ended")

	hero().OffMap = true
	round("the hero off the map")

	for k := range 3 {
		var paths []string
		for at := 0; at == 0 || at < len(paths); {
			units := hidden(f.live.world, "entities").Interface().([]sim.Entity)
			paths = paths[:0]
			all := map[string]func(){}
			brokenValues("", reflect.ValueOf(&units[0]).Elem(), k, all)
			for p := range all {
				if p != ".ID" {
					paths = append(paths, p)
				}
			}
			slices.Sort(paths)
			var broke []string
			for i := range units {
				if at == len(paths) || slices.Contains(f.live.mission.ids, units[i].ID) {
					continue
				}
				own := map[string]func(){}
				brokenValues("", reflect.ValueOf(&units[i]).Elem(), k, own)
				own[paths[at]]()
				broke = append(broke, paths[at])
				at++
			}
			round(fmt.Sprintf("value %d of %s", k, strings.Join(broke, " ")))
		}
	}

	world := reflect.TypeFor[sim.World]()
	for i := range world.NumField() {
		if field := world.Field(i); field.Type.Kind() == reflect.Slice && field.Name != "grid" && field.Name != "cost" && field.Name != "height" {
			if list := hidden(f.live.world, field.Name); list.Len() != 0 {
				list.Set(reflect.Append(list.Slice3(0, list.Len(), list.Len()), list.Index(list.Len()-1)))
				round("a second row of " + field.Name)
			}
		}
	}

	// What stands beside the World costs the World nothing.
	type spoiled struct {
		name string
		of   func(*Snapshot)
	}
	beside := func(rows []spoiled, kept func() bool) {
		t.Helper()
		for _, row := range rows {
			spoil = row.of
			raw := save(row.name)
			spoil = func(*Snapshot) {}
			if load(row.name, raw) && !kept() {
				t.Errorf("%s: the SAV lost more than that", row.name)
			}
		}
	}
	session := []spoiled{
		{"an offer taken twice", func(s *Snapshot) { s.Taken = []SnapshotOffer{{Chapter: 1}, {Chapter: 1}, {Chapter: -1}} }},
		{"missions won out of order", func(s *Snapshot) { s.Won = append([]int{3, 3, -1}, s.Won...) }},
		{"companions given out of order", func(s *Snapshot) { s.ConsumedHeroGrants = append([]int{0, -1}, s.ConsumedHeroGrants...) }},
		{"a shortcut of two kinds", func(s *Snapshot) { s.QuickSpells[0] = ui.Shortcut{Spell: 1, Item: "both"} }},
		{"no mission of the documents", func(s *Snapshot) { s.DocumentMission = -1 }},
	}
	load("the game to break", good)
	units := len(f.live.world.Entities())
	beside(append(slices.Clone(session),
		spoiled{"a screen of no size", func(s *Snapshot) {
			if a := s.ApplicationState; a != nil {
				view := *a
				view.View.Zoom, view.View.PeriodUS = math.NaN(), -1
				s.ApplicationState = &view
			}
		}},
		spoiled{"a visual identity twice", func(s *Snapshot) {
			s.Residue.VisualIdentities = []SnapshotVisualIdentity{{}, {}}
		}},
		spoiled{"a document of no version", func(s *Snapshot) { s.SavedDocument = &SnapshotSAVDocument{} }},
		spoiled{"a campaign in another place", func(s *Snapshot) {
			if s.second != nil {
				s.second = s.second.clone()
				s.second.Current = currentSecondLocation{placeTown, 1}
			}
		}},
	), func() bool { return len(f.live.world.Entities()) == units })

	// The town, with every field of its hero broken in turn.
	onMap = false
	f.Carried = f.LiveParty()
	if f.Town.second != nil {
		f.Town.second.current = partyPlace{kind: placeTown, id: 1}
	} else {
		f.Town.open, f.Town.main, f.Town.progress = true, 30, nil
	}
	good = nil
	round("the town")
	beside(append(slices.Clone(session),
		spoiled{"the World of a mission", func(s *Snapshot) { s.World = []byte{1} }},
		spoiled{"the notices of a mission", func(s *Snapshot) { s.Residue.PendingMessages = []int32{2, 3} }},
	), func() bool { return len(f.Carried) != 0 })
	whole := mapload.CloneParty(f.Carried)
	for k := range 3 {
		all := map[string]func(){}
		brokenValues("", reflect.ValueOf(&f.Carried[0]).Elem(), k, all)
		for _, path := range slices.Sorted(maps.Keys(all)) {
			f.Carried = mapload.CloneParty(whole)
			own := map[string]func(){}
			brokenValues("", reflect.ValueOf(&f.Carried[0]).Elem(), k, own)
			own[path]()
			load(path, save(fmt.Sprintf("value %d of the hero's %s", k, path)))
		}
	}
}
