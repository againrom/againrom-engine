package ui

import (
	"fmt"
	"image"
	"slices"
	"strconv"

	"againrom/pkg/modui"
)

type portraitPanel struct {
	controlSet[portraitControl]
	entries   []*modui.Entry
	current   int
	owner     uint32
	available bool
	open      bool
	view      modui.View
	page      modui.Row
	box       image.Rectangle
	press     windowRun
	pressed   string
	hud       hudPicture[portraitImage]
}

func (p *portraitPanel) entry() *modui.Entry {
	return p.entries[p.current]
}

func (p *portraitPanel) close() {
	p.open = false
	p.press.Clear()
	p.page = modui.Row{}
	p.view = modui.View{}
	p.box = image.Rectangle{}
	p.controlSet = controlSet[portraitControl]{}
}

func (p *portraitPanel) toggle(v *Viewer) {
	if p.open {
		p.close()
	} else {
		p.open = true
	}
	v.PlayUISound(UISoundCampaignPanel)
}

func (v *Viewer) modPortrait() *portraitPanel {
	o := v.modOverlay
	if o == nil || o.viewer != v || !o.portrait.available || !v.inventoryEligible() || o.portrait.owner != v.invSubject.ID {
		return nil
	}
	return &o.portrait
}

func (a *App) portraitShortcut(v *Viewer, e *modui.Entry) {
	p := v.modPortrait()
	if p == nil {
		a.flow.sayView(a.flow.word("mods.need.fighter"), MessageWhite)
		return
	}
	if i := slices.Index(p.entries, e); i >= 0 {
		if p.current != i {
			p.close()
			p.current = i
		}
		p.toggle(v)
	}
}

func (f *flow) portraitError(p *portraitPanel, err error) {
	p.close()
	p.current = (p.current + 1) % len(p.entries)
	f.sayView(f.word("mods.failed")+": "+collapseGaps(err.Error()), MessageRed)
}

func (a *App) refreshPortrait(v *Viewer) {
	o := v.modOverlay
	if o == nil || o.viewer != v || len(o.portrait.entries) == 0 {
		return
	}
	p := &o.portrait
	pane, visible := v.characterPaneRect()
	right, bottom := pane.Min.X-characterPaneSeamW, v.modFloor()-4
	if !visible || !v.inventoryEligible() || right < portraitWidth || bottom < portraitMaxHeight {
		p.available = false
		p.close()
		return
	}
	id := v.invSubject.ID
	if !p.open && p.available && p.owner == id {
		if e, ok := v.entityByID(id); ok && e.Life != LifeDead && (v.localOwner == 0 || v.localOwner == e.Owner) {
			return
		}
	}
	if p.owner != id {
		p.close()
	}
	_, snap := v.pageSnapshot(id, true)
	if !snap.HasHero || snap.Mage || snap.Hero.ID != id {
		p.available = false
		p.close()
		return
	}
	p.owner, p.available = id, true
	if !p.open {
		return
	}
	f := a.flow
	e := p.entry()
	g := &f.gameOptions
	live := slices.Concat(g.liveRows(false, id), g.liveRows(true, id))
	if slices.ContainsFunc(live, func(o LiveOption) bool { return o.Pending }) {
		snap.Live = slices.Clone(snap.Live)
		for _, o := range live {
			if o.Pending && o.Field >= 0 && o.Field < len(snap.Live) {
				snap.Live[o.Field] = int32(o.Value)
			}
		}
	}
	if p.page.Kind == "" || !snap.Equal(p.view.Snapshot) {
		p.view = modui.View{Snapshot: snap}
		page, err := e.Fill(p.view)
		if err != nil {
			f.portraitError(p, err)
			return
		}
		p.page = page
	}
	var kits *[2]KitRow
	if len(p.page.Children) > 0 && p.page.Children[0].Kind == "row" {
		kits = &[2]KitRow{}
		for i := range kits {
			var ok bool
			if g.Kit != nil {
				kits[i], ok = g.Kit(e.Mod, id, i+1)
			}
			if !ok {
				f.portraitError(p, fmt.Errorf("%s: %s", e.Mod, f.word("mods.refused")))
				return
			}
		}
	}
	p.layout(v, right, pane.Min.Y+12, bottom, p.page, live, kits)
}

