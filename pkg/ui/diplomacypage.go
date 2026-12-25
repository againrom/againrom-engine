package ui

import (
	"cmp"
	"image"
	"slices"
)

// The Diplomacy Settings window: the install's title and header over seven
// player bars, each with the local Player's checkbox of every column toward
// that Player, then OK and Cancel. A click changes the window's local copy;
// OK keeps it, Cancel and any other way off the window drop it.

// diplomacyWindow is the open window's local copy of the context's relations.
type diplomacyWindow struct {
	relations []GameMenuRelation
	// first is the row the first bar shows.
	first int
	// held are the map's own relations as last polled.
	held []GameMenuRelation
}

// pollDiplomacy makes the open window anew when a player joins or leaves the
// map or a relation of the local one moves. The unconfirmed marks toward a
// player whose row did not move stay (DIV-7404).
func (f *flow) pollDiplomacy() {
	if f.menuSurface != gameMenuMission || f.viewer == nil {
		return
	}
	ctx, held := f.liveDiplomacy(), f.diplomacy.held
	f.diplomacy.held = ctx.Relations
	same := func(a, b GameMenuRelation) bool {
		return a.Slot == b.Slot && a.Name == b.Name && a.Marks == b.Marks && a.Removable == b.Removable
	}
	if held == nil || slices.EqualFunc(held, ctx.Relations, same) {
		return
	}
	was, marked := f.menuContext.Relations, f.diplomacy.relations
	f.menuContext, f.settingsHold = ctx, settingsHold{}
	f.openDiplomacy()
	f.diplomacy.held = ctx.Relations
	for i := range f.diplomacy.relations {
		row := &f.diplomacy.relations[i]
		if at := slices.IndexFunc(was, func(r GameMenuRelation) bool { return same(r, *row) }); at >= 0 && at < len(marked) {
			row.Marks = marked[at].Marks
		}
	}
	f.rebuildGameMenu(f.menuPage, 0)
}

// enterDiplomacy opens the window on the map as it is now, not as the menu found
// it. Marks an OK kept stand until the map has carried them out.
func (f *flow) enterDiplomacy() {
	if f.menuSurface == gameMenuMission && f.viewer != nil && f.viewer.gameMenuContext != nil {
		ctx, was := f.viewer.readGameMenuContext(), f.menuContext
		ctx.Relations = slices.Clone(ctx.live)
		for i := range ctx.Relations {
			row := &ctx.Relations[i]
			at := slices.IndexFunc(was.live, func(r GameMenuRelation) bool {
				return r.Slot == row.Slot && r.Entry == row.Entry && r.Name == row.Name && r.Marks == row.Marks
			})
			if at >= 0 && at < len(was.Relations) {
				row.Marks = was.Relations[at].Marks
			}
		}
		f.menuContext = ctx
	}
	f.openDiplomacy()
	f.diplomacy.held = f.menuContext.live
}

// liveDiplomacy is the map's state now. The points and the teams of the open
// window follow it at once, and a row stands for the player who has it now.
func (f *flow) liveDiplomacy() GameMenuContext {
	ctx := f.viewer.readGameMenuContext()
	f.menuContext.Teams = ctx.Teams
	for _, rows := range [][]GameMenuRelation{f.diplomacy.relations, f.menuContext.Relations} {
		for i := range rows {
			at := slices.IndexFunc(ctx.live, func(r GameMenuRelation) bool { return r.Slot == rows[i].Slot && r.Name == rows[i].Name })
			if at >= 0 {
				rows[i].Score, rows[i].Entry = ctx.live[at].Score, ctx.live[at].Entry
			}
		}
	}
	return ctx
}

// diplomacyLines counts the window's rows: the players, then the teams.
func (f *flow) diplomacyLines() int { return len(f.diplomacy.relations) + len(f.menuContext.Teams) }

// diplomacyRowRect is shown bar i; the scroll bar of a window with more rows
// than bars takes its right end (MENU-546, R2-ENGINE-5970).
func (f *flow) diplomacyRowRect(i int) image.Rectangle {
	r := diplomacyBarRect(diplomacyBars, i)
	if f.diplomacyLines() > diplomacyBars {
		r.Max.X -= widgetSpriteSize + 2
	}
	return r
}

