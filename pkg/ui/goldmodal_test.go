package ui

import (
	"image"
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
)

// purseApp is an open map with entity 5 selected and a two-cell pack: one item
// and a purse of 2500 (cell 1).
func purseApp(t *testing.T) (*App, *Viewer) {
	t.Helper()
	a := inventoryTestApp(t)
	v := a.flow.viewer
	layoutViewport(v, MenuWindowW, wornBoxFixtureH)
	v.SetEntities([]MapEntity{{ID: 5, Cell: image.Pt(1, 1)}})
	v.sel = selection{5}
	v.SetInventorySubject(InventorySubject{
		ID:        5,
		Pack:      []*image.RGBA{solidPic(8, 8, color.RGBA{R: 0xff, A: 0xff}), solidPic(8, 8, color.RGBA{G: 0xff, A: 0xff})},
		PackCount: []uint32{1, 2500},
		PackPurse: []bool{false, true},
	})
	if _, n, ok := v.goldPurse(); !ok || n != 2500 {
		t.Fatalf("setup: purse = %d, %v", n, ok)
	}
	return a, v
}

type purseGesture struct {
	t *testing.T
	a *App
}

func (g purseGesture) press(x, y int, shift bool) {
	g.a.step(appInput{CursorX: x, CursorY: y, PrimaryPressed: true, ShiftHeld: shift,
		Viewer: Input{CursorX: x, CursorY: y, PrimaryDown: true, Shift: shift}}, commandFrozen)
}

func (g purseGesture) move(x, y int, shift bool) {
	g.a.step(appInput{CursorX: x, CursorY: y, ShiftHeld: shift,
		Viewer: Input{CursorX: x, CursorY: y, PrimaryDown: true, Shift: shift}}, commandFrozen)
}

func (g purseGesture) release(x, y int) {
	g.a.step(appInput{CursorX: x, CursorY: y, PrimaryReleased: true,
		Viewer: Input{CursorX: x, CursorY: y}}, commandFrozen)
}

func (g purseGesture) key(in appInput) {
	g.a.step(in, commandFrozen)
}

func (g purseGesture) doubleClick(x, y int) {
	g.press(x, y, false)
	g.release(x, y)
	g.press(x, y, false)
	g.release(x, y)
}

func (g purseGesture) ground() (int, int) {
	x, y, err := g.a.HeadlessGroundPoint()
	if err != nil {
		g.t.Fatal(err)
	}
	return x, y
}

func purseCenter(t *testing.T, v *Viewer) (int, int) {
	t.Helper()
	return packCellCenter(t, v, 1)
}

func TestPackDragDoesNotOutliveMapInput(t *testing.T) {
	for _, interrupt := range []appInput{{Unfocused: true}, {Escape: true}, {Enter: true}, {Help: true}} {
		a, v := purseApp(t)
		a.SetCheatCommands(func(string) {}, nil)
		v.SetFont(messageFont())
		a.flow.words.HelpText = "help"
		v.SetWords(a.flow.words)
		g := purseGesture{t, a}
		x, y := packCellCenter(t, v, 0)
		g.press(x, y, false)
		g.move(x+3*TapSlop, y, false)
		if !v.dragActive {
			t.Fatal("the item did not lift")
		}
		interrupt.Viewer.PrimaryDown = true
		g.key(interrupt)
		switch {
		case interrupt.Escape && a.Screen() != ScreenGameMenu:
			t.Fatal("Escape did not open the menu")
		case interrupt.Enter && !a.cheatChatOpen():
			t.Fatal("Enter did not open chat")
		case interrupt.Help && !v.HelpOpen():
			t.Fatal("Help did not open")
		}
		if !interrupt.Unfocused {
			g.key(appInput{Escape: true})
		}
		if a.Screen() != ScreenMap || v.popupOpen() || a.cheatChatOpen() || v.dragActive || v.invGrab {
			t.Fatalf("menu %v, chat %v, help %v, screen %v, dragging %v, captured %v", interrupt.Escape, interrupt.Enter, interrupt.Help, a.Screen(), v.dragActive, v.invGrab)
		}
		gx, gy := g.ground()
		g.release(gx, gy)
		if _, _, _, _, ok := v.TakeInventoryDrop(); ok {
			t.Fatal("the interrupted gesture dropped an item")
		}
	}
}