func (f *flow) pressPortrait(p *portraitPanel, r modui.Row) {
	e := p.entry()
	if e.Press == nil {
		return
	}
	answer, err := e.Press(p.view, r, -1)
	options := func(hero bool) []LiveOption { return f.gameOptions.liveRows(hero, p.owner) }
	leave := f.applyModCalls(e.Mod, answer, p.view, options, true)
	for _, msg := range answer.Messages {
		f.sayView(msg, MessageWhite)
	}
	if err != nil {
		f.portraitError(p, err)
		return
	}
	switch leave.Kind {
	case "close":
		p.close()
	case "open":
		for i, other := range p.entries {
			if e.Mod == other.Mod && other.Name == leave.ID {
				p.current, p.page = i, modui.Row{}
				return
			}
		}
		f.portraitError(p, fmt.Errorf("%s/%s: no entry %q in this place", e.Mod, e.Source, leave.ID))
	}
}

func (a *App) portraitGesture(v *Viewer, in appInput) bool {
	p := v.modPortrait()
	if p == nil || !p.open {
		return false
	}
	x, y := v.windowToFrame(in.CursorX, in.CursorY)
	row, hit := p.rows.hit(image.Pt(x, y))
	if !hit && !p.press.held() {
		return false
	}
	if in.SecondaryPressed {
		a.suppressSecondaryRelease = !in.SecondaryReleased
		return true
	}
	if !in.PrimaryPressed && !in.PrimaryReleased && !p.press.held() {
		return false
	}
	s := windowSpec{Sound: a.controlClick}
	for _, r := range p.rows {
		c := p.controls[r.id]
		if c.action != nil || c.button.Kind != "" {
			s.Controls = append(s.Controls, controlSpec{ID: r.id, Rect: r.rect, PointerOnly: true, Double: true})
		}
	}
	if in.PrimaryPressed && hit {
		p.pressed = p.controls[row.id].key
	}
	if id, take := p.press.point(s, in, row.id, hit); take {
		c := p.controls[id]
		if c.key == p.pressed {
			if c.action != nil {
				c.action()
			} else if c.button.Kind != "" {
				a.flow.pressPortrait(p, c.button)
			}
		}
	}
	return true
}

func (p *portraitPanel) tooltip(v *Viewer, at image.Point) (tooltipTarget, bool) {
	if slices.Contains(v.characterPaneCornerAt(at.X, at.Y), CharacterPaneBook) {
		hint := p.entry().Hint
		if hint == "" {
			hint = p.entry().Caption
		}
		return tooltipTarget{tooltipText, "portrait", tooltipLines(v.EngineBytes(hint)), v.cardFont()}, true
	}
	if !p.open {
		return tooltipTarget{}, false
	}
	c, hit := p.hit(at)
	if !hit || c.hint == "" {
		return tooltipTarget{}, hit
	}
	return tooltipTarget{tooltipText, "portrait/" + c.key, tooltipLines(c.hint), v.cardFont()}, true
}

func (a *App) HeadlessPortraitPoint(name string) (int, int, error) {
	v, err := a.headlessViewer()
	if err != nil {
		return 0, 0, err
	}
	if p := v.modPortrait(); p != nil {
		var box image.Rectangle
		if name == "toggle" {
			pane, _ := v.characterPaneRect()
			box = CharacterPaneCornerRect(pane, CharacterPaneBook)
		} else if p.open {
			for _, r := range p.rows {
				if p.controls[r.id].name == name && name != "" {
					box = r.rect
					break
				}
			}
		}
		if !box.Empty() {
			return headlessControlPoint(box, v.place.WindowSize(), v.place.FrameToWindow, v.place.WindowToFrame, "headless portrait point")
		}
	}
	return 0, 0, fmt.Errorf("headless portrait point: control %q is not visible", name)
}

func portraitChoice(v *Viewer, o LiveOption, r modui.Row) (string, func(int)) {
	i := slices.Index(r.Cycle, o.Value)
	value := strconv.Itoa(o.Value)
	if i >= 0 {
		value = r.Labels[i]
	} else if o.Value >= 0 && o.Value < len(o.Choices) {
		value = o.Choices[o.Value]
	}
	if o.Set == nil || len(r.Cycle) == 0 {
		return v.EngineBytes(value), nil
	}
	return v.EngineBytes(value), func(delta int) {
		start := i
		if start < 0 && delta < 0 {
			start = 0
		}
		o.Set(r.Cycle[(start+delta+len(r.Cycle))%len(r.Cycle)])
	}
}
