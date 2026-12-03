package sim

import (
	"reflect"
	"slices"
	"testing"
)

func savedTwin(t *testing.T, w *World) *World {
	t.Helper()
	rows, err := w.NativeAreaSaveStates()
	if err != nil || len(rows) != 1 {
		t.Fatal("area fixture", rows, err)
	}
	r := rows[0]
	layer, ok := AreaArmLayer(w.SpellArm(r.Spell))
	if !ok {
		t.Fatal("area has no layer")
	}
	twin := new(World)
	if err := twin.UnmarshalBinary(mustMarshal(t, w)); err != nil {
		t.Fatal(err)
	}
	v := SavedSpellEffect{Class: "AreaEffect", AE48: [4]byte{0, r.Radius, r.Direction << 5, r.Stage}, AE4C: r.Remaining, AE44: &r.Payload}
	twin.effects, twin.effectOrder = nil, nil
	twin.savedSpellGraph = &SavedSpellGraph{Nodes: []SavedSpellNode{{Value: v, Spell: r.Spell}}, Roots: []uint32{1}}
	twin.savedWorldEffects = &SavedWorldEffects{Areas: []SavedAreaDriver{{ID: 1, Root: 0, Identity: 17, Key: r.Key, Layer: uint8(layer), Mode: r.Mode, Spell: r.Spell}}}
	twin.refreshSavedSpellGraph()
	planes := &SavedCellPlanes{}
	for k := range planes.CostKnown {
		planes.Cost[k], planes.CostKnown[k] = 8, 1
	}
	twin.savedCellPlanes = planes
	twin.paintSavedArea(0)
	return twin
}

func TestSavedAreaTicksLikeTheLiveAreaToTheEnd(t *testing.T) {
	for _, tc := range []struct {
		name string
		rule SpellRule
	}{
		{"cloud", SpellRule{ID: 7, Area: true, Distribution: distributionDiamond, Radius: 2, AreaDuration: 3,
			DamageMin: 3, DamageMax: 9, Damaging: true, TargetsUnit: true}},
		{"wall", SpellRule{ID: 3, Area: true, Distribution: distributionWall, Radius: 2, AreaDuration: 3,
			DamageMin: 3, DamageMax: 9, Damaging: true, TargetsUnit: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			live := hlWorld(t, 5, Relations{}, []SpellRule{tc.rule}, spEnt(1, 8, 8), spEnt(2, 9, 8), spEnt(3, 7, 9))
			if !live.landArea(tc.rule, 0, 0, false, 8, 6, 8, 8, nil) {
				t.Fatal("landing refused")
			}
			for range 20 {
				live.stepWorldSpellEffects(nil)
			}
			if len(live.effects) != 1 {
				t.Fatal("area did not survive to mid-life")
			}
			twin := savedTwin(t, live)
			hits := 0
			for tick := 0; len(live.effects) != 0 || twin.savedWorldEffects != nil && twin.savedWorldEffects.Areas[0].Root >= 0; tick++ {
				if tick > 200 {
					t.Fatal("area never ended")
				}
				liveLeft := live.effects[0].Remaining
				var twinLeft uint16
				if len(twin.savedSpellGraph.Nodes) != 0 {
					twinLeft = twin.savedSpellGraph.Nodes[0].Value.AE4C
				}
				if liveLeft != twinLeft {
					t.Fatalf("tick %d remaining %d != %d", tick, liveLeft, twinLeft)
				}
				live.stepWorldSpellEffects(nil)
				twin.stepWorldSpellEffects(nil)
				if !reflect.DeepEqual(live.Entities(), twin.Entities()) || live.RandomState() != twin.RandomState() ||
					!slices.Equal(live.ActiveEffects(), twin.ActiveEffects()) {
					t.Fatalf("tick %d: live and loaded area differ", tick)
				}
				if live.entities[0].HP < 100 {
					hits++
				}
				if len(live.effects) == 0 {
					break
				}
			}
			if hits == 0 {
				t.Fatal("no hit was compared")
			}
			if len(live.effects) != 0 || twin.savedWorldEffects != nil && twin.savedWorldEffects.Areas[0].Root >= 0 {
				t.Fatalf("areas ended on different ticks: live %d saved %+v %+v", len(live.effects), twin.savedWorldEffects, twin.savedSpellGraph)
			}
		})
	}
}
