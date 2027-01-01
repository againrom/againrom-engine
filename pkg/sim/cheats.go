package sim

import (
	"encoding/binary"
	"fmt"

	"againrom/pkg/rules"
)

func (w *World) CheatGod(id EntityID) bool {
	i := indexOfEntity(w.entities, id)
	if i < 0 {
		return false
	}
	n := w.sourceMutationCopy(i)
	e := &n.entities[i]
	if e.ActorLoad.Source.Class != 0 {
		s := e.SourceNow()
		for j := 0; j < 6; j++ {
			binary.LittleEndian.PutUint16(s.Modifier[46+2*j:], 100)
			s.Modifier[58+j] = 100
		}
		if s.Class == 2 {
			if n.sourceDerive == nil {
				return false
			}
			derived, err := n.sourceDerive(s, e.ActorLoad.Accumulator, n.rules)
			if err != nil {
				return false
			}
			n.finishSourceDerive(i, derived)
		} else {
			e.ActorLoad.Source = s
			if !n.deriveSource(i) {
				return false
			}
		}
	} else {
		e.NativeBasis.ModifierPresent, e.NativeBasis.DefencePresent = true, true
		slots := 6
		if e.Humanoid {
			slots = 1
		}
		for j := 0; j < 6; j++ {
			at := 46 + 2*j
			binary.LittleEndian.PutUint16(e.NativeBasis.Modifier[at:], 100)
			e.NativeBasis.ModifierKnown |= uint64(3)<<at | uint64(1)<<(58+j)
			e.NativeBasis.Modifier[58+j] = 100
			if j < slots {
				binary.LittleEndian.PutUint16(e.NativeBasis.Defence[4+2*j:], 100)
				e.NativeBasis.Defence[16+j] = 100
				e.NativeBasis.DefenceKnown |= uint32(3)<<(4+2*j) | uint32(1)<<(16+j)
			}
		}
		if !e.Humanoid {
			e.Protection = [5]int32{100, 100, 100, 100, 100}
			e.Resistance = [5]uint8{100, 100, 100, 100, 100}
		}
	}
	*w = n
	return true
}

// CheatSpell gives a new Spell, also over a known one (MENU-105, R2-ENGINE-300).
func (w *World) CheatSpell(id EntityID, spell uint16) bool {
	i := indexOfEntity(w.entities, id)
	if i < 0 || spell == 0 || spell >= 32 {
		return false
	}
	if _, ok := w.findSpell(uint32(spell)); !ok {
		return false
	}
	storeBookSpell(&w.entities[i], spell, w.spells)
	w.refreshSavedBookRoots(i)
	return knowsSpell(w.entities[i], uint32(spell))
}

func (w *World) CheatKillPlayer(owner uint32) int {
	killed := 0
	for i := range w.entities {
		if w.entities[i].Owner == owner {
			w.cheatKillIndex(i)
			killed++
		}
	}
	return killed
}

// The pending fall marker of a cheat kill, a script health write or
// a zero-health raise shares the always-hits byte with Undying.
const entityCheatKilledBit byte = 0x04

// HealthOnly reports a stored health word awaiting the actor's first fall.
func (e Entity) HealthOnly() bool {
	return e.CheatKilled && !e.Alive() && e.Decay == DecayNone
}

// deferFall marks e for the fall of its next actor pass; a unit that stays
// alive or has fallen already waits for none.
func (e *Entity) deferFall() {
	e.CheatKilled = true
	e.CheatKilled = e.HealthOnly()
}

// endPendingFall takes the pending fall marker off a unit that lives again
// before its fall began, and off one an older save marks so.
func (e *Entity) endPendingFall() {
	if e.CheatKilled && e.Alive() && e.Decay == DecayNone {
		e.CheatKilled = false
	}
}

