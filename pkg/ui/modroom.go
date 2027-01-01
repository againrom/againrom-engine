package ui

import (
	"cmp"
	"image"

	"againrom/pkg/modui"
)

type ModRoom interface {
	Pick(step int) bool
	Snapshot() modui.Snapshot
	Mode()
	Scroll(int)
	Book(toggle bool) string
	Frame(modui.Row, []TownSurfaceButton, bool) (TownRoomView, *TownPackView)
}

type ModSquare struct {
	ID       int
	Key      string
	Occupied func(image.Rectangle) bool
	Plate    func() ModPlateArt
}

type modRoomHost interface {
	ModTownKey() (int, string)
	ModSquares(func(ModSquare))
	ModPlate() ModPlateArt
	NewModRoom(hero string) ModRoom
}

func (f *flow) here(e *modui.Entry) bool {
	if e.Place != "town" {
		return true
	}
	h, ok := f.town.(modRoomHost)
	if !ok {
		return e.Town == ""
	}
	_, key := h.ModTownKey()
	return f.entryInTown(e, key)
}

func (f *flow) entryInTown(e *modui.Entry, key string) bool {
	if e.Town != "" {
		return e.Town == key
	}
	if key != "" {
		for _, s := range f.modUI.screens {
			if v := s.Entry; v != nil && v.Place == e.Place && v.Town == key && v.Mod == e.Mod && v.Name == e.Name {
				return false
			}
		}
	}
	return true
}

func (f *flow) inModRoom() bool {
	d := f.modUI.dynamic
	return f.screen == ScreenMod && d != nil && d.room != nil
}

func (f *flow) closeRoomOverlay() bool {
	if !f.inModRoom() {
		return false
	}
	d := f.modUI.dynamic
	if d.book && (!d.pack || d.bookLast) {
		d.toggleBook(f)
		return true
	}
	if d.pack {
		d.pack = false
		d.form = nil
		return true
	}
	return false
}

func (d *modPages) toggleBook(f *flow) {
	d.book = !d.book
	d.turnBook(f, true)
}

func (d *modPages) turnBook(f *flow, toggle bool) {
	d.bookLast = d.book
	d.form = nil
	f.clearMessage()
	if msg := d.room.Book(toggle); msg != "" {
		f.sayView(msg, MessageWhite)
	}
}

type roomForm struct {
	cut      func(int, string)
	view     TownRoomView
	pack     *TownPackView
	commands [4]modui.Row
	bag      image.Rectangle
}

func (f *flow) roomForm() settingsPage {
	m := &f.modUI
	d := m.dynamic
	if d.form == nil {
		d.form = f.buildRoomForm(d)
	}
	r := d.form
	p := settingsPage{room: r, dialog: dialogGeometry{image.Rect(0, 0, 640, 480)}, focus: m.focus, rows: r.rows, focusHint: d.keyFocus}
	p.scrollKeys = func(a *App, in appInput) bool {
		if by := windowWalk(in); by != 0 {
			return a.walkView(p, by)
		}
		form := p.layout(a)
		for _, c := range form.controls {
			if c.drop != nil && c.drop.Open {
				return false
			}
		}
		at := m.focus.Selection()
		if at >= 0 && at < len(form.controls) && form.controls[at].kind == settingsField {
			return false
		}
		switch {
		case in.Inventory && d.page.Pack:
			d.pack = !d.pack
			d.bookLast = false
			d.form = nil
		case in.Book && d.page.Book:
			d.toggleBook(f)
		case d.book && (!d.pack || d.bookLast) && (in.PageUp || in.PageDown):
			d.turnBook(f, false)
		case d.pack && (in.PageUp || in.PageDown):
			step := 1
			if in.PageUp {
				step = -1
			}
			d.scrollRoomPack(step)
		case wheeled(in):
			pt, ok := a.windowToNativeFrame(in.CursorX, in.CursorY)
			if !ok {
				return false
			}
			if b := r.view.BookView; b != nil && b.covers(pt) {
				d.turnBook(f, false)
			} else if r.pack != nil && (controlLayout{{rect: r.pack.Layout.Pack}}).holds(0, pt) {
				d.scrollRoomPack(settingsPageList.WheelStep(in))
			} else {
				return false
			}
		default:
			return false
		}
		return true
	}
	return p
}