// diplomacyScroll is the window's scroll bar, when rows are hidden.
func (a *App) diplomacyScroll() (scrollOwner, bool) {
	f := a.flow
	lines := f.diplomacyLines()
	top, end := diplomacyBarRect(diplomacyBars, 0), diplomacyBarRect(diplomacyBars, diplomacyBars-1)
	bar := image.Rect(top.Max.X-widgetSpriteSize, top.Min.Y, top.Max.X, end.Max.Y)
	return scrollOwner{Bar: lineBar(bar, f.diplomacy.first, lines, diplomacyBars), Spec: noticeList, Visible: diplomacyBars,
		Set: func(n int) {
			f.diplomacy.first = n
			f.rebuildGameMenu(gameMenuDiplomacyPage, f.menuList.Selection())
		}}, lines > diplomacyBars
}

// diplomacyFrame is the window's frame for a bar count: the first game's seven bars make
// it 360 tall and more bars add the whole frame tiles that hold them, for the
// dialog base cuts a part of a tile off.
func diplomacyFrame(bars int) dialogGeometry {
	const h = 360
	more := (bars - diplomacyBaseBars) * diplomacyBarPitch
	return newDialogGeometry(584, h+(more+dialogSnapTileH-1)/dialogSnapTileH*dialogSnapTileH)
}

// diplomacyBars is how many player bars the window shows, seven others and
// the local Player's (AI-1612, R2-ENGINE-4487); diplomacyBaseBars is the
// count the frame's own size holds.
const (
	diplomacyBars     = 8
	diplomacyBaseBars = 7
)

const (
	diplomacyHeaderTop = 46
	diplomacyBarTop    = 66
	diplomacyBarPitch  = 30
	diplomacyBarH      = 28
	diplomacyBarLeft   = 28
	diplomacyButtonUp  = 60 // the buttons' top above the frame body's bottom
	diplomacyCheck     = 24
)

// diplomacyColumns are the window's columns in both games. The first game's
// own window has no vision column (AI-1611); a session of both games runs the
// second game's rules (DIV-6712), so it shows that column too.
var diplomacyColumns = []DiplomacyColumn{DiplomacyEnemy, DiplomacyAlliance, DiplomacyVisible, DiplomacySilent}

func diplomacyPage(f *flow) settingsPage {
	g := diplomacyFrame(diplomacyBars)
	return settingsPage{dialog: g, titleSpan: g.Body().Dx(), title: cmp.Or(f.words.DiplomacyTitle, AuthoredWords().DiplomacyTitle),
		rect: diplomacyButtonRect, control: (*App).diplomacyControl, extras: (*App).diplomacyExtras, scroll: (*App).diplomacyScroll}
}

// diplomacyRows are a checkbox row per shown player and column with the
// button that puts him out, then OK and Cancel.
func (f *flow) diplomacyRows() []gameMenuRow {
	n := len(diplomacyColumns)
	var rows []gameMenuRow
	for i := f.diplomacy.first; i < min(len(f.diplomacy.relations), f.diplomacy.first+diplomacyBars); i++ {
		for c := range n {
			rows = append(rows, gameMenuRow{Action: gameMenuDiplomacyMark, Literal: true, Mark: i*n + c,
				Enabled: f.menuContext.Diplomacy != nil})
		}
		if f.diplomacy.relations[i].Removable {
			rows = append(rows, gameMenuRow{Label: "X", Literal: true, Action: gameMenuDisconnect, Mark: i, Enabled: true})
		}
	}
	a := AuthoredWords()
	return append(rows,
		gameMenuRow{Label: cmp.Or(f.words.MenuOK, a.MenuOK), Fallback: 'O', Action: gameMenuPageReturn, Enabled: true},
		gameMenuRow{Label: cmp.Or(f.words.MenuCancel, a.MenuCancel), Fallback: 'C', Action: gameMenuOptionsCancel, Enabled: true})
}

// disconnectQuestion asks whether to put player out; window is the Diplomacy
// window it was asked from.
type disconnectQuestion struct {
	player GameMenuRelation
	window diplomacyWindow
}

func (f *flow) askDisconnect(i int) {
	if i < 0 || i >= len(f.diplomacy.relations) {
		return
	}
	f.disconnecting = disconnectQuestion{player: f.diplomacy.relations[i], window: f.diplomacy}
	f.rebuildGameMenu(gameMenuDisconnectConfirmation, 3)
}