// cheatKillIndex is the cheat kill's one store-only builder: it stores the
// health word -50 without the immediate fallen, action and defence
// transition, and marks the unit for the actor pass.
func (w *World) cheatKillIndex(i int) {
	w.storeUnitHealthWord(i, -50)
	w.entities[i].deferFall()
}

// cheatPickupEach refuses before any transfer when the hero is absent or the
// holdings would exceed the bounded item and effect values, then hands every
// ground sack, first to last, to take: CheatPickupAll's pickup of one sack by
// the hero (MENU-108). A take that leaves the sack stops the command.
func (w *World) cheatPickupEach(hero EntityID, take func(Sack) error) error {
	if indexOfEntity(w.entities, hero) < 0 {
		return fmt.Errorf("sim: cheat pickup names absent entity %d", hero)
	}
	if !w.cheatHoldingCapacity(nil, nil, true) {
		return fmt.Errorf("sim: cheat pickup holdings exceed bounded item/effect values")
	}
	for len(w.sacks) != 0 {
		sack := publicSack(w.sacks[0])
		if err := take(sack); err != nil {
			return err
		}
		if len(w.sacks) != 0 && w.sacks[0].X == sack.X && w.sacks[0].Y == sack.Y {
			return fmt.Errorf("sim: cheat pickup left the sack at (%d,%d)", sack.X, sack.Y)
		}
	}
	return nil
}

func (w *World) CheatAddGold(owner, count uint32) bool {
	return w.creditMoney(owner, int64(count))
}

func (w *World) creditMoney(owner uint32, count int64) bool {
	if owner >= w.players() {
		return false
	}
	w.purses[owner] += count
	return true
}

func (w *World) CheatAddItem(hero EntityID, stack ItemStack) bool {
	i := indexOfEntity(w.entities, hero)
	return i >= 0 && w.giveCarried(i, stack)
}

// packTakes reports that the pack of entity i takes new stacks.
func (w *World) packTakes(i int, stacks ...ItemStack) bool {
	for _, stack := range stacks {
		if stack.ObjectID != 0 || stack.Code == 0 || stack.Count == 0 || stack.Count > 65535 || len(stack.Effects) > 4096 || stack.ItemInstance.ValidateWeight() != nil {
			return false
		}
	}
	return w.hasActorContainer(i) && w.sourceMutationReady(i) && w.cheatHoldingCapacity(stacks, nil, false)
}

// NewStacks are count units of item as they enter a pack: one stack, or a
// stack each when the game does not join two such things.
func NewStacks(item ItemInstance, count uint32, game rules.SpellGame) []ItemStack {
	if count <= 1 || CanMergeItemValues(item, item, game) {
		return []ItemStack{StackItem(item, count)}
	}
	out := make([]ItemStack, count)
	for i := range out {
		out[i] = StackItem(item, 1)
	}
	return out
}

// giveCarried puts new stacks into the pack of entity i, all or none.
func (w *World) giveCarried(i int, stacks ...ItemStack) bool {
	if !w.packTakes(i, stacks...) {
		return false
	}
	n := w.sourceMutationCopy(i)
	before := n.beginLoadMutation(i)
	for _, stack := range stacks {
		if !n.addCarried(i, stack) {
			return false
		}
	}
	if !n.finishLoadMutation(i, before) || !n.savedMutationValid() {
		return false
	}
	n.publishHumanActorItems(i, false)
	w.keepUnitView(i)
	w.publishHeld(n)
	return true
}

func (w *World) CheatCurse(hero EntityID) bool {
	i := indexOfEntity(w.entities, hero)
	if i < 0 {
		return false
	}
	n := w.sourceMutationCopy(i)
	e := &n.entities[i]
	if e.ActorLoad.Source.Class != 0 {
		s := e.SourceNow()
		s.Experience = 0
		for n, v := range [...]int32{10, 10, 10, 1} {
			s.SetNumber(SourceNumber(n), v)
		}
		if s.Class != 2 || n.sourceDerive == nil {
			return false
		}
		derived, err := n.sourceDerive(s, e.ActorLoad.Accumulator, n.rules)
		if err != nil {
			return false
		}
		n.finishSourceDerive(i, derived)
	} else {
		e.NativeBasis = e.NativeBasis.WithBody(10)
		e.Reaction, e.Mind, e.Spirit = 10, 10, 1
		RefreshBook(n.rules, e, n.spells)
		n.refreshSavedBookRoots(i)
	}
	*w = n
	return true
}

