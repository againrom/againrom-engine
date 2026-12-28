package ui

import (
	"strconv"

	"againrom/pkg/render/text"
)

func (a *App) SetTooltipDelayPreference(ms int, persist func(int) error) {
	a.tooltip.setDelay(ms)
	a.flow.tooltip = &a.tooltip
	a.flow.persistTooltipDelay = persist
	if a.flow.viewer != nil {
		a.flow.viewer.tooltip = &a.tooltip
	}
}

func (a *App) TooltipDelay() int { return a.tooltip.delay }

// SetTooltipFont gives every hover surface the character card's installed font.
func (a *App) SetTooltipFont(font *text.Font) { a.tooltip.baseFont = font }

func (f *flow) tooltipDelayRow() gameMenuRow {
	ms := DefaultTooltipDelay
	if f.tooltip != nil {
		ms = f.tooltip.delay
	}
	label, unit := f.menuWord("tooltip.delay"), f.menuWord("tooltip.unit")
	return gameMenuRow{Label: label + strconv.Itoa(ms) + unit, Fallback: 'D',
		Action: gameMenuTooltipDelay, Enabled: f.tooltip != nil}
}

// nextTooltipDelay is the choice after ms on the row that cycles the delay.
func nextTooltipDelay(ms int) int { return (ms + 100) % 600 }

func (f *flow) cycleTooltipDelay() error {
	if f.tooltip == nil {
		return nil
	}
	return f.setTooltipDelay(nextTooltipDelay(f.tooltip.delay))
}

// setTooltipDelay takes and stores the player's delay.
func (f *flow) setTooltipDelay(ms int) error {
	var err error
	if f.persistTooltipDelay != nil {
		err = f.persistTooltipDelay(ms)
	}
	if err == nil || f.gameOptions.draft == nil {
		f.tooltip.setDelay(ms)
	}
	return err
}
