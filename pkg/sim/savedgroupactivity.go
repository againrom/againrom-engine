package sim

import "encoding/binary"

// groupActivityRule names the source of a saved Group's activity.
type groupActivityRule uint8

const (
	// activityByCovers: the first game's members near a player's units.
	activityByCovers groupActivityRule = iota
	// activityByMask: the second game's script activity mask.
	activityByMask
)

func (w *World) groupAwake(g *SavedGroup) bool {
	return g.AI[0x45] != 0 || w.safeMode
}

// groupActivities are the rules' bodies: recount counts the activity at the
// head of the group turn, before the script, and renew writes the Groups'
// bytes before the engagement pass. The first game writes them once, at the
// head, so what a script moves wakes nobody in its own pass (AI-654).
var groupActivities = [...]struct{ recount, renew func(w *World) }{
	activityByCovers: {recount: (*World).refreshSavedGroupActivity, renew: func(*World) {}},
	activityByMask: {recount: (*World).recountROM2Activity,
		renew: func(w *World) { w.refreshROM2SavedGroupActivity(w.rom2ActivityMask()) }},
}

// AI-ACTIVITY-324: the nonzero dispatch gate is a rebuilt member count.
// On-map actors with zero control supply the spatial sources. The walk reads
// no health: a body counts until its teardown (AI-653, AI-719).
func (w *World) refreshSavedGroupActivity() {
	covered := w.activityCovers(func(e *Entity) bool {
		return w.playerControlledUnit(*e) && !terminalRegistryActor(e) && !e.OffMap
	}, 5)
	for gi := range w.savedGroups.Groups {
		g := &w.savedGroups.Groups[gi]
		// Explicit native command groups keep their existing command lifetime.
		// This refresh repairs retained original groups.
		if g.Authored {
			continue
		}
		forced := binary.LittleEndian.Uint32(g.AI[0x48:]) != 0
		var count uint8
		represented := false
		for _, member := range g.Members {
			if !member.Bound {
				continue
			}
			i := indexOfEntity(w.entities, member.Entity)
			if i < 0 {
				continue
			}
			e := w.entities[i]
			if w.playerControlledUnit(e) || terminalRegistryActor(&e) || e.OffMap {
				continue
			}
			represented = true
			if forced || covered.holds(&e) {
				count++
			}
		}
		if represented {
			setGroupWords(w, g, nil, rowGate, groupValues{active: count})
		}
	}
}

// activityCovers marks the eight-cell blocks round each actor that covers:
// two blocks either way, within the squared block distance reach. The first
// game's 5 leaves out the four corners the second game's 8 takes in.
func (w *World) activityCovers(covers func(*Entity) bool, reach int) *activityBlocks {
	var covered activityBlocks
	for i := range w.entities {
		e := &w.entities[i]
		if !covers(e) {
			continue
		}
		for dx := -2; dx <= 2; dx++ {
			for dy := -2; dy <= 2; dy++ {
				x, y := int(e.X)>>3+dx, int(e.Y)>>3+dy
				if dx*dx+dy*dy <= reach && x >= 0 && x < 32 && y >= 0 && y < 32 {
					covered[x][y] = true
				}
			}
		}
	}
	return &covered
}

// activityBlocks is the map in eight-cell blocks.
type activityBlocks [32][32]bool

func (b *activityBlocks) holds(e *Entity) bool {
	x, y := int(e.X)>>3, int(e.Y)>>3
	return x >= 0 && x < 32 && y >= 0 && y < 32 && b[x][y]
}
