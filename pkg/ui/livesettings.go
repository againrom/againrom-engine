package ui

import (
	"fmt"
	"image"
	"slices"
	"strconv"

	"againrom/pkg/modui"
)

type LiveOption struct {
	Mod, Key, Label          string
	Field                    int
	Boolean, Pending         bool
	Min, Max, Default, Value int
	Choices                  []string
	Set                      func(int)
}

type livePage struct {
	hero  bool
	top   int
	drops map[int]*dropdown
}

func (f *flow) pageOptions(hero bool) []LiveOption {
	view := f.modUI.dynamic.view
	if hero && !view.HasHero {
		return nil
	}
	if host := f.townModHost(); host != nil {
		rows := host.TownModOptions(hero, view.Hero.ID)
		for i := range rows {
			if set := rows[i].Set; set != nil {
				rows[i].Set = func(n int) {
					set(n)
					f.modUI.dynamic.changed = true
				}
			}
		}
		return rows
	}
	if !f.overMission() {
		return nil
	}
	return f.gameOptions.liveRows(hero, view.Hero.ID)
}

func (g *GameOptionControls) liveRows(hero bool, id uint32) []LiveOption {
	if g.Live == nil {
		return nil
	}
	if !hero {
		id = 0
	}
	return g.Live(hero, id)
}

func (f *flow) pageOption(r modui.Row) LiveOption {
	mod := f.modUI.screens[f.modUI.open].Mod
	return liveRow(mod, r, append(f.pageOptions(false), f.pageOptions(true)...))
}

func liveRow(mod string, r modui.Row, options []LiveOption) LiveOption {
	for _, o := range options {
		if o.Mod == mod && o.Key == r.ID {
			return o
		}
	}
	o := LiveOption{Mod: mod, Key: r.ID, Label: r.Label, Boolean: r.Kind == "check", Min: r.Min, Max: r.Max, Value: r.Value}
	if r.Kind == "select" || r.Kind == "radio" {
		o.Choices = r.Labels
	}
	return o
}

func applyLive(mod string, r modui.Row, hero bool, options func(bool) []LiveOption) bool {
	if r.Kind == "reset" {
		own := slices.Clone(options(hero))
		own = slices.DeleteFunc(own, func(o LiveOption) bool { return o.Mod != mod })
		return resetLive(own)
	}
	if o := liveRow(mod, r, append(options(false), options(true)...)); o.Set != nil {
		o.Set(r.Value)
		return true
	}
	return false
}

func resetLive(opts []LiveOption) bool {
	may := false
	for _, o := range opts {
		may = may || o.Set != nil
		if o.Set != nil && o.Value != o.Default {
			o.Set(o.Default)
		}
	}
	return may
}

func (a *App) liveControl(o LiveOption, label string, r image.Rectangle, at int) settingsControl {
	f := a.flow
	if o.Pending {
		label = "... " + label
	}
	c := settingsControl{rect: r, disabled: o.Set == nil, hint: f.menuText(label), literal: true}
	if o.Boolean {
		c.kind, c.on = settingsCheck, o.Value != 0
		c.rect.Max.Y = c.rect.Min.Y + 26
		c.label = f.menuText(a.fitModText(label, r.Dx()-42))
		c.commit = func() {
			if o.Set != nil {
				o.Set(1 - o.Value)
			}
		}
		return c
	}
	c.kind = settingsSlider
	c.slider = hSlider{Rect: image.Rect(r.Min.X, r.Min.Y+22, r.Max.X, r.Min.Y+46), Pos: o.Value - o.Min, Max: o.Max - o.Min}
	v := o.Value
	if h := f.settingsHold; h.row == at+1 && h.slider.active() {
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
	return c
}

func (f *flow) visibleHeroOptions(options []LiveOption) []LiveOption {
	copied := false
	for _, s := range f.modUI.screens {
		if s.Entry == nil || len(s.Entry.Replaces) == 0 {
			continue
		}
		if !copied {
			options = slices.Clone(options)
			copied = true
		}
		options = slices.DeleteFunc(options, func(o LiveOption) bool {
			return s.Entry.ReplacesHero(o.Mod, o.Key)
		})
	}
	return options
}

func (a *App) liveRows(page *livePage, g dialogGeometry, close settingsControl) []settingsControl {
	f := a.flow
	opts := f.pageOptions(page.hero)
	if page.hero {
		opts = f.visibleHeroOptions(opts)
	}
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
		r := g.Rect(32, y, width-32, y+48)
		if len(o.Choices) == 0 {
			rows = append(rows, a.liveControl(o, label, r, len(rows)))
			continue
		}
		if o.Pending {
			label = "... " + label
		}
		c := settingsControl{kind: settingsDropdown, rect: g.Rect(width/2, y, width-32, y+26), disabled: o.Set == nil, hint: f.menuText(label), literal: true}
		rows = append(rows, settingsControl{kind: settingsValue, rect: g.Rect(32, y, width/2-4, y+26), label: a.fitModText(label, width/2-42), hint: c.hint})
		c, page.drops[i] = a.choiceDrop(o, o.Choices, c, page.drops[i])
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
	reset.commit = func() { resetLive(opts) }
	close.rect = g.Rect(width/2+8, 352, width-32, 382)
	return append(rows, reset, close)
}
