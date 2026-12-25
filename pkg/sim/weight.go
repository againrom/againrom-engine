package sim

import (
	"fmt"
	"sort"

	"againrom/pkg/rules"
)

// ItemWeight is the deterministic code-table fallback for native and legacy
// items without an explicit weight. Imported SAV instances own their signed
// Item+0x4a value (ITEM-STACK-003); that value takes precedence even when zero.
// Table resolution stays above pkg/sim's floating-point determinism boundary.
type ItemWeight struct {
	Code   uint16
	Weight int32
	// Constructor is resolved only for worlds containing retained actors.
	// It is a fresh definition-derived object, never a saved item's operand
	// override. The optional source-equipment section hashes it with this row.
	Constructor SourceEquipment
}

const (
	carrySaturation    int32 = 0xfa00
	carrySaturatedLoad int32 = 0x7d00
	carryHalving       int32 = 2
)

// normaliseItemWeights is the one legal representation of a weight table:
// sorted by code, at most one entry per code, and no entry for the zero code.
//
// IT REFUSES A DISAGREEMENT rather than picking a winner. Two entries naming
// one code with two weights is a caller that resolved the same item twice and
// got two answers, which cannot be true of a table whose weights are a function
// of the code — so it is a fault in what was handed over, not a shape to fold.
// Two entries naming one code with the SAME weight are folded silently, because
// a caller walking several containers reaches one code many times and that is
// not a disagreement about anything.
//
// THE ZERO CODE IS DROPPED, not refused, on carryFault's own split: zero is
// never an item and a zero travelling with a map's own null is not a mistake
// worth an error.
//
// The result is a fresh slice, so a caller may reuse the one it passed.
func normaliseItemWeights(in []ItemWeight) ([]ItemWeight, error) {
	out := make([]ItemWeight, 0, len(in))
	for _, w := range in {
		if w.Code == 0 {
			continue
		}
		if err := w.Constructor.Validate(); err != nil {
			return nil, err
		}
		if w.Constructor.Spell != (SourceItemSpell{}) || w.Constructor.EffectsUnsupported {
			return nil, fmt.Errorf("sim: item constructor carries instance-only state")
		}
		out = append(out, w)
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Code < out[b].Code })
	k := 0
	for i := range out {
		if i > 0 && out[i].Code == out[k-1].Code {
			if out[i].Weight != out[k-1].Weight {
				return nil, fmt.Errorf("sim: item code %d is declared at weight %d and at weight %d",
					out[i].Code, out[k-1].Weight, out[i].Weight)
			}
			if out[i].Constructor.Class != 0 {
				if out[k-1].Constructor.Class != 0 && out[k-1].Constructor != out[i].Constructor {
					return nil, fmt.Errorf("sim: item code %d has conflicting constructors", out[i].Code)
				}
				out[k-1].Constructor = out[i].Constructor
			}
			continue
		}
		out[k] = out[i]
		k++
	}
	return out[:k], nil
}

// DeclareItemWeights adds ws to this world's weight table and recomputes
// every actor's load against the result.
//
// IT IS ADDITIVE AND IDEMPOTENT: declaring a code already declared at the same
// weight changes nothing, and declaring one at a different weight is refused
// with the table left exactly as it was. That is what lets the two producers a
// world can have — the map load that builds it, and a caller that later
// replaces an actor's whole holdings out of an original save (ReplaceStock) —
// each declare what they know without either having to hold the other's list.
//
// IT IS A CONSTRUCTION-TIME ACT, ReplaceStock's own standing: it is not a tick,
// nothing schedules it, and calling it while a mission runs would move every
// actor's load in one statement. Nothing in this package calls it.
//
// Without a table, only explicit instance weights contribute. Native and
// predecessor items without such a value keep the historical zero fallback.
func (w *World) DeclareItemWeights(ws []ItemWeight) error {
	merged, err := normaliseItemWeights(append(append([]ItemWeight(nil), w.itemWeights...), ws...))
	if err != nil {
		return err
	}
	w.itemWeights = merged
	w.recomputeLoads()
	return nil
}

// BindMergeOperands adds ws to the constructor rows a pack merge reads a plain
// item's operands from (EffectiveJoin). The loader binds them from the same
// tables and code population as DeclareItemWeights. They are never encoded,
// so a world's hash does not move; a world without them compares stored
// forms only.
func (w *World) BindMergeOperands(ws []ItemWeight) error {
	merged, err := normaliseItemWeights(append(append([]ItemWeight(nil), w.mergeOperands...), ws...))
	if err != nil {
		return err
	}
	w.mergeOperands = merged
	return nil
}

