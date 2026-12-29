package sim

import (
	"reflect"
	"slices"
	"testing"
)

func init() {
	worldMethods = append(worldMethods, "LiveHero", "LiveSettings", "LiveValue", "MaySetLive", "SeatLiveSettings", "SetLiveHost")
	slices.Sort(worldMethods)
	worldWriters = append(worldWriters, "SeatLiveSettings", "SetLiveHost")
	id, field := reflect.ValueOf(EntityID(7)), reflect.ValueOf(int32(0))
	worldArgReaders["LiveHero"] = []reflect.Value{id}
	worldArgReaders["LiveValue"] = []reflect.Value{id, field}
	worldArgReaders["MaySetLive"] = []reflect.Value{reflect.Zero(reflect.TypeFor[Command]())}
}

func TestWhatAHeroWasGivenLeavesWithHim(t *testing.T) {
	const (
		sharedField int32 = 0
		heroField   int32 = 1
		sharedValue int32 = 7
		hero0Value  int32 = 3
		hero1Value  int32 = 5
		doll0Value  int32 = 1001
		doll1Value  int32 = 1002
	)
	build := func(t *testing.T) *World {
		t.Helper()
		w := mustWorld(t, 7, Bounds{Width: 16, Height: 16}, []Entity{
			{ID: 0, X: 4, Y: 4, HP: 20, MaxHP: 20, Speed: 1},
			{ID: 1, X: 6, Y: 6, HP: 20, MaxHP: 20, Speed: 1},
			{ID: 2, X: 8, Y: 8, HP: 20, MaxHP: 20, Speed: 1},
		})
		fields := slices.Grow(w.Rules().LiveFields(), 2)[:2]
		fields[sharedField].Mod, fields[sharedField].Key = "test", "shared"
		fields[sharedField].Min, fields[sharedField].Max = 0, 10
		fields[heroField].Mod, fields[heroField].Key = "test", "hero"
		fields[heroField].Hero = true
		fields[heroField].Min, fields[heroField].Max = 0, 10
		w.SetRules(w.Rules().WithLiveFields(fields, "hero-settings"))
		if err := w.SeatLiveSettings([]LiveSetting{
			{Actor: 0, Field: sharedField, Value: sharedValue},
			{Actor: 0, Field: heroField, Value: hero0Value},
			{Actor: 1, Field: heroField, Value: hero1Value},
		}); err != nil {
			t.Fatal(err)
		}
		if err := w.SeatMissionDolls([]MissionDoll{
			{Unit: 0, Doll: doll0Value},
			{Unit: 1, Doll: doll1Value},
		}); err != nil {
			t.Fatal(err)
		}
		return w
	}
	checkLeave := func(t *testing.T, gone, kept EntityID, keptValue int32) {
		t.Helper()
		w := build(t)
		rows := w.LiveSettings()
		dolls := w.MissionDolls()
		before := *w
		if !w.remove([]EntityID{gone}) {
			t.Fatal("remove")
		}
		want := []LiveSetting{
			{Actor: 0, Field: sharedField, Value: sharedValue},
			{Actor: kept, Field: heroField, Value: keptValue},
		}
		if !slices.Equal(w.LiveSettings(), want) {
			t.Fatalf("after removing %d: %+v, want %+v", gone, w.LiveSettings(), want)
		}
		if !slices.Equal(before.LiveSettings(), rows) {
			t.Fatalf("the copy reads %+v, want %+v", before.LiveSettings(), rows)
		}
		keptDoll := doll0Value
		if kept == 1 {
			keptDoll = doll1Value
		}
		wantDolls := []MissionDoll{{Unit: kept, Doll: keptDoll}}
		if !slices.Equal(w.MissionDolls(), wantDolls) {
			t.Fatalf("after removing %d: dolls %+v, want %+v", gone, w.MissionDolls(), wantDolls)
		}
		if !slices.Equal(before.MissionDolls(), dolls) {
			t.Fatalf("the copy reads dolls %+v, want %+v", before.MissionDolls(), dolls)
		}
		raw, err := w.MarshalBinary()
		if err != nil {
			t.Fatal(err)
		}
		back := build(t)
		if err = back.RestoreSession(raw, w.SessionWords()); err != nil {
			t.Fatal(err)
		}
		if back.Hash() != w.Hash() {
			t.Fatal("the restored world differs")
		}
	}
	t.Run("one hero", func(t *testing.T) { checkLeave(t, 1, 0, hero0Value) })
	t.Run("hero zero", func(t *testing.T) { checkLeave(t, 0, 1, hero1Value) })
	t.Run("return", func(t *testing.T) {
		w := build(t)
		before := w.LiveSettings()
		dolls := w.MissionDolls()
		i := indexOfEntity(w.entities, 1)
		e := &w.entities[i]
		e.setCurrentHealth(-50)
		e.CorpseDecayed = true
		w.returnHero(i, CellPoint{X: e.X, Y: e.Y})
		if back, ok := w.Entity(1); !ok || !back.Alive() {
			t.Fatal("the hero did not return")
		}
		if !slices.Equal(w.LiveSettings(), before) {
			t.Fatalf("after the return: %+v, want %+v", w.LiveSettings(), before)
		}
		if !slices.Equal(w.MissionDolls(), dolls) {
			t.Fatalf("after the return: dolls %+v, want %+v", w.MissionDolls(), dolls)
		}
	})
}