func (w *World) SetSafeMode(enabled bool) { w.safeMode = enabled }

// SetSmoothRegen spreads each health and mana gain over the sub-ticks of its
// window. It is a launch option: not saved, not hashed.
func (w *World) SetSmoothRegen(on bool) { w.smoothRegen = on }

// CheatSummon places the actor on the free cell nearest (x, y).
func (w *World) CheatSummon(template Entity, pack []ItemStack, worn [EquipSlots]ItemInstance, x, y int32) (EntityID, error) {
	if _, ok := w.cellIndex(x, y); !ok {
		return 0, fmt.Errorf("sim: cheat summon anchor is outside map")
	}
	return w.createActor(template, pack, worn, x, y, nearestFreeCell(x, y), false)
}

// ChatSummon is CheatSummon for the summon command: placement at radius 3,
// whose failure creates nothing (R2-ENGINE-301, UNIT-698). positions is what
// the creature wears in the places a mod adds.
func (w *World) ChatSummon(template Entity, pack []ItemStack, worn [EquipSlots]ItemInstance, x, y int32, positions ...Position) (EntityID, error) {
	if _, ok := w.cellIndex(x, y); !ok {
		return 0, fmt.Errorf("sim: cheat summon anchor is outside map")
	}
	id, err := w.createActor(template, pack, worn, x, y, secondPlacement(x, y, 3), true)
	if err == nil {
		w.dressAdded(id, positions)
	}
	return id, err
}

func (w *World) cheatHoldingCapacity(pack []ItemStack, worn *[EquipSlots]ItemInstance, ground bool) bool {
	var values uint64
	add := func(count uint32, effects int) bool {
		width := uint64(effects) + 1
		if uint64(count) > (MaxOriginalHoldingValues-values)/width {
			return false
		}
		values += uint64(count) * width
		return true
	}
	for i, e := range w.entities {
		if !e.livingOrDying() {
			continue
		}
		for _, stack := range w.carried[i] {
			if !add(stack.Count, len(stack.Effects)) {
				return false
			}
		}
		for _, item := range Worn(&w.equipment[i], w.positions[e.ID]...) {
			if !add(1, len(item.Effects)) {
				return false
			}
		}
	}
	for _, stack := range pack {
		if !add(stack.Count, len(stack.Effects)) {
			return false
		}
	}
	if worn != nil {
		for _, item := range Worn(worn) {
			if !add(1, len(item.Effects)) {
				return false
			}
		}
	}
	if ground {
		for _, sack := range w.sacks {
			for _, item := range sack.ItemInstances {
				if !add(1, len(item.Effects)) {
					return false
				}
			}
		}
	}
	return true
}

func (w *World) cheatSummonContainer(owner uint32, x, y int32) uint32 {
	for _, e := range w.entities {
		if e.Owner != owner || e.OffMap || e.X != x || e.Y != y {
			continue
		}
		if g := w.savedGroupFor(e.ID); g != nil {
			if p, found := w.savedPlayerByID(g.ContainerID); found && p.Slot == owner {
				return p.ID
			}
		}
	}
	return w.uniqueSavedPlayerSlot(owner)
}

func (w *World) cheatActorKeyUsed(key uint32) bool {
	for _, e := range w.entities {
		if e.SourceBinding.Identity == key {
			return true
		}
	}
	for _, e := range w.originalDead {
		if e.Source.Identity == key {
			return true
		}
	}
	return false
}
