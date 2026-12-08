package game

import (
	"slices"
	"strings"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
)

// speakerUnitState is what the world holds of one bound unit when a mission
// opens: alive, dead with a body record, or gone with neither.
type speakerUnitState int

const (
	speakerUnitLive speakerUnitState = iota
	speakerUnitDead
	speakerUnitGone
)

// speakerLoadOpen opens s's map twice with the unit of script number unit in
// state: fresh on the whole map, and as a SAV load leaves the map after
// retainSavedActorPlacements withdrew the placements of absent units.
func speakerLoadOpen(t *testing.T, s *mapInspectionEdits, unit uint16, state speakerUnitState) (fresh, loaded *mapWorld) {
	t.Helper()
	model, err := mapedit.New(s.model.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	whole, err := model.Map()
	if err != nil {
		t.Fatal(err)
	}
	world := func() *sim.World {
		without := *whole
		if state != speakerUnitLive {
			without.Units = slices.DeleteFunc(slices.Clone(whole.Units), func(u alm.Unit) bool { return u.UnitID == unit })
		}
		w, err := mapload.FromALMWith(&without, s.inspector.table, openDifficulty)
		if err != nil {
			t.Fatal(err)
		}
		return w
	}
	here := s.speakerHere()
	held := s.inspector.table.Mods.Missions
	s.inspector.table.Mods.Missions = mod.MissionData{Missions: []mod.Mission{{Mod: here.mod, Map: here.path, Number: 1}}}
	t.Cleanup(func() { s.inspector.table.Mods.Missions = held })
	open := func(m *alm.Map, w *sim.World, doc *SnapshotSAVDocument, authored []alm.Unit) *mapWorld {
		return openMission(&Mission{Number: 1, Map: m, World: w, savedDocument: doc, authoredUnits: authored},
			s.inspector.table, s.inspector.units, worldFixtureViewer(t, m), s.inspector.archives.artSource(), nil, speakerFaces(s.inspector.table))
	}
	fresh = open(whole, world(), nil, nil)

	w := world()
	doc := &SnapshotSAVDocument{Document: &sav.DocumentData{World: &sav.DocumentWorldData{}}}
	graph := sav.SavedActorGraph{CurrentPopulation: true}
	for _, e := range w.EntityView() {
		if e.MapUnitID != 0 {
			graph.Actors = append(graph.Actors, sav.ActorRecord{CurrentEntity: true, Actor: sav.Actor{MapUnitID: e.MapUnitID}})
		}
	}
	var dead []sav.DeadActor
	if state == speakerUnitDead {
		dead = append(dead, sav.DeadActor{MapUnitID: unit})
	}
	retained := *whole
	retained.Units = slices.Clone(whole.Units)
	authored := retained.Units
	retainSavedActorPlacements(&retained, graph, dead, doc)
	if gone := state == speakerUnitGone; gone != (len(retained.Units) == len(whole.Units)-1) {
		t.Fatalf("the load kept %d of %d placements", len(retained.Units), len(whole.Units))
	}
	return fresh, open(&retained, w, doc, authored)
}

// A bound line shows the same on both sides of a save, whether the unit is
// alive, dead or gone from the world.
func TestBoundSpeakerLineAcrossSaveAndLoad(t *testing.T) {
	for _, c := range []struct {
		name  string
		state speakerUnitState
	}{{"live", speakerUnitLive}, {"dead", speakerUnitDead}, {"gone", speakerUnitGone}} {
		t.Run(c.name, func(t *testing.T) {
			s, _, second := twoFighterSpeakers(t)
			fresh, loaded := speakerLoadOpen(t, s, speakerSecondFighterNumber, c.state)
			before, after := shownFace(t, fresh, second), shownFace(t, loaded, second)
			if !holdsInk(before, pickFighterInk) {
				t.Error("the unit's line does not show the unit before the save")
			}
			if holdsInk(before, pickFighterInk) != holdsInk(after, pickFighterInk) ||
				holdsInk(before, speakerPictureInk) != holdsInk(after, speakerPictureInk) {
				t.Error("the line shows another picture after LOAD than before the save")
			}
		})
	}
}

// A record make speaker wrote (no picture) for a unit gone from the world has
// a face on both sides of the save.
func TestUnitSpeakerOfAGoneUnitHasAFaceAcrossLoad(t *testing.T) {
	_, s, _ := modSpeakerEditor(t)
	id, err := s.AddUnitSpeaker(speakerLady, "")
	if err != nil {
		t.Fatal(err)
	}
	fresh, loaded := speakerLoadOpen(t, s, speakerLadyNumber, speakerUnitGone)
	_, _, before := fresh.SpeakerFace(int(id))
	_, _, after := loaded.SpeakerFace(int(id))
	if !before || !after {
		t.Errorf("the gone unit's line has a face before the save %v, after LOAD %v", before, after)
	}
}

// A later mod that only renames a record bound to a unit of an earlier mod's
// map leaves the binding with the earlier mod.
func TestRenamedBoundRecordKeepsItsMod(t *testing.T) {
	a, err := mod.ParseSpeakers("a", mod.SpeakersFile, []byte("[[speaker]]\nid = 20001\nname = \"Lady\"\nmap = \"maps/m.alm\"\nunit = 3\n"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := mod.ParseSpeakers("b", mod.SpeakersFile, []byte("[[speaker]]\nid = 20001\nname = \"Dame\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	records, _, err := mod.MergeSpeakers(mod.SpeakerData{Speakers: append(a.Speakers, b.Speakers...), Order: mod.Precedence{"b": {"a"}}})
	if err != nil {
		t.Fatal(err)
	}
	layer, err := speakerLayer(records, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !(speakerMap{mod: "a", path: "maps/m.alm"}).holds(layer[0].Face.Unit) {
		t.Error("mod a's mission no longer holds the unit its record is bound to")
	}
	if !(speakerMap{mod: "a", path: "maps/m.alm"}).holds(layer[0].BoundUnit()) {
		t.Error("the editor's pick no longer holds the unit the record is bound to")
	}
}

// A message write that fails after make speaker wrote the unit's record
// leaves no record behind.
func TestFailedMessageWriteLeavesNoUnitRecord(t *testing.T) {
	e, s, _ := modSpeakerEditor(t)
	if _, err := s.ExtendScript(); err != nil {
		t.Fatal(err)
	}
	tool, _ := editorMCP(t, e)
	r := tool("write_message", map[string]any{"page": 1,
		"parts": []any{map[string]any{"body": "Hello", "speaker_unit": speakerLady},
			map[string]any{"body": "Bye", "speaker": 99999}}})
	if !r.IsError {
		t.Fatal("a part with no such speaker was accepted")
	}
	src, err := s.draftSpeakersFile()
	if err != nil {
		t.Fatal(err)
	}
	own, err := mod.ParseSpeakers("ambush", mod.SpeakersFile, src)
	if err != nil || len(own.Speakers) != 0 {
		t.Errorf("the draft holds %+v (%v) after the failed write", own.Speakers, err)
	}
}

// The editor finds a bound record the way the game does: a map path that
// differs only in case is the same map.
func TestEditorFindsABoundRecordByTheGamesRule(t *testing.T) {
	_, s, _ := modSpeakerEditor(t)
	if _, err := s.AddUnitSpeaker(speakerLady, ""); err != nil {
		t.Fatal(err)
	}
	entries := s.inspector.table.NPCCatalog.Entries
	for k := range entries {
		if entries[k].Bound {
			entries[k].Map = strings.ToUpper(entries[k].Map)
		}
	}
	if _, ok := s.boundSpeaker(speakerLady); !ok {
		t.Error("a record bound to the unit by a path in another case is not found")
	}
}
