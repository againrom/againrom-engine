package ui

import (
	"fmt"
	"image"
	"math"
	"strings"
)

// HeadlessUnit is one unit of the running mission the player sees now. State
// is empty for a living unit, else "downed" or "dead".
type HeadlessUnit struct {
	ID      uint32 `json:"id"`
	Name    string `json:"name"`
	X       int    `json:"x"`
	Y       int    `json:"y"`
	HP      int    `json:"hp"`
	MaxHP   int    `json:"max_hp"`
	Owner   uint32 `json:"owner"`
	Own     bool   `json:"own,omitempty"`
	Hostile bool   `json:"hostile,omitempty"`
	State   string `json:"state,omitempty"`
}

// HeadlessTextLine is one text the screen shows and where it stands. A line
// placed "button", "row" or "reply" is a target HeadlessActivate finds.
type HeadlessTextLine struct {
	Place string `json:"place"`
	Text  string `json:"text"`
	Off   bool   `json:"off,omitempty"`
}

// SetHeadlessText sets the decoder a headless caller's text goes through,
// from the font's bytes to UTF-8; without one text stays as it is.
func (a *App) SetHeadlessText(decode func(string) string) { a.headlessText = decode }

// HeadlessText is text s of the screen as a headless caller reads it.
func (a *App) HeadlessText(s string) string {
	if a == nil || a.headlessText == nil {
		return s
	}
	return a.headlessText(s)
}

func (a *App) headlessTexts(list []string) []string {
	out := make([]string, len(list))
	for i, s := range list {
		out[i] = a.HeadlessText(s)
	}
	return out
}

// HeadlessRowText is row of HeadlessRows as a headless caller reads it: the
// screen's handler says whether its rows are UTF-8 or the font's bytes.
func (a *App) HeadlessRowText(row PickerRow) string {
	if a == nil || a.flow == nil || screenHandlers[a.flow.screen].PlainRows {
		return row.Text
	}
	return a.HeadlessText(row.Text)
}

// headlessSame reports that target is the UTF-8 text s in any letter case.
func headlessSame(target, s string) bool {
	s = strings.TrimSpace(s)
	return s != "" && strings.EqualFold(s, strings.TrimSpace(target))
}

// headlessNames is headlessSame over a text in the font's bytes, which also
// names itself.
func (a *App) headlessNames(target, s string) bool {
	return s != "" && strings.TrimSpace(s) == target || headlessSame(target, a.HeadlessText(s))
}

// headlessMatch is the one of n controls names accepts, -1 for none; two are
// refused as ambiguous.
func headlessMatch(target, kind string, n int, names func(int) bool) (int, error) {
	match := -1
	for i := range n {
		if !names(i) {
			continue
		}
		if match >= 0 {
			return -1, fmt.Errorf("headless activate %q: ambiguous %s %d and %d", target, kind, match, i)
		}
		match = i
	}
	return match, nil
}

// headlessMission is the viewer of the mission on the screen, nil without one.
func (a *App) headlessMission() *Viewer {
	if a == nil || a.flow == nil || a.cutscene != nil || !a.flow.mapShowing() {
		return nil
	}
	return a.flow.viewer
}

// HeadlessUnits lists the units the map draws under its fog, in the viewer's
// order, also outside the camera's view; nil without a mission.
func (a *App) HeadlessUnits() []HeadlessUnit {
	v := a.headlessMission()
	if v == nil {
		return nil
	}
	out := []HeadlessUnit{}
	words := v.Words()
	for _, e := range v.entities {
		if !v.fogGateEntity(e.Owner, e.Cell.X, e.Cell.Y) {
			continue
		}
		name, _ := DisplayName(InspectionUnit, e.Name, e.UnitNameIndex, &words)
		u := HeadlessUnit{ID: e.ID, Name: a.HeadlessText(name), X: e.Cell.X, Y: e.Cell.Y, HP: e.HP, MaxHP: e.MaxHP,
			Owner: e.Owner, Own: e.Owner == v.localOwner, Hostile: e.Hostile}
		switch e.Life {
		case LifeDowned:
			u.State = "downed"
		case LifeDead:
			u.State = "dead"
		}
		out = append(out, u)
	}
	return out
}

// HeadlessTextLines lists the texts on the screen: the mission's messages,
// quest card, tip, notice with its replies and buttons, and hover box, then
// the rows and buttons of the screen's list or town room.
func (a *App) HeadlessTextLines() []HeadlessTextLine {
	out := []HeadlessTextLine{}
	if a == nil || a.flow == nil {
		return out
	}
	list := func(place, s string, off bool) {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, HeadlessTextLine{Place: place, Text: s, Off: off})
		}
	}
	add := func(place, s string, off bool) { list(place, a.HeadlessText(s), off) }
	if v := a.headlessMission(); v != nil {
		for _, m := range v.MessageLines() {
			add("message", m.Text, false)
		}
		if c, shown := v.shownKeyCard(); shown {
			for _, s := range c.texts(v) {
				add(c.place, s, false)
			}
		}
		if tip := v.MissionTip(); tip.Showing() {
			add("tip", tip.Text, false)
		}
		if s, kind, open := v.NoticeState(); open {
			row, place := kind.row(), "outcome"
			if row.dialogue {
				place = "dialogue"
			}
			add(place, s, false)
			for i := range v.NoticeReplyCount() {
				add("reply", v.noticeReplies[i], v.NoticeReplyOff(i+1))
			}
			l := v.noticeLayout()
			for _, c := range row.controls {
				add("button", l.controlLabel(c), l.control(row, c).Empty())
			}
		}
	}
	for _, s := range a.HeadlessTooltipLines() {
		add("tooltip", s, false)
	}
	if a.flow.screen == ScreenTown {
		// A conversation owns the input; the room behind it takes no target.
		if _, talk := townDialogue(a.flow.town); talk {
			return out
		}
		if controls := headlessTownControls(a.flow.town); controls != nil {
			for _, c := range controls {
				add(c.place, c.label, !c.enabled)
			}
			return out
		}
	}
	for _, r := range a.HeadlessRows() {
		list("row", a.HeadlessRowText(r), !r.Choosable)
	}
	return out
}

