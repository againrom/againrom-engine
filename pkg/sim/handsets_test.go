package sim

import (
	"slices"
	"testing"
)

// Five fighters with a set and one enemy: the rule asks four in a tick by
// rotation, leaves an ordered one alone, and only the owner records.
func TestHandSetRuleTakesTurnsAndYieldsToOrders(t *testing.T) {
	heroes := []EntityID{1, 2, 3, 4, 5}
	var ents []Entity
	for _, id := range heroes {
		e := spEnt(id, int32(3+id), 5)
		e.Owner, e.ScanRange = SelfSlot, sightRings
		ents = append(ents, e)
	}
	enemy := spEnt(9, 6, 9) // out of reach, so nobody starts a blow
	enemy.Owner, enemy.HP, enemy.MaxHP = 2, 30000, 30000
	w := hlWorld(t, 5, acEnemies(t), nil, append(ents, enemy)...)
	w.SetMainHeroes(heroes)
	var asked []uint32
	answer, recorded := int64(0), false
	w.SetRules(w.Rules().WithDecision(ruleWeapon, RuleDecision{Calls: handRuleBatch, Decide: func(e RuleEvent, over bool) int64 {
		if !recorded {
			return 0
		}
		if over || e.Enemy.ID != 9 || !e.Sets[0].Ready || !e.Sets[0].Worn || !e.Sets[1].Ready || e.Sets[1].Worn {
			t.Fatalf("event %+v", e)
		}
		asked = append(asked, e.Hero.ID)
		return answer
	}}))
	w.SetHandRule(func(_ bool, item ItemInstance) HandItem {
		return HandItem{Slot: map[uint16]int{1: 1, 2: 2, 3: 1}[item.Code], TwoHanded: item.Code == 3}
	})
	item := func(code uint16) ItemInstance { return ItemInstance{Code: code, Kind: 2} }
	for i := range heroes {
		w.equipment[i][0], w.equipment[i][1] = item(1), item(2)
		w.carried[i] = []ItemStack{StackItem(item(3), 1)}
	}
	for _, id := range heroes {
		// The arrows pass the sword in hand before they reach the bow.
		for _, c := range []struct {
			action HandSetAction
			set    int
		}{{HandSetRecord, 1}, {HandSetNext, 2}, {HandSetNext, 2}} {
			Step(w, []Command{HandSetOrder(SelfSlot, id, c.action, c.set, 0)})
		}
	}
	recorded = true
	held := func() (out []uint16) {
		for i := range heroes {
			out = append(out, w.equipment[i][0].Code)
		}
		return out
	}
	if got := w.HandSets(1); !got[0].Worn || got[1].Weapon.Code != 3 || !got[1].Ready {
		t.Fatalf("sets %+v", got)
	}
	if w.MayHandSet(HandSetOrder(2, 1, HandSetTake, 2, 0)) || w.MayHandSet(HandSetOrder(SelfSlot, 9, HandSetRecord, 1, 0)) ||
		w.MayHandSet(HandSetOrder(SelfSlot, 1, HandSetTake, 3, 0)) || !w.MayHandSet(HandSetOrder(SelfSlot, 1, HandSetTake, 2, 0)) {
		t.Fatal("the rights of the order")
	}
	asked = nil
	Step(w, nil)
	first := slices.Clone(asked)
	asked = nil
	Step(w, nil)
	both := append(first, asked...)
	slices.Sort(both)
	if len(first) > handRuleBatch || len(asked) > handRuleBatch || !slices.Equal(both, []uint32{1, 2, 3, 4, 5}) {
		t.Fatal("rotation", first, asked)
	}
	// Two ticks reach all five: the one under an order keeps its hands.
	answer = 2
	Step(w, []Command{MoveTo(1, CellPoint{X: 1, Y: 1})})
	Step(w, nil)
	if got := held(); !slices.Equal(got, []uint16{1, 3, 3, 3, 3}) {
		t.Fatal("after two turns", got)
	}
	for i := 1; i < len(heroes); i++ {
		if !w.equipment[i][1].Empty() || len(w.carried[i]) != 2 {
			t.Fatal("two hands", w.equipment[i][:2], w.carried[i])
		}
	}
	data, err := w.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	var again World
	if err := again.UnmarshalBinary(data); err != nil {
		t.Fatal(err)
	}
	if again.Hash() != w.Hash() || len(again.handSets) != len(heroes) || again.equipment[2][0].kit != w.equipment[2][0].kit || again.equipment[2][0].kit == 0 {
		t.Fatal("the byte form lost a set")
	}
	wardedSwapAndForgetting(t, &again)
}

// wardedSwapAndForgetting: set II, the bow, now carries 60 health and the
// wounded fighter would fall without it. The rule keeps it; a hand may take set
// I all the same. Then a second Record and the end of the sets fold twins.
func wardedSwapAndForgetting(t *testing.T, w *World) {
	t.Helper()
	w.SetMainHeroes([]EntityID{1, 2, 3, 4, 5}) // the driver binds these, not the byte form
	var refused []string
	w.SetRules(w.Rules().WithDecision(ruleWeapon, RuleDecision{Calls: handRuleBatch,
		Decide: func(e RuleEvent, _ bool) int64 {
			stageRuleLabel(e)
			return 1
		},
		Reject: func(e RuleEvent, reason string) { refused = append(refused, reason) }}))
	w.SetHandRule(func(_ bool, item ItemInstance) HandItem {
		return HandItem{Slot: map[uint16]int{1: 1, 2: 2, 3: 1}[item.Code], TwoHanded: item.Code == 3}
	})
	for _, kind := range []uint8{6, 7} {
		n := w.sourceMutationCopy(1)
		n.equipment[1][0].Effects = []ItemEffect{{Kind: kind, Operand: 60}}
		n.entities[1].HP = 23
		for range 3 {
			for _, line := range StepReported(&n, nil).Texts {
				if line.Target == 2 {
					t.Fatal("refused change drew a label", line)
				}
			}
		}
		if e := n.entities[1]; e.HP != 23 || n.equipment[1][0].Code != 3 || !slices.Contains(refused, "the change would put the hero down") {
			t.Fatal("kind", kind, "the rule", e.HP, n.equipment[1][0].Code, refused)
		}
		Step(&n, []Command{HandSetOrder(SelfSlot, 2, HandSetTake, 1, 0)})
		if e := n.entities[1]; e.Alive() || n.equipment[1][0].Code == 3 {
			t.Fatal("kind", kind, "by hand he takes it as in the base game", e.HP, n.equipment[1][0].Code)
		}
	}
	// A spare sword beside the recorded one; set I is recorded anew from the
	// bow, so the sword it named joins its twin.
	w.carried[2] = append(w.carried[2], StackItem(ItemInstance{Code: 1, Kind: 2}, 1))
	swords := func() (out []uint32) {
		for _, s := range w.carried[2] {
			if s.Code == 1 {
				out = append(out, s.Count)
			}
		}
		return out
	}
	Step(w, []Command{HandSetOrder(SelfSlot, 3, HandSetRecord, 1, 0)})
	if got := swords(); !slices.Equal(got, []uint32{2}) {
		t.Fatal("a second Record left the twins apart", got, w.carried[2])
	}
	w.ForgetHandSets()
	if len(w.handSets) != 0 || w.equipment[2][0].kit != 0 || slices.ContainsFunc(w.carried[2], func(s ItemStack) bool { return s.kit != 0 }) {
		t.Fatal("the end of the sets left a mark", w.carried[2])
	}
}
