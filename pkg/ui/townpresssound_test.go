package ui

import (
	"image"
	"slices"
	"testing"

	"againrom/pkg/audio"
	"againrom/pkg/render/terrain"
)

// pressSoundRecorder keeps every request with its parameters.
type pressSoundRecorder struct{ requests []audio.Request }

func (r *pressSoundRecorder) Play(audio.Sample, audio.Placement) {}
func (r *pressSoundRecorder) RequestSample(_ audio.Sample, q audio.Request) audio.Voice {
	r.requests = append(r.requests, q)
	return nil
}

func wantClicks(t *testing.T, r *pressSoundRecorder, n int, what string) {
	t.Helper()
	if len(r.requests) != n {
		t.Fatalf("%s: %d request(s), want %d", what, len(r.requests), n)
	}
	for i, q := range r.requests {
		if q.Selector != "registry:2" || q.Priority != 220 || q.Group != audio.EffectsChannel || q.Repeat {
			t.Fatalf("%s: request %d is %s priority %d group %v repeat %v, want click01 at 220", what, i, q.Selector, q.Priority, q.Group, q.Repeat)
		}
	}
}

// clickingTipTown is a first-game town whose presses click.
type clickingTipTown struct{ fakeTipSurfaceEnumTown }

func (*clickingTipTown) TownClickSounds() bool { return true }

// TestTownTipClosePressRequestsClick01: the room tip's Close press requests
// click01 each time, the release and a press elsewhere nothing (TOWN-547).
func TestTownTipClosePressRequestsClick01(t *testing.T) {
	tip := TipPanelView{Rect: SchoolTipRect, Text: "the school teaches skills", Art: tipTestArt(), Font: shopTipTestFont()}
	town := &clickingTipTown{fakeTipSurfaceEnumTown{view: TownSurfaceView{Kind: TownSurfaceSchool, SchoolClass: -1, Tip: tip}}}
	a := latchTownApp(t, town)
	rec := &pressSoundRecorder{}
	a.SetAudio(rec, fixedUISoundBank())
	inside, _ := sampleInside(TipPanelCloseRect(tip.Rect))
	pointer := func(action string, p image.Point) {
		t.Helper()
		if err := a.HeadlessPointer(action, p.X, p.Y); err != nil {
			t.Fatal(err)
		}
	}
	pointer("press", image.Pt(600, 300))
	pointer("release", image.Pt(600, 300))
	wantClicks(t, rec, 0, "a press outside the tip")
	pointer("press", inside)
	wantClicks(t, rec, 1, "the Close press")
	pointer("release", inside)
	wantClicks(t, rec, 1, "the Close release")
	if town.closed != 1 {
		t.Fatalf("the Close release closed %d time(s)", town.closed)
	}
}

// TestMissionTipClosePressRequestsClick01 is the mission popup's Close.
func TestMissionTipClosePressRequestsClick01(t *testing.T) {
	v := &Viewer{}
	rec := &pressSoundRecorder{}
	v.SetAudio(rec, fixedUISoundBank())
	dress := MissionTipDress{Rect: image.Rect(100, 100, 412, 300), Art: tipTestArt(), Font: shopTipTestFont()}
	v.SetMissionTipDress(dress)
	v.ShowMissionTip("a mission tip")
	r := TipPanelCloseRect(v.MissionTip().Rect)
	p := r.Min.Add(r.Max).Div(2)
	v.missionTipGesture(image.Pt(5, 5), true, false)
	v.missionTipGesture(image.Pt(5, 5), false, true)
	wantClicks(t, rec, 0, "a press outside the mission tip")
	v.missionTipGesture(p, true, false)
	wantClicks(t, rec, 1, "the mission Close press")
	v.missionTipGesture(p, false, true)
	wantClicks(t, rec, 1, "the mission Close release")
	if v.MissionTip().Showing() {
		t.Fatal("the Close release left the mission tip showing")
	}
}

