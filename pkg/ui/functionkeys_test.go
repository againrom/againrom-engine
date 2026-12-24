package ui

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"image"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"againrom/pkg/words"
)

type spySaveSeams struct {
	saved   []bool
	loaded  []string
	entries []SaveEntry
	failure error
	toTown  bool
}

func (s *spySaveSeams) install(a *App) {
	a.SetSaveSeams(func(onMap bool) (string, error) {
		s.saved = append(s.saved, onMap)
		return "generated.ags", s.failure
	}, func() []SaveEntry { return s.entries }, func(name string) (MapOpener, bool, error) {
		s.loaded = append(s.loaded, name)
		return nil, s.toTown, s.failure
	})
}

func TestFunctionKeysHavePhysicalBindingsAndKeepDiagnostics(t *testing.T) {
	bindings := bindingSource(t)
	for action, key := range map[missionKeyAction]ebiten.Key{
		missionKeySaveGame: ebiten.KeyF2, missionKeyLoadGame: ebiten.KeyF3,
	} {
		for _, p := range missionKeyGameProfiles {
			if b := missionRow(t, p, action, key); b.ctrl != modHeld || b.shift != modAny || b.alt != modFree || b.hold {
				t.Errorf("binding %v = %+v, want a Ctrl press edge without Alt", key, b)
			}
		}
	}
	for _, tc := range []struct {
		key         ebiten.Key
		shift, ctrl bool
		want        func(appInput) bool
	}{
		{ebiten.KeyF4, false, false, func(in appInput) bool { return in.QuickSpell[0] && !in.Reveal }},
		{ebiten.KeyF4, true, true, func(in appInput) bool { return in.Reveal && !in.QuickSave }},
		{ebiten.KeyF9, false, false, func(in appInput) bool { return in.QuickSpell[5] }},
		{ebiten.KeyF10, true, true, func(in appInput) bool { return in.Grid }},
		{ebiten.KeyF11, true, true, func(in appInput) bool { return in.Readout }},
	} {
		in := appInput{Viewer: Input{Shift: tc.shift, Ctrl: tc.ctrl}}
		in.readMissionKeys(missionKeyPatrol, onlyKey(tc.key), tc.ctrl)
		if !tc.want(in) {
			t.Errorf("first-game key %v Shift %v Ctrl %v changed", tc.key, tc.shift, tc.ctrl)
		}
	}
	if bindings["ShiftHeld"] != "in.Viewer.Shift" {
		t.Errorf("ShiftHeld = %q, want the shared Shift level", bindings["ShiftHeld"])
	}
	if got, want := deviceSampleSource(t, "Shift"), "heldkey.Pressed(ebiten.KeyShiftLeft) || heldkey.Pressed(ebiten.KeyShiftRight)"; got != want {
		t.Errorf("sampled shift = %q, want %q", got, want)
	}
	for field, expr := range bindings {
		if strings.Contains(expr, "ebiten.KeyF2)") && field != "SaveGame" ||
			strings.Contains(expr, "ebiten.KeyF3)") && field != "LoadGame" ||
			strings.Contains(expr, "ebiten.KeyF4)") && field != "QuickSave" && field != "Reveal" ||
			strings.Contains(expr, "ebiten.KeyF9)") && field != "QuickLoad" {
			t.Errorf("duplicate original key binding: %s = %s", field, expr)
		}
	}
	for _, p := range missionKeyGameProfiles {
		for _, b := range missionBindings(p) {
			if b.key == ebiten.KeyF2 && b.action != missionKeySaveGame && b.action != missionKeyQuickSave ||
				b.key == ebiten.KeyF3 && b.action != missionKeyLoadGame && b.action != missionKeyQuickLoad {
				t.Errorf("profile %d: duplicate original key binding: %s = %s", p, b.name, missionKeyActionNames[b.action])
			}
		}
	}
}

func deviceSampleSource(t *testing.T, field string) string {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "viewer.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile("viewer.go")
	if err != nil {
		t.Fatal(err)
	}
	var out string
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "readInput" {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			kv, ok := n.(*ast.KeyValueExpr)
			if !ok {
				return true
			}
			if id, ok := kv.Key.(*ast.Ident); ok && id.Name == field {
				lo, hi := fset.Position(kv.Value.Pos()).Offset, fset.Position(kv.Value.End()).Offset
				out = string(src[lo:hi])
			}
			return true
		})
	}
	return out
}

