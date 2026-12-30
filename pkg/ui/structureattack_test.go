package ui

import (
	"image"
	"reflect"
	"testing"
	"time"
)

func watchStructureMoves(t *testing.T, a *App, v *Viewer, x, y int) func(...uint32) {
	t.Helper()
	fx, fy := v.windowToFrame(x, y)
	col, row, ok := v.groundCellAt(float64(fx), float64(fy))
	if !ok {
		t.Fatal("pointer outside the map")
	}
	var moved []uint32
	a.flow.order = func(actor uint32, c, r int) {
		if c != col || r != row {
			t.Fatalf("unit %d moved to %d,%d, want %d,%d", actor, c, r, col, row)
		}
		moved = append(moved, actor)
	}
	return func(want ...uint32) {
		t.Helper()
		if !reflect.DeepEqual(moved, want) {
			t.Fatalf("moves by %v, want %v", moved, want)
		}
	}
}

func TestStructureAttackProductionPointerIsExplicitAndKeepsSelection(t *testing.T) {
	a, v := inspectionFixture(t, image.Pt(1024, 768))
	a.flow.attack = func(_, _, _ uint32, _, _ int, _ bool) { t.Fatal("building attack") }
	var replies []VoiceGesture
	v.SetCommandAcknowledgment(func(g VoiceGesture, _ []uint32, _ time.Time) {
		replies = append(replies, g)
	})
	ref := InspectionSubject{Kind: InspectionStructure, ID: 7}
	inv := v.invSubject
	x, y, err := v.InspectionPoint(ref)
	if err != nil {
		t.Fatal(err)
	}
	checkMoves := watchStructureMoves(t, a, v, x, y)
	inspectionHover(t, a, v, ref)
	checkMoves()
	if err := a.HeadlessKey("attack"); err != nil {
		t.Fatal(err)
	}
	if err := a.HeadlessPointer("press", x, y); err != nil {
		t.Fatal(err)
	}
	checkMoves()
	if err := a.HeadlessPointer("release", x, y); err != nil {
		t.Fatal(err)
	}
	checkMoves(1)
	if !reflect.DeepEqual(replies, []VoiceGesture{VoiceMove}) {
		t.Fatalf("replies %v, want one move reply", replies)
	}
	if !reflect.DeepEqual(v.sel, selection{1}) || !reflect.DeepEqual(v.invSubject, inv) || v.AttackArmed() {
		t.Fatal("attack changed selection/inventory or retained one-shot mode")
	}
}

