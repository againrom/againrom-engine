package sim

import (
	"fmt"
	"math"
	"slices"

	"againrom/pkg/random"
	"againrom/pkg/rules"
)

type (
	eventTarget = rules.Target
	eventField  = rules.Field

	itemRef       = rules.ItemRef
	itemFacts     = rules.ItemFacts
	enchantment   = rules.Enchantment
	enchantChoice = rules.EnchantChoice
	scriptHarm    = rules.Harm
)

// eventAct is what a script may change while an event of a step runs.
type eventAct struct {
	w     *World
	event *rules.Event
	// player is who pressed a button of a page, zero in an event. He pays, and
	// only his units change.
	player uint32
}

func (a eventAct) Units() rules.UnitSource { return a.event.Units }

// chance is Event.Chance. It reads the generator and never moves it. The tick
// moves inside a step, so the one the step began at tells the steps apart.
func (w *World) chance(percent int32) (hit, ok bool) {
	if percent < 0 || percent > 100 {
		return false, false
	}
	s := &w.scripted
	s.chances++
	return random.Keyed(w.RandomState(), random.ModChance, s.began<<32|uint64(s.chances), 99) < percent, true
}

// begin readies a change of units: the offers of an attack show the start of
// the function, so they are made before it.
func (a eventAct) begin() {
	if a.event.Attacks != nil {
		a.event.Attacks()
	}
	a.w.scripted.acted = true
}

func (w *World) standingOnMap(id EntityID) int {
	i := indexOfEntity(w.entities, id)
	if i < 0 || w.entities[i].OffMap || !w.entities[i].InLife(LifeStanding) || w.removedNow(id) {
		return -1
	}
	return i
}

// A press may change only the player's own standing units.
func (a eventAct) standing(to eventTarget) int {
	i := a.w.standingOnMap(EntityID(to.ID))
	if i < 0 || to.Party || a.player != 0 && a.w.entities[i].Owner != a.player {
		return -1
	}
	return i
}

// payer is the player of the first unit of the event a person plays: the
// attacker or the hero before the target or the enemy.
func (a eventAct) payer() (uint32, bool) {
	if a.player != 0 {
		return a.player, true
	}
	e := a.event
	for _, u := range [2]struct {
		id   uint32
		none bool
	}{{e.Hero.ID, e.NoHero}, {e.Enemy.ID, e.NoEnemy}} {
		i := indexOfEntity(a.w.entities, EntityID(u.id))
		if u.none || i < 0 {
			continue
		}
		if owner := a.w.entities[i].Owner; owner < a.w.players() && a.w.HumanOwner(owner) && !a.w.PlayerLeft(owner) {
			return owner, true
		}
	}
	return 0, false
}

func (a eventAct) Spend(sum int) (int64, bool) {
	owner, ok := a.payer()
	gold := a.w.Balance(owner)
	if !ok || sum < 0 || sum > 0 && gold < int64(sum) {
		return gold, false
	}
	return gold - int64(sum), a.w.creditMoney(owner, -int64(sum))
}

func (a eventAct) Modify(to eventTarget, field eventField, amount int64) (int64, bool) {
	w, i := a.w, a.standing(to)
	if i < 0 {
		return 0, false
	}
	e := &w.entities[i]
	var value, low, high int64
	switch field.Kind {
	case "hp":
		value, low, high = int64(e.HP), 1, int64(e.MaxHP)
	case "mana":
		value, high = int64(e.Mana), int64(e.MaxMana)
	case "gold":
		if e.Owner == 0 || e.Owner >= w.players() {
			return 0, false
		}
		value, high = w.Balance(e.Owner), math.MaxInt32
	case "stat", "skill":
		r, ok := w.trainedRating(i, field)
		if !ok {
			return 0, false
		}
		value, low, high = int64(r.Value), 1, int64(r.Limit)
	default:
		return 0, false
	}
	if field.Pool() {
		amount = rules.PoolGain(value, high, amount)
	}
	if amount == 0 {
		return value, true
	}
	if amount < math.MinInt32 || amount > math.MaxInt32 || value < low-amount || value > high-amount {
		return 0, false
	}
	want := value + amount
	if field.Kind == "gold" {
		return want, w.creditMoney(e.Owner, amount)
	}
	a.begin()
	w.keepUnitView(i)
	switch field.Kind {
	case "hp":
		return want, e.ChangePool(6, int32(amount))
	case "mana":
		return want, e.ChangePool(9, int32(amount))
	case "stat":
		return want, w.changeStatNow(i, field.Slot, int32(amount))
	}
	return want, w.changeSkill(i, int32(field.Slot), int32(want))
}

// trainedRating is the value and the limit of a person's own statistic or
// skill, a hired person's too. A creature has none, and nobody has the skill
// of the other class.
func (w *World) trainedRating(i int, field eventField) (rules.Rating, bool) {
	e := &w.entities[i]
	class := e.ActorLoad.Source.Class
	if class != 2 && (class != 0 || !e.Humanoid || !InPersistBand(e.TypeID)) {
		return rules.Rating{}, false
	}
	mage := skillMage(*e)
	r := (&ScriptUnits{w: w}).ratings(w.viewOf(i), mage, nil)
	if field.Kind == "skill" {
		if field.Slot < 1 || field.Slot > len(r.Skills) || field.Mage != mage {
			return rules.Rating{}, false
		}
		return r.Skills[field.Slot-1], true
	}
	if field.Slot < 0 || field.Slot >= len(r.Stats) || class == 0 && field.Slot == 0 && !e.NativeBasis.BodyKnown {
		return rules.Rating{}, false
	}
	return r.Stats[field.Slot], true
}