func TestFunctionKeyContextTableUsesOriginalActions(t *testing.T) {
	// Independent transcription of keyboard.tsv rows 12-15. Menu row order
	// and its empty-store Load disable do not supply this expectation.
	for _, tc := range []struct {
		name     string
		town     bool
		campaign bool
		input    appInput
		want     Screen
		page     gameMenuPage
		saves    []bool
	}{
		{"campaign F2", false, true, appInput{SaveGame: true}, ScreenGameMenu, gameMenuRoot, []bool{true}},
		{"campaign F3 empty store", false, true, appInput{LoadGame: true}, ScreenLoad, gameMenuRoot, nil},
		{"campaign simultaneous", false, true, appInput{SaveGame: true, LoadGame: true}, ScreenGameMenu, gameMenuRoot, []bool{true}},
		{"standalone F2", false, false, appInput{SaveGame: true}, ScreenMap, gameMenuRoot, nil},
		{"standalone F3", false, false, appInput{LoadGame: true}, ScreenGameMenu, gameMenuDiplomacyPage, nil},
		{"standalone simultaneous", false, false, appInput{SaveGame: true, LoadGame: true}, ScreenGameMenu, gameMenuDiplomacyPage, nil},
		{"town F2", true, false, appInput{SaveGame: true}, ScreenGameMenu, gameMenuRoot, []bool{false}},
		{"town F3 empty store", true, false, appInput{LoadGame: true}, ScreenLoad, gameMenuRoot, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHaltFix(t, haltOpts{})
			h.v.SetGameMenuContext(func() GameMenuContext {
				return GameMenuContext{Campaign: tc.campaign, Relations: []GameMenuRelation{{Slot: 3, Name: "ally"}}}
			})
			if tc.town {
				h.a.SetTown(&stubTown{rows: []TownRow{{Text: "town", Choosable: true}}})
				if !h.a.flow.showTown("") {
					t.Fatal("town unavailable")
				}
			}
			spy := &spySaveSeams{}
			spy.install(h.a)
			h.frame(tc.input)
			if h.a.Screen() != tc.want || h.a.flow.menuPage != tc.page || !reflect.DeepEqual(spy.saved, tc.saves) {
				t.Fatalf("got screen/page/save = %v/%v/%v, want %v/%v/%v", h.a.Screen(), h.a.flow.menuPage, spy.saved, tc.want, tc.page, tc.saves)
			}
			if tc.want == ScreenLoad && (h.a.flow.msg != "no saved games" || h.a.flow.loadBack != ScreenGameMenu) {
				t.Fatalf("empty Load did not open with retained origin: %q / %v", h.a.flow.msg, h.a.flow.loadBack)
			}
			if len(tc.saves) > 0 && h.a.flow.msg != AuthoredWords().SaveAcknowledgement {
				t.Fatalf("Save lost its common acknowledgement: %q", h.a.flow.msg)
			}
			if tc.page == gameMenuDiplomacyPage && !reflect.DeepEqual(h.a.flow.menuContext.Relations, []GameMenuRelation{{Slot: 3, Name: "ally"}}) {
				t.Fatal("Diplomacy did not read the live relation context")
			}
		})
	}
}

func TestFunctionKeysPreserveSaveFailureAndModalOwnership(t *testing.T) {
	h := newHaltFix(t, haltOpts{})
	spy := &spySaveSeams{failure: errors.New("disk unavailable")}
	spy.install(h.a)
	h.frame(appInput{SaveGame: true})
	if h.a.Screen() != ScreenGameMenu || h.a.flow.msg != "disk unavailable" || !h.v.menuUp {
		t.Fatalf("failed save lost its held error surface: %v/%q", h.a.Screen(), h.a.flow.msg)
	}
	h.frame(appInput{SaveGame: true, LoadGame: true})
	if len(spy.saved) != 1 || h.a.Screen() != ScreenGameMenu || h.a.flow.msg != "disk unavailable" {
		t.Fatal("a key behind the error/menu surface created another action")
	}
}