func (f *flow) disconnectRows() []gameMenuRow {
	ask, _ := f.fitMenuRowLabel(f.menuWord("diplomacy.disconnect.ask"))
	name, _ := f.fitMenuRowLabel(f.disconnecting.player.Name)
	return []gameMenuRow{
		{Label: ask, Literal: true, Status: true},
		{Label: name, Literal: true, Status: true},
		{Label: f.menuWord("diplomacy.disconnect"), Fallback: 'D', Action: gameMenuDisconnectConfirm, Enabled: true},
		{Label: cmp.Or(f.words.MenuCancel, AuthoredWords().MenuCancel), Fallback: 'C', Action: gameMenuDisconnectBack, Enabled: true},
	}
}

func (f *flow) confirmDisconnect() {
	player, disconnect := f.disconnecting.player, f.menuContext.Disconnect
	f.closeGameMenu()
	if disconnect != nil {
		disconnect(player.Slot, player.Entry)
	}
}

// dropDisconnect goes back to the window with its marks as they were.
func (f *flow) dropDisconnect() {
	ctx, window := f.menuContext, f.disconnecting.window
	f.rebuildGameMenu(gameMenuDiplomacyPage, 0)
	f.menuContext, f.diplomacy = ctx, window
	f.rebuildGameMenu(gameMenuDiplomacyPage, 0)
}

// diplomacyMark is a mark's player row and column kind.
func (f *flow) diplomacyMark(mark int) (int, DiplomacyColumn, bool) {
	columns := diplomacyColumns
	n := len(columns)
	if n == 0 || mark < 0 || mark/n >= len(f.diplomacy.relations) {
		return 0, 0, false
	}
	return mark / n, columns[mark%n], true
}

// toggleDiplomacyMark flips a mark; setting Enemy clears Alliance and the
// other way round (MENU-546, R2-ENGINE-5969).
func (f *flow) toggleDiplomacyMark(mark int) {
	i, c, ok := f.diplomacyMark(mark)
	if !ok || f.menuContext.Diplomacy == nil {
		return
	}
	marks := &f.diplomacy.relations[i].Marks
	marks[c] = !marks[c]
	switch {
	case marks[c] && c == DiplomacyEnemy:
		marks[DiplomacyAlliance] = false
	case marks[c] && c == DiplomacyAlliance:
		marks[DiplomacyEnemy] = false
	}
}

// keepDiplomacy is OK: the changed relations go to the context's seam and
// stand in the menu's context when it takes them, so a window opened after a
// refusal shows the relations that hold.
func (f *flow) keepDiplomacy() {
	if f.menuContext.Diplomacy == nil || slices.Equal(f.diplomacy.relations, f.menuContext.Relations) {
		return
	}
	kept := slices.Clone(f.diplomacy.relations)
	if f.menuContext.Diplomacy(slices.Clone(kept)) {
		f.menuContext.Relations = kept
	}
}

func (f *flow) diplomacyHeader() string {
	header := cmp.Or(f.words.DiplomacyHeader, AuthoredWords().DiplomacyHeader)
	pos := slices.Index(diplomacyColumns, DiplomacyVisible)
	if len(spaceWords(header)) != len(diplomacyColumns) {
		return header
	}
	visible := f.menuWord("diplomacy.visible")
	word := 0
	for i := 0; i < len(header); {
		if header[i] == ' ' {
			i++
			continue
		}
		j := i
		for j < len(header) && header[j] != ' ' {
			j++
		}
		if word == pos+1 {
			return header[:i] + visible + "  " + header[i:]
		}
		word++
		i = j
	}
	return header
}

// diplomacyAdvance is s's drawn width.
func (f *flow) diplomacyAdvance(s string) int {
	if f.menuFont == nil {
		return len(s) * pickerAdvance
	}
	return f.menuFont.Advance(s)
}

func diplomacyBarRect(bars, i int) image.Rectangle {
	g := diplomacyFrame(bars)
	y := diplomacyBarTop + i*diplomacyBarPitch
	return g.Rect(diplomacyBarLeft, y, g.Body().Dx()-diplomacyBarLeft, y+diplomacyBarH)
}

func diplomacyHeaderAt(bars int) image.Point {
	return diplomacyFrame(bars).Min.Add(image.Pt(diplomacyBarLeft+settingsBarInset, diplomacyHeaderTop))
}

