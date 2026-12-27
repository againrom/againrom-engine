package ui

import (
	"fmt"
	"strconv"

	"againrom/pkg/render/terrain"
)

// The slider adds player pause before the nine shipped positive speeds.
const gameSpeedLevels = 9

// gameOptionsDraft is the Game Options dialog's local copy of every value it
// edits (MENU-073, MENU-074). A click changes the draft only. OK writes the
// draft; Cancel, Escape and any other way off the page drop it, and nothing
// outside the dialog is restored because nothing outside was changed.
type gameOptionsDraft struct {
	autosave      TimedAutosaveSettings
	autosaveStart TimedAutosaveSettings
	values        GameOptionValues
	tips          bool
	tipsStart     bool
	speed         int
	speedStart    int
	speedChanged  bool
	delay         int
	delayStart    int
}

func (f *flow) newGameOptionsDraft() *gameOptionsDraft {
	d := &gameOptionsDraft{values: f.readGameOptions()}
	if f.gameOptions.Autosave.Read != nil {
		d.autosave = f.gameOptions.Autosave.Read()
	}
	d.autosaveStart = d.autosave
	if f.menuTips != nil {
		d.tips = f.menuTips()
	}
	d.tipsStart = d.tips
	d.speed = min(max(f.menuSpeedRung()-terrain.CadenceShippedLo+1, 1), gameSpeedLevels)
	if f.menuBack == ScreenMap && f.stopped {
		d.speed = 0
	}
	d.speedStart = d.speed
	d.delay = DefaultTooltipDelay
	if f.tooltip != nil {
		d.delay = f.tooltip.delay
	}
	d.delayStart = d.delay
	return d
}

// optionValues is what the page shows: the draft while the page is open, the
// stored state otherwise.
func (f *flow) optionValues() GameOptionValues {
	if f.gameOptions.draft != nil {
		return f.gameOptions.draft.values
	}
	return f.readGameOptions()
}

// cycleDraftOption advances one checkbox or radio group of the local copy.
func (f *flow) cycleDraftOption(o GameOption) {
	d := f.gameOptions.draft
	if d == nil || o >= gameOptionCount {
		return
	}
	d.values[o] = o.nextOffer(f.gameOptions.Column, d.values[o])
}

func (f *flow) setDraftOption(o GameOption, value int) {
	if d := f.gameOptions.draft; d != nil && o.Offered(f.gameOptions.Column, value) {
		d.values[o] = value
	}
}

func (f *flow) setDraftSpeed(level int) {
	if d := f.gameOptions.draft; d != nil {
		d.speed = min(max(level, 0), gameSpeedLevels)
		if d.speed == 0 && (f.menuBack != ScreenMap || !f.viewer.mapHold().pause) {
			d.speed = 1
		}
		d.speedChanged = true
	}
}

func (f *flow) cycleDraftTooltipDelay() {
	if d := f.gameOptions.draft; d != nil && f.tooltip != nil {
		d.delay = nextTooltipDelay(d.delay)
	}
}

func (f *flow) toggleDraftTips() {
	if d := f.gameOptions.draft; d != nil && f.menuTips != nil && f.setMenuTips != nil {
		d.tips = !d.tips
	}
}

// setMenuSpeedRung applies one absolute speed rung: it is remembered as the
// preference and, over a map, becomes the running cadence.
func (f *flow) setMenuSpeedRung(rung int) {
	rung = terrain.ClampCadenceRung(rung)
	f.rememberCadenceRung(rung)
	if f.menuBack == ScreenMap {
		reset := f.unpaced
		f.rung, f.unpaced, f.stopped = rung, false, false
		f.syncCadence(reset)
	}
}

// commitGameOptions is the OK arm (MENU-074). It writes the speed, Tips and the
// Day/Night flag, then the four graphics flags with Animation 0 forcing
// Lighting 0, then the party flags, then sends the formation, retreat and
// autohealing commands on every OK, changed or not, then the loot-dot flag and
// the automatic-casting level: the option table's commit order. It reports
// the first failed write and carries on with the rest.
func (f *flow) commitGameOptions() error {
	d := f.gameOptions.draft
	if d == nil {
		return nil
	}
	var first error
	if d.autosave != d.autosaveStart && f.gameOptions.Autosave.Write != nil {
		if err := f.gameOptions.Autosave.Write(d.autosave); err != nil {
			return err
		}
		d.autosaveStart = d.autosave
	}
	note := func(err error) {
		if err != nil && first == nil {
			first = err
		}
	}
	if f.menuTips != nil && f.setMenuTips != nil && d.tips != d.tipsStart {
		f.setMenuTips(d.tips)
	}
	v := d.values.Constrained()
	order := gameOptionsBy(func(d gameOptionDefinition) int { return d.commit })
	offered := order[:0]
	for _, o := range order {
		if v[o] >= 0 && len(o.Offers(f.gameOptions.Column)) != 0 {
			offered = append(offered, o)
		}
	}
	if f.gameOptions.WriteDraft != nil {
		note(f.gameOptions.WriteDraft(f.gameOptionsOnMap(), offered, v))
	} else if f.gameOptions.Write != nil {
		for _, o := range offered {
			note(f.gameOptions.Write(f.gameOptionsOnMap(), o, v[o]))
		}
	}
	if f.tooltip != nil && d.delay != d.delayStart {
		note(f.setTooltipDelay(d.delay))
	}
	if first == nil && d.speedChanged {
		if d.speed == 0 && f.menuBack == ScreenMap {
			f.stopped = true
			f.syncCadence(false)
		} else {
			f.setMenuSpeedRung(terrain.CadenceShippedLo + d.speed - 1)
		}
	}
	return first
}

