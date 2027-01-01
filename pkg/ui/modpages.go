package ui

import (
	"cmp"
	"fmt"
	"image"
	"image/draw"
	"slices"
	"strings"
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
	plate                *modPlate
	room                 ModRoom
	form                 *roomForm
	pack, book, bookLast bool
	page                 modui.Row
	view                 modui.View
	tick                 uint64
	changed              bool
	lists                map[string]*Picker
	drops                map[string]*dropdown
	fields               map[string]*fieldDraft
	// bands numbers the rows laid out; keyFocus says the keyboard moved the
	// focus last, which shows its hint; suspended waits for a dialogue.
	bands     int
	keyFocus  bool
	cursor    image.Point
	suspended *suspendedPage
	// focused is the key of the control that holds the focus.
	focused   string
	roomFocus roomFocus
	hud       []modHUDLine
	hidden    bool
	overlay   mapOverlay
	town      *townModButton
	small     map[smallKey]*plaqueFace
}

func (v *Viewer) SetModSnapshot(read func(uint32, bool) (uint64, modui.Snapshot)) {
	v.modSnapshot = read
}

func (f *flow) placeEntries(place string) []int {
	var out []int
	for i, s := range f.modUI.screens {
		if s.Entry != nil && s.Entry.Place == place && f.here(s.Entry) && (!s.Entry.Live || f.liveEntryOpens(place)) {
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
	} else if f.menuBack == ScreenTown {
		host, ok := f.town.(townModHost)
		return ok && f.currentTownPlace() != "" && len(host.TownModOptions(false, 0)) != 0
	} else if f.menuBack != ScreenMap {
		return false
	}
	return f.gameOptions.Live != nil && len(f.gameOptions.Live(place == "hero", id)) != 0
}

func (f *flow) overMission() bool {
	return f.screen == ScreenMap || f.modUI.back == ScreenMap || f.modUI.back == ScreenGameMenu && f.menuBack == ScreenMap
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
	d.lists, d.drops, d.fields = map[string]*Picker{}, map[string]*dropdown{}, map[string]*fieldDraft{}
	d.room, d.form, d.pack, d.book, d.bookLast = nil, nil, false, false, false
	d.page = modui.Row{}
	d.view = modui.View{Local: map[string]int{}, Texts: map[string]string{}}
	d.changed, d.keyFocus, d.focused = true, false, ""
	d.roomFocus = roomFocus{}
	if f.viewer != nil {
		f.viewer.settingDropped = false
	}
	f.refreshView()
	if e := m.screens[i].Entry; e.Live && m.open == i {
		m.live = &livePage{hero: e.Hero != "", drops: map[int]*dropdown{}}
	}
}

func (a *App) stepView() {
	f := a.flow
	m := &f.modUI
	prior, page, open := m.lines, m.dynamic.page, m.open
	if !f.refreshView() || f.screen != ScreenMod || m.open != open {
		return
	}
	d := m.dynamic
	keepBar := false
	if page.Kind == "room" && d.room != nil {
		if sameRoomControl(page, d.page) {
			return
		}
		for id, list := range d.lists {
			if _, kept := d.view.Local[id]; !kept {
				delete(d.lists, id)
			} else if list == f.settingsHold.barList {
				keepBar = true
			}
		}
	} else {
		if page.Kind != "room" && d.room == nil && slices.EqualFunc(prior, a.pageLines(), sameControl) {
			return
		}
		clear(d.lists)
	}
	clear(d.drops)
	f.menuPress.Clear()
	if !keepBar {
		f.settingsHold = settingsHold{}
	}
}

func sameRoomControl(x, y modui.Row) bool {
	if x.Kind == "list" {
		return y.Kind == "list" && x.ID == y.ID && x.Max == y.Max
	}
	return x.Kind == y.Kind && x.ID == y.ID && x.Rect == y.Rect && x.Style == y.Style &&
		x.Pack == y.Pack && x.Book == y.Book && len(x.Cells) == len(y.Cells) &&
		len(x.Labels) == len(y.Labels) && slices.EqualFunc(x.Children, y.Children, sameRoomControl)
}

func sameControl(a, b modLine) bool {
	if a.span != b.span || (a.control == nil) != (b.control == nil) || (a.beside == nil) != (b.beside == nil) ||
		a.beside != nil && !sameControl(*a.beside, *b.beside) {
		return false
	}
	if a.control == nil {
		return true
	}
	x, y := a.control, b.control
	return x.Kind == y.Kind && x.ID == y.ID && len(x.Children) == len(y.Children) && len(x.Labels) == len(y.Labels) && len(x.Cells) == len(y.Cells)
}

func (f *flow) viewError(err error, prior ...string) {
	if f.screen == ScreenMod {
		f.modUI.list = nil
		f.closeModScreen()
	}
	f.sayFault(err, prior...)
}

func (f *flow) sayFault(err error, prior ...string) {
	msg := f.word("mods.failed") + ": " + collapseGaps(err.Error())
	f.sayView(strings.Join(append(prior, msg), " "), MessageRed)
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

func pageSelections(page modui.Row, local map[string]int, first bool) (map[string]int, bool) {
	keep := map[string]int{}
	changed := false
	var visit func(modui.Row)
	visit = func(r modui.Row) {
		if n, ok := local[r.ID]; ok {
			switch r.Kind {
			case "list":
				last := max(0, len(r.Labels)-1)
				if first {
					last = 0
				}
				keep[r.ID] = min(n, last)
				changed = changed || keep[r.ID] != n
			case "tabs":
				keep[r.ID] = min(n, len(r.Children)-1)
			}
		}
		for _, c := range r.Children {
			visit(c)
		}
	}
	visit(page)
	return keep, changed
}

// A shorter list can invalidate an index before fill returns its rows.
func (d *modPages) fill(e *modui.Entry, v modui.View) (modui.Row, error) {
	page, err := e.Fill(v)
	if len(v.Local) == 0 {
		return page, err
	}
	if err != nil {
		probe := v
		var changed bool
		probe.Local, changed = pageSelections(d.page, v.Local, true)
		if !changed {
			return page, err
		}
		p, fault := e.Fill(probe)
		if fault != nil {
			return page, err
		}
		page = p
	}
	if keep, changed := pageSelections(page, v.Local, false); changed {
		v.Local = keep
		return e.Fill(v)
	}
	if err != nil {
		return modui.Row{}, err
	}
	return page, nil
}

// snapshotFor is what page e is given of snap: the hero only when it asks for
// one.
func snapshotFor(e *modui.Entry, snap modui.Snapshot) modui.Snapshot {
	if e.Hero == "" {
		snap.Hero, snap.HasHero, snap.Mage, snap.Gear = modui.Snapshot{}.Hero, false, false, nil
	}
	return snap
}

// Resolve every press against the current host, including a shop over a mission.
func (f *flow) pressedView(e *modui.Entry) (modui.View, bool) {
	d := f.modUI.dynamic
	view := d.view
	var now modui.Snapshot
	switch {
	case d.room != nil:
		if !d.room.Pick(0) {
			return modui.View{}, false
		}
		now = d.room.Snapshot()
	case f.overMission():
		if f.viewer == nil {
			return modui.View{}, false
		}
		_, now = f.viewer.pageSnapshot(view.Hero.ID, view.HasHero)
		now = snapshotFor(e, now)
	case f.modUI.townPlace != "":
		host := f.townModHost()
		if host == nil || f.currentTownPlace() != f.modUI.townPlace {
			return modui.View{}, false
		}
		_, now = host.TownModSnapshot(e.Hero != "")
		now = snapshotFor(e, now)
	default:
		return view, true
	}
	if view.HasHero && (!now.HasHero || now.Hero.ID != view.Hero.ID || now.Mage != view.Mage) {
		return modui.View{}, false
	}
	view.Snapshot = now
	return view, true
}

func (f *flow) refreshView() bool {
	m := &f.modUI
	d := m.dynamic
	if m.open < 0 || m.open >= len(m.screens) {
		return false
	}
	if f.viewer != nil && f.viewer.settingDropped {
		f.viewer.settingDropped = false
		f.sayEngine(f.word("mods.refused"))
	}
	s := &m.screens[m.open]
	e := s.Entry
	if e == nil {
		return false
	}
	var tick uint64
	var snap modui.Snapshot
	var page modui.Row
	if d.room != nil {
		if !d.room.Pick(0) {
			m.list = nil
			f.closeModScreen()
			return false
		}
		if !d.changed {
			return false
		}
		snap = d.room.Snapshot()
		view := d.view
		view.Snapshot = snap
		var err error
		page, err = d.fill(e, view)
		if err != nil {
			f.viewError(err)
			return false
		}
		if page.Kind == "window" {
			host := f.townModHost()
			if host == nil {
				f.closeModScreen()
				return false
			}
			d.room, d.form, d.pack, d.book = nil, nil, false, false
			tick, snap = host.TownModSnapshot(e.Hero != "")
			page = modui.Row{}
		}
	} else if f.overMission() {
		tick, snap = f.viewer.pageSnapshot(d.view.Hero.ID, d.view.HasHero)
	} else if host := f.townModHost(); host != nil {
		if !d.changed && !missionShopOpen(f.town) {
			return false
		}
		tick, snap = host.TownModSnapshot(e.Hero != "")
		if d.view.HasHero && snap.Hero.ID != d.view.Hero.ID {
			snap.HasHero = false
		}
	}
	if !d.changed && tick == d.tick {
		return false
	}
	d.tick = tick
	if d.room == nil {
		snap = snapshotFor(e, snap)
	}
	if host, ok := f.town.(modRoomHost); ok && d.room == nil && e.Place == "town" && e.Fill != nil {
		ordinary := d.view
		ordinary.Snapshot = snap
		var err error
		if heroFits(e, snap) {
			page, err = d.fill(e, ordinary)
		}
		if page.Kind != "window" {
			room := host.NewModRoom(e.Hero)
			if room.Pick(0) {
				candidate := d.view
				candidate.Snapshot = room.Snapshot()
				result, roomErr := d.fill(e, candidate)
				switch {
				case roomErr != nil:
					f.viewError(roomErr)
					return false
				case result.Kind == "room":
					d.room, page, snap = room, result, candidate.Snapshot
				case err != nil:
					f.viewError(err)
					return false
				}
			} else if e.Hero == "" {
				f.closeModScreen()
				f.sayView(f.word("mods.town.any"), MessageWhite)
				return false
			}
		}
	}
	if !heroFits(e, snap) {
		opening := d.page.Kind == ""
		inTown := f.townModHost() != nil
		f.closeModScreen()
		if opening {
			key := "mods.need." + e.Hero
			if inTown || modui.IsTownPlace(e.Place) {
				key = "mods.town." + e.Hero
			}
			f.sayView(f.word(key), MessageWhite)
		}
		return false
	}
	if !d.changed && snap.Equal(d.view.Snapshot) && !d.page.Read.Changed(snap.Units) {
		return false
	}
	if snap.Units == nil && snap.SampleItems == nil {
		if host, ok := f.town.(interface{ PageItems() modui.Units }); ok {
			snap.SampleItems = host.PageItems()
		}
	}
	d.view.Snapshot = snap
	d.view.Units = nil
	d.changed = false
	if e.Live {
		page.Kind, page.Label = "window", s.MenuLabel
	} else if e.Fill == nil {
		page.Kind, page.Label = "window", s.MenuLabel
		page.Children = append(page.Children, modui.Row{Kind: "hud", Label: f.word("mods.all_lines")})
		for i, l := range d.hud {
			page.Children = append(page.Children, modui.Row{Kind: "hud", Label: l.entry.Mod, Value: i + 1})
		}
	} else if page.Kind == "" {
		var err error
		view := d.view
		view.Units = snap.Units
		page, err = d.fill(e, view)
		if err != nil {
			f.viewError(err)
			return false
		}
	}
	if len(d.view.Local) > 0 {
		d.view.Local, _ = pageSelections(page, d.view.Local, false)
	}
	if page.Kind == "room" && d.room == nil {
		f.viewError(fmt.Errorf("%s/%s: room needs a town member", e.Mod, e.Source))
		return false
	}
	if d.room != nil {
		d.pack = d.pack && page.Pack
		if d.book && !page.Book {
			d.room.Book(true)
			d.book = false
		}
	}
	page.Children = inheritHints(page.Children, "")
	d.page = page
	d.form = nil
	s.Title = page.Label
	if d.room != nil {
		s.Title = s.MenuLabel
	}
	m.lines = nil
	return true
}

func (f *flow) pressView(row modui.Row, index int) {
	m := &f.modUI
	e := m.screens[m.open].Entry
	if e.Press == nil {
		return
	}
	f.clearMessage()
	view, ok := f.pressedView(e)
	if !ok {
		m.list = nil
		f.closeModScreen()
		return
	}
	f.pressEntry(e, view, row, index)
}

// pressEntry presses control row of entry e, of the open page or of the
// portrait, for what view says.
func (f *flow) pressEntry(e *modui.Entry, view modui.View, row modui.Row, index int) {
	d := f.modUI.dynamic
	press := modui.Press{Word: f.word, Here: f.here}
	if host := f.townModHost(); host != nil {
		press.State = host.ModAct()
	}
	switch {
	case press.State != nil:
	case f.townModHost() != nil:
		press.Unavailable = f.word("mods.act.visit")
	default:
		press.Unavailable = f.word("mods.act.unavailable")
		if f.overMission() && f.gameOptions.Press != nil {
			press.Order = &modui.PressOrder{}
		}
	}
	answer, err := e.Press(view, row, index, press)
	if press.Order != nil && press.Order.Func != "" {
		f.orderPress(view, *press.Order)
		return
	}
	town := press.State != nil || d.room != nil
	if town {
		d.changed = true
	}
	host := callHost{mod: e.Mod, bound: view.HasHero, options: func(hero bool) []LiveOption { return f.viewOptions(view, hero) }}
	if f.overMission() && view.HasHero {
		host.hero, host.kit = view.Hero.ID, f.gameOptions.Kit
	}
	f.showAnswer(e, answer, err, host, town)
}

// showAnswer does what a press of entry e answered, which is the open page or
// the portrait. The portrait has no page to close. joined shows the messages as
// one line.
func (f *flow) showAnswer(e *modui.Entry, answer modui.Row, err error, host callHost, joined bool) {
	m := &f.modUI
	corner := e.Place == modui.Portrait
	leave := f.runCalls(host, answer.Children)
	switch leave.Kind {
	case "close":
		if corner {
			break
		}
		m.list = nil
		f.closeModScreen()
	case "open":
		i := slices.IndexFunc(m.screens, func(s ModScreen) bool {
			return s.Entry != nil && s.Mod == e.Mod && modui.Opens(e.Place, s.Entry.Place) && s.Key == leave.ID && f.here(s.Entry)
		})
		if i < 0 {
			f.viewError(fmt.Errorf("%s/%s: no entry %q in this place", e.Mod, e.Source, leave.ID))
			return
		}
		if corner {
			f.openModScreen(i, ScreenMap, 0)
		} else {
			f.showModPage(i)
		}
		if err == nil && (f.screen != ScreenMod || m.open != i) {
			return
		}
	}
	if joined {
		if err != nil {
			f.viewError(err, answer.Messages...)
		} else if len(answer.Messages) > 0 {
			f.sayView(strings.Join(answer.Messages, " "), MessageWhite)
		}
		return
	}
	for _, msg := range answer.Messages {
		f.sayView(msg, MessageWhite)
	}
	if err != nil {
		f.viewError(err)
	}
}

func (a *App) viewLines(children []modui.Row, width int) []modLine {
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
			lines = append(lines, hinted(a.modLinesIn(ModScreen{Kind: ModScreenInfo, Paragraphs: []string{r.Label}}, width), r.Hint)...)
			continue
		case "value":
			lines = append(lines, hinted(a.modLinesIn(ModScreen{Kind: ModScreenTable, Rows: [][2]string{{r.Label, r.Labels[0]}}}, width), r.Hint)...)
			continue
		case "row":
			lines = append(lines, a.rowLines(r, width)...)
			continue
		case "button":
			if len(r.Faces) > 0 {
				height = modui.ButtonSide + rowGap
			} else if p := a.modPlate(r.Style); p != nil {
				height = p.rim.Dy()
			}
		case "slider", "field", "number":
			height = 52
		case "select":
			height = 28
			if width < 300 {
				height = 52
			}
		case "radio":
			height = 24 + 24*len(r.Labels)
		case "item":
			height = itemCellSize + rowGap
		case "spell":
			height = spellCellSize + rowGap
		case "hero":
			height = min(portraitH, a.flow.modDialog().readingArea().Dy())
		case "picture":
			height = 96
		case "list":
			height = cmp.Or(r.Max, 4)*max(24, listRowPitch(a.flow.menuFont)) + listBottomExtra
		case "kit":
			height = pitch + itemCellSize + rowGap
		case "progress":
			height = pitch + terrain.StatusBarHeight
		}
		span := (height + pitch - 1) / pitch
		lines = append(lines, modLine{control: &children[i], span: span})
		for j := 1; j < span; j++ {
			lines = append(lines, modLine{span: -1})
		}
		if r.Kind == "tabs" {
			n := min(d.view.Local[r.ID], len(r.Children)-1)
			lines = append(lines, a.viewLines(r.Children[n].Children, width)...)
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
			c.hint = captionHint(f.menuText(text), c.hint)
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
		waits := f.pressWaits(r.ID, -1)
		press := func() { f.pressView(r, -1) }
		if len(r.Faces) > 0 {
			b := a.smallButton(r, rect.Min, f.pageOption, waits, press)
			c.kind, c.rect, c.push, c.label, c.hint = settingsPush, b.push.Rect, &b.push, b.label, b.hint
			c.commit, c.disabled, c.small = b.act, b.act == nil, true
			break
		}
		if waits {
			r.Label = "... " + r.Label
		}
		b, cut := a.modPush(r.Style, r.Label, r.Line, rect)
		c.kind, c.label, c.rect, c.push = settingsPush, b.Label, b.Rect, &b
		c.hint = offHint(captionHint(cut, c.hint), f.menuText(r.Off))
		b.Off = r.Off != ""
		c.commit, c.disabled = press, r.Off != ""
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
			full := c.hint
			c.hint = f.menuText(r.Hint)
			if r.Kind == "check" && c.label != full || r.Kind == "slider" && !strings.HasPrefix(c.label, full+"  ") {
				c.hint = captionHint(full, c.hint)
			}
		}
	case "tabs":
		c.kind, c.set = settingsTabs, set
		for _, p := range r.Children {
			short := a.fitModText(p.Label, max(1, rect.Dx()/len(r.Children)-12))
			hint := f.menuText(p.Hint)
			if short != p.Label {
				hint = captionHint(f.menuText(p.Label), hint)
			}
			c.tabHints = append(c.tabHints, hint)
			c.tabs.Captions = append(c.tabs.Captions, f.menuText(short))
		}
		c.tabs.Active = min(d.view.Local[r.ID], len(r.Children)-1)
		c.hint = c.tabHints[c.tabs.Active]
	case "list":
		for i := range r.Labels {
			if f.pressWaits(r.ID, i) {
				r.Labels = slices.Clone(r.Labels)
				r.Labels[i] = "... " + r.Labels[i]
			}
		}
		pitch := max(24, listRowPitch(f.menuFont))
		box := listAtPitch(rect, max(1, (rect.Dy()-listBottomExtra)/pitch), pitch)
		c.rect = box.Rect
		box.noBar = len(r.Labels) <= box.Rows
		if !box.noBar {
			box.Rect.Max.X -= box.Bar().Dx()
		}
		list := d.lists[r.ID]
		if list == nil || list.Len() != len(r.Labels) {
			rows := make([]PickerRow, len(r.Labels))
			for i := range rows {
				rows[i].Choosable = true
			}
			list = NewPicker(rows)
			list.Select(min(d.view.Local[r.ID], len(rows)-1))
			d.lists[r.ID] = list
		}
		list.SetWindow(box.Rows)
		if len(r.Values) > 0 {
			box.Columns = []int{3, 1}
		}
		for i, s := range r.Labels {
			line := f.menuText(s)
			if i < len(r.Values) && r.Values[i] != "" {
				line += "\t" + f.menuText(r.Values[i])
			}
			list.Rows()[i].Text = line
		}
		c.kind, c.box, c.list = settingsList, box, list
		c.text = func(i, width int) string {
			if len(box.Columns) > 0 {
				line := list.Rows()[i].Text
				if f.menuFont != nil {
					return box.fitCells(menuFit(f.menuFont), line, width)
				}
				return line
			}
			return f.menuText(a.fitModText(r.Labels[i], width))
		}
		c.commit = func() {
			if i, ok := list.Choose(); ok {
				set(i)
				f.pressView(r, i)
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

func drawModProgress(dst *image.RGBA, bar image.Rectangle, r modui.Row) {
	for _, run := range terrain.AppendStatusBarRuns(nil, terrain.HealthBar, bar, r.Value, r.Max, false) {
		draw.Draw(dst, run.Rect, image.NewUniform(run.Color), image.Point{}, draw.Src)
	}
}

func captionHint(full, hint string) string {
	if full == "" {
		return hint
	}
	if hint == "" || full == hint {
		return full
	}
	return full + "#" + hint
}

func inheritHints(rows []modui.Row, hint string) []modui.Row {
	rows = slices.Clone(rows)
	for i := range rows {
		r := &rows[i]
		if r.Hint == "" {
			r.Hint = hint
		}
		switch r.Kind {
		case "row", "panel", "tabs":
			r.Children = inheritHints(r.Children, r.Hint)
		case "page":
			r.Children = inheritHints(r.Children, hint)
		}
	}
	return rows
}
