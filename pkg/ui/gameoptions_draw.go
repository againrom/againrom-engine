package ui

import "image"

// gameOptionSpeedLabel is the slider's caption rectangle.
func gameOptionSpeedLabel() image.Rectangle { return gameOptionsDialog.Rect(24, 48, 216, 72) }

func optionRadioRows(r image.Rectangle) image.Rectangle {
	return image.Rect(r.Min.X, r.Max.Y-3*24, r.Max.X, r.Max.Y)
}

// isGameOptionButton reports the push buttons among the page's rows.
func isGameOptionButton(a gameMenuAction) bool {
	if o, ok := actionOption(a); ok {
		return o.stepping()
	}
	return a == gameMenuTooltipDelay || a == gameMenuAutosaveMinutes || a == gameMenuPageReturn || a == gameMenuOptionsCancel
}

// isGameOptionCheck reports whether a Game Options row is a checkbox.
func isGameOptionCheck(a gameMenuAction) bool {
	if a == gameMenuToggleTips || a == gameMenuTimedAutosave {
		return true
	}
	o, ok := actionOption(a)
	return ok && o.Choices() == 2
}

func isRadioAction(a gameMenuAction) bool {
	o, ok := actionOption(a)
	return ok && o.Choices() == 3 && !o.stepping()
}

// actionOption is the option a page action names.
func actionOption(a gameMenuAction) (GameOption, bool) {
	if a < gameMenuDayNight || a >= gameMenuDayNight+gameMenuAction(gameOptionCount) {
		return 0, false
	}
	return GameOption(a - gameMenuDayNight), true
}

func gameOptionsPage(f *flow) settingsPage {
	if f.gameOptions.Read == nil {
		return settingsPage{}
	}
	g := gameOptionsDialog
	return settingsPage{dialog: g, titleSpan: g.Body().Dx(), title: f.gameOptions.Words.Title,
		control: (*App).gameOptionsControl, enterOK: true}
}

// gameOptionsControl is a Game Options row's control. The speed slider is
// two rows over one rectangle (MENU-118); the second draws nothing.
func (a *App) gameOptionsControl(row gameMenuRow, c *settingsControl) {
	f, r := a.flow, c.rect
	if row.Status {
		*c = settingsControl{kind: settingsCaption, rect: r, label: row.Label}
		return
	}
	d, w := f.gameOptions.draft, f.gameOptions.Words
	if o, ok := actionOption(row.Action); ok {
		c.hint = w.Hints[o]
	}
	rebuild := func() { f.rebuildGameMenu(gameMenuGameOptionsPage, f.menuList.Selection()) }
	c.kind = settingsHidden
	switch {
	case r.Empty():
	case row.Action == gameMenuSpeedDown || row.Action == gameMenuSpeedUp:
		s := hSlider{Rect: r, Pos: d.speed, Max: gameSpeedLevels}
		c.adjust = func(delta int) { f.setDraftSpeed(d.speed + delta*s.step()); rebuild() }
		if row.Action == gameMenuSpeedDown {
			c.hint = w.SpeedHint
			c.kind, c.label, c.disabled, c.slider = settingsSlider, "", false, s
			c.set = func(pos int) int { f.setDraftSpeed(pos); rebuild(); return d.speed }
		}
	case isRadioAction(row.Action):
		o := GameOption(row.Action - gameMenuDayNight)
		c.kind, c.label = settingsRadio, w.Labels[o]
		c.group = choiceGroup{Kind: choiceRadio, Rect: optionRadioRows(r), Labels: w.Choices[o][:3],
			Selected: f.optionValues()[o], Off: f.gameOptions.Radios[0], On: f.gameOptions.Radios[1]}
		c.hintRect = c.group.Rect
		c.set = func(n int) int { f.setDraftOption(o, n); rebuild(); return n }
	case row.Action == gameMenuModScreen || isGameOptionButton(row.Action):
		c.kind = settingsPush
		if row.Action == gameMenuAutosaveMinutes {
			minutes := func(delta int) {
				d.autosave.Minutes = min(max(d.autosave.Minutes+delta, 1), MaxAutosaveMinutes)
				rebuild()
			}
			c.adjust = minutes
			c.activate = func(p image.Point) {
				// The button's left half lowers the minutes, the right half raises them.
				if p.X < r.Min.X+r.Dx()/2 {
					minutes(-1)
				} else {
					minutes(1)
				}
			}
		}
	default:
		c.kind = settingsCheck
		switch row.Action {
		case gameMenuToggleTips:
			c.label, c.on, c.hint = w.Tips, d.tips, w.TipsHint
		case gameMenuTimedAutosave:
			c.label, _ = f.timedAutosaveLabels(d)
			c.on = d.autosave.Enabled
		default:
			o := GameOption(row.Action - gameMenuDayNight)
			c.label, c.on = w.Labels[o], f.optionValues()[o] != 0
		}
	}
}