// The purse drag reserves one thousand in the preview without touching the
// stored subject, and a release on the ground spends that share as a request
// that names the selected unit. No item request is raised.
func TestPurseDragReservesPreviewAndRequestsOnGround(t *testing.T) {
	a, v := purseApp(t)
	g := purseGesture{t, a}
	cx, cy := purseCenter(t, v)
	g.press(cx, cy, false)
	g.move(cx+3*TapSlop, cy, false)
	if v.GoldHeld() != 1000 || v.invSubject.PackCount[1] != 2500 || v.previewSubject().PackCount[1] != 1500 {
		t.Fatalf("held %d stored %d preview %d, want 1000 2500 1500", v.GoldHeld(), v.invSubject.PackCount[1], v.previewSubject().PackCount[1])
	}
	gx, gy := g.ground()
	g.release(gx, gy)
	req, ok := v.TakeGoldDrop()
	if !ok || req != (GoldDrop{Amount: 1000, Primary: 5, Over: 5}) {
		t.Fatalf("request %+v, %v, want 1000 from unit 5", req, ok)
	}
	if v.GoldHeld() != 0 {
		t.Fatalf("held %d after the release", v.GoldHeld())
	}
	if idx, ok := v.TakeInventoryEquip(); ok {
		t.Fatalf("the purse raised an equip request for %d", idx)
	}
	if _, idx, _, _, ok := v.TakeInventoryDrop(); ok {
		t.Fatalf("the purse raised an item drop for %d", idx)
	}
}

// Shift takes the whole available balance, and a share never exceeds it.
func TestPurseDragWithShiftTakesTheBalanceAndShareIsBounded(t *testing.T) {
	a, v := purseApp(t)
	g := purseGesture{t, a}
	cx, cy := purseCenter(t, v)
	g.press(cx, cy, true)
	g.move(cx+3*TapSlop, cy, true)
	if v.GoldHeld() != 2500 || v.previewSubject().PackCount[1] != 0 {
		t.Fatalf("shift held %d preview %d, want 2500 and 0", v.GoldHeld(), v.previewSubject().PackCount[1])
	}
	gx, gy := g.ground()
	g.release(gx, gy)
	if req, ok := v.TakeGoldDrop(); !ok || req.Amount != 2500 {
		t.Fatalf("shift request %+v, %v", req, ok)
	}

	v.SetInventorySubject(InventorySubject{ID: 5, Pack: v.invSubject.Pack, PackCount: []uint32{1, 70}, PackPurse: []bool{false, true}})
	g.press(cx, cy, false)
	g.move(cx+3*TapSlop, cy, false)
	if v.GoldHeld() != 70 {
		t.Fatalf("a purse of 70 held %d", v.GoldHeld())
	}

	// A purse of 0 or below holds its whole word (R2-ENGINE-5557, SHOP-250):
	// the preview shows none, a release requests nothing and the editor stays
	// closed.
	a, v = purseApp(t)
	g = purseGesture{t, a}
	v.SetInventorySubject(InventorySubject{ID: 5, Pack: v.invSubject.Pack, PackCount: []uint32{1, 1<<32 - 100}, PackPurse: []bool{false, true}})
	g.press(cx, cy, true)
	g.move(cx+3*TapSlop, cy, true)
	if v.GoldHeld() != 1<<32-100 || v.previewSubject().PackCount[1] != 0 {
		t.Fatalf("a purse of -100 held %d, preview %d, want %d and 0", v.GoldHeld(), v.previewSubject().PackCount[1], uint32(1<<32-100))
	}
	gx, gy = g.ground()
	g.release(gx, gy)
	if req, ok := v.TakeGoldDrop(); ok {
		t.Fatalf("a purse of -100 released %+v", req)
	}
	v.openGoldModal()
	if v.goldModalOpen() {
		t.Fatal("a purse of -100 opened the editor")
	}
}