// changeStatNow changes a statistic by the whole amount or not at all, and
// lets it stand at once: the sheet of a native hero follows after the step.
func (w *World) changeStatNow(i, slot int, amount int32) bool {
	if amount > w.statRoom(i, slot) {
		return false
	}
	e := &w.entities[i]
	want := e.statValue(slot) + amount
	if !w.ChangeStat(e.ID, slot, amount) {
		return false
	}
	if e.ActorLoad.Source.Class == 0 {
		e.setStatValue(slot, want)
	}
	return true
}

// EnchantItem changes the make of the worn piece ref names, seen being what the
// function read. The new piece is worn through the Shop's wear path, the old one
// goes, and health and mana stay as they are within the new maximum.
func (a eventAct) EnchantItem(to eventTarget, ref rules.ItemRef, seen rules.UnitSource) bool {
	w, i := a.w, a.standing(to)
	wish := ref.Change
	ref.Change = enchantment{}
	if i < 0 || seen == nil || ref.Unit != to.ID || !ref.Worn || ref.Cell != 0 || wish.Effect == 0 || w.scripted.words == nil {
		return false
	}
	id := w.entities[i].ID
	facts, holds := seen.Item(ref), (&ScriptUnits{w: w}).holdings(ref)
	slot := int(facts.Place)
	ref.Cell = slot
	if slot <= 0 || holds.Item(ref) != facts || !slices.Equal(holds.ItemEffects(ref), seen.ItemEffects(ref)) {
		return false
	}
	was := w.wornItem(i, slot)
	if was.Empty() || was.innateWeapon() || holds.Single != nil && !holds.Single(slot, was) {
		return false
	}
	made, _ := w.scripted.words.Enchant(was, wish)
	if made.Empty() {
		return false
	}
	made.ObjectID, made.innMarked = 0, false
	// The equip builds a Weapon's Spell from its Effects.
	if !w.takeOffWorn(i, slot, &made) {
		return false
	}
	a.begin()
	before, hp, mana := w.beforeScriptEquipment(i), w.entities[i].HP, w.entities[i].Mana
	n := w.sourceMutationCopy(i)
	n.fallHeld = true
	if !n.WearCarried(id, []ItemStack{StackItem(made, 1)}, []WearStep{{Item: made, Slot: slot}}) {
		return false
	}
	old := gainedCell(w.carried[i], n.carried[i])
	if old < 0 || !n.TradeCarried(id, []int{old}, nil, n.Balance(n.entities[i].Owner)) {
		return false
	}
	e := &n.entities[i]
	hp, mana = min(hp, e.MaxHP), min(mana, e.MaxMana)
	if hp != e.HP && !e.ChangePool(6, hp-e.HP) || mana != e.Mana && !e.ChangePool(9, mana-e.Mana) || !e.InLife(LifeStanding) {
		return false
	}
	n.fallHeld = w.fallHeld
	w.keepUnitView(i)
	w.publishHeld(n)
	w.castObservation.recordScriptEquipment(before)
	w.reclassAfterEquipment(i, true)
	w.renewGear(i, slot, &was)
	return true
}

// gainedCell is the cell of now that holds the one unit was lacks, or -1. A
// piece taken off is found so whatever the removal made of its value: a Weapon
// leaves its Spell behind.
func gainedCell(was, now []ItemStack) int {
	units := func(stacks []ItemStack, like *ItemStack) (n uint64) {
		for _, s := range stacks {
			if like == nil || SameUnit(s, *like, UnitLoaded) {
				n += uint64(s.Count)
			}
		}
		return n
	}
	if units(now, nil) != units(was, nil)+1 {
		return -1
	}
	return slices.IndexFunc(now, func(s ItemStack) bool { return units(now, &s) > units(was, &s) })
}

// packOf is the unit and the thing of a call for a pack, -1 for a unit or a
// thing that refuses it.
func (a eventAct) packOf(to eventTarget, name string) (int, ItemInstance, error) {
	words := a.w.scripted.words
	if words == nil {
		return -1, ItemInstance{}, nil
	}
	item, ok := words.Named(name)
	if !ok {
		return -1, item, fmt.Errorf("unknown item %q", name)
	}
	if item.Empty() {
		return -1, item, nil
	}
	return a.standing(to), item, nil
}

func (a eventAct) GiveItem(to eventTarget, name string, count uint32) (bool, error) {
	i, item, err := a.packOf(to, name)
	if i < 0 {
		return false, err
	}
	a.begin()
	return a.w.giveCarried(i, NewStacks(item, count, a.w.SpellGame())...), nil
}

func (a eventAct) TakeItem(to eventTarget, name string, count uint32) (bool, error) {
	i, item, err := a.packOf(to, name)
	if i < 0 || i >= len(a.w.carried) || !a.w.sourceMutationReady(i) {
		return false, err
	}
	a.begin()
	return a.w.consumeCarried(i, count, func(_ int, held *ItemInstance) bool { return a.w.scripted.words.Same(held, &item) }), nil
}

func (a eventAct) GiveExperience(to eventTarget, amount int64, slot int32) ([]rules.Gain, error) {
	if a.player != 0 && a.standing(to) < 0 {
		return nil, nil
	}
	return a.event.Give(to.Recipient, amount, slot), nil
}

// give is the award of an event that is no deed: nobody stands against the
// receiver.
func (a eventAct) give(to rules.Recipient, n int64, slot int32) []rules.Gain {
	a.begin()
	return a.w.GiveExperience(EntityID(to.ID), n, slot)
}
