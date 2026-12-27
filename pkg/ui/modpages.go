package ui

import (
	"fmt"
	"image"
	"image/draw"
	"slices"
	"time"

	"againrom/pkg/modui"
	"againrom/pkg/render/terrain"
)

func (a *App) holdModMap(in appInput, now time.Time) {
	v := a.flow.viewer
	if v == nil {
		return
	}
	a.updateModLines(v)
	a.runMapUnder(in, now)
}

type modPages struct {
	page    modui.Row
	view    modui.View
	tick    uint64
	changed bool
	lists   map[string]*Picker
	hud     []modHUDLine
	hidden  bool
	overlay mapOverlay
}

func (v *Viewer) SetModSnapshot(read func(uint32, bool) (uint64, modui.Snapshot)) {
	v.modSnapshot = read
}

func (f *flow) placeEntries(place string) []int {
	var out []int
	for i, s := range f.modUI.screens {
		if s.Entry != nil && s.Entry.Place == place && (!s.Entry.Live || f.liveEntryOpens(place)) {
			out = append(out, i)
		}
	}
	return out
}

func (f *flow) groupIndex(ids []int) int {
	if len(ids) == 1 {
		return ids[0]
	}
	return len(f.modUI.screens)
}

func (f *flow) liveEntryOpens(place string) bool {
	var id uint32
	if place == "hero" {
		_, snap := f.viewer.pageSnapshot(0, false)
		if !snap.HasHero {
			return false
		}
		id = snap.Hero.ID
	} else if f.menuBack != ScreenMap {
		return false
	}
	return f.gameOptions.Live != nil && len(f.gameOptions.Live(place == "hero", id)) != 0
}

func (f *flow) overMission() bool {
	return f.modUI.back == ScreenMap || f.modUI.back == ScreenGameMenu && f.menuBack == ScreenMap
}

// An unbound page reads the one selected unit.
func (v *Viewer) pageSnapshot(id uint32, bound bool) (uint64, modui.Snapshot) {
	if v == nil || v.modSnapshot == nil {
		return 0, modui.Snapshot{}
	}
	if !bound && v.oneSelected() {
		id, bound = v.SelectedUnit()
	}
	return v.modSnapshot(id, bound)
}

func (f *flow) startView(i int) {
	m := &f.modUI
	if i >= len(m.screens) || m.screens[i].Entry == nil {
		return
	}
	d := m.dynamic
	d.lists = map[string]*Picker{}
	d.page = modui.Row{}
	d.view = modui.View{Local: map[string]int{}}
	d.changed = true
	f.refreshView()
	if e := m.screens[i].Entry; e.Live && m.open == i {
		m.live = &livePage{hero: e.Hero != "", actor: d.view.Hero.ID, drops: map[int]*dropdown{}}
	}
}

func (a *App) stepView() {
	f := a.flow
	m := &f.modUI
	prior, open := m.lines, m.open
	if !f.refreshView() || f.screen != ScreenMod || m.open != open {
		return
	}
	if !slices.EqualFunc(prior, a.pageLines(), sameControl) {
		m.dynamic.lists = map[string]*Picker{}
		f.menuPress.Clear()
		f.settingsHold = settingsHold{}
	}
}

func sameControl(a, b modLine) bool {
	if a.span != b.span || (a.control == nil) != (b.control == nil) {
		return false
	}
	if a.control == nil {
		return true
	}
	x, y := a.control, b.control
	return x.Kind == y.Kind && x.ID == y.ID && len(x.Children) == len(y.Children) && len(x.Labels) == len(y.Labels)
}

func (f *flow) viewError(err error) {
	f.modUI.list = nil
	f.closeModScreen()
	f.sayView(f.word("mods.failed")+": "+collapseGaps(err.Error()), MessageRed)
}

func (f *flow) sayView(msg string, ink MessageInk) {
	if f.screen == ScreenMenu {
		f.addNoticeText(f.menuWord("menu.mods"), f.menuText(msg))
		return
	}
	f.sayEngine(msg)
	f.modUI.said = f.msg
	if f.screen == ScreenMap && f.viewer != nil {
		f.viewer.PostEngineMessage(msg, ink, 6*time.Second)
	}
}