// A release anywhere but the ground returns the share: no request, no held
// amount and no item action.
func TestPurseDragReleasedOffTheGroundRequestsNothing(t *testing.T) {
	for _, name := range []string{"doll box", "origin cell", "pack bar"} {
		t.Run(name, func(t *testing.T) {
			a, v := purseApp(t)
			g := purseGesture{t, a}
			cx, cy := purseCenter(t, v)
			box, ok := v.heldItemBox()
			if !ok {
				t.Fatal("setup: no doll box")
			}
			at := map[string]image.Point{
				"doll box":    box.Min.Add(box.Max).Div(2),
				"origin cell": image.Pt(cx, cy),
				"pack bar":    image.Pt(cx+1, cy),
			}[name]
			g.press(cx, cy, false)
			g.move(cx+3*TapSlop, cy, false)
			g.release(at.X, at.Y)
			if req, ok := v.TakeGoldDrop(); ok {
				t.Errorf("request %+v", req)
			}
			if v.GoldHeld() != 0 {
				t.Errorf("held %d", v.GoldHeld())
			}
			if idx, ok := v.TakeInventoryEquip(); ok {
				t.Errorf("equip request %d", idx)
			}
			if v.goldModalOpen() {
				t.Error("the release opened the editor")
			}
		})
	}
}

// A double-click on the purse opens the editor over the literal text 0 and
// raises no equip request; a double-click on an item still equips.
func TestPurseDoubleClickOpensTheEditorAndItemDoubleClickStillEquips(t *testing.T) {
	a, v := purseApp(t)
	g := purseGesture{t, a}
	cx, cy := purseCenter(t, v)
	g.doubleClick(cx, cy)
	got, open := a.HeadlessGold()
	if !open || !got.Open || got.Text != "0" || got.Caret != 0 || got.SelStart != 0 || got.SelEnd != 0 || got.Focus != "edit" {
		t.Fatalf("editor state %+v, %v", got, open)
	}
	if idx, ok := v.TakeInventoryEquip(); ok {
		t.Fatalf("the purse raised an equip request for %d", idx)
	}
	g.key(appInput{Escape: true})
	if _, open := a.HeadlessGold(); open {
		t.Fatal("Escape did not close the editor")
	}

	ix, iy := packCellCenter(t, v, 0)
	g.doubleClick(ix, iy)
	if idx, ok := v.TakeInventoryEquip(); !ok || idx != 0 {
		t.Fatalf("item double-click equip = (%d, %v)", idx, ok)
	}
	if _, open := a.HeadlessGold(); open {
		t.Fatal("an item double-click opened the editor")
	}

	// A quest item no drag lifts still answers the double click
	// (R2-ENGINE-5670).
	v.invSubject.PackFixed = []bool{true, false}
	g.press(ix, iy, false)
	g.move(ix+3*TapSlop, iy, false)
	if v.dragActive {
		t.Fatal("a fixed item was lifted")
	}
	g.release(g.ground())
	if _, _, _, _, ok := v.TakeInventoryDrop(); ok {
		t.Fatal("a fixed item was dropped")
	}
	g.doubleClick(ix, iy)
	if idx, ok := v.TakeInventoryEquip(); !ok || idx != 0 {
		t.Fatalf("fixed item double-click use = (%d, %v)", idx, ok)
	}
}

func openPurseEditor(t *testing.T) (*App, *Viewer, purseGesture) {
	t.Helper()
	a, v := purseApp(t)
	g := purseGesture{t, a}
	cx, cy := purseCenter(t, v)
	g.doubleClick(cx, cy)
	if !v.goldModalOpen() {
		t.Fatal("setup: the editor did not open")
	}
	return a, v, g
}

func typeGold(g purseGesture, s string) {
	for _, r := range s {
		g.key(appInput{Typed: string(r)})
	}
}

// Delete clears the prefilled 0, typed digits fill the field and Enter submits
// the amount at the selected owner's cell. The stored purse is untouched.
func TestPurseEditorSubmitsTheTypedAmountAtTheSubject(t *testing.T) {
	a, v, g := openPurseEditor(t)
	g.key(appInput{Delete: true})
	typeGold(g, "700")
	if got, _ := a.HeadlessGold(); got.Text != "700" || got.Caret != 3 {
		t.Fatalf("editor %+v, want text 700 caret 3", got)
	}
	g.key(appInput{Enter: true})
	req, ok := v.TakeGoldDrop()
	if !ok || req.Amount != 700 || !req.AtSubject {
		t.Fatalf("request %+v, %v", req, ok)
	}
	if _, open := a.HeadlessGold(); open {
		t.Fatal("the editor stayed open after Enter")
	}
	if v.invSubject.PackCount[1] != 2500 {
		t.Fatalf("the stored purse changed to %d", v.invSubject.PackCount[1])
	}
}

