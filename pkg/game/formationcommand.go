package game

import (
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// cycleFormation is the ui.MapFormation installed on a live mission viewer. It
// reads the current setting (the canonical byte, or the latest queued command
// when a stopped world keeps ordinary commands pending) only to choose the
// next authored UI setting and appends opcode 0x46 selector 2 to the same
// pending command stream every order uses. It does not mutate the world, mark
// an entity commanded or step a stopped world.
func (mw *mapWorld) cycleFormation() {
	if _, found := mw.world.CommandFormationMode(mw.localSlot); !found {
		return
	}
	mw.cycleOption(ui.GameOptionFormation, mw.formationSetting())
}

// cycleFormation is the key's cycle; the program holds the new setting.
func (p *PersistenceContext) cycleFormation(mw *mapWorld) {
	mw.cycleFormation()
	p.labels.formation = holdSetting(mw.formationSetting())
}

// enqueueFormation orders the setting; the one a LOAD only shows is over.
func (mw *mapWorld) enqueueFormation(value int32) {
	mw.shownFormation = 0
	mw.pending = append(mw.pending, sim.SetPlayerParameter(mw.localSlot, sim.PlayerParameterFormation, value))
	mw.rememberApplicationFormation(value)
}

// cycleOption is the one hotkey cycle of a queued option: the label after
// current, wrapping, applied through the option's row. A current value outside
// the row's labels (a damaged or hand-built cache) counts as the row's
// initial label, so the cycle never selects the last label from malformed
// state.
func (mw *mapWorld) cycleOption(o ui.GameOption, current int) int {
	r := &gameOptionRows[o]
	if current < 0 || current >= o.Choices() {
		current = r.initial("")
	}
	next := (current + 1) % o.Choices()
	r.apply(mw, next)
	return next
}