func (f *flow) buildRoomForm(d *modPages) *roomForm {
	r := &roomForm{}
	count := 0
	for _, row := range d.page.Children {
		if row.Kind == "button" {
			r.commands[count] = row
			count++
		}
	}
	if count < 4 {
		r.commands[3] = modui.Row{Kind: "button", Label: f.word("mods.room.exit")}
	}
	buttons := make([]TownSurfaceButton, len(r.commands))
	for i, b := range r.commands {
		buttons[i] = TownSurfaceButton{Label: f.menuText(b.Label), Value: f.menuText(b.Line), Enabled: b.Kind != "" && b.Off == "", Off: b.Off != ""}
	}
	r.view, r.pack = d.room.Frame(d.page, buttons, d.pack)
	if b := r.view.BookView; b != nil {
		b.Tip = DollTip{Kind: tooltipSpell, Key: "book"}
	}
	if d.page.Pack && !d.pack {
		r.bag = CharacterPaneCornerRect(TownCharacterRegion, CharacterPaneBackpack)
		r.bag = r.bag.Add(image.Pt(464, 480).Sub(r.bag.Max))
	}
	return r
}

func (r *roomForm) rows(a *App) []settingsControl {
	f := a.flow
	d := f.modUI.dynamic
	d.bands = 0
	var rows []settingsControl
	for i, panel := range d.page.Children {
		if panel.Kind != "panel" {
			continue
		}
		body := (frameSpec{Kind: frameWindow, Rect: panel.Rect}).body().Inset(20)
		lines := a.viewLines(panel.Children, body.Dx())
		start := len(rows)
		rows = a.appendViewLines(rows, lines, body, 0, len(lines), 0, len(lines))
		if r.cut != nil {
			for _, c := range rows[start:] {
				name := cmp.Or(c.label, c.value)
				cut := c.area(c.rect) != c.rect
				if v := c.row; v != nil {
					name = cmp.Or(v.ID, v.Label, v.Kind)
					switch v.Kind {
					case "button":
						full := f.menuText(v.Label)
						if v.Line != "" {
							full += "\n" + f.menuText(v.Line)
						}
						cut = cut || c.label != full && len(v.Faces) == 0
					case "heading":
						cut = cut || c.label != v.Label
					}
				}
				if cut && name != "" {
					r.cut(i+1, name)
				}
			}
		}
	}
	var covered image.Rectangle
	if r.pack != nil {
		covered = r.pack.Layout.Pack
	}
	if b := r.view.BookView; b != nil {
		covered = covered.Union(b.Hit)
	}
	for i := range rows {
		c := &rows[i]
		area := c.area(c.rect)
		if area.Empty() || area.Intersect(covered) == area || area.Intersect(r.bag) == area {
			c.disabled = true
		}
	}
	for i, b := range r.commands {
		if b.Kind == "" {
			continue
		}
		rect := r.view.Page.Buttons[i]
		c := a.viewControls(modLine{control: &b}, rect, len(rows))[0]
		c.surface = TownSurfaceControl{Kind: TownSurfaceControlButton, Index: i}
		if b.ID == "" {
			c.key = "close"
			c.commit = func() {
				if a.settleModEdits(true) {
					f.modUI.list = nil
					f.closeModScreen()
				}
			}
		}
		if b.Style != "" {
			r.view.Page.Panel.custom[i] = c.push
		}
		rows = append(rows, c)
	}
	add := func(key string, rect image.Rectangle, kind TownSurfaceControlKind, commit func()) {
		rows = append(rows, settingsControl{kind: settingsPush, key: key, rect: rect, hint: f.menuWord("mods.room." + key), surface: TownSurfaceControl{Kind: kind}, commit: commit})
	}
	hero := r.view.Hero
	corner := func(c CharacterPaneCorner) image.Rectangle { return CharacterPaneCornerRect(hero.paneRect(), c) }
	step := func(by int) func() {
		return func() {
			if a.settleModEdits(true) && d.room.Pick(by) {
				d.changed = true
				d.fields = map[string]*fieldDraft{}
				f.clearMessage()
			}
		}
	}
	if hero.MemberCount > 1 {
		add("previous", corner(CharacterPanePrev), TownSurfaceControlPrevious, step(-1))
		add("next", corner(CharacterPaneNext), TownSurfaceControlNext, step(1))
	}
	add("character", corner(CharacterPaneMode), TownSurfaceControlMode, func() { d.room.Mode(); d.form = nil })
	if d.page.Book {
		add("book", corner(CharacterPaneBook), TownSurfaceControlBook, func() { d.toggleBook(f) })
	}
	if b := r.view.BookView; b != nil {
		add("book", b.Hit, TownSurfaceControlBookPage, func() { d.turnBook(f, false) })
		rows[len(rows)-1].key = "turn"
	}
	if !r.bag.Empty() {
		add("pack", r.bag, TownSurfaceControlCell, func() { d.pack = true; d.bookLast = false; d.form = nil })
	}
	if v := r.pack; v != nil {
		edges := v.Layout.packEdges()
		for i, enabled := range []bool{v.PackBack, v.PackForward} {
			if !enabled {
				continue
			}
			step := 2*i - 1
			add("pack", edges.rect(i), TownSurfaceControlCell, func() { d.scrollRoomPack(step) })
			rows[len(rows)-1].key = []string{"packBack", "packForward"}[i]
		}
	}
	return rows
}