// TestMissionTipHeldCloseIsDropped: what drops a held Close of the town's tip
// drops the mission's, and a release without a new press then closes nothing.
func TestMissionTipHeldCloseIsDropped(t *testing.T) {
	for name, in := range map[string]appInput{
		"lost focus": {Unfocused: true}, "Escape": {Escape: true}, "right button": {SecondaryPressed: true},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFlow(NewPicker(flowFixture()), nil)
			v := missionTipViewer(t)
			f.enter(v, nil, nil, nil, nil, nil, nil, nil, nil, nil)
			v.ShowMissionTip("a mission tip")
			r := TipPanelCloseRect(v.MissionTip().Rect)
			p := r.Min.Add(r.Max).Div(2)
			a := &App{flow: f}
			v.missionTipGesture(p, true, false)
			a.validateTipPointer(appInput{})
			if !v.mtip.closePress.Holds() {
				t.Fatal("a quiet tick dropped the held Close")
			}
			a.validateTipPointer(in)
			v.missionTipGesture(p, false, true)
			if !v.MissionTip().Showing() {
				t.Fatal("the release closed the tip after its press was dropped")
			}
		})
	}
}

// missionTipViewer is a fresh map viewer dressed for the mission tip.
func missionTipViewer(t *testing.T) *Viewer {
	t.Helper()
	v, err := NewViewer("t", grid(8, 8), &terrain.Tileset{})
	if err != nil {
		t.Fatalf("NewViewer: %v", err)
	}
	v.SetMissionTipDress(MissionTipDress{Rect: image.Rect(100, 100, 412, 300), Art: tipTestArt(), Font: shopTipTestFont()})
	return v
}