// A request above the purse takes the available balance; the leading number of
// the text counts, and zero, negative and digitless text request nothing.
func TestPurseEditorClampsToTheBalanceAndRefusesUnparsableText(t *testing.T) {
	cases := []struct {
		name string
		text string
		want uint32
	}{
		{"above the purse", "99999999999", 2500},
		{"wraps no more", "3000000000", 2500},
		{"past the range", "1e400", 2500},
		{"exact", "2500", 2500},
		{"fraction truncates", "12.9", 12},
		{"zero", "", 0},
		{"letters", "abc", 0},
		{"exponent", "1e3", 1000},
		{"percent", "50%", 50},
		{"negative", "-5", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a, v, g := openPurseEditor(t)
			v.missionScreen.ClampedGold = true
			g.key(appInput{Delete: true})
			typeGold(g, c.text)
			g.key(appInput{Enter: true})
			req, ok := v.TakeGoldDrop()
			if c.want == 0 && ok || c.want != 0 && (!ok || req.Amount != c.want) {
				t.Fatalf("text %q gave request %+v, %v, want %d", c.text, req, ok, c.want)
			}
			if _, open := a.HeadlessGold(); open {
				t.Fatal("the editor stayed open")
			}
		})
	}
}

// Cancel, Escape and a focused Cancel button's Enter all request nothing.
func TestPurseEditorCancelPathsRequestNothing(t *testing.T) {
	for name, close := range map[string]func(purseGesture, *App){
		"Escape": func(g purseGesture, a *App) { g.key(appInput{Escape: true}) },
		"Tab to Cancel then Enter": func(g purseGesture, a *App) {
			g.key(appInput{PaneMode: true})
			g.key(appInput{PaneMode: true})
			if got, _ := a.HeadlessGold(); got.Focus != "cancel" {
				g.t.Fatalf("focus %q after two Tabs", got.Focus)
			}
			g.key(appInput{Enter: true})
		},
		"Cancel click": func(g purseGesture, a *App) {
			x, y, err := a.HeadlessGoldControlPoint("cancel")
			if err != nil {
				g.t.Fatal(err)
			}
			g.press(x, y, false)
			g.release(x, y)
		},
	} {
		t.Run(name, func(t *testing.T) {
			a, v, g := openPurseEditor(t)
			g.key(appInput{Delete: true})
			typeGold(g, "700")
			close(g, a)
			if _, open := a.HeadlessGold(); open {
				t.Fatal("the editor stayed open")
			}
			if req, ok := v.TakeGoldDrop(); ok {
				t.Fatalf("request %+v", req)
			}
		})
	}
}

// The action button submits on a release over it, and Shift+Tab walks the
// focus ring backwards. The second game's buttons are narrower, at the card's
// local rectangles (R2-ENGINE-7903); each middle still acts.
func TestPurseEditorActionClickAndFocusRing(t *testing.T) {
	for name, screen := range map[string]MissionScreen{
		"first":  {},
		"second": {GoldButtons: [2]image.Rectangle{image.Rect(68, 118, 138, 138), image.Rect(158, 118, 228, 138)}},
	} {
		t.Run(name, func(t *testing.T) {
			a, v, g := openPurseEditor(t)
			v.missionScreen = screen
			box := v.goldModalBox()
			_, action, cancel := v.goldModalControls()
			wantAction, wantCancel := image.Rect(16, 120, 136, 152).Add(box.Min), image.Rect(160, 120, 280, 152).Add(box.Min)
			if len(screen.GoldButtons) == 2 && !screen.GoldButtons[0].Empty() {
				wantAction, wantCancel = screen.GoldButtons[0].Add(box.Min), screen.GoldButtons[1].Add(box.Min)
			}
			if action != wantAction || cancel != wantCancel {
				t.Fatalf("buttons %v and %v, want %v and %v", action, cancel, wantAction, wantCancel)
			}
			g.key(appInput{Delete: true})
			typeGold(g, "5")
			g.key(appInput{PaneMode: true, ShiftHeld: true})
			if got, _ := a.HeadlessGold(); got.Focus != "cancel" {
				t.Fatalf("Shift+Tab from edit = %q, want cancel", got.Focus)
			}
			x, y, err := a.HeadlessGoldControlPoint("action")
			if err != nil {
				t.Fatal(err)
			}
			fx, fy := v.windowToFrame(x, y)
			if !image.Pt(fx, fy).In(action) {
				t.Fatalf("action point %v is not in %v", image.Pt(fx, fy), action)
			}
			g.press(x, y, false)
			g.release(x, y)
			if req, ok := v.TakeGoldDrop(); !ok || req.Amount != 5 {
				t.Fatalf("action click request %+v, %v", req, ok)
			}
			a2, v2, g2 := openPurseEditor(t)
			v2.missionScreen = screen
			_, _, cancel2 := v2.goldModalControls()
			x, y, err = a2.HeadlessGoldControlPoint("cancel")
			if err != nil {
				t.Fatal(err)
			}
			fx, fy = v2.windowToFrame(x, y)
			if !image.Pt(fx, fy).In(cancel2) {
				t.Fatalf("cancel point %v is not in %v", image.Pt(fx, fy), cancel2)
			}
			g2.press(x, y, false)
			g2.release(x, y)
			if _, open := a2.HeadlessGold(); open {
				t.Fatal("cancel click left the editor open")
			}
			if req, ok := v2.TakeGoldDrop(); ok {
				t.Fatalf("cancel click requested %+v", req)
			}
		})
	}
}