// diplomacyColumnCentres are the x centres of the header's words after the
// first; a header with another word count spreads n columns over the bar's
// right part instead.
func (f *flow) diplomacyColumnCentres(n int) []int {
	header, x0 := f.diplomacyHeader(), diplomacyHeaderAt(diplomacyBars).X
	var centres []int
	for i := 0; i < len(header); {
		if header[i] == ' ' {
			i++
			continue
		}
		j := i
		for j < len(header) && header[j] != ' ' {
			j++
		}
		centres = append(centres, x0+f.diplomacyAdvance(header[:i])+f.diplomacyAdvance(header[i:j])/2)
		i = j
	}
	if len(centres) == n+1 {
		return centres[1:]
	}
	bar := f.diplomacyRowRect(0)
	left, step := bar.Min.X+bar.Dx()/3, bar.Dx()*2/3/max(n, 1)
	centres = centres[:0]
	for c := range n {
		centres = append(centres, left+step*c+step/2)
	}
	return centres
}

func diplomacyButtonRect(action gameMenuAction) image.Rectangle {
	g := diplomacyFrame(diplomacyBars)
	mid := g.Body().Dx() / 2
	top := g.Body().Dy() - diplomacyButtonUp
	if action == gameMenuOptionsCancel {
		return g.Rect(mid+10, top, mid+150, top+24)
	}
	return g.Rect(mid-150, top, mid-10, top+24)
}

// diplomacyControl makes a mark's row a checkbox in its bar and column, and
// puts the button that puts a player out at the bar's left end.
func (a *App) diplomacyControl(row gameMenuRow, c *settingsControl) {
	if row.Action == gameMenuDisconnect {
		at := a.flow.diplomacyRowRect(row.Mark - a.flow.diplomacy.first).Min.Add(image.Pt(diplomacyButtonInset, diplomacyButtonInset))
		c.rect = image.Rectangle{Min: at, Max: at.Add(image.Pt(diplomacyCheck, diplomacyCheck))}
		return
	}
	if row.Action != gameMenuDiplomacyMark {
		return
	}
	f, n := a.flow, len(diplomacyColumns)
	i, column, _ := f.diplomacyMark(row.Mark)
	x := f.diplomacyColumnCentres(n)[row.Mark%n] - diplomacyCheck/2
	y := f.diplomacyRowRect(i-f.diplomacy.first).Min.Y + (diplomacyBarH-diplomacyCheck)/2
	c.kind, c.rect = settingsCheck, image.Rect(x, y, x+diplomacyCheck, y+diplomacyCheck)
	c.on = i < len(f.diplomacy.relations) && f.diplomacy.relations[i].Marks[column]
}

// diplomacyScoreGap is the room between a player's points and the first
// column's checkbox.
const diplomacyScoreGap = 6

const diplomacyButtonInset = (diplomacyBarH - diplomacyCheck) / 2

// diplomacyLabelShift is how far the names move right for the buttons.
func (f *flow) diplomacyLabelShift() int {
	if slices.ContainsFunc(f.diplomacy.relations, func(r GameMenuRelation) bool { return r.Removable }) {
		return diplomacyCheck
	}
	return 0
}

// diplomacyLabel is row i's text. A player's points end before the first
// checkbox whatever the font, and his name is cut to the room they leave. The
// bars after the players hold the teams, which have no checkbox.
func (f *flow) diplomacyLabel(i int) string {
	bar := f.diplomacyRowRect(0)
	left := bar.Min.X + settingsBarInset + f.diplomacyLabelShift()
	if i < len(f.diplomacy.relations) {
		r := f.diplomacy.relations[i]
		if r.Score == "" {
			return r.Name
		}
		mark := f.diplomacyColumnCentres(len(diplomacyColumns))[0] - diplomacyCheck/2
		return rowEnds(f.menuFont, r.Name, r.Score, mark-diplomacyScoreGap-left)
	}
	t := i - len(f.diplomacy.relations)
	if t >= len(f.menuContext.Teams) {
		return ""
	}
	if f.menuFont == nil {
		return f.menuContext.Teams[t]
	}
	return menuFit(f.menuFont).Fit(f.menuContext.Teams[t], bar.Max.X-settingsBarInset-left)
}

// diplomacyExtras are the header and the bars with their texts.
func (a *App) diplomacyExtras() []settingsControl {
	f := a.flow
	bars := diplomacyBars
	at := diplomacyHeaderAt(bars)
	out := []settingsControl{{kind: settingsCaption, gold: true, label: f.diplomacyHeader(),
		rect: image.Rect(at.X, at.Y, diplomacyBarRect(bars, 0).Max.X, diplomacyBarRect(bars, 0).Min.Y)}}
	for i := range bars {
		out = append(out, settingsControl{kind: settingsBar, rect: f.diplomacyRowRect(i), label: f.diplomacyLabel(f.diplomacy.first + i),
			labelAt: image.Pt(f.diplomacyLabelShift(), 0)})
	}
	return out
}