// gameOptionsPageRows lists the page's controls in focus order. The speed
// slider is two rows that share one rectangle.
func (f *flow) gameOptionsPageRows() []gameMenuRow {
	d := f.gameOptions.draft
	if d == nil {
		d = f.newGameOptionsDraft()
	}
	w := f.gameOptions.Words
	speed := w.Speed
	if speed == "" {
		speed = "Game Speed"
	}
	g := gameOptionsDialog
	width := g.Body().Dx()
	track := g.Rect(24, 76, 216, 100)
	rows := []gameMenuRow{
		{bounds: gameOptionSpeedLabel(), Label: speed + ": " + strconv.Itoa(d.speed), Literal: true, Status: true},
		{bounds: track, Label: f.menuWord("speed.slower"), Fallback: 'S', Action: gameMenuSpeedDown, Enabled: d.speed > 0},
		{bounds: track, Label: f.menuWord("speed.faster"), Fallback: 'F', Action: gameMenuSpeedUp, Enabled: d.speed < gameSpeedLevels},
	}
	if d.speed == 0 {
		rows[0].Label = speed + ": " + f.pauseLabel()
	}
	enabled := f.gameOptions.Write != nil
	option := func(o GameOption) gameMenuRow {
		state := "OFF"
		if d.values[o] != 0 {
			state = "ON"
		}
		if o.Choices() > 2 && d.values[o] >= 0 && d.values[o] < o.Choices() {
			state = w.Choices[o][d.values[o]]
		}
		if gameOptionTable[o].unknown && d.values[o] < 0 {
			state = "--"
		}
		return gameMenuRow{bounds: gameOptionTable[o].rect.Add(g.Min), Label: w.Labels[o] + ": " + state, Literal: true, Enabled: enabled, Action: optionAction(o)}
	}
	// The engine rows that are not options take their places between the
	// table's focus values.
	delay := f.tooltipDelayRow()
	delay.bounds = g.Rect(24, 228, 234, 248)
	label, unit := f.menuWord("tooltip.delay_options"), f.menuWord("tooltip.unit")
	delay.Label = label + strconv.Itoa(d.delay) + unit
	tips := gameMenuRow{bounds: g.Rect(240, 104, 456, 128), Label: w.Tips + ": " + onOff(d.tips), Literal: true, Action: gameMenuToggleTips,
		Enabled: f.menuTips != nil && f.setMenuTips != nil}
	extra := []struct {
		focus int
		rows  []gameMenuRow
	}{{55, []gameMenuRow{delay}}, {75, []gameMenuRow{tips}}}
	if f.gameOptions.Autosave.Read != nil {
		toggle, interval := f.timedAutosaveLabels(d)
		extra = append(extra, struct {
			focus int
			rows  []gameMenuRow
		}{125, []gameMenuRow{
			{bounds: g.Rect(24, 340, 234, 364), Label: toggle + ": " + onOff(d.autosave.Enabled), Literal: true, Action: gameMenuTimedAutosave, Enabled: f.gameOptions.Autosave.Write != nil},
			{bounds: g.Rect(24, 364, 234, 388), Label: interval, Literal: true, Action: gameMenuAutosaveMinutes, Enabled: f.gameOptions.Autosave.Write != nil}}})
	}
	for _, o := range gameOptionsBy(func(d gameOptionDefinition) int { return d.focus }) {
		for len(extra) != 0 && extra[0].focus < gameOptionTable[o].focus {
			rows, extra = append(rows, extra[0].rows...), extra[1:]
		}
		if len(o.Offers(f.gameOptions.Column)) != 0 {
			rows = append(rows, option(o))
		}
	}
	for _, e := range extra {
		rows = append(rows, e.rows...)
	}
	if f.modUI.dynamic != nil {
		if idx := f.placeEntries("settings"); len(idx) > 0 {
			rows = append(rows, gameMenuRow{bounds: g.Rect(width/2-70, 412, width/2+70, 436), Label: f.menuWord("menu.mods"), Literal: true, Action: gameMenuModScreen, Enabled: true, Mod: f.groupIndex(idx) + 1, Place: "settings"})
		}
	}
	ok, cancel := w.OK, w.Cancel
	if ok == "" {
		ok = "OK"
	}
	if cancel == "" {
		cancel = "Cancel"
	}
	return append(rows,
		gameMenuRow{bounds: g.Rect(width/7, 436, 3*width/7, 460), Label: ok, Fallback: 'O', Action: gameMenuPageReturn, Enabled: true},
		gameMenuRow{bounds: g.Rect(4*width/7, 436, 6*width/7, 460), Label: cancel, Fallback: 'C', Action: gameMenuOptionsCancel, Enabled: true})
}

func onOff(on bool) string {
	if on {
		return "ON"
	}
	return "OFF"
}

// gameOptionsFailure is the line a failed OK reports.
func (f *flow) gameOptionsFailure(err error) string {
	return fmt.Sprintf(f.word("options.not_saved"), err)
}