// TestMissionTipOutlivesMission (SESS-309, R2-ENGINE-5753): an open tip box
// stays through a load or a town into the next mission, not the main menu.
func TestMissionTipOutlivesMission(t *testing.T) {
	const text = "a mission tip"
	enter := func(f *flow, v *Viewer) {
		f.enter(v, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	}
	loaded := func(t *testing.T) *flow {
		t.Helper()
		f := newFlow(NewPicker(flowFixture()), nil)
		old := missionTipViewer(t)
		enter(f, old)
		old.ShowMissionTip(text)
		f.leaveMap()
		enter(f, missionTipViewer(t))
		return f
	}
	t.Run("through a load", func(t *testing.T) {
		f := loaded(t)
		got := f.viewer.MissionTip()
		if got.Text != text || !got.Showing() {
			t.Fatalf("new mission tip %q showing %v, want %q showing", got.Text, got.Showing(), text)
		}
	})
	t.Run("through the town", func(t *testing.T) {
		f := newFlow(NewPicker(flowFixture()), nil)
		old, fresh := missionTipViewer(t), missionTipViewer(t)
		enter(f, old)
		old.ShowMissionTip(text)
		f.leaveMap()
		f.dropCarry(ScreenTown)
		enter(f, fresh)
		if got := fresh.MissionTip(); got.Text != text || !got.Showing() {
			t.Fatalf("tip %q showing %v after the town, want %q showing", got.Text, got.Showing(), text)
		}
	})
	t.Run("closed in the town", func(t *testing.T) {
		f := newFlow(NewPicker(flowFixture()), nil)
		old, fresh := missionTipViewer(t), missionTipViewer(t)
		enter(f, old)
		old.ShowMissionTip(text)
		f.leaveMap()
		f.dropCarry(ScreenTown)
		town := &fakeTipSquareEnumTown{}
		f.town, f.screen = town, ScreenTown
		if !f.closeTip() || town.closed != 1 {
			t.Fatal("the press did not close the town's tip")
		}
		enter(f, fresh)
		if got := fresh.MissionTip(); got.Showing() {
			t.Fatalf("tip %q came back after Close in the town", got.Text)
		}
	})
	t.Run("through toMenu", func(t *testing.T) {
		f := newFlow(NewPicker(flowFixture()), nil)
		old := missionTipViewer(t)
		enter(f, old)
		old.ShowMissionTip(text)
		f.toMenu()
		if old.MissionTip().Showing() {
			t.Fatalf("the viewer outlived the menu with tip %q", old.MissionTip().Text)
		}
		enter(f, missionTipViewer(t))
		if got := f.viewer.MissionTip(); got.Showing() {
			t.Fatalf("mission tip after toMenu shows %q, want none", got.Text)
		}
	})
	// Into the next mission the pack strip and the spell book go over too and a
	// LOAD keeps neither; the new mission's own selection stands (UNIT-685).
	for _, next := range []bool{true, false} {
		f := newFlow(NewPicker(flowFixture()), nil)
		old, fresh := missionTipViewer(t), missionTipViewer(t)
		old.SetEntities([]MapEntity{{ID: 7, PartyID: "hero"}, {ID: 8, PartyID: "gone"}, {ID: 9}})
		fresh.SetEntities([]MapEntity{{ID: 21}, {ID: 22, PartyID: "friend"}, {ID: 23, PartyID: "hero"}})
		enter(f, old)
		old.sel = selection{7, 8, 9}
		fresh.sel = selection{23}
		old.SetPackShown(true)
		old.SetSpellBookShown(true)
		fresh.SetPackShown(false)
		fresh.SetSpellBookShown(false)
		if next {
			f.advance = func(...NoticeAction) (NoticeDest, string, MapOpener) {
				return NoticeToMission, "", func() (*Viewer, MapTick, MapOrder, MapCadence, MapAffect, MapAdvance, MapAttack, MapGrab, MapStance, MapMarch, error) {
					return fresh, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil
				}
			}
			f.takeNoticeAction(NoticeVictory)
		} else {
			f.leaveMap()
			enter(f, fresh)
		}
		want := []uint32{23}
		if got := fresh.SelectedUnits(); f.viewer != fresh || !slices.Equal(got, want) ||
			fresh.hudShown(hudPanelPack) != next || fresh.hudShown(hudPanelBook) != next {
			t.Fatalf("next mission %v: selection %v, pack %v, book %v", next, got, fresh.hudShown(hudPanelPack), fresh.hudShown(hudPanelBook))
		}
	}
}

// TestTownDialoguePagePressRequestsClick01: a dialogue's page button press
// requests click01 in a town and in a mission, and its release nothing
// (DIALOGUE-080 reads the town's panel).
func TestTownDialoguePagePressRequestsClick01(t *testing.T) {
	for _, tc := range []struct {
		surface string
		want    int
		clicks  bool
	}{{"town", 1, true}, {"town", 1, false}, {"mission", 1, true}} {
		f := newDialoguePointerFixture(t, tc.surface)
		if town, ok := f.app.flow.town.(*pointerDialogueTown); ok {
			town.clicks = tc.clicks
		}
		rec := &pressSoundRecorder{}
		f.app.SetAudio(rec, fixedUISoundBank())
		p := f.button.Min.Add(f.button.Max).Div(2)
		f.pointer(t, "press", p, 0)
		wantClicks(t, rec, tc.want, tc.surface+" page press")
		f.pointer(t, "release", p, 1)
		wantClicks(t, rec, tc.want, tc.surface+" page release")
	}
}

// TestFirstGameTownSurfaceButtonsRequestNoClick: a first-game tavern or
// school button release requests no click01 (TOWN-548, TAVERN-028,
// TOWN-551); a town without the first game's click model still clicks.
func TestFirstGameTownSurfaceButtonsRequestNoClick(t *testing.T) {
	for _, first := range []bool{false, true} {
		plain := fakeTipSurfaceEnumTown{view: TownSurfaceView{Kind: TownSurfaceSchool, SchoolClass: -1,
			Buttons: []TownSurfaceButton{{Enabled: true}, {Enabled: true}}}}
		var town TownScreen = &plain
		if first {
			town = &clickingTipTown{plain}
		}
		a := latchTownApp(t, town)
		rec := &pressSoundRecorder{}
		a.SetAudio(rec, fixedUISoundBank())
		r := TownSurfaceButtonRect(TownSurfaceSchool, 0)
		p := r.Min.Add(r.Max).Div(2)
		for _, edge := range []string{"press", "release"} {
			if err := a.HeadlessPointer(edge, p.X, p.Y); err != nil {
				t.Fatal(err)
			}
		}
		want := 1
		if first {
			want = 0
		}
		wantClicks(t, rec, want, "a school button press and release")
	}
}
