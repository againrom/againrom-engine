package game

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"strings"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/modrt"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
)

func TestClearwaySavesAndJoin(t *testing.T) {
	saveFallen := func(t *testing.T, f *FrontEnd, id uint16) []byte {
		t.Helper()
		w := f.live.world
		b := poolEntity(t, w, id)
		if !b.Alive() || b.MaxHP == 0 || b.Owner != 2 {
			t.Fatal("missing creature")
		}
		if err := w.HeadlessDamage(b.ID, b.HP); err != nil {
			t.Fatal(err)
		}
		actions := w.Actions()
		for i := range actions.Actors {
			if actions.Actors[i].Entity == b.ID {
				actions.Actors[i].ClearPath = 2
			}
		}
		if err := w.RestoreActions(actions, nil); err != nil {
			t.Fatal(err)
		}
		return savedMission(t, f)
	}
	t.Run("first mission file", func(t *testing.T) {
		f := currentPoolFixtureFrontOwned(t, 2, 91, 92)
		if err := f.App("Clear a passage").OpenMission(f.MissionOpener(10)); err != nil {
			t.Fatal(err)
		}
		raw := saveFallen(t, f, 91)
		if !exceedsSAV(raw) {
			t.Fatal("missing extended save")
		}
		cold := openCurrentRetainedRuntime(t, currentPoolFixtureFrontOwned(t, 2, 91, 92), raw)
		assertCurrentWorldEqual(t, f.live.world, cold.live.world, "spent attempts")
		if b := poolEntity(t, cold.live.world, 91); b.ClearPath != 2 || !b.Restorable() {
			t.Fatal("lost attempts in the first mission file")
		}
	})
	t.Run("second mission file", func(t *testing.T) {
		content := victimKindMission()
		f, app, screen, _ := secondBagFrontOf(t, nil, content)
		secondBagEnter(t, f, app, screen)
		raw := saveFallen(t, f, 11)
		cold := secondMissionLoadBytesOf(t, content, raw)
		if b := poolEntity(t, cold.live.world, 11); b.ClearPath != 2 || !b.Restorable() {
			t.Fatal("lost attempts in the second mission file")
		}
	})
	for _, base := range []string{"rom1-en", "rom2-ru"} {
		t.Run(base, func(t *testing.T) {
			var traces []string
			res := loadCastExample(t, "clearway", base, "on_clear_path", modrt.Options{
				Report: func(s string) { t.Error(s) },
				Trace:  func(s string) { traces = append(traces, s) },
			})
			fields := res.Rules.LiveFields()
			panel := false
			for _, view := range res.Views {
				if view.Place == "panel" {
					panel = true
					break
				}
			}
			if len(fields) != 1 || fields[0].Key != "allies" || !fields[0].Boolean || fields[0].Default != 0 || fields[0].Hero ||
				!panel || len(res.PageErrors) != 0 {
				t.Fatal(fields, "panel", panel, res.PageErrors)
			}
			d := res.Rules.Decision(rules.ClearingPath)
			if d.Decide == nil || d.Calls != 8 || d.Decide(rules.Event{}, false) != 1 || d.Decide(rules.Event{Ally: true}, false) != 0 {
				t.Fatal("wrong default")
			}
			var script *sim.Script
			var err error
			if base == "rom2-ru" {
				script, err = sim.NewROM2Script(nil, nil, nil)
				if err != nil {
					t.Fatal(err)
				}
			}
			grid := bytes.Repeat([]byte{1}, 40*40)
			clear(grid[20*40 : 21*40])
			var rel sim.Relations
			rel.Set(2, sim.SelfSlot, 1)
			w, err := sim.NewRelatedWorld(17, sim.Bounds{Width: 40, Height: 40}, sim.ModeCanonical, sim.Terrain{Block: grid}, []sim.Entity{
				{ID: 1, Owner: 2, Group: 1, TypeID: 1, X: 20, Y: 20, HP: 100, MaxHP: 100, ScanRange: 8, Reach: 1, Speed: 16, RotationSpeed: 8, AttackCharge: 4, AttackRelax: 5, DamageBase: 5, ToHit: -1000, AttackTarget: 3, HasAttackTarget: true},
				{ID: 2, Owner: 2, Group: 2, TypeID: 1, X: 21, Y: 20, MaxHP: 100, DyingTime: 200, Defence: 1000},
				{ID: 3, Owner: sim.SelfSlot, Group: 3, TypeID: 1, X: 22, Y: 20, HP: 100, MaxHP: 100},
			}, script, rel)
			if err != nil {
				t.Fatal(err)
			}
			w.SetRules(res.Rules)
			if !w.MaySetLive(sim.SetModSetting(sim.SelfSlot, 0, 1)) || w.MaySetLive(sim.SetModSetting(2, 0, 1)) {
				t.Fatal("host setting")
			}
			if err := w.SeatLiveSettings([]sim.LiveSetting{{Value: 1}}); err != nil {
				t.Fatal(err)
			}
			table := currentPoolFixtureFront(t, 91, 92).Table
			seen := map[sim.AttackPhase]bool{}
			traces = nil
			for range 100 {
				if !seen[sim.AttackBoundaryTwo] {
					sim.Step(w, nil)
				}
				a := pendingVictimEntity(t, w, 1)
				body := pendingVictimEntity(t, w, 2)
				spent := a.ClearPath == 0 && body.ClearPath != 0
				if spent {
					if body.ClearPath != 1 || a.AttackTarget != 3 || a.HasPendingAttackTarget || body.HP != 0 {
						t.Fatal("one miss did not return to the target")
					}
					if !seen[sim.AttackReady] || !seen[sim.AttackCharging] || !seen[sim.AttackRelaxing] {
						t.Fatal("missing phases", seen)
					}
				}
				if !spent && (a.ClearPath == 0 || seen[a.AttackPhase]) {
					continue
				}
				if len(traces) != 1 || !strings.HasSuffix(traces[0], "on_clear_path attacker 1 target 3 fallen 2 ally true -> True") {
					t.Fatal("expected one accepted swing", traces)
				}
				seen[a.AttackPhase] = true
				if !spent && (a.AttackTarget != 2 || !a.HasPendingAttackTarget || a.PendingAttackTarget != 3 || body.ClearPath != 1) {
					t.Fatal("missing pair")
				}
				before := w.Hash()
				var transfer runningMap
				ms := &Mission{World: w, Party: []mapload.PartyMember{{Name: "Guest"}}}
				ms.Start.IDs = []sim.EntityID{3}
				if err := transfer.capture(ms, table); err != nil {
					t.Fatal(err)
				}
				wire, err := transfer.pack()
				if err != nil {
					t.Fatal(err)
				}
				joined, err := unpackRunningMap(wire)
				if err != nil {
					t.Fatal(err)
				}
				guest := new(sim.World)
				guest.SetRules(res.Rules)
				if err := joined.restore(guest, table); err != nil {
					t.Fatal(err)
				}
				if guest.Hash() != before || w.Hash() != before || guest.LiveValue(0, 0) != 1 {
					t.Fatal("guest lost the chase or setting")
				}
				state := pendingVictimOriginalDocument()
				record := &state.Document.Objects[0]
				savedObjectSetValue(record, "U5C", 0)
				clear(record.Raw[3].Bytes)
				if err := projectSavedActorActions(state, w, nil); err != nil {
					t.Fatal(err)
				}
				if !spent && (savedRecordValueForTest(t, *record, "U5C") != savedRecordValueForTest(t, state.Document.Objects[1], "Identity") ||
					binary.LittleEndian.Uint32(record.Raw[3].Bytes[12:]) != savedRecordValueForTest(t, state.Document.Objects[2], "Identity")) {
					t.Fatal("SAV victims")
				}
				cold := new(sim.World)
				cold.SetRules(res.Rules)
				if err := cold.RestoreSession(transfer.world, transfer.Words); err != nil {
					t.Fatal(err)
				}
				clearRows := cold.Actions()
				for i := range clearRows.Actors {
					clearRows.Actors[i].ClearPath = 0
				}
				if err := cold.RestoreActions(clearRows, nil); err != nil {
					t.Fatal(err)
				}
				if cold.Hash() == before {
					t.Fatal("clearing byte missing from hash")
				}
				doc := state.Document
				var mission sim.MissionContinuation
				if script == nil {
					data := currentActionData{Version: 1, Actions: w.Actions()}
					if !data.exceeds(doc, false) {
						t.Fatal("unmarked extension")
					}
					raw, err := json.Marshal(data)
					if err != nil {
						t.Fatal(err)
					}
					if err := sav.SetNativeActions(&doc.State, raw); err != nil {
						t.Fatal(err)
					}
					saved, err := readCurrentActions(doc)
					if err != nil || saved == nil {
						t.Fatal(err)
					}
					if err := cold.RestoreActions(saved.Actions, nil); err != nil {
						t.Fatal(err)
					}
				} else {
					units := missionUnits{actors: map[uint32]sim.EntityID{}, records: map[uint32]archiveIndex{}}
					keys := map[sim.EntityID]uint32{}
					for k, b := range state.Actors {
						key := uint32(k + 21)
						keys[b.EntityID], units.actors[key], units.records[key] = key, b.EntityID, b.ObjectIndex
					}
					rows := new(currentMissionRows)
					rows.stateActions(w, doc, units.records, keys)
					data := &currentActionData{Version: 1, Mission: rows}
					if !data.exceeds(doc, true) {
						t.Fatal("unmarked mission extension")
					}
					if err := writeTownRows(doc, data); err != nil {
						t.Fatal(err)
					}
					raw, present, err := sav.NativeActions(doc.State)
					if err != nil || !present {
						t.Fatal(err)
					}
					saved, err := readMissionRows(raw)
					if err != nil {
						t.Fatal(err)
					}
					mission = saved.Mission.continuation(doc, units)
					mission.LeftOut = nil
					if err := cold.RestoreMissionContinuation(mission); err != nil {
						t.Fatal(err)
					}
				}
				verify := func() {
					t.Helper()
					for _, other := range []*sim.World{cold, guest} {
						got := pendingVictimEntity(t, other, 1)
						if got.ClearPath != a.ClearPath || got.AttackTarget != a.AttackTarget || got.PendingAttackTarget != a.PendingAttackTarget ||
							got.AttackCountdown != a.AttackCountdown || got.AttackPhase != a.AttackPhase || pendingVictimEntity(t, other, 2).ClearPath != body.ClearPath || other.Hash() != w.Hash() {
							t.Fatalf("phase %d: different continuation after load or join", a.AttackPhase)
						}
					}
				}
				verify()
				if spent {
					return
				}
				if a.AttackPhase == sim.AttackBoundaryTwo {
					sim.Step(w, nil)
					sim.Step(cold, nil)
					sim.Step(guest, nil)
					a, body = pendingVictimEntity(t, w, 1), pendingVictimEntity(t, w, 2)
					verify()
					if a.AttackTarget != 3 || a.HasPendingAttackTarget || body.HP != 0 || body.ClearPath != 1 {
						t.Fatal("did not resume after miss")
					}
					continue
				}
				if script == nil {
					bad := cold.Actions()
					bad.Actors[1].ClearPath = 255
					if err := cold.RestoreActions(bad, nil); err != nil {
						t.Fatal(err)
					}
				} else {
					for i := range mission.Actions.Units {
						if row := &mission.Actions.Units[i].Actor; row.Entity == 2 {
							row.ClearPath = 255
						}
					}
					if err := cold.RestoreMissionContinuation(mission); err != nil {
						t.Fatal(err)
					}
				}
				if pendingVictimEntity(t, cold, 2).ClearPath != 0 || pendingVictimEntity(t, cold, 1).ClearPath != a.ClearPath {
					t.Fatal("load did not discard just the invalid count")
				}
				sim.Step(cold, nil)
				if got := pendingVictimEntity(t, cold, 1); got.ClearPath != 0 || got.AttackTarget != 3 || got.HasPendingAttackTarget {
					t.Fatalf("phase %d: broken strike survived the next step", a.AttackPhase)
				}
			}
			t.Fatal("no completed clearing strike", seen)
		})
	}
}