// Editing keys reach the edit only while it holds focus, a typed character
// gives it the focus (R2-ENGINE-5742), and an unfocused window delivers nothing.
func TestPurseEditorGatesInputByFocus(t *testing.T) {
	a, v, g := openPurseEditor(t)
	g.key(appInput{Typed: "7", Unfocused: true})
	g.key(appInput{Delete: true, Unfocused: true})
	g.key(appInput{Enter: true, Unfocused: true})
	if got, _ := a.HeadlessGold(); !got.Open || got.Text != "0" {
		t.Fatalf("unfocused input changed the editor: %+v", got)
	}
	if _, ok := v.TakeGoldDrop(); ok {
		t.Fatal("unfocused Enter requested gold")
	}
	g.key(appInput{PaneMode: true}) // action button focused
	g.key(appInput{Delete: true})
	g.key(appInput{Backspace: true})
	if got, _ := a.HeadlessGold(); got.Text != "0" || got.Focus != "action" {
		t.Fatalf("keys reached the edit through a focused button: %+v", got)
	}
	g.key(appInput{Typed: "9"})
	if got, _ := a.HeadlessGold(); got.Text != "9" || got.Focus != "edit" {
		t.Fatalf("a typed character left the edit without the focus: %+v", got)
	}
}

// With the editor open the map reads no key: Backspace clears no message line
// whether or not the edit takes it, and a typed digit moves no selection.
func TestPurseEditorBlocksMessageClearAndMapKeys(t *testing.T) {
	a, v, g := openPurseEditor(t)
	v.PostMessage("keep me", MessageWhite, time.Hour)
	g.key(appInput{Backspace: true}) // caret zero: the edit declines it
	if len(v.MessageLines()) == 0 {
		t.Fatal("an inert Backspace cleared the message line")
	}
	g.key(appInput{Delete: true})
	typeGold(g, "12")
	g.key(appInput{Backspace: true}) // the edit takes it
	if len(v.MessageLines()) == 0 {
		t.Fatal("an edit Backspace cleared the message line")
	}
	if got, _ := a.HeadlessGold(); got.Text != "1" {
		t.Fatalf("text %q after Backspace, want 1", got.Text)
	}
	if len(v.sel) != 1 || v.sel[0] != 5 {
		t.Fatalf("selection moved to %v", v.sel)
	}
	v.SetRefusedText("~")
	v.blink.off = true
	g.key(appInput{Typed: "~2"})
	if got, _ := a.HeadlessGold(); got.Text != "12" || !v.blink.on() {
		t.Fatalf("text %q, caret shown %v after a refused character and a digit, want 12 and a caret", got.Text, v.blink.on())
	}
	g.key(appInput{Escape: true})
	g.key(appInput{ClearMessages: true})
	if len(v.MessageLines()) != 0 {
		t.Fatal("Backspace no longer clears the message line once the editor is closed")
	}
}