func TestFunctionKeysRespectFocusPopupTextAndTownDialogue(t *testing.T) {
	for _, key := range []appInput{{SaveGame: true}, {LoadGame: true}} {
		for _, blocked := range []string{"focus", "notice", "notice closes", "popup", "text", "documents", "menu", "picker", "town dialogue"} {
			t.Run(blocked, func(t *testing.T) {
				input := key
				h := newHaltFix(t, haltOpts{})
				spy := &spySaveSeams{}
				spy.install(h.a)
				switch blocked {
				case "focus":
					input.Unfocused = true
				case "notice":
					h.v.SetNotice("notice", NoticeDialogue)
				case "notice closes":
					h.v.SetNotice("notice", NoticeDialogue)
					input.Enter = true
				case "popup":
					h.v.menuUp = true
				case "text":
					h.a.flow.screen = ScreenChargen // character-name text owns keys
				case "documents":
					h.a.flow.screen = ScreenDocuments
				case "menu":
					h.a.flow.screen = ScreenMenu
				case "picker":
					h.a.flow.screen = ScreenPicker
				case "town dialogue":
					h.a.SetTown(&fakeTownDialogue{pic: image.NewRGBA(image.Rect(0, 0, 10, 10))})
					h.a.flow.showTown("")
				}
				before := h.a.Screen()
				h.frame(input)
				if h.a.Screen() != before || len(spy.saved) != 0 || h.a.flow.loadList != nil {
					t.Fatalf("%s failed to own the function key", blocked)
				}
			})
		}
	}
}

func TestFunctionKeyNavigationConsumesSameFrameSideInput(t *testing.T) {
	for _, key := range []appInput{{SaveGame: true}, {LoadGame: true}} {
		h := newHaltFix(t, haltOpts{})
		spy := &spySaveSeams{}
		spy.install(h.a)
		key.Grid, key.Readout, key.LightStep, key.Pause = true, true, true, true
		key.PrimaryPressed, key.PrimaryReleased, key.Enter = true, true, true
		key.Typed = "s"
		key.Viewer = Input{PanRight: true}
		world, anim, cameraX, cameraY := h.w.world, h.v.AnimationCounter(), h.v.Camera().X, h.v.Camera().Y
		h.frame(key)
		if h.w.world != world || h.v.AnimationCounter() != anim || h.v.Camera().X != cameraX || h.v.Camera().Y != cameraY || h.v.GridOverlay() || h.a.flow.stopped {
			t.Fatal("function-key navigation leaked side input into the old map")
		}
		if len(spy.saved) > 1 || len(spy.loaded) != 0 {
			t.Fatal("the navigation frame also activated its new surface")
		}
	}
}

func TestFunctionKeyNavigationOwnsEarlierHeldMouseRelease(t *testing.T) {
	// Literal destination coordinates and effects, independent of menuRows.
	// Earlier-down is the returned review history; same-frame-down is its
	// passing control. Every new route must also permit the next fresh click.
	for _, tc := range []struct {
		name             string
		town, standalone bool
		save             bool
		x, y             int
	}{
		{"map Save", false, false, true, 240, 130},
		{"map Load", false, false, false, 200, 380},
		{"town Save", true, false, true, 240, 180},
		{"town Load", true, false, false, 200, 380},
		{"standalone Diplomacy", false, true, false, 396, 394},
	} {
		for _, downWithKey := range []bool{false, true} {
			t.Run(tc.name+map[bool]string{false: "/earlier-down", true: "/same-frame-down"}[downWithKey], func(t *testing.T) {
				h := newHaltFix(t, haltOpts{})
				h.a.Layout(640, 480)
				if tc.town {
					h.a.SetTown(&stubTown{rows: []TownRow{{Text: "town", Choosable: true}}})
					h.a.flow.showTown("")
				}
				if tc.standalone {
					h.v.SetGameMenuContext(func() GameMenuContext { return GameMenuContext{} })
				}
				spy := &spySaveSeams{entries: []SaveEntry{{Name: "named.ags", Label: "selected save"}}, failure: errors.New("observed action")}
				spy.install(h.a)
				held := appInput{CursorX: 300, CursorY: 300, Viewer: Input{PrimaryDown: true, CursorX: 300, CursorY: 300}}
				if !downWithKey {
					press := held
					press.PrimaryPressed = true
					h.frame(press)
					h.frame(held)
				}
				key := held
				key.PrimaryPressed = downWithKey
				key.SaveGame, key.LoadGame = tc.save, !tc.save
				h.frame(key)
				wantScreen, wantPage := h.a.Screen(), h.a.flow.menuPage
				wantSaves := 0
				if tc.save {
					wantSaves = 1
				}
				h.frame(held)
				h.frame(held)
				release := appInput{PrimaryReleased: true, CursorX: tc.x, CursorY: tc.y, Viewer: Input{CursorX: tc.x, CursorY: tc.y}}
				h.frame(release)
				if len(spy.saved) != wantSaves || len(spy.loaded) != 0 || h.a.Screen() != wantScreen || h.a.flow.menuPage != wantPage {
					t.Fatalf("old-screen release activated destination: saves=%d want=%d loads=%d screen=%v page=%v", len(spy.saved), wantSaves, len(spy.loaded), h.a.Screen(), h.a.flow.menuPage)
				}
				press := release
				press.PrimaryPressed, press.PrimaryReleased, press.Viewer.PrimaryDown = true, false, true
				h.frame(press)
				h.frame(release)
				switch {
				case tc.save:
					if len(spy.saved) != 2 {
						t.Fatal("fresh Save click was suppressed")
					}
				case tc.standalone:
					if h.a.flow.menuPage != gameMenuRoot {
						t.Fatal("fresh Cancel click was suppressed")
					}
				default:
					if len(spy.loaded) != 1 {
						t.Fatal("fresh Load click was suppressed")
					}
				}
			})
		}
	}
}