// ItemWeights is this world's whole weight table, in code order — a copy, so a
// caller cannot write through into the world's own.
func (w *World) ItemWeights() []ItemWeight {
	return append([]ItemWeight(nil), w.itemWeights...)
}

// itemWeightOf is what one unit of code weighs, and ZERO FOR A CODE THE
// TABLE DOES NOT NAME. A code nothing declared is an item this world knows
// the identity of and not the weight of, and there is no third answer
// available to a package that cannot open a definition table: the choice is
// between weighing it as nothing and refusing to hold it at all, and
// refusing would make a script's own give-item instant able to fail a
// mission.
//
// The original's weight travels on
// the item object, so it has no undeclared case, and the cost of resolving
// above the determinism wall is a producer population that has to be kept
// complete by hand.
func (w *World) itemWeightOf(code uint16) int32 {
	i := sort.Search(len(w.itemWeights), func(i int) bool { return w.itemWeights[i].Code >= code })
	if i < len(w.itemWeights) && w.itemWeights[i].Code == code {
		if w.itemWeights[i].Constructor.Class != 0 {
			return int32(int16(w.itemWeights[i].Weight))
		}
		return w.itemWeights[i].Weight
	}
	return 0
}

// containerWeight is the container's own running sum, `Σ (weight x count)`
// over its elements — the original's `[actor+0x7c]+0x20`, maintained there
// by four IMUL sites inside the container class and computed here by walking
// the elements instead (ITEM-STACK-003, High).
//
// This recomputation is not preservation of a saved accumulator or current
// actor load.
//
// THE ARITHMETIC IS 32-BIT AND WRAPS, which is the original's dword and not an
// accident here. Count is uint32 in this package and u16 in the original (0138
// D-1's own widening), so a container this package can build but the original
// cannot may reach a product no dword holds; wrapping is what the original's
// own IMUL does with the low half, and it is a defined operation in Go for a
// sized signed type.
func (w *World) containerWeight(i int) int32 {
	var sum int32
	for _, st := range w.carried[i] {
		sum += w.stackUnitWeight(st) * int32(st.Count)
	}
	return sum
}

// ContainerWeight is entity id's container running sum, containerWeight's
// value.
func (w *World) ContainerWeight(id EntityID) (int32, bool) {
	i := indexOfEntity(w.entities, id)
	if i < 0 {
		return 0, false
	}
	return w.containerWeight(i), true
}

// wornWeight is the actor's OWN weight, `actor+0x8e`: the total weight of
// what he is wearing and holding.
//
// IT IS NOT A BODY WEIGHT AND NOT A COLUMN. So the field is an accumulator
// over the worn set, and an actor wearing nothing has a zero in it. That is
// what makes a drawn WEIGHT row of `0.0` a character with an empty doll
// rather than a defect -- the owner's own FERGARD card, whose ATTACK row is
// likewise absent.
//
// A SLOT'S CODE COUNTS ONCE. Equipment slots hold single items, not stacks.
func (w *World) wornWeight(i int) int32 {
	var sum int32
	for _, item := range w.equipment[i] {
		if item.Code == 0 {
			continue
		}
		sum += w.instanceWeight(item)
	}
	return sum
}

// itemConstructor is the constructor of code: the declared row when the weight
// table holds one, else the bound merge operands, zero when neither does.
func (w *World) itemConstructor(code uint16) SourceEquipment {
	i := sort.Search(len(w.itemWeights), func(i int) bool { return w.itemWeights[i].Code >= code })
	if i < len(w.itemWeights) && w.itemWeights[i].Code == code && w.itemWeights[i].Constructor.Class != 0 {
		return w.itemWeights[i].Constructor
	}
	j := sort.Search(len(w.mergeOperands), func(j int) bool { return w.mergeOperands[j].Code >= code })
	if j < len(w.mergeOperands) && w.mergeOperands[j].Code == code {
		return w.mergeOperands[j].Constructor
	}
	return SourceEquipment{}
}

// WornWeight is entity id's own weight, the sum over its worn set.
func (w *World) WornWeight(id EntityID) (int32, bool) {
	i := indexOfEntity(w.entities, id)
	if i < 0 {
		return 0, false
	}
	return w.wornWeight(i), true
}