// control is the rectangle of a notice's button c, empty when the layout
// leaves it off.
func (l Dialog) control(row noticeKindRow, c noticeControl) image.Rectangle {
	switch {
	case !c.second:
		return l.Button
	case row.secondGated && l.SecondaryDisabled:
		return image.Rectangle{}
	}
	return l.SecondaryButton
}

// controlLabel is the text painted on button c.
func (l Dialog) controlLabel(c noticeControl) string {
	if c.second {
		return l.SecondaryButtonLabel
	}
	return l.ButtonLabel
}

// headlessActivateNotice presses the reply or button target names on the
// open notice; "notice" is the Enter key, which chooses the lit reply.
func (a *App) headlessActivateNotice(target string) error {
	if !a.flow.noticeOpen() {
		return fmt.Errorf("headless activate %q: map has no such active control", target)
	}
	if headlessSame(target, "notice") {
		return a.HeadlessKey("enter")
	}
	v := a.flow.viewer
	l, row := v.noticeLayout(), v.noticeKind.row()
	if n := v.NoticeReplyCount(); n > 0 {
		match, err := headlessMatch(target, "replies", n, func(i int) bool { return a.headlessNames(target, v.noticeReplies[i]) })
		switch {
		case err != nil:
			return err
		case match < 0:
			return fmt.Errorf("headless activate %q: the dialogue waits for a reply; available: %q", target, a.headlessTexts(v.noticeReplies))
		case v.NoticeReplyOff(match + 1):
			return fmt.Errorf("headless activate %q: the reply is greyed", target)
		}
		return a.headlessPressNotice(target, l.ReplyRows[match])
	}
	if len(row.controls) == 0 {
		return fmt.Errorf("headless activate %q: map has no such active control", target)
	}
	var live []noticeControl
	for _, c := range row.controls {
		if !l.control(row, c).Empty() {
			live = append(live, c)
		}
	}
	match, err := headlessMatch(target, "buttons", len(live), func(i int) bool { return headlessSame(target, live[i].word) })
	if match < 0 && err == nil {
		match, err = headlessMatch(target, "buttons", len(live), func(i int) bool { return a.headlessNames(target, l.controlLabel(live[i])) })
	}
	switch {
	case err != nil:
		return err
	case match < 0:
		return fmt.Errorf("headless activate %q: outcome panel has no enabled control", target)
	}
	return a.headlessPressNotice(target, l.control(row, live[match]))
}

// headlessPressNotice presses and releases on r of the open notice's layout
// through the ordinary pointer dispatch.
func (a *App) headlessPressNotice(target string, r image.Rectangle) error {
	v := a.flow.viewer
	_, at, scale, visible := v.noticePresent()
	if !visible {
		return fmt.Errorf("headless activate %q: the panel is not visible", target)
	}
	up := func(n int) int { return int(math.Ceil(float64(n) * scale)) }
	r = image.Rect(up(r.Min.X), up(r.Min.Y), up(r.Max.X), up(r.Max.Y)).Add(at)
	x, y, err := headlessControlPoint(r, v.place.WindowSize(), v.place.FrameToWindow, v.place.WindowToFrame, "headless notice control")
	if err != nil {
		return err
	}
	if err := a.HeadlessPointer("press", x, y); err != nil {
		return err
	}
	return a.HeadlessPointer("release", x, y)
}

// headlessTownControl is one cell or button of a town room.
type headlessTownControl struct {
	place, label string
	control      TownSurfaceControl
	shop         ShopControl
	enabled      bool
}

func headlessTownControls(t TownScreen) []headlessTownControl {
	if shop, ok := townShopScreen(t); ok {
		out := make([]headlessTownControl, 0, len(shop.Live))
		for i, label := range shop.buttonLabels() {
			out = append(out, headlessTownControl{place: "button", label: label,
				shop: ShopControl{Kind: ShopControlButton, Index: i}, enabled: !shop.ButtonStyle.disabled(shop.Live[i])})
		}
		return out
	}
	surface, ok := townSurfaceScreen(t)
	if !ok {
		return nil
	}
	out := make([]headlessTownControl, 0, len(surface.Cells)+len(surface.Buttons))
	for i, cell := range surface.Cells {
		visible, enabled := townSurfaceCellState(surface, i)
		if !visible {
			continue
		}
		label := cell.Semantic
		if label == "" {
			label = cell.Label
		}
		out = append(out, headlessTownControl{place: "row", label: label, control: TownSurfaceControl{Kind: TownSurfaceControlCell, Index: i}, enabled: enabled})
	}
	for i, button := range surface.Buttons {
		out = append(out, headlessTownControl{place: "button", label: button.Label,
			control: TownSurfaceControl{Kind: TownSurfaceControlButton, Index: i}, enabled: button.Enabled})
	}
	return out
}
