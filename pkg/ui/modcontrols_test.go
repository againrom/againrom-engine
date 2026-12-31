package ui

import (
	"image"
	"slices"
	"strconv"
	"testing"

	"againrom/pkg/modui"
	"againrom/pkg/render/text"
	"againrom/pkg/render/textsmooth"
)

func TestTheControlsOfAModWindow(t *testing.T) {
	a, v, _ := atOnMap(t)
	f := a.flow
	f.menuFont = gameMenuTestFont()
	f.encodeMenuKey = func(r rune) (byte, bool) {
		if r >= 'А' && r <= 'я' {
			return byte(0xc0 + r - 'А'), true
		}
		return defaultMenuKeyEncode(r)
	}
	for k := 0xc0 - 32; k < 0x100-32; k++ {
		f.menuFont.Glyphs[k] = text.Glyph{Width: 10, Height: 8, Pixels: make([]text.Pixel, 80), Advance: 10}
	}
	values := map[string]int{"low": 35, "stance": 0}
	var sent []string
	f.gameOptions.Live = func(hero bool, _ uint32) []LiveOption {
		if !hero {
			return nil
		}
		var out []LiveOption
		for _, key := range []string{"low", "stance"} {
			o := LiveOption{Mod: "card", Key: key, Label: key, Max: 100, Value: values[key]}
			if key == "stance" {
				o.Choices = []string{"Guard", "Chase"}
			}
			o.Set = func(n int) { values[key], sent = n, append(sent, key+"="+strconv.Itoa(n)) }
			out = append(out, o)
		}
		return out
	}
	gear := &modui.Gear{}
	items := make([]modui.Row, 12)
	for i := range items {
		items[i] = modui.Row{Kind: "item", Cells: []modui.Cell{{Info: []string{"Sword", "sharp"}, Count: uint32(i)}}}
	}
	v.SetModSnapshot(func(uint32, bool) (uint64, modui.Snapshot) {
		return 1, modui.Snapshot{HasHero: true, Hero: modui.Snapshot{}.Hero, Gear: gear}
	})
	long := "Широкая карточка героя мода"
	entry := modui.Entry{Mod: "card", Name: "card", Place: "panel", Caption: long, Hero: "any", Fill: func(modui.View) (modui.Row, error) {
		return modui.Row{Kind: "window", Label: "Card", Children: []modui.Row{
			{Kind: "row", Children: []modui.Row{{Kind: "hero"}, {Kind: "radio", ID: "stance", Labels: []string{"Guard", "Chase"}}, {Kind: "number", ID: "low", Max: 100}}},
			{Kind: "row", Children: items},
			{Kind: "row", Children: []modui.Row{{Kind: "field", ID: "note", Label: "Note"}, {Kind: "select", ID: "stance", Labels: []string{"Guard", "Chase"}}}},
		}}, nil
	}}
	if err := a.SetModScreens(nil, entry); err != nil {
		t.Fatal(err)
	}

	button := a.modButtons(v).Controls[0].Rect
	over := midOf(button)
	if tip := a.modTip(v, over); len(tip.lines) == 0 {
		t.Fatal("a clipped caption has no hint")
	}
	atTapPoint(a, over.X, over.Y)
	if a.Screen() != ScreenMod {
		t.Fatal(f.msg)
	}
	focused := func() settingsControl {
		m := f.modPage().layout(a)
		return m.controls[m.focus.Selection()]
	}
	cells := func() (at []image.Rectangle) {
		for _, c := range f.modPage().layout(a).controls {
			if c.kind == settingsCell && c.item {
				at = append(at, c.rect)
			}
		}
		return at
	}
	step := func(in appInput) {
		t.Helper()
		a.step(in, atAt)
		a.settingsPicture(f.modPage())
		if a.Screen() != ScreenMod {
			t.Fatalf("%+v left the window: %s", in, f.msg)
		}
	}
	tab := appInput{PaneMode: true}
	until := func(kind settingsKind, label string) settingsControl {
		t.Helper()
		for range 40 {
			step(tab)
			if c := focused(); c.kind == kind && (label == "" || c.label == label) {
				return c
			}
		}
		t.Fatalf("Tab never reaches %d %q", kind, label)
		return settingsControl{}
	}
	if c := focused(); c.kind != settingsCell || c.item {
		t.Fatalf("the first focus is %+v", c)
	}
	step(tab)
	step(appInput{Down: true})
	if values["stance"] != 1 || focused().kind != settingsRadio {
		t.Fatal("the arrow does not move the radio group", sent)
	}
	until(settingsField, "")
	for _, in := range []appInput{{Backspace: true}, {Backspace: true}, {Typed: "4x2"}, {Enter: true}} {
		step(in)
	}
	if values["low"] != 42 {
		t.Fatal("typed number", sent)
	}
	before := len(sent)
	step(appInput{Typed: "9"})
	step(appInput{Enter: true})
	if len(sent) != before || f.msg == "" || focused().field.Text != "429" {
		t.Fatalf("a number out of bounds: %v %q", sent, f.msg)
	}
	step(appInput{Escape: true})
	if focused().field.Text != "42" || f.msg != "" {
		t.Fatal("Escape keeps the edit", focused().field.Text)
	}

	until(settingsCell, "")
	for !focused().item {
		step(tab)
	}
	row := cells()
	if len(row) != 12 || row[11].Min.Y <= row[0].Min.Y || row[1].Min.Y != row[0].Min.Y || row[1].Min.X != row[0].Max.X+rowGap {
		t.Fatal("cells do not flow", row)
	}
	walked := map[*modui.Row]bool{}
	for focused().item {
		walked[focused().row] = true
		step(tab)
	}
	if len(walked) != 12 {
		t.Fatal("Tab does not reach every wrapped cell", len(walked))
	}
	for !focused().item {
		step(appInput{PaneMode: true, ShiftHeld: true})
	}
	for range 20 {
		step(appInput{Left: true})
	}
	first := focused().rect
	step(appInput{Right: true})
	if got := focused().rect; got.Min.X <= first.Min.X || got.Min.Y != first.Min.Y {
		t.Fatal("the arrow does not move within the row", first, got)
	}

	until(settingsField, "")
	for focused().part != 1 || focused().row.Kind != "field" {
		until(settingsField, "")
	}
	step(appInput{Typed: "old bow"})
	step(appInput{Enter: true})
	step(appInput{Typed: "!"})
	step(appInput{Escape: true})
	if d := f.modUI.dynamic; d.view.Texts["note"] != "old bow" || focused().field.Text != "old bow" {
		t.Fatal("field", d.view.Texts)
	}
	step(tab)
	step(appInput{Enter: true})
	if c := focused(); c.drop == nil || !c.drop.Open {
		t.Fatal("Enter does not open the list")
	}
	step(appInput{Escape: true})
	if focused().drop.Open {
		t.Fatal("Escape keeps the list open")
	}

	v.SetNotice("words", NoticeDialogue)
	v.noticeOpen, v.noticeTerminal = true, true
	a.step(appInput{}, atAt)
	if a.Screen() != ScreenMap || f.modUI.dynamic.suspended == nil {
		t.Fatal("a dialogue does not suspend the window")
	}
	a.step(appInput{}, atAt)
	v.noticeOpen = false
	a.step(appInput{}, atAt)
	if a.Screen() != ScreenMod || f.modUI.dynamic.view.Texts["note"] != "old bow" {
		t.Fatal("the window did not come back", a.Screen())
	}
	a.step(appInput{Escape: true}, atAt)
	if a.Screen() != ScreenMap {
		t.Fatal("Escape does not close", a.Screen())
	}

	gold, purse, _ := openPurseEditor(t)
	words := purse.Words()
	words.GoldHints = [2]string{"drop", "cancel"}
	purse.SetWords(words)
	for _, size := range []image.Point{{1024, 768}, {1920, 1080}, {2560, 1440}} {
		a.Layout(size.X, size.Y)
		buttons := a.modButtons(v).Controls
		if len(buttons) == 0 {
			t.Fatalf("%v: missing mod button", size)
		}
		centre := midOf(buttons[0].Rect)
		x, y, err := v.frameToWindow(centre, "mod button")
		if err != nil {
			t.Fatal(err)
		}
		v.step(Input{CursorX: x, CursorY: y}, atAt)
		if tip := a.modTip(v, image.Pt(v.cursorX, v.cursorY)); len(tip.lines) == 0 {
			t.Errorf("%v: no caption hint", size)
		}
		gold.Layout(size.X, size.Y)
		for _, name := range []string{"action", "cancel"} {
			x, y, err := gold.HeadlessGoldControlPoint(name)
			if err != nil {
				t.Fatal(err)
			}
			purse.step(Input{CursorX: x, CursorY: y}, atAt)
			if tip := purse.tooltipTarget(); tip.id != "gold/"+name || len(tip.lines) == 0 {
				t.Errorf("%v: gold %s hint %q", size, name, tip.id)
			}
		}
	}

	for _, size := range []image.Point{{640, 480}, {1920, 1080}} {
		a.Layout(size.X, size.Y)
		f.openModScreen(0, ScreenMap, 0)
		group := f.modPage().layout(a).controls[2]
		values["stance"] = 1
		row, at := group.group.RowRect(0), image.Point{}
		for y := row.Min.Y; y < row.Max.Y && at == (image.Point{}); y++ {
			for x := row.Min.X; x < row.Max.X; x++ {
				if wx, wy, ok := a.nativeFrameToWindow(image.Pt(x, y)); ok {
					at = image.Pt(wx, wy)
					break
				}
			}
		}
		a.step(appInput{CursorX: at.X, CursorY: at.Y, PrimaryPressed: true}, atAt)
		a.step(appInput{CursorX: at.X, CursorY: at.Y, PrimaryReleased: true}, atAt)
		if values["stance"] != 0 {
			t.Fatal("a press misses the radio row", size, at, sent)
		}
		f.closeModScreen()
	}

	v.frameH = hudMinimapReserve - modEntryH
	f.menuBack = ScreenMap
	if len(a.modButtons(v).Controls) != 0 || len(f.modScreenIndexes(true)) != 0 {
		t.Fatal("a button without room appeared in the game's list", f.modScreenIndexes(true))
	}

	v.frameH = 0
	a.Layout(640, 480)
	modWindowEdges(t, a, v, values, &sent)
}

