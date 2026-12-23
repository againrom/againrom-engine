package ui

import (
	"cmp"
	"image/color"
	"slices"
	"strconv"
	"time"

	"againrom/pkg/render/text"
)

// RoundResult is the result window of an arena round that ended: its title and
// the players by place.
type RoundResult struct {
	Title string
	Rows  []RoundResultRow
}

// RoundResultRow is one player's place in a round; Own marks the local one.
type RoundResultRow struct {
	Name, Points string
	Own          bool
}

// roundOverLineLife is how long the line after the closed window stands
// (R2-ENGINE-5761).
const roundOverLineLife = 10 * time.Second

// roundDialog is the result window's frame (R2-ENGINE-5761).
var roundDialog = newDialogGeometry(600, 500)

func roundListBox(f *text.Font) listBox {
	const top, bottom = 48, 76
	rows := max(1, (roundDialog.Dy()-top-bottom)/listRowPitch(f))
	box := newListBox(roundDialog.Rect(32, top, roundDialog.W()-56, top), rows, f)
	box.NoSelect = true
	return box
}

// roundPage is the result window: its title, the list and one button.
func roundPage() settingsPage {
	return settingsPage{dialog: roundDialog, titleSpan: roundDialog.W(), title: func(f *flow) string { return f.round.Title },
		control: (*App).roundControl}
}

func (f *flow) roundPageRows() []gameMenuRow {
	return []gameMenuRow{
		{Label: cmp.Or(f.words.MenuOK, AuthoredWords().MenuOK), Fallback: 'O', Action: gameMenuPageReturn, Enabled: true},
		{Action: gameMenuRoundList, Enabled: true, Literal: true},
	}
}

func (a *App) roundControl(row gameMenuRow) settingsControl {
	g, f := roundDialog, a.flow
	if row.Action != gameMenuRoundList {
		return settingsControl{kind: settingsPush, rect: g.Rect(g.W()/3, g.Dy()-60, 2*g.W()/3, g.Dy()-36), label: row.Label}
	}
	box := roundListBox(f.menuFont)
	return settingsControl{kind: settingsList, rect: box.Rect, literal: true, list: f.roundList, box: box, wheel: settingsPageList,
		text: func(row, width int) string {
			if row < 0 || row >= len(f.round.Rows) {
				return ""
			}
			r := f.round.Rows[row]
			return rowEnds(f.menuFont, strconv.Itoa(row+1)+". "+r.Name, r.Points, width)
		}}
}

// RequestRoundResult has the front end open the result window over the map.
func (v *Viewer) RequestRoundResult(r RoundResult) {
	if v != nil {
		v.roundResult = &r
	}
}

// showRoundResult opens a requested result window; what stands over the map
// closes first (R2-ENGINE-5761).
func (f *flow) showRoundResult() bool {
	v := f.viewer
	if v.roundResult == nil {
		return false
	}
	result := *v.roundResult
	v.roundResult = nil
	f.closeMapPages()
	f.round = result
	rows := make([]PickerRow, len(result.Rows))
	for i, r := range result.Rows {
		rows[i] = PickerRow{Text: r.Name}
		if r.Own {
			rows[i].Ink = color.RGBA{R: 255, G: 255, B: 255, A: 255}
		}
	}
	f.roundList = NewPicker(rows).SetWindow(roundListBox(f.menuFont).Rows)
	f.openGameMenu(ScreenMap)
	f.rebuildGameMenu(gameMenuRoundPage, 0)
	return true
}

// dropRoundPage posts the line that follows the closed window: a round's end
// fells every hero, who then asks for his return.
func (f *flow) dropRoundPage() {
	f.round, f.roundList = RoundResult{}, nil
	if line := f.words.CharacterDead[1]; line != "" && f.viewer != nil {
		f.viewer.PostMessage(line, MessageWhite, roundOverLineLife)
	}
}

// HeadlessRoundResult is the result window now open.
func (a *App) HeadlessRoundResult() (RoundResult, bool) {
	if a == nil || a.flow == nil || a.flow.screen != ScreenGameMenu || a.flow.menuPage != gameMenuRoundPage {
		return RoundResult{}, false
	}
	return RoundResult{Title: a.flow.round.Title, Rows: slices.Clone(a.flow.round.Rows)}, true
}
