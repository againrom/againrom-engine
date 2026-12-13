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

// diplomacyDialog is the window's frame.
var diplomacyDialog = newDialogGeometry(584, 360)

// diplomacyBars is how many player bars the window shows.
const diplomacyBars = 7

const (
	diplomacyHeaderTop = 46
	diplomacyBarTop    = 66
	diplomacyBarPitch  = 30
	diplomacyBarH      = 28
	diplomacyBarLeft   = 28
	diplomacyButtonTop = 292
	diplomacyCheck     = 24
)

// firstGameDiplomacyColumns are the first game's columns, its header's
// enemy, alliance and silent.
var firstGameDiplomacyColumns = []DiplomacyColumn{DiplomacyEnemy, DiplomacyAlliance, DiplomacySilent}

func (p GameMenuProfile) diplomacyColumns() []DiplomacyColumn {
	if p.DiplomacyColumns == nil {
		return firstGameDiplomacyColumns
	}
	return p.DiplomacyColumns
}

func diplomacyPage() settingsPage {
	g := diplomacyDialog
	return settingsPage{dialog: g, titleSpan: g.Body().Dx(),
		title:   func(f *flow) string { return cmp.Or(f.words.DiplomacyTitle, AuthoredWords().DiplomacyTitle) },
		control: (*App).diplomacyControl, extras: (*App).diplomacyExtras}
}

// diplomacyRows are a checkbox row per shown player and column, then OK and
// Cancel.
func (f *flow) diplomacyRows() []gameMenuRow {
	n := len(f.pages.menu.diplomacyColumns())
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
	columns := f.pages.menu.diplomacyColumns()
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
// stand in the menu's context.
func (f *flow) keepDiplomacy() {
	if f.menuContext.Diplomacy == nil || slices.Equal(f.diplomacy.relations, f.menuContext.Relations) {
		return
	}
	kept := slices.Clone(f.diplomacy.relations)
	f.menuContext.Diplomacy(slices.Clone(kept))
	f.menuContext.Relations = kept
}

func (f *flow) diplomacyHeader() string {
	return cmp.Or(f.words.DiplomacyHeader, AuthoredWords().DiplomacyHeader)
}

// diplomacyAdvance is s's drawn width.
func (f *flow) diplomacyAdvance(s string) int {
	if f.menuFont == nil {
		return len(s) * pickerAdvance
	}
	return f.menuFont.Advance(s)
}

func diplomacyBarRect(i int) image.Rectangle {
	g := diplomacyDialog
	y := diplomacyBarTop + i*diplomacyBarPitch
	return g.Rect(diplomacyBarLeft, y, g.Body().Dx()-diplomacyBarLeft, y+diplomacyBarH)
}

func diplomacyHeaderAt() image.Point {
	return diplomacyDialog.Min.Add(image.Pt(diplomacyBarLeft+settingsBarInset, diplomacyHeaderTop))
}

// diplomacyColumnCentres are the x centres of the header's words after the
// first; a header with another word count spreads n columns over the bar's
// right part instead.
func (f *flow) diplomacyColumnCentres(n int) []int {
	header, x0 := f.diplomacyHeader(), diplomacyHeaderAt().X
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
	bar := diplomacyBarRect(0)
	left, step := bar.Min.X+bar.Dx()/3, bar.Dx()*2/3/max(n, 1)
	centres = centres[:0]
	for c := range n {
		centres = append(centres, left+step*c+step/2)
	}
	return centres
}

func diplomacyButtonRect(action gameMenuAction) image.Rectangle {
	g := diplomacyDialog
	mid := g.Body().Dx() / 2
	if action == gameMenuOptionsCancel {
		return g.Rect(mid+10, diplomacyButtonTop, mid+150, diplomacyButtonTop+24)
	}
	return g.Rect(mid-150, diplomacyButtonTop, mid-10, diplomacyButtonTop+24)
}

func (a *App) diplomacyControl(row gameMenuRow) settingsControl {
	f := a.flow
	if row.Action != gameMenuDiplomacyMark {
		return settingsControl{kind: settingsPush, rect: diplomacyButtonRect(row.Action), label: row.Label, disabled: !row.Enabled}
	}
	n := len(f.pages.menu.diplomacyColumns())
	i, c, _ := f.diplomacyMark(row.Mark)
	x := f.diplomacyColumnCentres(n)[row.Mark%n] - diplomacyCheck/2
	y := diplomacyBarRect(i).Min.Y + (diplomacyBarH-diplomacyCheck)/2
	on := i < len(f.diplomacy.relations) && f.diplomacy.relations[i].Marks[c]
	return settingsControl{kind: settingsCheck, rect: image.Rect(x, y, x+diplomacyCheck, y+diplomacyCheck), on: on, disabled: !row.Enabled}
}

// diplomacyExtras are the header and the seven bars with the shown players'
// names.
func (a *App) diplomacyExtras() []settingsControl {
	f := a.flow
	at := diplomacyHeaderAt()
	out := []settingsControl{{kind: settingsCaption, gold: true, label: f.diplomacyHeader(),
		rect: image.Rect(at.X, at.Y, diplomacyBarRect(0).Max.X, diplomacyBarRect(0).Min.Y)}}
	for i := range diplomacyBars {
		c := settingsControl{kind: settingsBar, rect: diplomacyBarRect(i)}
		if i < len(f.diplomacy.relations) {
			c.label = f.diplomacy.relations[i].Name
		}
		out = append(out, c)
	}
	return out
}
