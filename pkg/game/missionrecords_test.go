package game

import (
	"slices"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
)

func TestMissionScriptBindsOnlyPresentRecords(t *testing.T) {
	o := errorOptions()
	o.Type7Payload = areaScript([]scriptNode{
		{opcode: 2, id: 1, tags: []uint32{1}, values: []uint32{17}},
		{opcode: 19, id: 2, tags: []uint32{4, 3}, values: []uint32{99, 1}},
		{opcode: 6, id: 3, tags: []uint32{2}, values: []uint32{33}},
		{opcode: 4, id: 4},
		{opcode: 26, id: 5, tags: []uint32{9}, values: []uint32{7}},
	}, []scriptNode{
		{opcode: 0x10002, id: 1, tags: []uint32{1}, values: []uint32{8}},
		{opcode: 21, id: 2, tags: []uint32{9, 9}, values: []uint32{7, 9}},
		{opcode: 10, id: 3, tags: []uint32{3, 3}, values: []uint32{1, 3}},
		{opcode: 5, id: 4, tags: []uint32{4}, values: []uint32{10}},
		{opcode: 21, id: 5, tags: []uint32{9}, values: []uint32{7}},
		{opcode: 1, id: 6, tags: []uint32{2}, values: []uint32{20}},
		{opcode: 0x10003, id: 7},
		{opcode: 0x10002, id: 8, tags: []uint32{1}, values: []uint32{42}},
	}, []areaTrigger{{pairs: [][3]uint32{{2, 4, 0}, {7, 8, 0}}, acts: []uint32{2, 4, 5}}})
	editor := built(t, o, nil, nil)
	m, err := editor.Map()
	if err != nil {
		t.Fatal(err)
	}
	ms, err := StartMissionFrom(m, "map", 10, nil, mapload.DifficultyNormal, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(ms.OmittedActions, []uint32{2, 3}) || !slices.Equal(ms.OmittedChecks, []uint32{2, 3}) {
		t.Fatalf("omitted actions %v checks %v, want [2 3] each", ms.OmittedActions, ms.OmittedChecks)
	}
	s := ms.World.Script()
	c := s.Checks()
	if len(c) != 5 || !c[1].HasUnit || c[1].Unit != 0 || !c[2].HasStructure || c[2].Structure != 0 || !c[3].HasGroup {
		t.Fatalf("surviving checks %+v", c)
	}
	tr := s.Triggers()[0]
	if tr.Pairs[0].Left != 0 || tr.Pairs[0].Right != 1 || tr.Pairs[1].Left != 4 || tr.Pairs[1].Right != 4 ||
		tr.Instants[0] != 0 || tr.Instants[1] != 1 || tr.Instants[2] != 2 ||
		!slices.Equal(ms.Raises, []mapload.ScriptRaise{{Latch: 0, Event: 17}}) {
		t.Fatalf("trigger %+v raises %v", tr, ms.Raises)
	}
	saved := savedFileWithSession(t, 10, nil, 0, 1, 3, 4, 1)
	front := originalMissionFixture(missionSource{"scenario/10.alm": editor.Bytes()})
	loaded, report, err := loadOriginalMission(front, saved)
	if err != nil {
		t.Fatal(err)
	}
	if !report.SessionApplied || !slices.Equal(loaded.OmittedActions, []uint32{2, 3, 5}) ||
		!slices.Equal(loaded.OmittedChecks, []uint32{2, 3, 4, 5, 6}) {
		t.Fatalf("LOAD omitted %v and %v", loaded.OmittedActions, loaded.OmittedChecks)
	}
	w := loaded.World
	tr = w.Script().Triggers()[0]
	if tr.Pairs[0].Right != 0 || tr.Pairs[1].Left != 1 || tr.Instants[2] != 0 ||
		w.ScriptRegister(1) != 42 || !w.ScriptLatched(0) || len(loaded.Raises) != 2 {
		t.Fatalf("LOAD trigger %+v registers %v raises %v", tr, w.ScriptRegisters(), loaded.Raises)
	}
	if err := restoreCurrentScriptProgram(ms, nil, captureCurrentScriptProgram(w)); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(ms.Raises, loaded.Raises) {
		t.Fatalf("current program raises %v, want saved slots %v", ms.Raises, loaded.Raises)
	}
	// With the actor present, check the binder against the decoded admission plan.
	actors := []savedActor{{cell: 0x0c0c, runtimeID: 1, mapUnitID: 10}}
	sf, err := sav.Open(savedFileWithSession(t, 10, actors, 0, 1, 3, 4, 1))
	if err != nil {
		t.Fatal(err)
	}
	graph, err := sf.ActorGraph()
	if err != nil {
		t.Fatal(err)
	}
	registry, _, err := planOriginalActors(m, graph, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	src := &originalSource{sf: sf, hasSession: true, campaign: &originalCampaignDecode{}}
	load := originalLoad{ms: ms, src: src, registry: registry}
	if err := load.bindScriptRecords(); err != nil {
		t.Fatal(err)
	}
	checks := ms.World.Script().Checks()
	if len(checks) < 2 || !checks[1].HasUnit || checks[1].Unit != 0 || slices.Contains(ms.OmittedChecks, 4) {
		t.Fatalf("binding with unit 10 checks %+v, omitted %v", checks, ms.OmittedChecks)
	}
}

func TestMissionSackIDsFollowFirstGroundRecord(t *testing.T) {
	o := cleanOptions()
	o.Units = nil
	m := built(t, o, func(e *mapedit.Editor) {
		for _, x := range []uint32{20, 20, 12} {
			if _, err := e.Place(mapedit.KindLoot, e.GroundSack(x*256, 15*256, 0x101)); err != nil {
				t.Fatal(err)
			}
		}
	}, nil).Bytes()
	front := extendedScriptFront(t, m)
	w := openExtendedMission(t, front, 0)
	sacks := w.Sacks()
	if len(sacks) != 2 || sacks[0].X != 12 || sacks[1].X != 20 || len(sacks[1].Items) != 2 {
		t.Fatalf("ground records %+v", sacks)
	}
	if got := w.SackRuntimeIDs(); !slices.Equal(got, []uint32{3, 2}) || w.NextRuntimeID() != 4 {
		t.Fatalf("Sack IDs %v, next %d, want [3 2] then 4", got, w.NextRuntimeID())
	}
	raw := currentRuntimeSave(t, front)
	first, key := sackTokenAtCell(t, raw, 20, 15)
	second, other := sackTokenAtCell(t, raw, 12, 15)
	if first != 2 || second != 3 || key == 0 || other == 0 || key == other {
		t.Fatalf("saved Sacks %d/%#x %d/%#x", first, key, second, other)
	}
	back, _, err := loadOriginalMission(extendedScriptFront(t, m), raw)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(back.World.SackRuntimeIDs(), w.SackRuntimeIDs()) {
		t.Fatal("Sack IDs after restore", back.World.SackRuntimeIDs())
	}
}
