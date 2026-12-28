package game

import (
	"fmt"

	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// PendingGameOption is an additive AGS field. Old saves carry none. Only the
// option rows with a queued Player parameter are kept (formation, retreat,
// global healing and the automatic-casting level); display flags ride View.
type PendingGameOption struct {
	Option ui.GameOption
	Value  int
}

// eachQueuedParameter is the one scan of a command queue for a player's
// Player-parameter commands, in queue order.
func eachQueuedParameter(commands []sim.Command, player uint32, visit func(parameter sim.PlayerParameter, value int32)) {
	for _, c := range commands {
		if c.Kind == sim.KindPlayerParameter && c.Player == player {
			visit(sim.PlayerParameter(c.X), c.Y)
		}
	}
}

// queuedParameter is the value the latest waiting command of the local player
// sets the parameter to; queued is false when none waits.
func (mw *mapWorld) queuedParameter(parameter sim.PlayerParameter) (value int32, queued bool) {
	eachQueuedParameter(mw.ordersNotCarried(), mw.localSlot, func(p sim.PlayerParameter, y int32) {
		if p == parameter {
			value, queued = y, true
		}
	})
	return value, queued
}

func pendingGameOptions(commands []sim.Command, player uint32) []PendingGameOption {
	var out []PendingGameOption
	eachQueuedParameter(commands, player, func(p sim.PlayerParameter, y int32) {
		for o, r := range gameOptionRows {
			if r.queue == nil || p != r.queue.parameter {
				continue
			}
			if v, ok := r.queue.value(y); ok {
				out = append(out, PendingGameOption{ui.GameOption(o), v})
			}
		}
	})
	return out
}

func validatePendingGameOptions(orders []PendingGameOption) error {
	if len(orders) > 4096 {
		return fmt.Errorf("pending game options exceed 4096 commands")
	}
	for _, order := range orders {
		if int(order.Option) >= len(gameOptionRows) || gameOptionRows[order.Option].queue == nil || order.Value < 0 || order.Value >= order.Option.Choices() {
			return fmt.Errorf("invalid pending game option %d value %d", order.Option, order.Value)
		}
	}
	return nil
}
