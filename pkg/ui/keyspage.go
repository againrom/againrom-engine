package ui

import (
	"errors"
	"fmt"
	"image"
	"slices"
	"strings"

	"againrom/pkg/render/text"
)

// keysDialog is the Keys page's frame (DIV-4939).
var keysDialog = newDialogGeometry(520, 400)

const keysListRows = 12

// keyWaitMark is a waiting row's key column.
const keyWaitMark = "..."

func keysListBox(f *text.Font) listBox {
	return newListBox(keysDialog.Rect(32, 48, keysDialog.W()-56, 48), keysListRows, f)
}

// keysPage is the Keys page: the list of the game's mission actions with
// their keys, Defaults and Return; the page's message wraps under the list.
func keysPage(f *flow) settingsPage {
	g := keysDialog
	top := keysListBox(f.menuFont).Rect.Max.Y + 6
	return settingsPage{dialog: g, titleSpan: g.W(), title: f.menuWord("keys.title"),
		control: (*App).keysControl, notice: image.Rect(g.Min.X+32, top, g.Max.X-32, top+40)}
}

func (f *flow) keysPageRows() []gameMenuRow {
	g := keysDialog
	w, y := g.W(), g.Dy()-60
	return []gameMenuRow{
		{Action: gameMenuKeyList, Enabled: true, Literal: true},
		{bounds: g.Rect(w/7, y, 3*w/7, y+24), Label: f.menuWord("keys.defaults"), Fallback: 'D', Action: gameMenuKeyDefaults, Enabled: true},
		{bounds: g.Rect(4*w/7, y, 6*w/7, y+24), Label: f.menuWord("keys.return"), Fallback: 'R', Action: gameMenuPageReturn, Enabled: true},
	}
}

// keysControl makes the list's row the actions with their keys.
func (a *App) keysControl(row gameMenuRow, c *settingsControl) {
	if row.Action == gameMenuKeyList {
		box := keysListBox(a.flow.menuFont)
		c.kind, c.rect, c.list, c.box = settingsList, box.Rect, a.keysList(), box
		c.text, c.picked = a.keyRowText, a.startKeyCapture
	}
}

// keysList is the page's list model, one row per listed action.
func (a *App) keysList() *Picker {
	slots := listedMissionKeys(a.missionKeys)
	var pages []PickerRow
	for _, s := range a.flow.modUI.screens {
		if s.Entry != nil && s.Entry.Key {
			pages = append(pages, PickerRow{Text: s.pageKey()})
		}
	}
	if a.player.list == nil || a.player.list.Len() != len(slots)+len(pages) {
		rows := make([]PickerRow, len(slots))
		for i, s := range slots {
			rows[i] = PickerRow{Text: s.name()}
		}
		a.player.list = NewPicker(append(rows, pages...)).SetWindow(keysListRows)
	}
	return a.player.list
}

// keyRowText is an action's caption with its keys at the row's right end.
func (a *App) keyRowText(row, width int) string {
	f := a.flow
	slots := listedMissionKeys(a.missionKeys)
	if row >= len(slots) && row < a.keysList().Len() {
		name := a.player.list.Rows()[row].Text
		for _, s := range f.modUI.screens {
			if s.Entry == nil || !s.Entry.Key || s.pageKey() != name {
				continue
			}
			caption := f.menuWord("keys.none")
			if a.player.capture == name {
				caption = keyWaitMark
			} else if c, ok := a.player.keys[name]; ok && !c.None {
				caption = c.caption()
			}
			return rowEnds(f.menuFont, f.menuText(s.Mod+"  "+s.MenuLabel), caption, width)
		}
	}
	if row < 0 || row >= len(slots) {
		return ""
	}
	s := slots[row]
	keys := f.menuWord("keys.none")
	if a.player.capture == s.name() {
		// The prompt stands under the list; the row keeps room for its name.
		keys = keyWaitMark
	} else if k := a.missionKeyCaptions(s); k != "" {
		keys = k
	}
	return rowEnds(f.menuFont, keyActionCaption(f, s), keys, width)
}

// rowEnds is a list row with left at its left end, cut to fit, and right at
// its right end.
func rowEnds(font *text.Font, left, right string, width int) string {
	if font == nil {
		return left + "  " + right
	}
	gap := max(font.Advance(" "), 1)
	left = menuFit(font).Fit(left, width-font.Advance(right)-2*gap)
	pad := max((width-font.Advance(left)-font.Advance(right))/gap, 1)
	return left + strings.Repeat(" ", pad) + right
}

func keyActionCaption(f *flow, s missionKeySlot) string {
	w := f.menuWord("keys.action." + missionKeyActionNames[s.action])
	switch s.action {
	case missionKeyShortcut, missionKeyBindSpell, missionKeyBindItem:
		return fmt.Sprintf(w, s.arg+1)
	case missionKeyGroup:
		return fmt.Sprintf(w, s.arg)
	}
	return w
}

// missionKeyCaptions are slot's keys on this map: its rows without a held
// modifier, or every row when each holds one.
func (a *App) missionKeyCaptions(s missionKeySlot) string {
	var plain, all []string
	for _, b := range missionKeyRows(a.missionKeys, a.player.keys) {
		if b.fixed && !b.listed || b.slot() != s || !b.appliesToMap(a.missionKeys, a.activeQuestCard()) {
			continue
		}
		c := rowChord(b).caption()
		if !strings.Contains(c, "+") && !slices.Contains(plain, c) {
			plain = append(plain, c)
		}
		if !slices.Contains(all, c) {
			all = append(all, c)
		}
	}
	if len(plain) == 0 {
		plain = all
	}
	return strings.Join(plain, ", ")
}

// startKeyCapture waits for the selected action's new key.
func (a *App) startKeyCapture() {
	list := a.keysList()
	if i := list.Selection(); i >= 0 && i < list.Len() {
		a.player.capture = list.Rows()[i].Text
		a.flow.sayInstall(a.flow.menuWord("keys.press"))
	}
}

// stepKeyCapture gives the waiting action the next key: Escape or a click
// cancels, a lone modifier waits for its key, a reserved key is refused.
func (a *App) stepKeyCapture(in appInput) {
	p := &a.player
	if in.Escape || in.PrimaryPressed || in.Unfocused {
		p.capture = ""
		a.flow.clearMessage()
		return
	}
	for _, key := range in.Keys {
		if loneModifier(key) {
			continue
		}
		err := a.bindMissionKey(p.capture, MissionKeyChord{Key: key, Ctrl: in.Viewer.Ctrl, Shift: in.Viewer.Shift, Alt: in.Viewer.Alt})
		if errors.Is(err, errMissionKeyFixed) {
			a.flow.sayInstall(a.flow.menuWord("keys.reserved"))
			return
		}
		a.flow.clearMessage()
		if err != nil {
			a.flow.sayInstallThenEngine(a.flow.menuWord("keys.not_saved"), err.Error())
		}
		p.capture = ""
		return
	}
}

func (a *App) restoreKeysPage() {
	a.player.capture = ""
	if err := a.restoreMissionKeys(); err != nil {
		a.flow.sayInstallThenEngine(a.flow.menuWord("keys.not_saved"), err.Error())
	}
}
