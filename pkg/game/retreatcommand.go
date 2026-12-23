package game

import (
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// cycleRetreat advances the process preference Off -> Low -> High -> Off,
// persists the new label and appends opcode 0x46 selector 3 to the live world's
// ordinary pending-command stream. It does not mutate entity thresholds or
// step a stopped world; sim.Step remains the only command executor.
func (p *PersistenceContext) cycleRetreat(mw *mapWorld) {
	if p == nil || mw == nil {
		return
	}
	p.labels.retreat = mw.cycleOption(ui.GameOptionRetreat, p.labels.retreat)
	_ = p.Options.SetWimpyMode(p.labels.retreat)
}

func (mw *mapWorld) enqueueRetreat(mode int) {
	mw.pending = append(mw.pending, sim.SetPlayerParameter(mw.localSlot, sim.PlayerParameterRetreat, int32(mode)))
}