func TestFunctionKeyLoadIdleThenImmediateEscapeOrReturnOwesNoTime(t *testing.T) {
	for _, again := range []bool{false, true} {
		h := newHaltFix(t, haltOpts{})
		spy := &spySaveSeams{}
		spy.install(h.a)
		h.frame(appInput{LoadGame: true})
		if h.a.Screen() != ScreenLoad {
			t.Fatal("F3 did not open Load")
		}
		world, anim := h.w.world, h.v.AnimationCounter()
		for i := 0; i < 310; i++ { // 31 seconds, not one missed ordinary tick
			h.frame(haltNeutral())
		}
		h.frame(appInput{Escape: true}) // Load -> map, no neutral frame
		if again {
			// The menu opened and closed at once keeps the held span too.
			h.frame(appInput{Escape: true})
			h.frame(appInput{Typed: "r"})
		}
		if h.a.Screen() != ScreenMap || h.w.world != world || h.v.AnimationCounter() != anim {
			t.Fatalf("again=%v repaid time during dismissal: world=%d anim=%d", again, h.w.world-world, h.v.AnimationCounter()-anim)
		}
		h.frame(haltNeutral())
		h.frame(haltNeutral())
		// Two ordinary 100-ms frames may earn at most four 62-ms sim ticks
		// and two 100-ms ambient frames, never the 31-second hidden interval.
		if got := h.w.world - world; got < 1 || got > 4 {
			t.Fatalf("again=%v resumed with %d sim ticks, want 1..4", again, got)
		}
		if got := h.v.AnimationCounter() - anim; got > 3 {
			t.Fatalf("again=%v resumed with %d ambient ticks, want <=3", again, got)
		}
	}
}

func TestFunctionKeyLoadFailureAndSuccessKeepExistingLoadRoute(t *testing.T) {
	h := newHaltFix(t, haltOpts{})
	h.a.SetTown(&stubTown{rows: []TownRow{{Text: "town", Choosable: true}}})
	spy := &spySaveSeams{entries: []SaveEntry{{Name: "named.ags", Label: "selected save"}}, failure: errors.New("bad save")}
	spy.install(h.a)
	h.frame(appInput{LoadGame: true})
	h.frame(appInput{Enter: true})
	if h.a.Screen() != ScreenLoad || h.a.flow.msg != "named.ags: "+words.For("").Text("load.failure.refused") || h.a.HeadlessLoadRefusal() != "bad save" {
		t.Fatalf("load refusal lost its file and retry surface: %v %q", h.a.Screen(), h.a.flow.msg)
	}
	spy.failure, spy.toTown = nil, true
	h.frame(appInput{Enter: true})
	if h.a.Screen() != ScreenTown || !reflect.DeepEqual(spy.loaded, []string{"named.ags", "named.ags"}) {
		t.Fatal("successful F3 Load did not use the common load destination")
	}
}

func TestFunctionKeysAreAvailableThroughHeadlessPhysicalVocabulary(t *testing.T) {
	h := newHaltFix(t, haltOpts{})
	spy := &spySaveSeams{}
	spy.install(h.a)
	if err := h.a.HeadlessKey("ctrl-f2"); err != nil || len(spy.saved) != 1 {
		t.Fatalf("headless Ctrl+F2: saves=%v err=%v", spy.saved, err)
	}
	h.a.step(appInput{Escape: true}, time.Unix(100, 0))
	if err := h.a.HeadlessKey("ctrl-f3"); err != nil || h.a.Screen() != ScreenLoad {
		t.Fatalf("headless F3: screen=%v err=%v", h.a.Screen(), err)
	}
}