func (f *flow) refreshView() bool {
	m := &f.modUI
	d := m.dynamic
	if m.open < 0 || m.open >= len(m.screens) {
		return false
	}
	s := &m.screens[m.open]
	e := s.Entry
	if e == nil {
		return false
	}
	var tick uint64
	var snap modui.Snapshot
	if f.overMission() {
		tick, snap = f.viewer.pageSnapshot(d.view.Hero.ID, d.view.HasHero)
	}
	if !d.changed && tick == d.tick {
		return false
	}
	d.tick = tick
	if e.Hero == "" {
		snap.Hero = modui.Snapshot{}.Hero
		snap.HasHero, snap.Mage = false, false
	}
	if e.Hero != "" && (!snap.HasHero || e.Hero == "mage" && !snap.Mage || e.Hero == "fighter" && snap.Mage) {
		opening := d.page.Kind == ""
		f.closeModScreen()
		if opening {
			f.sayView(f.word("mods.need."+e.Hero), MessageWhite)
		}
		return false
	}
	if !d.changed && snap.Equal(d.view.Snapshot) {
		return false
	}
	d.view.Snapshot = snap
	d.changed = false
	var page modui.Row
	if e.Live {
		page.Kind, page.Label = "window", s.MenuLabel
	} else if e.Fill == nil {
		page.Kind, page.Label = "window", s.MenuLabel
		page.Children = append(page.Children, modui.Row{Kind: "hud", Label: f.word("mods.all_lines")})
		for i, l := range d.hud {
			page.Children = append(page.Children, modui.Row{Kind: "hud", Label: l.entry.Mod, Value: i + 1})
		}
	} else {
		var err error
		page, err = e.Fill(d.view)
		if err != nil {
			f.viewError(err)
			return false
		}
	}
	if len(d.view.Local) > 0 {
		keep := map[string]int{}
		var retain func(modui.Row)
		retain = func(r modui.Row) {
			if n, ok := d.view.Local[r.ID]; ok {
				if r.Kind == "list" && len(r.Labels) > 0 {
					keep[r.ID] = min(n, len(r.Labels)-1)
				}
				if r.Kind == "tabs" {
					keep[r.ID] = min(n, len(r.Children)-1)
				}
			}
			for _, c := range r.Children {
				retain(c)
			}
		}
		retain(page)
		d.view.Local = keep
	}
	d.page = page
	s.Title = page.Label
	m.lines = nil
	return true
}

func (f *flow) pressView(id string, index int) {
	m := &f.modUI
	d := m.dynamic
	e := m.screens[m.open].Entry
	if e.Press == nil {
		return
	}
	f.clearMessage()
	answer, err := e.Press(d.view, id, index)
	if err != nil {
		f.viewError(err)
		return
	}
	switch answer.Kind {
	case "close":
		m.list = nil
		f.closeModScreen()
	case "set", "reset":
		f.changeLive(e.Mod, answer)
	case "open":
		for i, s := range m.screens {
			if s.Entry != nil && s.Mod == e.Mod && s.Entry.Place == e.Place && s.Key == answer.ID {
				f.showModPage(i)
				return
			}
		}
	}
}

func (a *App) viewLines(children []modui.Row) []modLine {
	d := a.flow.modUI.dynamic
	var lines []modLine
	pitch := a.modLineHeight()
	for i, r := range children {
		height := 28
		switch r.Kind {
		case "text":
			if i > 0 && children[i-1].Kind == "text" {
				lines = append(lines, modLine{})
			}
			lines = append(lines, hinted(a.modLines(ModScreen{Kind: ModScreenInfo, Paragraphs: []string{r.Label}}), r.Hint)...)
			continue
		case "value":
			lines = append(lines, hinted(a.modLines(ModScreen{Kind: ModScreenTable, Rows: [][2]string{{r.Label, r.Labels[0]}}}), r.Hint)...)
			continue
		case "slider":
			height = 48
		case "picture":
			height = 96
		case "list":
			height = 4*max(24, listRowPitch(a.flow.menuFont)) + listBottomExtra
		case "progress":
			height = pitch + terrain.StatusBarHeight
		}
		span := min(a.modVisibleLines(), (height+pitch-1)/pitch)
		lines = append(lines, modLine{control: &children[i], span: span})
		for j := 1; j < span; j++ {
			lines = append(lines, modLine{span: -1})
		}
		if r.Kind == "tabs" {
			n := min(d.view.Local[r.ID], len(r.Children)-1)
			lines = append(lines, a.viewLines(r.Children[n].Children)...)
		}
	}
	return lines
}

func hinted(lines []modLine, hint string) []modLine {
	for i := range lines {
		lines[i].hint = hint
	}
	return lines
}

