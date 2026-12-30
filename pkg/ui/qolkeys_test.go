package ui

import (
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"againrom/pkg/render/camera"
	"againrom/pkg/render/terrain"
	"github.com/hajimehoshi/ebiten/v2"
)

const qolOwner = 3

// qolApp is a running map screen holding three units of the local player and
// one of another, with a two-spell book; every unit knows both spells.
func qolApp(t *testing.T) (*App, *Viewer) {
	t.Helper()
	a := spellbookTestApp(t)
	mapAtScaleOne(a)
	v := a.flow.viewer
	v.SetLocalOwner(qolOwner)
	v.SetEntities(qolEntities(0, 0, 0))
	v.SetSpellbook(1, sbBook())
	return a, v
}

// qolEntities are units 1, 2 and 3 of the local player, autocasting the three
// given spells, and unit 4 of player 9; every one knows spells 1 and 6.
func qolEntities(a1, a2, a3 uint32) []MapEntity {
	known := uint32(1)<<1 | uint32(1)<<6
	unit := func(id, owner, auto uint32) MapEntity {
		return MapEntity{ID: id, Life: LifeAlive, Owner: owner, SpellStateKnown: true, KnownSpells: known,
			CastCapable: true, AutoSpells: AutocastList{uint8(auto)}}
	}
	return []MapEntity{unit(1, qolOwner, a1), unit(2, qolOwner, a2), unit(3, qolOwner, a3), unit(4, 9, 0)}
}

func qolAutocastSink(v *Viewer) *[][3]uint32 {
	var sent [][3]uint32
	v.SetAutocastSink(func(entity, spell uint32, act AutocastAct) {
		sent = append(sent, [3]uint32{entity, spell, uint32(act)})
	})
	return &sent
}

// Ctrl+A over a mixed selection: any caster not on the selected spell turns
// the spell on for every caster; all on turns it off for all. A right click
// on the spell's cell sends the same commands.
func TestCtrlATogglesAutocastForTheWholeSelection(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	for _, tc := range []struct {
		name       string
		auto       [3]uint32
		sel        selection
		spell      uint32
		want       [][3]uint32
		knowsOnly1 bool
	}{
		{"one off turns all on", [3]uint32{1, 0, 1}, selection{1, 2, 3}, 1, [][3]uint32{{1, 1}, {2, 1}, {3, 1}}, false},
		{"another spell counts as off", [3]uint32{1, 1, 6}, selection{1, 2, 3}, 1, [][3]uint32{{1, 1}, {2, 1}, {3, 1}}, false},
		{"all on turns all off", [3]uint32{1, 1, 1}, selection{1, 2, 3}, 1, [][3]uint32{{1, 0}, {2, 0}, {3, 0}}, false},
		{"another player's unit is left alone", [3]uint32{0, 0, 0}, selection{1, 4}, 1, [][3]uint32{{1, 1}}, false},
		{"a unit that does not know the spell is left alone", [3]uint32{0, 0, 0}, selection{1, 2}, 6, [][3]uint32{{1, 6}}, true},
		{"no spell selected and all on turns all off", [3]uint32{1, 6, 1}, selection{1, 2, 3}, 0, [][3]uint32{{1, 0}, {2, 0}, {3, 0}}, false},
		{"no spell selected and one off does nothing", [3]uint32{1, 0, 1}, selection{1, 2, 3}, 0, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, v := qolApp(t)
			ents := qolEntities(tc.auto[0], tc.auto[1], tc.auto[2])
			if tc.knowsOnly1 {
				ents[1].KnownSpells = 1 << 1
			}
			v.SetEntities(ents)
			v.sel = tc.sel
			v.selectedSpell = tc.spell
			sent := qolAutocastSink(v)
			a.step(appInput{Autocast: true, Viewer: Input{Ctrl: true}}, now)
			if !slices.Equal(*sent, tc.want) {
				t.Errorf("Ctrl+A sent %v, want %v", *sent, tc.want)
			}
			cell := slices.IndexFunc(v.spellbook, func(e SpellEntry) bool { return e.ID == tc.spell })
			if cell < 0 {
				return
			}
			*sent, v.selectedSpell = nil, 0
			x, y := sbEntryPoint(t, v, v.spellbook, cell)
			a.step(appInput{CursorX: x, CursorY: y, SecondaryPressed: true}, now)
			if !slices.Equal(*sent, tc.want) {
				t.Errorf("a right click sent %v, want Ctrl+A's %v", *sent, tc.want)
			}
		})
	}

	// Ctrl+right click: a support spell joins the units without it or leaves
	// them all; an attacking one stands alone, as by the plain click.
	const arrow, heal, shield = 1, 6, 18
	const join, leave = uint32(AutocastJoin), uint32(AutocastLeave)
	one, both := AutocastList{heal}, AutocastList{heal, shield}
	fire, back := AutocastList{arrow}, AutocastList{shield, heal}
	for _, tc := range []struct {
		name  string
		auto  [3]AutocastList // unit 3 without Shield in its book
		cell  int
		plain bool
		want  [][3]uint32
	}{
		{"support joins", [3]AutocastList{{}, fire, {}}, 1, false, [][3]uint32{{1, heal, join}, {2, heal, join}, {3, heal, join}}},
		{"support joins only where it lacks", [3]AutocastList{both, {shield}, one}, 1, false, [][3]uint32{{2, heal, join}}},
		{"support leaves when all have it", [3]AutocastList{both, one, back}, 1, false, [][3]uint32{{1, heal, leave}, {2, heal, leave}, {3, heal, leave}}},
		{"only those who know it count", [3]AutocastList{both, {shield}, {}}, 2, false, [][3]uint32{{1, shield, leave}, {2, shield, leave}}},
		{"an attack replaces a series", [3]AutocastList{both, back, fire}, 0, false, [][3]uint32{{1, arrow}, {2, arrow}, {3, arrow}}},
		{"an attack that stands is cleared", [3]AutocastList{fire, fire, fire}, 0, false, [][3]uint32{{1, 0}, {2, 0}, {3, 0}}},
		{"a plain click leaves one of a series", [3]AutocastList{both, back, both}, 1, true, [][3]uint32{{1, heal}, {2, heal}, {3, heal}}},
		{"a spell nobody casts by himself", [3]AutocastList{both, {}, {}}, 3, false, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, v := qolApp(t)
			book := []SpellEntry{{ID: arrow, Name: "Fire Arrow", AutocastAlone: true}, {ID: heal, Name: "Heal"},
				{ID: shield, Name: "Shield"}, {ID: 26, Name: "Teleport", ManualOnly: true}}
			v.SetSpellbook(1, book)
			ents := qolEntities(0, 0, 0)
			for i, auto := range tc.auto {
				ents[i].AutoSpells = auto
				ents[i].KnownSpells |= 1<<shield | 1<<26
			}
			ents[2].KnownSpells &^= 1 << shield
			v.SetEntities(ents)
			v.sel = selection{1, 2, 3}
			sent := qolAutocastSink(v)
			x, y := sbEntryPoint(t, v, book, tc.cell)
			a.step(appInput{CursorX: x, CursorY: y, SecondaryPressed: true, Viewer: Input{Ctrl: !tc.plain}}, now)
			if !slices.Equal(*sent, tc.want) {
				t.Errorf("the click sent %v, want %v", *sent, tc.want)
			}
			if said := len(v.messages.lines) != 0; said != (tc.want == nil) {
				t.Errorf("message lines %v", v.messages.lines)
			}
			// The left button with Ctrl sets nothing.
			*sent = nil
			a.step(appInput{CursorX: x, CursorY: y, PrimaryPressed: true, Viewer: Input{Ctrl: true}}, now)
			a.step(appInput{CursorX: x, CursorY: y, PrimaryReleased: true, Viewer: Input{Ctrl: true}}, now)
			if len(*sent) != 0 {
				t.Errorf("Ctrl+left click sent %v", *sent)
			}
		})
	}
}

