package ui

import (
	"againrom/pkg/ui/widgetkit"
	"fmt"
	"image"
	"image/color"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// The purse transaction. The inventory's purse cell can be dragged to the
// ground, which requests one share or the whole available balance, or
// double-clicked, which opens a bounded amount editor. Both end in one GoldDrop
// request the tier above turns into a player-addressed command (MENU-090,
// MENU-093). Nothing here debits anything: the viewer holds a preview
// reservation and a draft, and the simulation is the authority on the balance.

const (
	// goldDragShare is the amount a plain drag of the purse requests (MENU-093).
	goldDragShare = 1000
	// goldTextLimit bounds the edit text. The native limit is Unknown; the
	// bound keeps a draft finite.
	goldTextLimit = 24
)

type goldFocus uint8

const (
	goldFocusEdit goldFocus = iota
	goldFocusAction
	goldFocusCancel
	goldFocusCount
)

// goldWindow is the editor's controls. Enter over the line is Ok
// (R2-ENGINE-6358, MENU-093). Typing gives the line the focus (R2-ENGINE-5742).
var goldWindow = windowSpec{First: int(goldFocusEdit), Enter: int(goldFocusAction), Arrows: true, Controls: []controlSpec{
	{ID: int(goldFocusEdit), Field: true, Keys: func(in appInput) bool { return in.Typed != "" }}, {ID: int(goldFocusAction)}, {ID: int(goldFocusCancel)},
}}

// focused is the editor's control with the focus.
func (g *goldState) focused() goldFocus { return goldFocus(g.press.focused(goldWindow)) }

// GoldDrop is one purse request. When AtSubject is set the cell is the
// selected inventory owner's own cell, which the tier above reads. A drag that
// names a Primary, the one selected unit, goes to that unit's cell or to the
// one of Over, the unit under the pointer (else Primary), as the tier above
// decides.
type GoldDrop struct {
	Amount        uint32
	AtSubject     bool
	Primary, Over uint32
}

type goldState struct {
	open     bool
	text     string
	caret    int
	selStart int
	selEnd   int
	// used is set by the first open: a later one starts from the caret, the
	// selection and the focus the last use left.
	used        bool
	initialZero bool
	// press is the focus, the held press and the pointer's last place.
	press windowRun
	// textHeld is a press on the edit line still held: a move selects.
	textHeld  bool
	held      uint32
	request   GoldDrop
	requested bool
}

// HeadlessGoldState is the amount editor and the held preview as a scenario
// sees them.
type HeadlessGoldState struct {
	Open     bool
	Text     string
	Caret    int
	SelStart int
	SelEnd   int
	Focus    string
	Held     uint32
}

var goldFocusNames = [goldFocusCount]string{"edit", "action", "cancel"}

func (v *Viewer) goldModalOpen() bool { return v != nil && v.gold.open }

// goldPurse is the pack index of the purse cell and its previewed quantity.
func (v *Viewer) goldPurse() (int, uint32, bool) {
	for i := len(v.invSubject.Pack) - 1; i >= 0; i-- {
		if i < len(v.invSubject.PackPurse) && v.invSubject.PackPurse[i] && i < len(v.invSubject.PackCount) {
			return i, v.invSubject.PackCount[i], true
		}
	}
	return 0, 0, false
}

func (v *Viewer) isPurseCell(idx int) bool {
	return idx >= 0 && idx < len(v.invSubject.PackPurse) && v.invSubject.PackPurse[idx]
}

// goldAvailable is the previewed purse less whatever a drag currently holds.
func (v *Viewer) goldAvailable() uint32 {
	_, n, ok := v.goldPurse()
	if !ok || v.gold.held >= n {
		return 0
	}
	return n - v.gold.held
}

// armGoldDrag reserves a drag's share in the preview. A purse of 0 or below,
// read signed, holds its whole word as Shift does, so the preview shows none
// (R2-ENGINE-5557, SHOP-250). Otherwise the share is one thousand or the whole
// balance, never above the balance.
func (v *Viewer) armGoldDrag(idx int, shift bool) {
	v.gold.held = 0
	if !v.isPurseCell(idx) || idx >= len(v.invSubject.PackCount) {
		return
	}
	n := v.invSubject.PackCount[idx]
	if int32(n) <= 0 || shift {
		v.gold.held = n
		return
	}
	v.gold.held = min(n, goldDragShare)
}

// releaseGoldDrag spends the held share as a request at a world cell when the
// release is on the ground and the share read signed is above zero; otherwise
// it returns the share to the preview.
func (v *Viewer) releaseGoldDrag(onGround bool, drop GoldDrop) {
	drop.Amount = v.gold.held
	v.gold.held = 0
	if onGround && int32(drop.Amount) > 0 {
		v.gold.request, v.gold.requested = drop, true
	}
}

// goldBox is one game's Drop Gold as data.
type goldBox struct {
	// labels, buttons and hints are the installed words; empty takes the
	// engine's words.
	labels, buttons, hints [2]string
	// amount is what the typed text takes of the purse.
	amount func(text string, purse uint32) uint32
}

// goldBox is the game's Drop Gold row, and the one reader of the profile flag
// that picks its amount: the first game's (MENU-391) or the second's, which
// clamps the scanned number to the purse (R2-ENGINE-5550).
func (v *Viewer) goldBox() goldBox {
	w := v.Words()
	row := goldBox{
		labels: w.GoldLabels, buttons: w.GoldButtons, hints: w.GoldHints,
		amount: func(text string, purse uint32) uint32 {
			return takenGold(parseGoldAmount(text), purse)
		},
	}
	if v.missionScreen.ClampedGold {
		row.amount = func(text string, purse uint32) uint32 {
			return clampedGold(goldTextNumber(text), purse)
		}
	}
	return row
}

// goldDropAt is the drop a purse drag released at (x, y) asks for: a unit's
// cell, never the ground's, and only while exactly one object is selected
// (MENU-321, R2-ENGINE-5670).
func (v *Viewer) goldDropAt(x, y int) (GoldDrop, bool) {
	present := presentSelected(v.sel, v.entities)
	if len(present) != 1 {
		return GoldDrop{}, false
	}
	drop := GoldDrop{Primary: present[0].ID, Over: present[0].ID}
	if _, hit, ok := v.hoverMask(x, y); ok {
		drop.Over = hit
	}
	return drop, true
}

// TakeGoldDrop reads the pending purse request and clears it in the same
// statement.
func (v *Viewer) TakeGoldDrop() (GoldDrop, bool) {
	if v == nil || !v.gold.requested {
		return GoldDrop{}, false
	}
	r := v.gold.request
	v.gold.request, v.gold.requested = GoldDrop{}, false
	return r, true
}

// GoldHeld is the amount the viewer reserves from the previewed purse while a
// drag carries it.
func (v *Viewer) GoldHeld() uint32 {
	if v == nil {
		return 0
	}
	return v.gold.held
}

// openGoldModal opens the editor with the literal text 0. The first open
// starts at caret 0 with the edit focused; a later open keeps the caret and
// the selection, and the focus moves to the control after the last focused one
// (MENU-321, R2-ENGINE-5742). The first digit replaces only the window's
// own zero (DIV-7954). A purse of 0 or less, read signed, opens nothing (SHOP-250).
func (v *Viewer) openGoldModal() {
	if _, n, ok := v.goldPurse(); !ok || int32(n) <= 0 {
		return
	}
	g := &v.gold
	last := g.press.focused(goldWindow)
	g.open, g.text, g.initialZero, g.press = true, "0", true, windowRun{}
	if g.used {
		g.press.take(goldWindow.walk(last, 1))
	} else {
		g.caret, g.selStart, g.selEnd = 0, 0, 0
	}
	g.used = true
}

// closed is the state a close leaves: the pending request and what the next
// open starts from.
func (g goldState) closed() goldState {
	return goldState{request: g.request, requested: g.requested, used: g.used,
		caret: g.caret, selStart: g.selStart, selEnd: g.selEnd,
		press: windowRun{focus: g.press.focus, taken: g.press.taken}}
}

// goldInHand reports a purse drag that holds a share.
func (v *Viewer) goldInHand() bool {
	return v.dragActive && v.dragCandKind == dragFromPack && v.gold.held > 0
}

// cancelGold drops the open gold editor and any unsubmitted draft. Gold held
// in the hand stays there through Escape, F1 to F3 and a SAVE (MENU-485).
// Nothing reaches the simulation.
func (v *Viewer) cancelGold() {
	if v == nil {
		return
	}
	if v.goldInHand() {
		held := v.gold.held
		v.gold = v.gold.closed()
		v.gold.held = held
		return
	}
	v.gold = v.gold.closed()
	if v.dragCandKind == dragFromPack {
		v.endDrag()
	}
}

// endDrag drops the item in the hand and its candidate: gold held goes back
// to the shown purse. Every end of a mission drag comes here; the press latch
// (invGrab) is the caller's.
func (v *Viewer) endDrag() {
	v.dragActive, v.dragCandKind, v.dragIcon = false, dragNone, nil
	v.invEquipTap = false
	v.gold.held = 0
}

func (g *goldState) clampEdit() {
	g.edit(TextInputKeys{Clamp: true})
}

func (g *goldState) move(to int, shift bool) {
	g.edit(TextInputKeys{MoveTo: &to, Shift: shift})
}

func (g *goldState) backspace() bool {
	return g.edit(TextInputKeys{Backspace: true}).Handled
}

func (g *goldState) deleteForward() {
	g.edit(TextInputKeys{Delete: true})
}

func (g *goldState) insert(s string) {
	for _, r := range s {
		if g.initialZero && r >= '0' && r <= '9' {
			at := strings.IndexByte(g.text, '0')
			g.selStart, g.selEnd = at, at+1
			g.initialZero = false
		}
		g.edit(TextInputKeys{Typed: string(r)})
	}
}

func (g *goldState) edit(keys TextInputKeys) TextInputState {
	state := TextInputState{Text: g.text, Caret: g.caret, Start: g.selStart, End: g.selEnd}
	rules := TextInputRules{ByteUnits: true, Limit: goldTextLimit, Selection: TextDetachedSelection,
		Accept: func(r rune) bool { return r >= 0x20 && r <= 0x7e }}
	state = widgetkit.EditText(state, keys, rules)
	g.initialZero = g.initialZero && strings.Contains(state.Text, "0")
	g.text, g.caret, g.selStart, g.selEnd = state.Text, state.Caret, state.Start, state.End
	return state
}

// goldNumber is the part of the edit text the original's scan reads: a sign,
// digits with one point, and an exponent (MENU-391).
var goldNumber = regexp.MustCompile(`^[+-]?([0-9]+\.?[0-9]*|\.[0-9]+)([eE][+-]?[0-9]+)?`)

// goldTextNumber scans the edit text's leading number through a 32-bit float
// (MENU-391). Text without digits is zero; a number out of range keeps the
// infinity ParseFloat returns.
func goldTextNumber(text string) float64 {
	f, _ := strconv.ParseFloat(goldNumber.FindString(strings.TrimSpace(text)), 32)
	return f
}

// parseGoldAmount reads the edit text as the first game's MENU-391 rule does:
// the leading number's whole part, the low 32 bits; a magnitude of 2^63 or more
// is amount zero. Text without digits is amount zero here; the original
// converts an older stack value.
func parseGoldAmount(text string) int32 {
	f := goldTextNumber(text)
	if math.Abs(f) >= 1<<63 {
		return 0
	}
	return int32(int64(f))
}

// clampedGold is what the second game's amount takes from a purse
// (R2-ENGINE-5550): zero when the number is not above zero, the purse when it
// is above the purse, else the truncated number.
func clampedGold(f float64, purse uint32) uint32 {
	switch {
	case !(f > 0):
		return 0
	case f > float64(purse):
		return purse
	default:
		return uint32(f)
	}
}

// takenGold is what an amount takes from a purse: the whole purse when the
// signed 32-bit remainder is not above zero, else the amount, and nothing for
// an amount of zero or below (MENU-391).
func takenGold(amount int32, purse uint32) uint32 {
	if int32(purse-uint32(amount)) <= 0 {
		return purse
	}
	return uint32(max(amount, 0))
}

// submitGold is the action: it requests the row's amount of the available
// purse at the selected owner's cell and closes the editor. An amount of zero
// requests nothing.
func (v *Viewer) submitGold() {
	amount := v.goldBox().amount(v.gold.text, v.goldAvailable())
	v.gold = v.gold.closed()
	if amount > 0 {
		v.gold.request, v.gold.requested = GoldDrop{Amount: amount, AtSubject: true}, true
	}
}

// The editor's rectangle is the original's own (MENU-COMBAT-017): 296x168 at x 100,
// bottom edge 32 above the frame's.
func (v *Viewer) goldModalBox() image.Rectangle {
	return image.Rect(100, v.frameH-200, 396, v.frameH-32)
}

// goldModalLayout is the dialog's controls in the frame, placed from its box.
func (v *Viewer) goldModalLayout() controlLayout {
	box := v.goldModalBox()
	action := image.Rect(box.Min.X+16, box.Max.Y-48, box.Min.X+16+120, box.Max.Y-16)
	cancel := image.Rect(box.Max.X-16-120, box.Max.Y-48, box.Max.X-16, box.Max.Y-16)
	if b := v.missionScreen.GoldButtons; !b[0].Empty() && !b[1].Empty() {
		action, cancel = b[0].Add(box.Min), b[1].Add(box.Min)
	}
	return controlLayout{
		{id: int(goldFocusEdit), rect: image.Rect(30, 65, 266, 85).Add(box.Min)}, // MENU-504
		{id: int(goldFocusAction), rect: action},
		{id: int(goldFocusCancel), rect: cancel},
	}
}

func (v *Viewer) goldModalControls() (edit, action, cancel image.Rectangle) {
	l := v.goldModalLayout()
	return l.rect(int(goldFocusEdit)), l.rect(int(goldFocusAction)), l.rect(int(goldFocusCancel))
}

func (v *Viewer) goldControlAt(p image.Point) (goldFocus, bool) {
	l := v.goldModalLayout()
	for _, c := range []goldFocus{goldFocusEdit, goldFocusAction, goldFocusCancel} {
		if l.holds(int(c), p) {
			return c, true
		}
	}
	return 0, false
}

// goldKeys are the keyboard edges the editor reads.
type goldKeys struct {
	Typed                        string
	Backspace, Delete, Home, End bool
	Left, Right, Escape, Shift   bool
}

// stepGold applies one frame of editor input. A typed character reaches the
// edit from every control; every other key only while the edit holds the focus,
// not the key that brings it there, and a focused button answers Enter alone.
// Escape is the cancel
// alias, Enter the action alias except on a focused cancel button.
func (v *Viewer) stepGold(k goldKeys, in appInput) {
	if !v.gold.open || in.Unfocused {
		return
	}
	g := &v.gold
	if k.Escape {
		v.cancelGold()
		return
	}
	before := g.focused()
	g.press.keys(goldWindow, in)
	if g.focused() == goldFocusEdit && (before == goldFocusEdit || k.Typed != "") {
		switch {
		case k.Home:
			g.move(0, k.Shift)
		case k.End:
			g.move(len(g.text), k.Shift)
		case k.Left:
			g.move(g.caret-1, k.Shift)
		case k.Right:
			g.move(g.caret+1, k.Shift)
		}
		if k.Delete {
			g.deleteForward()
		}
		if k.Backspace {
			g.backspace()
		}
		if k.Typed != "" {
			g.insert(k.Typed)
		}
	}
	if c, enter := g.press.enter(goldWindow, in); enter {
		v.chooseGold(goldFocus(c))
	}
}

// chooseGold runs a button of the editor.
func (v *Viewer) chooseGold(c goldFocus) {
	if c == goldFocusCancel {
		v.cancelGold()
		return
	}
	v.submitGold()
}

// stepGoldPointer applies the pointer to the editor. A press or a move over
// the line places its caret.
func (v *Viewer) stepGoldPointer(in appInput) {
	if !v.gold.open {
		return
	}
	x, y, pressed, released := in.CursorX, in.CursorY, in.PrimaryPressed, in.PrimaryReleased
	fx, fy := v.windowToFrame(x, y)
	c, hit := v.goldControlAt(image.Pt(fx, fy))
	moved := v.gold.press.place.at != image.Pt(x, y)
	window := goldWindow
	window.Sound = func(int) { v.PlayUISound(UISoundCommonControl) }
	id, activated := v.gold.press.point(window, in, int(c), hit)
	if pressed {
		v.gold.textHeld = hit && c == goldFocusEdit
	}
	if onText := hit && c == goldFocusEdit && v.font != nil; onText && (pressed || moved && v.gold.textHeld) {
		edit, _, _ := v.goldModalControls()
		at := letterAt([]rune(v.gold.text), 0, fx-edit.Min.X, func(s string) int {
			w, _ := v.font.Measure(s)
			return w
		})
		if pressed {
			v.gold.move(at, false)
		} else {
			v.gold.edit(TextInputKeys{StretchTo: &at})
		}
	}
	v.gold.textHeld = v.gold.textHeld && !released
	if activated {
		v.chooseGold(goldFocus(id))
	}
}

// HeadlessGold reports the editor and the held preview. The second result is
// false while neither exists.
func (a *App) HeadlessGold() (HeadlessGoldState, bool) {
	if a == nil || a.flow == nil || a.flow.viewer == nil {
		return HeadlessGoldState{}, false
	}
	g := a.flow.viewer.gold
	return HeadlessGoldState{Open: g.open, Text: g.text, Caret: g.caret, SelStart: g.selStart, SelEnd: g.selEnd,
		Focus: goldFocusNames[g.focused()], Held: g.held}, g.open || g.held != 0
}

// HeadlessGoldControlPoint is a window pixel inside one editor control
// ("edit", "action" or "cancel").
func (a *App) HeadlessGoldControlPoint(name string) (int, int, error) {
	v, err := a.headlessViewer()
	if err != nil {
		return 0, 0, err
	}
	edit, action, cancel := v.goldModalControls()
	r := map[string]image.Rectangle{"edit": edit, "action": action, "cancel": cancel}[name]
	if r.Empty() || !v.gold.open {
		return 0, 0, fmt.Errorf("headless gold control %q: editor open %v", name, v.gold.open)
	}
	return v.frameToWindow(r.Min.Add(r.Max).Div(2), "headless gold control")
}

var goldFill = color.RGBA{R: 0x10, G: 0x12, B: 0x18, A: 0xff}

// goldWord is an engine word in the installed font.
func (v *Viewer) goldWord(id string) string {
	s := v.words.Engine.Text(id)
	if v.engineText != nil {
		s = v.engineText(s)
	}
	return s
}

func (v *Viewer) goldModalPresent() (*image.RGBA, image.Point, bool) {
	if !v.gold.open || v.frameW <= 0 || v.frameH <= 0 {
		return nil, image.Point{}, false
	}
	box := v.goldModalBox()
	size := box.Size()
	img := image.NewRGBA(image.Rect(0, 0, box.Dx(), box.Dy()))
	frame := panelFrame(image.Rectangle{Max: size}, goldFill, invBorder)
	if v.dialogFrame.valid() {
		frame = frameSpec{Kind: frameWindow, Rect: image.Rectangle{Max: size}, Art: v.dialogFrame} // MENU-506
	}
	spec := Dialog{Box: image.Rectangle{Max: size}, Frames: []dialogFrame{{Spec: frame}}}
	edit, action, cancel := v.goldModalControls()
	edit, action, cancel = edit.Sub(box.Min), action.Sub(box.Min), cancel.Sub(box.Min)
	f := v.font
	row := v.goldBox()
	g := v.gold
	g.clampEdit()
	e := editField{Rect: edit, Focus: g.focused() == goldFocusEdit, Phase: v.blink.on()}
	spec.Edit = &dialogEdit{Field: e}
	if f != nil {
		_, e.TextH = f.Measure("0")
		e.Caret, _ = f.Measure(g.text[:g.caret])
		if g.selEnd > g.selStart {
			e.SelFrom, _ = f.Measure(g.text[:g.selStart])
			e.SelTo, _ = f.Measure(g.text[:g.selEnd])
		}
		line := func(s string, at image.Point) dialogLine {
			return dialogLine{Runs: []inkRun{{Text: s}}, At: at, Ink: shopPriceInk, Shadow: shopPriceShadow}
		}
		spec.Lines = []dialogLine{line(v.goldWord("gold.title"), image.Pt(16, 16))}
		if w := row.labels; w[0] != "" {
			// MENU-504: two lines centred in x 20..276.
			spec.Lines = nil
			for i, s := range w {
				width, _ := f.Measure(s)
				spec.Lines = append(spec.Lines, dialogLine{Runs: []inkRun{{Text: s}}, Ink: pushButtonIdleInk, Shadow: 1,
					At: image.Pt(20+centredOffset(256, width), 20+20*i)})
			}
		}
		text := line(g.text, image.Point{})
		spec.Edit = &dialogEdit{Field: e, Line: &text}
	}
	ok, no := v.Words().NoticeButton, v.goldWord("save.cancel")
	if ok == "" {
		ok = AuthoredNoticeButton
	}
	if w := row.buttons; w[0] != "" && w[1] != "" {
		ok, no = w[0], w[1]
	}
	pointer, pointerOK := image.Pt(v.cursorX, v.cursorY).Sub(box.Min), v.hasCursor
	for i, b := range []struct {
		r image.Rectangle
		s string
	}{{action, ok}, {cancel, no}} {
		inside := pointerOK && pointer.In(b.r)
		spec.Pushes = append(spec.Pushes, pushButton{Rect: b.r, Label: b.s, Literal: true, Hover: inside, Inside: inside,
			Focus: g.focused() == goldFocusAction+goldFocus(i), Pressed: g.press.Pressed(int(goldFocusAction) + i)})
	}
	drawDialog(img, f, spec)
	return img, box.Min, true
}

// goldTooltip is the hint of a Drop Gold button under the pointer; the
// dialog gives no other hover text.
func (v *Viewer) goldTooltip() tooltipTarget {
	fx, fy := v.windowToFrame(v.cursorX, v.cursorY)
	c, hit := v.goldControlAt(image.Pt(fx, fy))
	if !hit || c == goldFocusEdit {
		return tooltipTarget{}
	}
	hint := v.goldBox().hints[c-goldFocusAction]
	if hint == "" {
		return tooltipTarget{}
	}
	return tooltipTarget{tooltipText, "gold/" + goldFocusNames[c], tooltipLines(hint), v.font}
}

// previewSubject subtracts the held quantity from the drawn pack without
// changing the stored subject.
func (v *Viewer) previewSubject() InventorySubject {
	s := v.invSubject
	idx, n, ok := v.goldPurse()
	if ok && v.gold.held != 0 {
		s.PackCount = append([]uint32(nil), s.PackCount...)
		s.PackCount[idx] = n - min(n, v.gold.held)
		s.Balance -= min(s.Balance, int64(v.gold.held))
	}
	idx = v.dragCandIdx
	if v.dragActive && v.dragCandKind == dragFromPack && !v.isPurseCell(idx) && idx >= 0 && idx < len(s.PackCount) {
		s.PackCount = append([]uint32(nil), s.PackCount...)
		if v.dragWhole {
			s.PackCount[idx] = 0
		} else {
			s.PackCount[idx] -= min(s.PackCount[idx], 1)
		}
	}
	return s
}

// packCellTap is the matching second press on a pack cell: an item cell raises
// the equip request, the purse cell opens the amount editor.
func (v *Viewer) packCellTap(idx int) {
	if v.isPurseCell(idx) {
		v.openGoldModal()
		return
	}
	v.invEquipRequest = idx + 1
}

// stepGoldModal feeds one frame of input to the open editor and returns what
// the map may still see of it: the pointer position and focus, with no key and
// no button edge. The editor owns every key while it is open, so a typed digit
// reaches no map binding and a Backspace the edit declines clears no message.
// Alt+Backspace is a system key message that reaches no GUI child (MENU-082).
func (a *App) stepGoldModal(v *Viewer, in appInput) appInput {
	v.stepGold(goldKeys{
		Typed: typedWithout(in.Typed, v.refusedText), Backspace: in.Backspace && !in.Viewer.Alt, Delete: in.Delete, Home: in.Home, End: in.End,
		Left: in.Left, Right: in.Right, Shift: in.ShiftHeld || in.Viewer.Shift,
	}, in)
	if !in.Unfocused {
		v.stepGoldPointer(in)
	}
	return in.passing(passGoldModal)
}