func (a *App) viewControl(r modui.Row, rect image.Rectangle, at int) settingsControl {
	f := a.flow
	d := f.modUI.dynamic
	c := settingsControl{rect: rect, literal: true, hint: f.menuText(r.Hint)}
	label := func(text string, pad int) string {
		short := a.fitModText(text, rect.Dx()-pad)
		if short != text {
			c.hint = f.menuText(text)
		}
		return short
	}
	set := func(i int) int {
		if n, ok := d.view.Local[r.ID]; !ok || n != i {
			d.view.Local[r.ID] = i
			d.changed = true
		}
		return i
	}
	switch r.Kind {
	case "heading":
		c.kind, c.label = settingsHeading, label(r.Label, 0)
	case "picture":
		c.kind, c.picture = settingsPicture, r.Picture
	case "progress":
		c.kind = settingsHeading
		c.label = label(fmt.Sprintf("%s  %d/%d", r.Label, r.Value, r.Max), 0)
		c.rect.Max.Y -= terrain.StatusBarHeight
		c.progress = &r
	case "button":
		c.kind, c.label = settingsPush, f.menuText(label(r.Label, 16))
		c.commit = func() { f.pressView(r.ID, -1) }
	case "hud":
		c.kind, c.label = settingsCheck, f.menuText(label(r.Label, 32))
		hide := &d.hidden
		if r.Value > 0 {
			hide = &d.hud[r.Value-1].hidden
		}
		c.on = !*hide
		c.commit = func() { *hide = !*hide; d.overlay.dirty = true }
	case "check", "slider":
		o := f.pageOption(r)
		c = a.liveControl(o, o.Label, rect, at)
		if r.Hint != "" {
			c.hint = f.menuText(r.Hint)
		}
	case "tabs":
		c.kind, c.set = settingsTabs, set
		for _, p := range r.Children {
			c.tabHints = append(c.tabHints, f.menuText(p.Label))
			c.tabs.Captions = append(c.tabs.Captions, f.menuText(a.fitModText(p.Label, max(1, rect.Dx()/len(r.Children)-12))))
		}
		c.tabs.Active = min(d.view.Local[r.ID], len(r.Children)-1)
	case "list":
		pitch := max(24, listRowPitch(f.menuFont))
		box := listAtPitch(rect, max(1, (rect.Dy()-listBottomExtra)/pitch), pitch)
		list := d.lists[r.ID]
		if list == nil {
			rows := make([]PickerRow, len(r.Labels))
			for i := range rows {
				rows[i].Choosable = true
			}
			list = NewPicker(rows).SetWindow(box.Rows)
			list.Select(min(d.view.Local[r.ID], len(rows)-1))
			d.lists[r.ID] = list
		}
		for i, s := range r.Labels {
			list.Rows()[i].Text = f.menuText(s)
		}
		c.kind, c.box, c.rect, c.list = settingsList, box, box.Rect, list
		c.text = func(i, width int) string { return f.menuText(a.fitModText(r.Labels[i], width)) }
		c.commit = func() {
			if i, ok := list.Choose(); ok {
				set(i)
				f.pressView(r.ID, i)
			}
		}
		c.picked = func() {
			if i, ok := list.Choose(); ok {
				set(i)
			}
		}
	}
	return c
}

func (a *App) viewScroll(p settingsPage, in appInput) bool {
	m := &a.flow.modUI
	if m.lines == nil || !(in.Up || in.Down || in.PageUp || in.PageDown || in.Home || in.End || wheeled(in)) {
		return false
	}
	form := p.layout(a)
	i := m.focus.Selection()
	if wheeled(in) {
		hit, ok := a.formWindow(form).at(a.windowToNativeFrame(in.CursorX, in.CursorY))
		if !ok {
			return false
		}
		i = hit
	}
	return i >= 0 && i < len(form.controls) && form.controls[i].kind == settingsList
}

func (a *App) walkView(p settingsPage, by int) bool {
	m := &a.flow.modUI
	form := p.layout(a)
	at := m.focus.Selection()
	if at < 0 {
		return false
	}
	closeIndex := len(form.controls) - 1
	lines := a.pageLines()
	top := min(m.top, a.modMaxTop())
	body := p.dialog.readingArea()
	line := len(lines)
	if at == closeIndex {
		if by > 0 {
			line = -1
		}
	} else {
		line = top + (form.controls[at].rect.Min.Y-body.Min.Y)/a.modLineHeight()
	}
	for n := line + by; n >= 0 && n < len(lines); n += by {
		r := lines[n].control
		if r == nil || !slices.Contains([]string{"list", "tabs", "button", "hud", "check", "slider"}, r.Kind) {
			continue
		}
		m.top = min(n, max(top, n+lines[n].span-a.modVisibleLines()))
		for i, c := range p.layout(a).controls {
			if c.rect.Min.Y == body.Min.Y+(n-m.top)*a.modLineHeight() {
				m.focus.Select(i)
				return true
			}
		}
	}
	m.focus.Select(closeIndex)
	return true
}

func drawModProgress(dst *image.RGBA, bar image.Rectangle, r modui.Row) {
	for _, run := range terrain.AppendStatusBarRuns(nil, terrain.HealthBar, bar, r.Value, r.Max, false) {
		draw.Draw(dst, run.Rect, image.NewUniform(run.Color), image.Point{}, draw.Src)
	}
}