// A dead unit in the selection takes no autocast; the control is the same
// selection alive, which does.
func TestCtrlALeavesADeadUnitAlone(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	for _, dead := range []bool{false, true} {
		a, v := qolApp(t)
		ents := qolEntities(0, 0, 0)
		if dead {
			ents[1].Life, ents[1].Selectable = LifeDead, true
		}
		v.SetEntities(ents)
		v.sel = selection{1, 2}
		v.selectedSpell = 1
		sent := qolAutocastSink(v)
		a.step(appInput{Autocast: true, Viewer: Input{Ctrl: true}}, now)
		want := [][3]uint32{{1, 1}, {2, 1}}
		if dead {
			want = want[:1]
		}
		if !slices.Equal(*sent, want) {
			t.Errorf("dead=%t: Ctrl+A sent %v, want %v", dead, *sent, want)
		}
	}
}

// W names every living selected unit of the local player to the swap sink,
// once per press; Alt+W, the debug range, names none.
func TestWeaponSwapKeyNamesTheOwnedSelection(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	a, v := qolApp(t)
	ents := qolEntities(0, 0, 0)
	ents[2].Life, ents[2].Selectable = LifeDead, true
	v.SetEntities(ents)
	v.sel = selection{1, 2, 3, 4}
	var calls [][]uint32
	v.SetWeaponSwapSink(func(ids []uint32) { calls = append(calls, ids) })

	a.step(appInput{}, now)
	if len(calls) != 0 {
		t.Fatalf("a frame without the key named %v", calls)
	}
	a.step(appInput{WeaponSwap: true}, now)
	if len(calls) != 1 || !slices.Equal(calls[0], []uint32{1, 2}) {
		t.Fatalf("W named %v, want one call naming [1 2]", calls)
	}
	in := appInput{WeaponSwap: true, Viewer: Input{Alt: true}}
	in.suppressAltLetters()
	a.step(in, now)
	if len(calls) != 1 {
		t.Errorf("Alt+W reached the swap: %v", calls)
	}
}

