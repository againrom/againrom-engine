package game

import (
	"bytes"
	"encoding/json"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

func TestCurrentDyingAdmissionKeepsOrdinaryTimer(t *testing.T) {
	for _, current := range []bool{false, true} {
		actor := &poolFixtureActor{mapID: 91, cell: 0x100f, stage: 1, hp: 65528, maxHP: 31, timer: 7}
		file, err := sav.Open(savedContainer(poolFixtureBody([]*poolFixturePlayer{{groups: [][]*poolFixtureActor{{actor}}}}, nil)))
		if err != nil {
			t.Fatal(err)
		}
		graph, err := file.ActorGraph()
		if err != nil || len(graph.Actors) != 1 || !graph.Actors[0].Dying() {
			t.Fatal("ordinary dying fixture", graph, err)
		}
		a := graph.Actors[0]
		a.CurrentEntity = current
		registry := &originalActorRegistry{actors: []originalActorBinding{{Source: a, ID: 0}}, groups: graph.Groups,
			sources: graph.Actors, byOff: map[int]int{a.Off: 0}}
		// A mission start runs one session step, and an admission needs an
		// unadvanced World, so the fixture builds the map actor alone.
		world, err := sim.NewWorld(1, sim.Bounds{Width: 32, Height: 32}, sim.ModeCanonical, nil, []sim.Entity{{ID: 0, X: 0x0f, Y: 0x10, HP: 31, MaxHP: 31}})
		if err != nil {
			t.Fatal(err)
		}
		ms := &Mission{World: world, Start: mapload.Start{Roster: map[sim.EntityID]mapload.PartyMember{}}}
		if err := admitOriginalActorRegistry(ms, registry, actorRegistryTable()); err != nil {
			t.Fatal("dying admission", current, err)
		}
		e := ms.World.Entities()[0]
		if e.ID != 0 || e.HP != -8 || e.MaxHP != 31 || e.Decay != sim.DecayFallen || e.Dwell != 7 {
			t.Fatalf("current=%t changed ordinary dying tuple: %+v", current, e)
		}
		if err := ms.World.ImportOriginalDyingActors([]sim.OriginalDyingActor{{ID: 0, HP: -8, Timer: 7}}); err != nil {
			t.Fatal("ordinary cleanup no longer accepts its construction tuple", current, err)
		}
	}
	// A struck unit keeps its pending fall when LOAD numbers the units anew: the
	// file calls it 0 and its healthy neighbour 1, the registry the reverse.
	struck := &poolFixtureActor{mapID: 91, cell: 0x100f, hp: 65535, maxHP: 31}
	healthy := &poolFixtureActor{mapID: 92, cell: 0x1012, hp: 31, maxHP: 31}
	file, err := sav.Open(savedContainer(poolFixtureBody([]*poolFixturePlayer{{groups: [][]*poolFixtureActor{{struck, healthy}}}}, nil)))
	if err != nil {
		t.Fatal(err)
	}
	graph, err := file.ActorGraph()
	if err != nil || len(graph.Actors) != 2 || !graph.Actors[0].Struck() {
		t.Fatal("struck fixture", graph, err)
	}
	registry := &originalActorRegistry{groups: graph.Groups, sources: graph.Actors, byOff: map[int]int{}}
	doc := &sav.DocumentData{}
	actions := currentActionData{Version: 1, Values: map[sim.EntityID]sim.ActorValues{0: {CheatKilled: true}, 1: {}}}
	for i, a := range graph.Actors {
		a.CurrentEntity = true
		registry.byOff[a.Off] = i
		registry.actors = append(registry.actors, originalActorBinding{Source: a, ID: sim.EntityID(1 - i)})
		doc.Objects = append(doc.Objects, sav.DocumentRecordData{Class: "Unit", Values: []sav.DocumentValueData{
			{Name: "Identity", Value: a.Identity}, {Name: "Health", Value: uint32(uint16(a.HP))}, {Name: "HealthMax", Value: 31}}})
		actions.Bindings = append(actions.Bindings, currentActionBinding{ID: sim.EntityID(i), Object: archiveIndex(i + 1)})
		actions.Actions.Actors = append(actions.Actions.Actors, sim.ActorContinuation{Entity: sim.EntityID(i)})
	}
	leaf, err := json.Marshal(actions)
	if err != nil {
		t.Fatal(err)
	}
	if err := sav.SetNativeActions(&doc.State, leaf); err != nil {
		t.Fatal(err)
	}
	world, err := sim.NewWorld(1, sim.Bounds{Width: 32, Height: 32}, sim.ModeCanonical, nil,
		[]sim.Entity{{ID: 0, X: 0x12, Y: 0x10, HP: 31, MaxHP: 31}, {ID: 1, X: 0x0f, Y: 0x10, HP: 31, MaxHP: 31}})
	if err != nil {
		t.Fatal(err)
	}
	ms := &Mission{World: world, Start: mapload.Start{Roster: map[sim.EntityID]mapload.PartyMember{}}}
	if err := admitOriginalActorRegistry(ms, registry, actorRegistryTable(), &SnapshotSAVDocument{Document: doc}); err != nil {
		t.Fatal("struck admission", err)
	}
	if e := ms.World.Entities(); e[0].HP != 31 || e[0].CheatKilled || e[1].HP != -1 || e[1].Decay != sim.DecayNone || !e[1].HealthOnly() {
		t.Fatalf("the pending fall left its unit: healthy %d %v, struck %d stage %d %v", e[0].HP, e[0].CheatKilled, e[1].HP, e[1].Decay, e[1].CheatKilled)
	}
}

func TestCurrentAdmissionKeepsNativeIDsAcrossUnjoinedALM(t *testing.T) {
	for _, kind := range []string{"unique", "duplicate", "zero", "missing"} {
		t.Run(kind, func(t *testing.T) {
			ids := []uint16{91, 92}
			if kind == "duplicate" {
				ids[1] = ids[0]
			} else if kind == "zero" {
				ids[0], ids[1] = 0, 0
			}
			f := currentPoolFixtureFront(t, ids...)
			if err := f.App("native admission").OpenMission(f.MissionOpener(10)); err != nil {
				t.Fatal(err)
			}
			before := f.live.world.Entities()
			if len(before) != 3 || before[0].ID != 0 || before[0].TokenSize != 1 || before[1].TokenSize != 1 {
				t.Fatal("fixture did not reach one-cell map actors of its class", before)
			}
			s, label, err := f.Snapshot(true)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := f.ExportCurrentSave(s, label)
			if err != nil {
				t.Fatal(err)
			}
			for _, footprint := range []uint32{0, 3} {
				doc, err := sav.DecodeDocumentData(raw)
				if err != nil {
					t.Fatal(err)
				}
				a, err := readCurrentActions(&doc)
				if err != nil {
					t.Fatal(err)
				}
				var object archiveIndex
				for _, b := range a.Bindings {
					if !b.Structure && !b.Missing && b.ID == 0 {
						object = b.Object
					}
				}
				if object == 0 {
					t.Fatal("native actor zero lacks exact ordinary binding")
				}
				leaf, _, _ := sav.NativeActions(doc.State)
				mustSetValue(&doc.Objects[object-1], "U49", footprint)
				changed, err := sav.EncodeDocumentData(doc)
				if err != nil {
					t.Fatal(err)
				}
				back, err := sav.DecodeDocumentData(changed)
				if err != nil {
					t.Fatal(err)
				}
				unchanged, _, _ := sav.NativeActions(back.State)
				if !bytes.Equal(leaf, unchanged) {
					t.Fatal("ordinary footprint edit changed current policy")
				}
				for cycle := 0; cycle < 2; cycle++ {
					coldIDs := ids
					if kind == "missing" {
						coldIDs = []uint16{801, 802}
					}
					cold := currentPoolFixtureFront(t, coldIDs...)
					open, town, err := cold.RestoreOriginal(changed)
					if err == nil && !town {
						err = cold.App("cold native admission").OpenMission(open)
					}
					if err != nil || town {
						t.Fatalf("footprint=%d cycle=%d: %v", footprint, cycle, err)
					}
					after := cold.live.world.Entities()
					if len(after) != len(before) {
						t.Fatal("native actor population changed", len(after), len(before))
					}
					for i, want := range before {
						got := after[i]
						size := want.TokenSize
						if want.ID == sim.EntityID(0) {
							size = uint8(footprint)
						}
						if got.ID != want.ID || got.MapUnitID != want.MapUnitID || got.TokenSize != size || got.Owner != want.Owner ||
							got.X != want.X || got.Y != want.Y || got.HP != want.HP || got.MaxHP != want.MaxHP {
							t.Fatalf("footprint=%d cycle=%d native actor%d lost exact ID/map ID/size/owner/position/pool", footprint, cycle, want.ID)
						}
					}
					if cycle == 0 {
						next, label, err := cold.Snapshot(true)
						if err != nil {
							t.Fatal(err)
						}
						changed, err = cold.ExportCurrentSave(next, label)
						if err != nil {
							t.Fatal(err)
						}
					}
				}
			}
		})
	}
}
