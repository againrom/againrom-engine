package sim

import (
	"encoding/binary"
	"math"
	"slices"
	"testing"
)

type eventWords struct{ ScriptWords }

func (eventWords) Named(word string) (ItemInstance, bool) { return PlainItem(0x0101), word == "axe" }

func (eventWords) Same(item, named *ItemInstance) bool { return item.Code == named.Code }

func (eventWords) ItemDetails(*ItemInstance, *itemFacts) {}

func (eventWords) Enchant(item ItemInstance, wish enchantment) (ItemInstance, []enchantChoice) {
	item.Effects = append(slices.Clone(item.Effects), ItemEffect{Kind: wish.Effect, Operand: uint32(wish.Amount)})
	return item, nil
}

// enchantFirstWorn puts two points of defence on the first worn piece of id.
func enchantFirstWorn(w *World, id uint32) bool {
	w.scripted.words = eventWords{}
	ref := itemRef{Unit: id, Worn: true, Change: enchantment{Effect: 15, Amount: 2}}
	return eventAct{w: w, event: &RuleEvent{}}.EnchantItem(eventTarget{Recipient: RuleRecipient{ID: id}}, ref, &ScriptUnits{w: w})
}

func eventActWorld(t *testing.T, second, saved bool) *World {
	t.Helper()
	var levels [skillSlots]int32
	levels[1] = 20
	w := asWorld(t, second, awardHero(true, 24, 1, levels), awardVictim(3))
	w.SetMainHeroes([]EntityID{1})
	w.scripted.words = eventWords{}
	w.purses[SelfSlot] = 500
	e := &w.entities[0]
	e.HP, e.MaxMana, e.Mana, e.Reaction, e.Spirit, e.Capacity = 60, 40, 10, 24, 24, 1000
	if !saved {
		e.NativeBasis = e.NativeBasis.WithBody(24)
		e.PotionHeadroom = [4]int32{10, 10, 10, 10}
		return w
	}
	e.NativeClass, e.NativeTraining = NativeClass{}, NativeTraining{}
	s := SourceActor{Class: 2, Fighter: true, Stats: [14]uint16{24, 24, 24, 24}}
	binary.LittleEndian.PutUint16(s.Base[4:], 20)
	binary.LittleEndian.PutUint16(s.Attack[4:], 20)
	s.Attack[16] = e.XPSlot
	e.ActorLoad = ActorLoad{Present: true, ContainerPresent: true, Source: s}
	e.ActorLoad.Source = e.SourceNow()
	w.BindSourceDerive(func(s SourceActor, _ int32, _ Rules) (SourceActor, error) { return s, nil })
	return w
}

