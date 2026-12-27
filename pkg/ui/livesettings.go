package ui

import (
	"fmt"
	"image"
	"strconv"
)

type LiveOption struct {
	Mod, Label               string
	Boolean, Pending         bool
	Min, Max, Default, Value int
	Choices                  []string
	Set                      func(int)
}

type livePage struct {
	hero  bool
	actor uint32
	top   int
	drops map[int]*dropdown
}

func (f *flow) openLiveOptions(hero bool, actor uint32, selection int) {
	if f.gameOptions.Live == nil || len(f.gameOptions.Live(hero, actor)) == 0 {
		return
	}
	if hero {
		f.openGameMenu(ScreenMap)
	}
	m := &f.modUI
	m.back, m.returnRow = ScreenGameMenu, selection
	m.list, m.entries = nil, nil
	m.live = &livePage{hero: hero, actor: actor, drops: map[int]*dropdown{}}
	f.showModPage(len(m.screens))
}

func (v *Viewer) heroModsButton() pushButton {
	a, ok := v.host.(*App)
	if !ok || a.flow.screen != ScreenMap || a.flow.gameOptions.Live == nil || a.flow.popupOpen() || v.cardFont() == nil {
		return pushButton{}
	}
	r, ok := v.panelRect()
	if !ok {
		return pushButton{}
	}
	id, ok := v.SelectedUnit()
	if !ok || len(v.sel) != 1 || len(a.flow.gameOptions.Live(true, id)) == 0 {
		return pushButton{}
	}
	x, y := r.Min.X-characterPaneSeamW, r.Min.Y+4
	rect := image.Rect(x-84, y, x, y+28)
	px, py := v.windowToFrame(a.pointer.X, a.pointer.Y)
	over := image.Pt(px, py).In(rect)
	return pushButton{Rect: rect, Label: a.flow.menuWord("menu.mods"), Literal: true, Hover: over, Inside: over, Pressed: a.flow.modUI.press.Pressed(1)}
}

func (a *App) stepHeroMods(v *Viewer, in appInput) bool {
	b := v.heroModsButton()
	press := &a.flow.modUI.press
	if b.Rect.Empty() {
		if press.Holds() {
			press.Clear()
		}
		return false
	}
	x, y := v.windowToFrame(in.CursorX, in.CursorY)
	over := image.Pt(x, y).In(b.Rect)
	held := press.Holds()
	window := windowSpec{Controls: []controlSpec{{ID: 1, Rect: b.Rect}}, Sound: a.controlClick, Release: releaseSame}
	if _, open := press.point(window, in, 1, over); open {
		if id, ok := v.SelectedUnit(); ok {
			a.flow.openLiveOptions(true, id, 0)
		}
		return true
	}
	return held || over && in.PrimaryPressed
}

func (a *App) liveRows(page *livePage, g dialogGeometry, close settingsControl) []settingsControl {
	f := a.flow
	opts := f.gameOptions.Live(page.hero, page.actor)
	const count = 5
	if len(opts) == 0 {
		return []settingsControl{close}
	}
	width := g.Body().Dx()
	var rows []settingsControl
	for i := page.top; i < min(len(opts), page.top+count); i++ {
		o := opts[i]
		y := 48 + (i-page.top)*54
		label := o.Mod + " / " + o.Label
		if o.Pending {
			label = "... " + label
		}
		r := g.Rect(32, y, width-32, y+48)
		c := settingsControl{rect: r, disabled: o.Set == nil, hint: f.menuText(label), literal: true}
		switch {
		case o.Boolean:
			c.kind, c.on = settingsCheck, o.Value != 0
			c.rect.Max.Y = c.rect.Min.Y + 26
			c.label = f.menuText(a.fitModText(label, r.Dx()-42))
			c.commit = func() {
				if o.Set != nil {
					o.Set(1 - o.Value)
				}
			}
		case len(o.Choices) > 0:
			c.kind = settingsDropdown
			c.rect = g.Rect(width/2, y, width-32, y+26)
			rows = append(rows, settingsControl{kind: settingsValue, rect: g.Rect(32, y, width/2-4, y+26), label: a.fitModText(label, width/2-42), hint: c.hint})
			d := page.drops[i]
			if d == nil {
				items := make([]PickerRow, len(o.Choices))
				for j, s := range o.Choices {
					items[j] = PickerRow{Text: f.menuText(a.fitModText(s, c.rect.Dx()-36)), Choosable: true}
				}
				d = &dropdown{List: NewPicker(items)}
				page.drops[i] = d
			}
			if c.disabled {
				d.Open = false
			}
			if !d.Open {
				d.List.Select(o.Value)
			}
			c.drop = d
			c.set = func(n int) int {
				if o.Set != nil {
					o.Set(n)
				}
				return n
			}
		default:
			c.kind = settingsSlider
			c.slider = hSlider{Rect: g.Rect(32, y+22, width-32, y+46), Pos: o.Value - o.Min, Max: o.Max - o.Min}
			v := o.Value
			if h := f.settingsHold; h.row == len(rows)+1 && h.slider.active() {
				v = h.value + o.Min
			}
			value := "  " + strconv.Itoa(v)
			c.label = f.menuText(a.fitModText(label, r.Dx()-a.modMeasure(value)-4) + value)
			c.focusing = true
			c.set = func(n int) int { return n }
			c.submit = func(n int) {
				if o.Set != nil {
					o.Set(o.Min + n)
				}
			}
			c.adjust = func(delta int) {
				if o.Set != nil {
					o.Set(min(o.Max, max(o.Min, o.Value+delta)))
				}
			}
		}
		rows = append(rows, c)
	}
	if len(opts) > count {
		nav := func(x, delta int, label string) settingsControl {
			next := page.top + delta
			return settingsControl{kind: settingsPush, rect: g.Rect(x, 318, x+60, 344), label: label, literal: true, disabled: next < 0 || next >= len(opts), commit: func() { page.top = next; f.modUI.focus = NewPicker(nil) }}
		}
		rows = append(rows, nav(42, -count, "<"), settingsControl{kind: settingsText, rect: g.Rect(110, 318, width-110, 344), label: fmt.Sprintf("%d / %d", page.top/count+1, (len(opts)+count-1)/count)}, nav(width-102, count, ">"))
	}
	reset := settingsControl{kind: settingsPush, rect: g.Rect(32, 352, width/2-8, 382), label: f.menuWord("keys.defaults"), literal: true, disabled: true}
	for _, o := range opts {
		if o.Set != nil {
			reset.disabled = false
			break
		}
	}
	reset.commit = func() {
		for _, o := range opts {
			if o.Set != nil && o.Value != o.Default {
				o.Set(o.Default)
			}
		}
	}
	close.rect = g.Rect(width/2+8, 352, width-32, 382)
	return append(rows, reset, close)
}
