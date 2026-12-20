package game

import (
	"fmt"

	"againrom/pkg/ui"
)

const tooltipDelayKey = "TooltipDelay"

var tooltipDelayOption = optionInt{tooltipDelayKey, 0, 500}

func (s OptionsStore) TooltipDelay() (int, error) {
	ms, err := s.readInt(tooltipDelayOption, ui.DefaultTooltipDelay)
	if !ui.ValidTooltipDelay(ms) {
		ms = ui.DefaultTooltipDelay
	}
	return ms, err
}

func (s OptionsStore) SetTooltipDelay(ms int) error {
	if !ui.ValidTooltipDelay(ms) {
		return fmt.Errorf("invalid tooltip delay %d", ms)
	}
	return s.setInts(tooltipDelayOption.at(ms))
}
