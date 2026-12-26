package sim

import "math"

// KindPlayerDropGold is ROM1 player-command opcode 0x23. Player is the
// addressed roster slot, Group carries the full 32-bit gold amount and X and Y
// carry the requested cell. Like KindPlayerParameter it addresses a roster slot
// rather than an entity and is applied before entity lookup.
const KindPlayerDropGold uint8 = 0x23

// playerFirstActor is the index of the addressed roster slot's first unit, or
// -1 when the slot has none or its binding is ambiguous. A fallen or off-map
// unit counts until it is torn down (ITEM-362, R2-ENGINE-4290).
//
// With a saved Player registry the slot must name exactly one Player
// container; the first bound member of that Player's Groups, in the
// maintained container order, is the actor. A slot named by two containers is
// ambiguous and has no first actor. Actors the registry does not bind, and
// worlds without a registry, are walked in the World's order.
// Neither the current selection nor the smallest entity ID takes part.
func (w *World) playerFirstActor(slot uint32) int {
	if slot >= w.players() {
		return -1
	}
	indices, unique := w.playerUnits(slot)
	if !unique || len(indices) == 0 {
		return -1
	}
	return indices[0]
}

func (w *World) playerUnits(slot uint32) ([]int, bool) {
	var indices []int
	seen := map[int]bool{}
	add := func(i int) {
		if i >= 0 && !seen[i] && w.entities[i].Owner == slot && !terminalRegistryActor(&w.entities[i]) {
			indices = append(indices, i)
			seen[i] = true
		}
	}
	unique := true
	if w.savedGroups.PlayersPresent {
		player := w.uniqueSavedPlayerSlot(slot)
		if player == 0 {
			for _, p := range w.savedGroups.Players {
				if p.Slot == slot {
					unique = false
					break
				}
			}
		} else {
			for _, g := range w.savedGroups.Groups {
				if g.ContainerID != player {
					continue
				}
				for _, m := range g.Members {
					if m.Bound {
						add(indexOfEntity(w.entities, m.Entity))
					}
				}
			}
		}
	}
	for i := range w.entities {
		add(i)
	}
	return indices, unique
}

// applyPlayerDropGold debits the addressed player's purse and puts the gold on
// the ground. The request is admitted only for a positive amount the purse
// covers, both read signed (SHOP-250, R2-ENGINE-3573), and a first actor standing on a cell that can hold a Sack; any other
// request changes nothing, so a refusal never costs gold.
//
// The requested cell is used when it is within two cells of the first actor on
// each axis and can hold a Sack; otherwise the first actor's own cell is used.
// A cell that is merely ground-blocked is kept, and no neighbouring cell is
// searched. The gold merges into a Sack already on the cell.
func (w *World) applyPlayerDropGold(player, amount uint32, at CellPoint) {
	if int32(amount) <= 0 {
		return
	}
	i := w.playerFirstActor(player)
	if i < 0 || int64(amount) > w.purses[player] {
		return
	}
	x, y := w.entities[i].X, w.entities[i].Y
	if sackFault(w.bounds, Sack{X: x, Y: y}) != nil {
		return
	}
	dx, dy := at.X-x, at.Y-y
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	if dx <= 2 && dy <= 2 && sackFault(w.bounds, Sack{X: at.X, Y: at.Y}) == nil {
		x, y = at.X, at.Y
	}
	if j := w.savedGroundIndex(x, y); j >= 0 && w.sacks[j].Gold > math.MaxInt64-int64(amount) {
		return
	}
	if w.savedObjects != nil {
		n := w.sourceMutationCopy(i)
		n.purses[player] -= int64(amount)
		if !n.putGroundObjectAt(i, x, y, int64(amount), ItemStack{}) || !n.savedMutationValid() {
			return
		}
		n.keepSack(x, y)
		*w = n
		return
	}
	w.purses[player] -= int64(amount)
	w.pourSack(x, y, int64(amount), nil)
	w.keepSack(x, y)
}