// Backspace changes the text and caret but no selection endpoint, Delete acts
// on a positive selection first, and typed characters replace one.
func TestGoldEditSelectionSemantics(t *testing.T) {
	for _, tc := range []struct {
		name string
		keys []appInput
		want string
	}{
		{"moved caret", []appInput{{End: true}, {Typed: "12"}}, "12"},
		{"ignored input", []appInput{{Backspace: true}, {Typed: "\x0112"}}, "12"},
		{"typed zero", []appInput{{Typed: "0"}, {Typed: "12"}}, "012"},
		{"zero in batch", []appInput{{Typed: "012"}}, "012"},
		{"edited back to zero", []appInput{{Typed: "x"}, {Backspace: true}, {Typed: "12"}}, "12"},
		{"sign in batch", []appInput{{Typed: "-12"}}, "-12"},
		{"space retained", []appInput{{Typed: " "}, {Typed: "12"}}, " 12"},
		{"letter retained", []appInput{{Typed: "x12"}}, "x12"},
		{"letter after zero", []appInput{{End: true}, {Typed: "x12"}}, "12x"},
		{"zero deleted", []appInput{{Delete: true}, {Typed: "x12"}}, "x12"},
		{"zero erased", []appInput{{End: true}, {Backspace: true}, {Typed: "x12"}}, "x12"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, _, gesture := openPurseEditor(t)
			for _, key := range tc.keys {
				gesture.key(key)
			}
			if got, open := a.HeadlessGold(); !open || got.Text != tc.want {
				t.Fatalf("editor %+v, want text %q", got, tc.want)
			}
		})
	}
	g := goldState{text: "12345"}
	g.caret, g.selStart, g.selEnd = 5, 0, 0
	g.move(2, true)
	g.move(1, true)
	if g.caret != 1 || g.selStart != 1 || g.selEnd != 5 {
		t.Fatalf("shift selection = caret %d [%d,%d), want caret 1 [1,5)", g.caret, g.selStart, g.selEnd)
	}
	g.caret = 3
	before := [2]int{g.selStart, g.selEnd}
	if !g.backspace() || g.text != "1245" || g.caret != 2 || [2]int{g.selStart, g.selEnd} != before {
		t.Fatalf("backspace over a selection: %+v", g)
	}
	g.caret = 0
	if g.backspace() || g.text != "1245" {
		t.Fatalf("backspace at caret zero changed the text: %+v", g)
	}
	g.selStart, g.selEnd, g.caret = 1, 3, 3
	g.deleteForward()
	if g.text != "15" || g.caret != 1 || g.selStart != 1 || g.selEnd != 1 {
		t.Fatalf("delete over a selection: %+v", g)
	}
	g.selStart, g.selEnd, g.caret = 0, 2, 2
	g.insert("9")
	if g.text != "9" || g.caret != 1 {
		t.Fatalf("a character over a selection: %+v", g)
	}
	g.move(0, false)
	g.insert("\x01\xff")
	if g.text != "9" {
		t.Fatalf("control and non-ASCII characters inserted: %q", g.text)
	}
	g.text = "123456789012345678901234"
	g.caret, g.selStart, g.selEnd = 24, 24, 24
	g.insert("5")
	if len(g.text) != goldTextLimit {
		t.Fatalf("text grew past the bound: %d", len(g.text))
	}
}

// A press on the amount puts the caret before the letter under the pointer, a
// held move selects, a bare move does neither (MENU-583).
func TestPurseEditorPressPlacesTheCaretAndDragSelects(t *testing.T) {
	a, v, g := openPurseEditor(t)
	g.key(appInput{Delete: true})
	typeGold(g, "2345")
	v.font = gameMenuTestFont()
	x, y := 0, 0
	at := func(letters int) {
		edit, _, _ := v.goldModalControls()
		w, _ := v.font.Measure(v.gold.text[:letters])
		var err error
		if x, y, err = v.frameToWindow(image.Pt(edit.Min.X+editTextX+w, (edit.Min.Y+edit.Max.Y)/2), "amount"); err != nil {
			t.Fatal(err)
		}
	}
	want := func(caret, from, to int) {
		t.Helper()
		if got, _ := a.HeadlessGold(); got.Caret != caret || got.SelStart != from || got.SelEnd != to {
			t.Fatalf("caret %d [%d,%d), want %d [%d,%d)", got.Caret, got.SelStart, got.SelEnd, caret, from, to)
		}
	}
	at(1)
	g.press(x, y, false)
	if got, _ := a.HeadlessGold(); got.Caret != 1 || got.SelStart != got.SelEnd {
		t.Fatalf("a press between the first letters gave %+v", got)
	}
	at(3)
	g.move(x, y, false)
	want(3, 1, 3)
	g.release(x, y)
	at(4)
	g.move(x, y, false)
	want(3, 1, 3)
	typeGold(g, "7")
	if got, _ := a.HeadlessGold(); got.Text != "275" {
		t.Fatalf("typing over the selection leaves %q, want 275", got.Text)
	}
	// One move back over the start keeps the whole first stretch.
	at(1)
	g.press(x, y, false)
	at(3)
	g.move(x, y, false)
	at(0)
	g.move(x, y, false)
	want(0, 0, 3)
}

