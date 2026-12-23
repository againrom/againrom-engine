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
}

// diplomacyFrame is the window's frame for a bar count: the first game's seven bars make
// it 360 tall and each bar more adds one pitch.
func diplomacyFrame(bars int) dialogGeometry {
	return newDialogGeometry(584, 360+(bars-diplomacyBaseBars)*diplomacyBarPitch)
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
	diplomacyButtonTop = 292
	diplomacyCheck     = 24
)

// diplomacyColumns are the window's columns in both games. The first game's
// own window has no vision column (AI-1611); a session of both games runs the
// second game's rules (DIV-6712), so it shows that column too.
var diplomacyColumns = []DiplomacyColumn{DiplomacyEnemy, DiplomacyAlliance, DiplomacyVisible, DiplomacySilent}

func diplomacyPage(bars int) settingsPage {
	g := diplomacyFrame(bars)
	return settingsPage{dialog: g, titleSpan: g.Body().Dx(),
		title:   func(f *flow) string { return cmp.Or(f.words.DiplomacyTitle, AuthoredWords().DiplomacyTitle) },
		control: (*App).diplomacyControl, extras: (*App).diplomacyExtras}
}

// diplomacyRows are a checkbox row per shown player and column, then OK and
// Cancel.
func (f *flow) diplomacyRows() []gameMenuRow {
	n := len(diplomacyColumns)
	var rows []gameMenuRow
	for i := range min(len(f.diplomacy.relations), diplomacyBars) {
		for c := range n {
			rows = append(rows, gameMenuRow{Action: gameMenuDiplomacyMark, Literal: true, Mark: i*n + c,
				Enabled: f.menuContext.Diplomacy != nil})
		}
	}
	a := AuthoredWords()
	return append(rows,
		gameMenuRow{Label: cmp.Or(f.words.MenuOK, a.MenuOK), Fallback: 'O', Action: gameMenuPageReturn, Enabled: true},
		gameMenuRow{Label: cmp.Or(f.words.MenuCancel, a.MenuCancel), Fallback: 'C', Action: gameMenuOptionsCancel, Enabled: true})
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

func (f *flow) toggleDiplomacyMark(mark int) {
	if i, c, ok := f.diplomacyMark(mark); ok && f.menuContext.Diplomacy != nil {
		f.diplomacy.relations[i].Marks[c] = !f.diplomacy.relations[i].Marks[c]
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
	visible := f.words.Engine.Text("diplomacy.visible")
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
	bar := diplomacyBarRect(diplomacyBars, 0)
	left, step := bar.Min.X+bar.Dx()/3, bar.Dx()*2/3/max(n, 1)
	centres = centres[:0]
	for c := range n {
		centres = append(centres, left+step*c+step/2)
	}
	return centres
}

func diplomacyButtonRect(bars int, action gameMenuAction) image.Rectangle {
	g := diplomacyFrame(bars)
	mid := g.Body().Dx() / 2
	top := (bars - diplomacyBaseBars) * diplomacyBarPitch
	if action == gameMenuOptionsCancel {
		return g.Rect(mid+10, diplomacyButtonTop+top, mid+150, diplomacyButtonTop+top+24)
	}
	return g.Rect(mid-150, diplomacyButtonTop+top, mid-10, diplomacyButtonTop+top+24)
}

func (a *App) diplomacyControl(row gameMenuRow) settingsControl {
	f := a.flow
	if row.Action != gameMenuDiplomacyMark {
		return settingsControl{kind: settingsPush, rect: diplomacyButtonRect(diplomacyBars, row.Action), label: row.Label, disabled: !row.Enabled}
	}
	n := len(diplomacyColumns)
	i, c, _ := f.diplomacyMark(row.Mark)
	x := f.diplomacyColumnCentres(n)[row.Mark%n] - diplomacyCheck/2
	y := diplomacyBarRect(diplomacyBars, i).Min.Y + (diplomacyBarH-diplomacyCheck)/2
	on := i < len(f.diplomacy.relations) && f.diplomacy.relations[i].Marks[c]
	return settingsControl{kind: settingsCheck, rect: image.Rect(x, y, x+diplomacyCheck, y+diplomacyCheck), on: on, disabled: !row.Enabled}
}

// diplomacyScoreGap is the room between a player's points and the first
// column's checkbox.
const diplomacyScoreGap = 6

// diplomacyLabel is bar i's text. A player's points end before the first
// checkbox whatever the font, and his name is cut to the room they leave. The
// bars after the players hold the teams, which have no checkbox.
func (f *flow) diplomacyLabel(i int) string {
	bar := diplomacyBarRect(diplomacyBars, i)
	left := bar.Min.X + settingsBarInset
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
		out = append(out, settingsControl{kind: settingsBar, rect: diplomacyBarRect(bars, i), label: f.diplomacyLabel(i)})
	}
	return out
}