// modWindowEdges drives what a body too small for its rows, an open list, a
// refilled page and a lost focus do to a script window.
func modWindowEdges(t *testing.T, a *App, v *Viewer, values map[string]int, sent *[]string) {
	t.Helper()
	f := a.flow
	tick, items, gear := uint64(1), 3, &modui.Gear{}
	v.SetModSnapshot(func(uint32, bool) (uint64, modui.Snapshot) {
		return tick, modui.Snapshot{HasHero: true, Gear: gear}
	})
	ten := []string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9"}
	page := func(rows ...modui.Row) modui.Entry {
		return modui.Entry{Mod: "card", Name: "card", Place: "panel", Caption: "c", Hero: "any", Fill: func(modui.View) (modui.Row, error) {
			return modui.Row{Kind: "window", Label: "W", Children: rows}, nil
		}}
	}
	edit := page()
	edit.Fill = func(modui.View) (modui.Row, error) {
		row := modui.Row{Kind: "row"}
		for range items {
			row.Children = append(row.Children, modui.Row{Kind: "item", Cells: []modui.Cell{{Info: []string{"Sword"}}}})
		}
		return modui.Row{Kind: "window", Label: "W", Children: []modui.Row{row, {Kind: "number", ID: "low", Max: 100},
			{Kind: "select", ID: "stance", Labels: []string{"Guard", "Chase"}}}}, nil
	}
	cell := modui.Row{Kind: "item", Cells: []modui.Cell{{Info: []string{"Ring"}}}}
	side := modui.Row{Kind: "row", Children: []modui.Row{{Kind: "row", Children: []modui.Row{cell, cell, cell}}}}
	beside := page(modui.Row{Kind: "row", Children: []modui.Row{{Kind: "hero"}, side}})
	if err := a.SetModScreens(nil, page(modui.Row{Kind: "text", Label: "Portrait"}, modui.Row{Kind: "hero"},
		modui.Row{Kind: "radio", ID: "stance", Labels: ten}), edit, beside); err != nil {
		t.Fatal(err)
	}
	controls := func() settingsForm { return f.modPage().layout(a) }
	focused := func() settingsControl { m := controls(); return m.controls[m.focus.Selection()] }
	find := func(kind settingsKind, part int) settingsControl {
		t.Helper()
		for _, c := range controls().controls {
			if c.kind == kind && c.part == part {
				return c
			}
		}
		t.Fatal("no control", kind, part)
		return settingsControl{}
	}
	step := func(in appInput) {
		a.step(in, atAt)
		if a.Screen() == ScreenMod {
			a.settingsPicture(f.modPage())
		}
	}
	press := func(r image.Rectangle) {
		t.Helper()
		x, y := modControlPoint(t, a, r)
		step(appInput{CursorX: x, CursorY: y, PrimaryPressed: true})
		step(appInput{CursorX: x, CursorY: y, PrimaryReleased: true})
	}
	tab := appInput{PaneMode: true}

	// A portrait under a text is cut and stays in view after a wheel notch.
	f.openModScreen(0, ScreenMap, 0)
	body, leave := f.modDialog().readingArea(), f.modDialog().closeButton()
	for range 2 {
		hero := find(settingsCell, 0)
		if seen := hero.area(hero.rect); seen.Dy() < 100 || !seen.In(body) {
			t.Fatal("the portrait is not in view", hero.rect, seen, body)
		}
		step(appInput{WheelY: -1})
	}
	// A column beside the portrait moves whole.
	f.openModScreen(2, ScreenMap, 0)
	all := controls().controls
	for _, c := range all {
		if c.item && c.rect.Min.X < find(settingsCell, 0).rect.Max.X {
			t.Fatal("a cell of the column lies on the portrait", c.rect)
		}
	}
	f.closeModScreen()
	f.openModScreen(0, ScreenMap, 0)
	// Ten choices are cut above Close, and the keyboard reaches the last.
	for _, c := range controls().controls {
		if c.kind >= settingsCheck && c.view != (image.Rectangle{}) && c.area(c.hit()).Overlaps(leave) {
			t.Fatal("a control lies on Close", c.kind, c.area(c.hit()))
		}
	}
	values["stance"] = 0
	for range 4 {
		if focused().kind != settingsRadio {
			step(tab)
		}
	}
	for range 9 {
		step(appInput{Down: true})
	}
	radio := focused()
	if last := radio.group.RowRect(9); values["stance"] != 9 || !last.In(body) {
		t.Fatal("the tenth choice", values["stance"], last, sent)
	}
	before := len(*sent)
	press(image.Rect(leave.Min.X, leave.Min.Y+2, leave.Max.X, leave.Min.Y+8))
	if a.Screen() == ScreenMod || len(*sent) != before {
		t.Fatal("the top of Close does not close", a.Screen(), (*sent)[before:])
	}

	// A list shuts on Tab; a typed number holds its field while a cell above
	// goes, and is kept on Tab, by + and by Close.
	values["stance"], values["low"] = 0, 35
	f.openModScreen(1, ScreenMap, 0)
	for focused().kind != settingsDropdown {
		step(tab)
	}
	step(appInput{Enter: true})
	list := focused().drop
	step(tab)
	if list.Open || focused().kind == settingsDropdown {
		t.Fatal("Tab leaves the list open")
	}
	for focused().kind != settingsField {
		step(tab)
	}
	step(appInput{Backspace: true})
	step(appInput{Backspace: true})
	step(appInput{Typed: "5"})
	items, tick, gear = 9, 2, &modui.Gear{}
	step(appInput{})
	items, tick, gear = 1, 3, &modui.Gear{}
	step(appInput{})
	if c := focused(); c.kind != settingsField || c.field.Text != "5" || values["low"] != 35 {
		t.Fatal("a change of the pack moved the edit", c.kind, values["low"])
	}
	step(appInput{Typed: "0"})
	step(tab)
	if values["low"] != 50 {
		t.Fatal("a typed number is lost with the focus", values["low"])
	}
	typed := func(s string) {
		for focused().kind != settingsField {
			step(tab)
		}
		step(appInput{Backspace: true})
		step(appInput{Backspace: true})
		step(appInput{Typed: s})
	}
	typed("60")
	press(find(settingsPush, 3).rect)
	if values["low"] != 61 {
		t.Fatal("+ does not count from the field", *sent)
	}
	typed("429")
	before = len(*sent)
	press(leave)
	if a.Screen() != ScreenMod || f.msg == "" || len(*sent) != before {
		t.Fatal("Close lost the range error", a.Screen(), f.msg, *sent)
	}
	if c := focused(); c.kind != settingsField || c.field.Text != "429" {
		t.Fatal("Close lost the invalid edit", c.kind, c.field)
	}
	step(appInput{SecondaryPressed: true})
	if a.Screen() != ScreenMod || focused().field.Text != "61" || f.msg != "" {
		t.Fatal("right click did not discard the invalid edit")
	}
	typed("70")
	step(appInput{Escape: true})
	if a.Screen() != ScreenMod || focused().field.Text != "61" {
		t.Fatal("Escape keeps the typed number")
	}
	typed("70")
	press(leave)
	if a.Screen() == ScreenMod || values["low"] != 70 {
		t.Fatal("Close drops the typed number", a.Screen(), values["low"])
	}
}