func TestParseGoldAmount(t *testing.T) {
	for text, want := range map[string]int32{
		"700": 700, "+5": 5, " 7 ": 7, "12.9": 12, "0": 0, "": 0, ".": 0, ".5": 0, "-5": -5,
		"1e3": 1000, "1E3": 1000, "1e+3": 1000, "1e-3": 0, "1e": 1, "abc": 0, "%d": 0, "inf": 0,
		"500%": 500, "5abc": 5, "0x10": 0, "1,000": 1, "16777217": 16777216,
		"2147483647": math.MinInt32, "2147483648": math.MinInt32, "3000000000": -1294967296,
		"4294967296": 0, "5000000000": 705032704, "1e19": 0, "1e39": 0, "1e400": 0,
	} {
		if got := parseGoldAmount(text); got != want {
			t.Errorf("parseGoldAmount(%q) = %d, want %d", text, got, want)
		}
	}
	for amount, want := range map[int32]uint32{7: 7, 100: 100, 101: 100, 0: 0, -5: 0, math.MinInt32: 100} {
		if got := takenGold(amount, 100); got != want {
			t.Errorf("takenGold(%d, 100) = %d, want %d", amount, got, want)
		}
	}
}

// Gold held in the hand stays there through a save point's gesture cancel, and
// the next release drops it or gives it back (MENU-485). The open editor is
// dropped.
func TestPurseGestureCancelKeepsTheGoldInHand(t *testing.T) {
	a, v := purseApp(t)
	g := purseGesture{t, a}
	cx, cy := purseCenter(t, v)
	g.press(cx, cy, false)
	g.move(cx+3*TapSlop, cy, false)
	held := v.GoldHeld()
	if held == 0 {
		t.Fatal("setup: nothing held")
	}
	v.cancelPointerGesture()
	v.cancelGold()
	if v.GoldHeld() != held || !v.dragActive {
		t.Fatalf("held %d drag %v after the cancel, want %d", v.GoldHeld(), v.dragActive, held)
	}
	gx, gy := g.ground()
	g.press(gx, gy, false)
	g.release(gx, gy)
	if req, ok := v.TakeGoldDrop(); !ok || req.Amount != held {
		t.Fatalf("the release after the cancel requested %+v %v, want %d", req, ok, held)
	}

	g.doubleClick(cx, cy)
	if !v.goldModalOpen() {
		t.Fatal("setup: editor closed")
	}
	v.cancelPointerGesture()
	if v.goldModalOpen() {
		t.Fatal("the cancel left the editor open")
	}
}

// The editor draws: its composed picture is the original's rectangle and shows
// the text, so a frame with the editor open differs from one without.
func TestPurseEditorPictureTracksTheDraft(t *testing.T) {
	a, v, g := openPurseEditor(t)
	_ = a
	before, at, ok := v.goldModalPresent()
	if !ok || before.Bounds().Dx() != 296 || before.Bounds().Dy() != 168 || at != image.Pt(100, v.frameH-200) {
		t.Fatalf("editor picture %v at %v, %v", before.Bounds(), at, ok)
	}
	first := append([]byte(nil), before.Pix...)
	g.key(appInput{PaneMode: true})
	after, _, _ := v.goldModalPresent()
	same := len(first) == len(after.Pix)
	for i := 0; same && i < len(first); i++ {
		same = first[i] == after.Pix[i]
	}
	if same {
		t.Fatal("moving focus did not change the drawn editor")
	}
}