func TestCtrlClickFollowsMissionPointer(t *testing.T) {
	unit := InspectionSubject{InspectionUnit, 7}
	building := InspectionSubject{InspectionStructure, 7}
	for _, game := range []struct {
		name string
		keys PointerKeys
		foe  string
	}{
		{"first", PointerKeys{}, "attack"},
		{"second", PointerKeys{CtrlSwarmsFoe: true, AltFirst: true}, "swarm"},
	} {
		for _, tc := range []struct {
			name           string
			target         InspectionSubject
			hostile, armed bool
			want           string
		}{
			{"ground", InspectionSubject{}, false, false, "swarm"},
			{"sack", InspectionSubject{}, false, false, "swarm"},
			{"enemy unit", unit, true, false, game.foe},
			{"enemy structure", building, true, false, "select"},
			{"own unit", unit, false, false, "attack"},
			{"own structure", building, false, false, "attack"},
			{"A then enemy unit", unit, true, true, "attack"},
			{"A then own structure", building, false, true, "attack"},
			{"A then enemy structure", building, true, true, "attack"},
		} {
			t.Run(game.name+"/"+tc.name, func(t *testing.T) {
				a, v := inspectionFixture(t, image.Pt(1024, 768))
				a.SetCursorRegistry(mcRegistry())
				v.SetCursorManager(a.flow.cursor)
				v.missionScreen.Pointer = game.keys
				v.entities[0].PlayerCharacter = true
				v.entities[1].Hostile = tc.hostile
				v.structureStates[0].Hostile = tc.hostile
				if !tc.hostile {
					v.entities[1].Owner = v.entities[0].Owner
					if tc.armed && tc.target == building {
						v.sel = selection{1, 7}
					}
				}
				var x, y int
				var err error
				if tc.target.Kind == InspectionNone {
					cell := image.Pt(10, 8)
					if tc.name == "sack" {
						v.SetSacks([]MapSack{{Cell: cell}})
					}
					x, y, err = a.HeadlessGroundPoint(cell)
				} else {
					x, y, err = v.InspectionPoint(tc.target)
				}
				if err != nil {
					t.Fatal(err)
				}
				if tc.name == "sack" {
					a.step(atFrame(x, y), atAt)
					if got := shownCursor(v); got != "pickup" {
						t.Fatalf("sack without Ctrl: pointer %q", got)
					}
				}
				var calls []string
				checkMoves := watchStructureMoves(t, a, v, x, y)
				var wantMoves []uint32
				wantCalls := []string{tc.want}
				if tc.target == building && tc.want == "attack" {
					wantMoves = append(wantMoves, v.sel...)
					wantCalls = nil
				}
				a.flow.grab = func(uint32, int, int, GrabAction) { t.Fatal("unexpected pickup") }
				a.flow.attack = func(actor, victim, spell uint32, _, _ int, cell bool) {
					if tc.target != unit || actor != 1 || victim != tc.target.ID || spell != 0 || cell {
						t.Fatalf("attack by %d on %d, spell %d, cell %v", actor, victim, spell, cell)
					}
					calls = append(calls, "attack")
				}
				a.flow.march = func(actor uint32, patrol bool, col, row int) {
					fx, fy := v.windowToFrame(x, y)
					c, r, ok := v.groundCellAt(float64(fx), float64(fy))
					if actor != 1 || patrol || !ok || col != c || row != r {
						t.Fatalf("march by %d to %d,%d, patrol %v, want swarm to %d,%d", actor, col, row, patrol, c, r)
					}
					calls = append(calls, "swarm")
				}
				if tc.armed {
					atArm(a, v)
				}
				in := afHeld(x, y)
				if tc.armed && tc.target == building {
					in = atFrame(x, y)
				}
				a.step(in, atAt)
				pointer := a.flow.cursor.CurrentName()
				if pointer != tc.want || pointer != shownCursor(v) || v.AttackArmed() != tc.armed || v.readoutSubjectOf(0).Armed != tc.armed {
					t.Fatalf("pointer %q, armed %v, readout %v, want %q, %v", pointer, v.AttackArmed(), v.readoutSubjectOf(0).Armed, tc.want, tc.armed)
				}
				in.PrimaryPressed, in.Viewer.PrimaryDown = true, true
				a.step(in, atAt)
				checkMoves()
				if len(calls) != 0 {
					t.Fatalf("before release: %v", calls)
				}
				in.PrimaryPressed, in.Viewer.PrimaryDown, in.PrimaryReleased = false, false, true
				a.step(in, atAt)
				if ref, ok := v.selectedStructure(); ok && ref == building {
					calls = append(calls, "select")
				}
				checkMoves(wantMoves...)
				if !reflect.DeepEqual(calls, wantCalls) || v.AttackArmed() {
					t.Fatalf("pointer %q, got %v, armed %v", pointer, calls, v.AttackArmed())
				}
			})
		}
	}
}

// hideCellQuad gives cell (col,row) of a 32-wide fog plane and the three cells
// its sight state is read with one state.
func hideCellQuad(fog []byte, col, row int, state byte) {
	for y := row; y <= row+1; y++ {
		for x := col; x <= col+1; x++ {
			fog[y*32+x] = state
		}
	}
}

func TestStructureAttackPointerRefusesUnarmedHiddenAndRuinedTargets(t *testing.T) {
	for _, mode := range []string{"unarmed", "unseen", "explored", "ruin"} {
		t.Run(mode, func(t *testing.T) {
			a, v := inspectionFixture(t, image.Pt(1024, 768))
			a.flow.attack = func(_, _, _ uint32, _, _ int, _ bool) { t.Fatal("building attack") }
			x, y, err := v.InspectionPoint(InspectionSubject{InspectionStructure, 7})
			if err != nil {
				t.Fatal(err)
			}
			if mode != "unarmed" {
				if err := a.HeadlessKey("attack"); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "unseen" || mode == "explored" {
				fog := make([]byte, 1024)
				for i := range fog {
					fog[i] = FogVisible
				}
				state := byte(FogUnseen)
				if mode == "explored" {
					state = FogExplored
				}
				hideCellQuad(fog, 6, 6, state)
				v.SetFog(fog, 32, 32)
			}
			if mode == "ruin" {
				v.SetStructures([]MapStructure{{ID: 7, Health: 0, MaxHealth: 789, Cell: image.Pt(6, 6)}})
			}
			checkMoves := watchStructureMoves(t, a, v, x, y)
			if err := a.HeadlessPointer("press", x, y); err != nil {
				t.Fatal(err)
			}
			if err := a.HeadlessPointer("release", x, y); err != nil {
				t.Fatal(err)
			}
			if mode == "unarmed" {
				checkMoves()
			} else {
				checkMoves(1)
			}
		})
	}
}