func TestEventActInEveryEventAtBothBounds(t *testing.T) {
	hero, foe := eventTarget{Recipient: RuleRecipient{ID: 1}}, eventTarget{Recipient: RuleRecipient{ID: 2}}
	check := func(t *testing.T, w *World, e RuleEvent) {
		t.Helper()
		act, held := e.Act, &w.entities[0]
		for _, tc := range []struct {
			field eventField
			low   int64
		}{
			{eventField{Kind: "hp"}, 1}, {eventField{Kind: "mana"}, 0}, {eventField{Kind: "gold"}, 0},
			{eventField{Kind: "stat"}, 1}, {eventField{Kind: "stat", Slot: 2}, 1}, {eventField{Kind: "skill", Slot: 1}, 1},
		} {
			high := map[string]int64{"hp": 100, "mana": 40, "gold": math.MaxInt32}[tc.field.Kind]
			if high == 0 {
				r, _ := w.trainedRating(0, tc.field)
				high = int64(r.Limit)
			}
			now, ok := act.Modify(hero, tc.field, 0)
			if !ok {
				t.Fatal("no value", tc.field)
			}
			for _, to := range [][2]int64{{high, 1}, {tc.low, -1}} {
				if tc.field.Pool() && to[1] > 0 {
					// Health and mana stop at the maximum and say what they are.
					if n, ok := act.Modify(hero, tc.field, high-now+5); !ok || n != high {
						t.Fatal("past a maximum", tc.field, now, n, ok)
					}
					now = high
				} else if n, ok := act.Modify(hero, tc.field, to[0]-now+to[1]); ok {
					t.Fatal("past the bound", tc.field, now, to, n)
				}
				if n, _ := act.Modify(hero, tc.field, 0); n != now {
					t.Fatal("a refusal changed", tc.field, now, n)
				}
				if n, ok := act.Modify(hero, tc.field, to[0]-now); !ok || n != to[0] {
					t.Fatal("to the bound", tc.field, now, to, n, ok)
				}
				now = to[0]
				if n, _ := act.Modify(hero, tc.field, 0); n != now {
					t.Fatal("not at once", tc.field, now, n)
				}
			}
		}
		if held.SkillXP[1] != w.rules.SkillXP(1) || held.HP != 1 || held.Mana != 0 {
			t.Fatal("fields", held.SkillXP, held.HP, held.Mana)
		}
		if _, ok := act.Modify(hero, eventField{Kind: "skill", Slot: 1, Mage: true}, 1); ok {
			t.Fatal("skill of the other class")
		}
		if given, err := act.GiveItem(hero, "axe", 1); !given || err != nil || len(w.carried[0]) != 1 || held != &w.entities[0] {
			t.Fatal("item", given, err, w.carried[0])
		}
		if given, err := act.GiveItem(hero, "absent", 1); given || err == nil {
			t.Fatal("unknown item", given, err)
		}
		if _, err := act.TakeItem(hero, "absent", 1); err == nil {
			t.Fatal("an unknown item was taken")
		}
		for _, tc := range []struct {
			give, take uint32
			done       bool
			left       uint32
		}{{4, 0, true, 5}, {0, 6, false, 5}, {0, 3, true, 2}, {0, 2, true, 0}, {0, 1, false, 0}, {1, 0, true, 1}} {
			move, count := act.GiveItem, tc.give
			if tc.take != 0 {
				move, count = act.TakeItem, tc.take
			}
			done, err := move(hero, "axe", count)
			var left uint32
			for _, s := range w.carried[0] {
				left += s.Count
			}
			if done != tc.done || err != nil || left != tc.left || held != &w.entities[0] {
				t.Fatalf("give %d, take %d: %v %v, %d left, want %v and %d", tc.give, tc.take, done, err, left, tc.done, tc.left)
			}
		}
		if gains := e.Give(hero.Recipient, 1, 2); len(gains) != 1 || gains[0].Amount != 1 || held.SkillXP[2] != 1 {
			t.Fatal("experience", gains, held.SkillXP)
		}

		w.SetBalance(SelfSlot, 5)
		if n, ok := act.Spend(6); ok || n != 5 {
			t.Fatal("paid more than the purse", n)
		}
		if n, ok := act.Spend(5); !ok || n != 0 || w.Balance(SelfSlot) != 0 {
			t.Fatal("payment", n, ok)
		}
		if _, ok := act.Modify(foe, eventField{Kind: "stat", Slot: 2}, 1); ok {
			t.Fatal("statistic of a creature")
		}
		if n, ok := act.Modify(foe, eventField{Kind: "hp"}, -1); !ok || n != 99 {
			t.Fatal("health of a creature", n, ok)
		}
		for _, spoil := range []func(*Entity){func(e *Entity) { e.OffMap = true }, func(e *Entity) { e.HP = 0 }} {
			was := w.entities[1]
			spoil(&w.entities[1])
			_, health := act.Modify(foe, eventField{Kind: "hp"}, 1)
			_, gold := act.Modify(foe, eventField{Kind: "gold"}, 1)
			if given, _ := act.GiveItem(foe, "axe", 1); health || gold || given || w.Balance(3) != 0 {
				t.Fatal("a fallen or absent unit was changed")
			}
			w.entities[1] = was
		}

		// The human seats are no part of the byte form, so they go back.
		creature, person, seats := ruleUnit(&w.entities[1]), ruleUnit(&w.entities[0]), w.humanSlots
		defer func() { w.humanSlots = seats }()
		for _, tc := range []struct {
			event RuleEvent
			seat  uint8
			from  uint32
		}{
			{RuleEvent{Hero: creature, Enemy: person}, 0, SelfSlot},
			{RuleEvent{Hero: creature, Enemy: creature}, 0, 0},
			{RuleEvent{Hero: creature, Enemy: person}, humanSlotHuman, 3},
		} {
			w.humanSlots[SelfSlot], w.humanSlots[3] = humanSlotHuman, tc.seat
			w.SetBalance(SelfSlot, 5)
			w.SetBalance(3, 5)
			_, ok := eventAct{w: w, event: &tc.event}.Spend(2)
			for _, owner := range []uint32{SelfSlot, 3} {
				want := int64(5)
				if owner == tc.from {
					want = 3
				}
				if w.Balance(owner) != want || ok != (tc.from != 0) {
					t.Fatal("whose purse", tc.seat, tc.from, owner, w.Balance(owner), ok)
				}
			}
		}
	}
	eachGame(t, func(t *testing.T, second bool) {
		for _, saved := range []bool{false, true} {
			for kind := RuleTraining; kind <= ruleMissionSecond; kind++ {
				w := eventActWorld(t, second, saved)
				w.scripted.inStep = true
				asked := false
				w.askRule(kind, RuleDecision{Calls: 1, Decide: func(e RuleEvent, _ bool) int64 {
					asked = true
					check(t, w, e)
					return 0
				}}, RuleEvent{Hero: ruleUnit(&w.entities[0]), Enemy: ruleUnit(&w.entities[1])}, nil)
				if !asked {
					t.Fatal("not asked", kind)
				}
				w.scripted.inStep = false
				w.askRule(kind, RuleDecision{Calls: 2, Decide: func(e RuleEvent, _ bool) int64 {
					if e.Act != nil {
						t.Fatal("acts outside a step")
					}
					return 0
				}}, RuleEvent{Hero: ruleUnit(&w.entities[0])}, nil)
				cheatCold(t, w)
			}
		}
	})
}