// Alt+Backspace reaches no GUI child, the open editor's edit included
// (MENU-082, MENU-088). Plain Backspace is the loss control.
func TestPurseEditorIgnoresAltBackspace(t *testing.T) {
	a, v, g := openPurseEditor(t)
	v.PostMessage("keep me", MessageWhite, time.Hour)
	typeGold(g, "12")
	if got, _ := a.HeadlessGold(); got.Text != "12" || got.Caret != 2 {
		t.Fatalf("setup: editor %+v", got)
	}
	if err := a.HeadlessKey("alt-backspace"); err != nil {
		t.Fatal(err)
	}
	if got, _ := a.HeadlessGold(); got.Text != "12" || got.Caret != 2 || !got.Open {
		t.Fatalf("Alt+Backspace changed the editor: %+v", got)
	}
	if len(v.MessageLines()) == 0 {
		t.Fatal("Alt+Backspace cleared the message line")
	}
	if err := a.HeadlessKey("backspace"); err != nil {
		t.Fatal(err)
	}
	if got, _ := a.HeadlessGold(); got.Text != "1" || got.Caret != 1 {
		t.Fatalf("control: Backspace left %+v, want text 1 caret 1", got)
	}
}

func TestPurseEditorBackspaceThroughTheReader(t *testing.T) {
	_, v, g := openPurseEditor(t)
	v.PostMessage("keep me", MessageWhite, time.Hour)
	press := func() appInput {
		var in appInput
		in.Backspace = true
		in.readMissionKeyRows(missionKeyPatrol, func(k ebiten.Key) bool { return k == ebiten.KeyBackspace },
			func(k ebiten.Key) bool { return k == ebiten.KeyBackspace }, false)
		if !in.ClearMessages {
			t.Fatal("the reader did not set the map's message clear from Backspace")
		}
		return in
	}
	g.key(press())
	if len(v.MessageLines()) == 0 {
		t.Fatal("a Backspace read through the reader cleared the message line under the purse editor")
	}
	g.key(appInput{Escape: true})
	g.key(press())
	if len(v.MessageLines()) != 0 {
		t.Fatal("a Backspace read through the reader no longer clears the message line once the editor is closed")
	}
}

// Drop Gold reopens from its last use (MENU-321, R2-ENGINE-5742), and gold
// dragged onto the map needs one selected unit (R2-ENGINE-5670).
func TestDropGoldKeepsItsLastUseAndDropsAtAUnit(t *testing.T) {
	a, v := purseApp(t)
	g := purseGesture{t, a}
	cx, cy := purseCenter(t, v)
	expect := func(when, text string, caret int, focus string) {
		t.Helper()
		if got, open := a.HeadlessGold(); !open || got.Text != text || got.Caret != caret || got.Focus != focus {
			t.Fatalf("%s: %+v, want text %q, caret %d, focus %s", when, got, text, caret, focus)
		}
	}
	g.doubleClick(cx, cy)
	expect("first open", "0", 0, "edit")
	typeGold(g, "500")
	expect("typed over the 0", "500", 3, "edit")
	g.key(appInput{Enter: true})
	if req, ok := v.TakeGoldDrop(); !ok || req.Amount != 500 || !req.AtSubject {
		t.Fatalf("request %+v, %v", req, ok)
	}
	g.doubleClick(cx, cy)
	expect("after Enter in the edit", "0", 3, "action")
	typeGold(g, "7")
	expect("typed after the reopen", "7", 1, "edit")
	g.key(appInput{Escape: true})

	gx, gy := g.ground()
	drag := func() (GoldDrop, bool) {
		g.press(cx, cy, false)
		g.move(cx+3*TapSlop, cy, false)
		g.release(gx, gy)
		return v.TakeGoldDrop()
	}
	if req, ok := drag(); !ok || req.Amount != 1000 || req.Primary != 5 || req.Over != 5 {
		t.Fatalf("drag onto the ground %+v, %v, want 1000 from unit 5", req, ok)
	}
	v.SetEntities([]MapEntity{{ID: 5, Cell: image.Pt(1, 1)}, {ID: 6, Cell: image.Pt(2, 1)}})
	v.sel = selection{5, 6}
	if req, ok := drag(); ok || v.GoldHeld() != 0 {
		t.Fatalf("two selected units dropped %+v, holding %d", req, v.GoldHeld())
	}
}