func (d *modPages) scrollRoomPack(step int) {
	d.bookLast = false
	d.room.Scroll(step)
	d.form = nil
}

func (r *roomForm) shadeNotice(line image.Rectangle, children []modui.Row) bool {
	if r.pack != nil && !line.Intersect(r.pack.Layout.Pack).Empty() {
		return true
	}
	if b := r.view.BookView; b != nil && !line.Intersect(b.Bar).Empty() {
		return true
	}
	for _, panel := range children {
		if panel.Kind == "panel" && !line.Intersect(panel.Rect).Empty() {
			return true
		}
	}
	return false
}

func (r *roomForm) covers(p image.Point) bool {
	return (controlLayout{{rect: r.bag}}).holds(0, p) || r.pack != nil && (controlLayout{{rect: r.pack.Layout.Pack}}).holds(0, p)
}

func (r *roomForm) route(w *windowSpec, controls []settingsControl, p image.Point) {
	hit, _ := r.view.SurfaceControlAt(p)
	if r.covers(p) {
		hit = TownSurfaceControl{Kind: TownSurfaceControlCell}
	}
	for i, c := range controls {
		if c.surface != hit {
			w.Controls[i].Rect = image.Rectangle{}
		}
	}
}

func (r *roomForm) picture(a *App, m settingsForm, p image.Point, ok bool) *image.RGBA {
	v := r.view
	v.Hover, v.HasHover = p, ok
	for i, c := range m.controls {
		if c.surface.Kind == TownSurfaceControlButton && a.flow.menuPress.Pressed(i) {
			v.Press = c.surface
		}
	}
	v.BookView = nil
	dst := ComposeTownRoom(v)
	for _, panel := range a.flow.modUI.dynamic.page.Children {
		if panel.Kind == "panel" {
			drawFrame(dst, frameSpec{Kind: frameWindow, Rect: panel.Rect, Art: a.flow.menuArt})
		}
	}
	return dst
}

func (r *roomForm) overlays(a *App, dst *image.RGBA, p image.Point, ok bool) {
	if v := r.pack; v != nil {
		v.drawGround(dst)
		v.drawCells(dst, nil)
		v.drawCorners(dst, p, ok)
	} else if !r.bag.Empty() {
		pic, _ := characterPaneCornerPicture(r.view.Hero.CornerArt, CharacterPaneBackpack, false, false, true)
		if pic != nil {
			drawPicture(dst, pic, r.bag.Min, r.bag, pictureOver)
		} else {
			a.drawSettingsPush(dst, pushButton{Rect: r.bag, Label: a.flow.menuWord("mods.room.pack")})
		}
	}
	if b := r.view.BookView; b != nil {
		b.draw(dst)
	}
}
