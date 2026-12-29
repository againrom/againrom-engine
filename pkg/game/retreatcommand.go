package game

import (
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// cycleRetreat advances the preference Off -> Low -> High -> Off, persists it
// and queues opcode 0x46 selector 3; only sim.Step executes it.
func (p *PersistenceContext) cycleRetreat(mw *mapWorld) {
	if p == nil || mw == nil {
		return
	}
	p.labels.retreat = mw.cycleOption(ui.GameOptionRetreat, p.labels.retreat)
	p.Options.keep(p.Options.fromKey().SetWimpyMode(p.labels.retreat))
}

func (mw *mapWorld) enqueueRetreat(mode int) {
	mw.pending = append(mw.pending, sim.SetPlayerParameter(mw.localSlot, sim.PlayerParameterRetreat, int32(mode)))
}