func modControlPoint(t *testing.T, a *App, r image.Rectangle) (int, int) {
	t.Helper()
	mid := midOf(r)
	for y := mid.Y; y < r.Max.Y; y++ {
		for x := mid.X; x < r.Max.X; x++ {
			if wx, wy, ok := a.nativeFrameToWindow(image.Pt(x, y)); ok {
				return wx, wy
			}
		}
	}
	t.Fatal("no window pixel", r)
	return 0, 0
}

func TestModWindowResumesListAndSendsVisibleText(t *testing.T) {
	a, v, _ := atOnMap(t)
	f := a.flow
	f.menuFont = gameMenuTestFont()
	labels := []string{"Alex"}
	var sent string
	entry := modui.Entry{Mod: "card", Name: "card", Place: "panel", Caption: "Card", Fill: func(modui.View) (modui.Row, error) {
		return modui.Row{Kind: "window", Label: "Card", Children: []modui.Row{
			{Kind: "field", ID: "note", Label: "Note"},
			{Kind: "button", ID: "send", Label: "Send"},
			{Kind: "list", ID: "who", Labels: labels},
			{Kind: "text", Label: "Below"},
		}}, nil
	}, Press: func(view modui.View, row modui.Row, _ int, _ modui.Press) (modui.Row, error) {
		id := row.ID
		if id == "send" {
			sent = view.Texts["note"]
		}
		return modui.Row{Children: []modui.Row{{Kind: "close"}}}, nil
	}}
	if err := a.SetModScreens(nil, entry); err != nil {
		t.Fatal(err)
	}
	f.openModScreen(0, ScreenMap, 0)
	a.settingsPicture(f.modPage())
	v.SetNotice("words", NoticeDialogue)
	v.noticeOpen, v.noticeTerminal = true, true
	a.step(appInput{}, atAt)
	if a.Screen() != ScreenMap {
		t.Fatal("dialogue did not interrupt the window")
	}
	a.step(appInput{}, atAt)
	labels = append(labels, "Sam")
	v.noticeOpen = false
	a.step(appInput{}, atAt)
	if a.Screen() != ScreenMod {
		t.Fatal("window did not resume")
	}
	var pic *image.RGBA
	calls := text.RecordStream(func() { pic = a.settingsPicture(f.modPage()) })
	form := f.modPage().layout(a)
	if list := form.controls[4].list; list.Len() != 2 || list.Rows()[1].Text != "Sam" {
		t.Fatal("missing row after dialogue", list.Rows())
	}
	below := slices.IndexFunc(form.controls, func(c settingsControl) bool { return c.label == "Below" })
	if below < 0 || !slices.ContainsFunc(textsmooth.Settle(pic, calls), func(c text.DrawCall) bool { return image.Pt(c.X, c.Y).In(form.controls[below].rect) }) {
		t.Fatal("the text under the controls is not in the picture", below)
	}
	for _, in := range []appInput{{Typed: "oak"}, {Enter: true}, {Typed: "s"}} {
		a.step(in, atAt)
	}
	send := f.modPage().layout(a).controls[3]
	x, y := modControlPoint(t, a, send.area(send.rect))
	atTapPoint(a, x, y)
	if sent != "oaks" || a.Screen() != ScreenMap {
		t.Fatal("Send received", sent, a.Screen())
	}
}