// loadOf is the carried load, `actor+0x90`, exactly as ITEM-LOAD-005 gives
// the derive at `L03920`..`L03921`:
//
//	load = ownWeight
//	if container != nil:
//	        if container.sum >= 0xfa00 : load  = 0x7d00
//	        else                       : load += container.sum / 2
//
// WHAT YOU WEAR COUNTS IN FULL AND WHAT YOU CARRY COUNTS HALF. That is the
// whole of the rule and it is the reason the two terms are computed separately.
//
// THE `container != nil` ARM IS ALWAYS TAKEN HERE. Every entity in this package
// has a container — a slice, possibly empty — where the original allocates one
// and may hold a null pointer. An empty container sums to zero and adds zero,
// so the two builds agree on the value for an actor with no container: the arm
// is unreachable rather than dropped.
//
// THE SATURATION ASSIGNS AND DOES NOT ADD. A container at or past 64 000 puts
// the load at a flat 32 000 whatever the actor is wearing. That is the
// instruction the claim names, and it is why this returns rather than falling
// through.
func (w *World) loadOf(i int) int32 {
	return CarriedLoad(w.wornWeight(i), w.containerWeight(i))
}

func (w *World) instanceWeight(item ItemInstance) int32 {
	if item.WeightPresent {
		return int32(item.Weight)
	}
	return w.itemWeightOf(item.Code)
}

// weightByCode is the weight the code table gives the item; an item of a mod's
// own material, which no code names, has the one it states.
func (w *World) weightByCode(item ItemInstance) int32 {
	if item.Own != 0 {
		return int32(item.Weight)
	}
	return w.itemWeightOf(item.Code)
}

// CarriedLoad is the load law itself, over the two sums an actor's own state
// gives it, and it is the ONE statement of that law in this tree.
//
// IT IS EXPORTED FOR A CALLER WITH NO WORLD. A party member between missions
// has a worn set and a carried list and no entity anywhere, and his sheet has
// to state the same load his sheet inside a mission states. The alternative was
// a second copy of the arithmetic in the tier that draws him, which is how the
// two would come to disagree about a saturated container.
//
// It takes the two sums rather than an actor because computing them is the
// caller's own job: inside a world they are the container and the equipment
// arrays, and outside one they are whatever the caller holds.
func CarriedLoad(worn, container int32) int32 {
	if container >= carrySaturation {
		return carrySaturatedLoad
	}
	return worn + container/carryHalving
}

// LoadStepsWith reports whether putting on and taking off pieces can move the
// whole quotient of the wearer's load by its capacity, the change that
// derives a Human (UNIT-351). It asks the load within their summed weight on
// both sides, so the order of the changes and the bag's half do not matter. A
// unit with no stated capacity has no quotient and derives.
func (w *World) LoadStepsWith(id EntityID, pieces ...ItemInstance) bool {
	i := indexOfEntity(w.entities, id)
	if i < 0 || w.entities[i].Capacity <= 0 {
		return true
	}
	e, sum := &w.entities[i], int32(0)
	for _, piece := range pieces {
		if !piece.Empty() {
			sum += w.instanceWeight(piece)
		}
	}
	return (e.Load-sum)/e.Capacity != (e.Load+sum)/e.Capacity
}

// recomputeLoad writes entity i's load. It is the ONE writer of Entity.Load,
// so no producer can move a container and leave the field naming the contents
// it had before.
func (w *World) recomputeLoad(i int) {
	if i < 0 || i >= len(w.entities) {
		return
	}
	// Declarations and reconstruction do not enact an item operation on an
	// imported actor. Actual mutations use finishLoadMutation.
	if w.entities[i].ActorLoad.Present {
		return
	}
	w.entities[i].Load = w.loadOf(i)
	w.entities[i].HumanMovement = HumanMovement{}
}

// settleCurrentBodyLoad gives a dead body read back as a current entity the
// computed load word the dead join gave it before SAVE. SAVE writes the body's
// loaded word U90, which LOAD reads into Load; the World holds the
// computed word, so a cold LOAD keeps the World it saved.
func (w *World) settleCurrentBodyLoad(i int) {
	if i < 0 || i >= len(w.entities) {
		return
	}
	e := &w.entities[i]
	e.Load = w.loadOf(i)
	if e.HumanMovement.Present {
		e.HumanMovement.Load = e.Load
	}
}

// recomputeLoads writes every entity's load. It is what a whole-world act calls
// — construction, a weight-table declaration — where a per-entity producer calls
// recomputeLoad instead. An actor whose load stays keeps his speed word: a Shop
// declares its goods while the mission runs.
func (w *World) recomputeLoads() {
	for i, e := range w.entities {
		if _, kept := e.RetainedHumanSpeed(); kept && e.Load == w.loadOf(i) {
			continue
		}
		w.recomputeLoad(i)
	}
}

// humanSpeedWord is the Human derive's speed word for a native Human's
// unencumbered speed and the signed modifier inside it, with the modifier the
// derive keeps (rules.NativeHumanSpeed). The load is its only consumer
// (ITEM-LOAD-005), compared in 32 bits.
func humanSpeedWord(speed, modifier, load, capacity int32) (word, kept int32) {
	return rules.NativeHumanSpeed(speed, modifier, load, capacity)
}