// Home returns the zoom to the opening zoom and keeps the view's centre to
// within the camera's own one-cell clamp; the control is the zoom the wheel
// left, which differs.
func TestHomeRestoresTheOpeningZoomAboutTheCentre(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	a, v := qolApp(t)
	v.cam.SetZoom(defaultMapZoom())
	v.cam.CenterOn(900, 900)
	a.step(appInput{Viewer: Input{WheelY: 1}}, now)
	a.step(appInput{Viewer: Input{WheelY: 1}}, now)
	if v.cam.Zoom == defaultMapZoom() {
		t.Fatal("control: the wheel left the opening zoom")
	}
	cx, cy := v.cam.ScreenToWorld(float64(v.cam.ViewW)/2, float64(v.cam.ViewH)/2)
	a.step(appInput{ZoomReset: true}, now)
	if v.cam.Zoom != defaultMapZoom() {
		t.Errorf("Home left zoom %v, want %v", v.cam.Zoom, defaultMapZoom())
	}
	nx, ny := v.cam.ScreenToWorld(float64(v.cam.ViewW)/2, float64(v.cam.ViewH)/2)
	if math.Abs(nx-cx) > camera.CellSize || math.Abs(ny-cy) > camera.CellSize {
		t.Errorf("Home moved the view centre from (%v,%v) to (%v,%v)", cx, cy, nx, ny)
	}
}

// End returns the speed to the shipped default rung, stores it as the
// preference and leaves the unlimited loop with its phase reset; a popup
// refuses it. The control is the rung the faster key left.
func TestEndRestoresTheDefaultGameSpeed(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	a, v := qolApp(t)
	type call struct {
		period          int
		unpaced, resets bool
	}
	var calls []call
	a.flow.cadence = func(period int, _, unpaced, reset bool) { calls = append(calls, call{period, unpaced, reset}) }
	var stored []int
	a.flow.persistRung = func(rung int) { stored = append(stored, rung) }

	a.step(appInput{Faster: true}, now)
	a.step(appInput{Faster: true}, now)
	a.step(appInput{Unpaced: true}, now)
	if a.flow.rung == terrain.DefaultCadenceRung || !a.flow.unpaced {
		t.Fatalf("control: rung %d unpaced %t after two faster presses and the unlimited loop", a.flow.rung, a.flow.unpaced)
	}
	calls = nil
	a.step(appInput{SpeedReset: true}, now)
	if a.flow.rung != terrain.DefaultCadenceRung || a.flow.unpaced {
		t.Errorf("End left rung %d unpaced %t, want %d paced", a.flow.rung, a.flow.unpaced, terrain.DefaultCadenceRung)
	}
	if len(stored) == 0 || stored[len(stored)-1] != terrain.DefaultCadenceRung {
		t.Errorf("End stored %v, want the default rung last", stored)
	}
	want := call{terrain.CadencePeriod(terrain.DefaultCadenceRung), false, true}
	if len(calls) != 1 || calls[0] != want {
		t.Errorf("End told the far side %v, want [%v]", calls, want)
	}

	a.step(appInput{Faster: true}, now)
	v.OpenHelp("help")
	a.step(appInput{SpeedReset: true}, now)
	if a.flow.rung == terrain.DefaultCadenceRung {
		t.Error("End acted under the help panel")
	}
}

// The help panel lists the added keys after the install text, in the install
// text's line break; an empty install text opens no panel.
func TestHelpBodyListsTheAddedKeys(t *testing.T) {
	f := newFlow(nil, nil)
	if got := f.helpBody(""); got != "" {
		t.Errorf("empty install text gave %q", got)
	}
	got := f.helpBody("Line one\r\nLine two\r\n")
	want := "Line one\r\nLine two\r\n\r\nAdditional keys:\r\nW - take the previous weapon back from the backpack\r\n" +
		"Ctrl+A - autocast on or off for every selected caster\r\n" +
		"Ctrl+right click in the book - add support to autocast or take it out; cast in the order you add it\r\nHome - default zoom\r\nEnd - default game speed"
	if got != want {
		t.Errorf("help body = %q, want %q", got, want)
	}
	if lf := f.helpBody("One\nTwo"); strings.Contains(lf, "\r") {
		t.Errorf("a LF install text gained a CR: %q", lf)
	}
}

// The three keys are bound as the story names them, each without Ctrl.
func TestQualityOfLifeKeyBindings(t *testing.T) {
	for action, key := range map[missionKeyAction]ebiten.Key{missionKeyWeaponSwap: ebiten.KeyW, missionKeyZoomReset: ebiten.KeyHome, missionKeySpeedReset: ebiten.KeyEnd} {
		requireMissionRow(t, action, key, modFree)
	}
}
