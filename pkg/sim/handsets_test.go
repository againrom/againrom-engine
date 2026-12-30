package sim

import (
	"slices"
	"testing"
)

func TestHandSetReserveOrders(t *testing.T) {
	hero := spEnt(1, 5, 5)
	hero.Owner = SelfSlot
	item := func(code uint16) ItemInstance {
		return ItemInstance{Code: code, Kind: 2}
	}
	start := func() *World {
		w := hlWorld(t, 5, acEnemies(t), nil, hero)
		w.SetMainHeroes([]EntityID{hero.ID})
		w.SetRules(w.Rules().WithDecision(ruleWeapon, RuleDecision{Calls: handRuleBatch, Decide: func(RuleEvent, bool) int64 {
			return 0
		}}))
		w.SetWearRule(func(_ bool, v ItemInstance) WearItem {
			if v.Code == 2 {
				return WearItem{Slot: 2}
			}
			return WearItem{Slot: 1, TwoHanded: v.Code == 4}
		})
		w.equipment[0][0], w.equipment[0][1] = item(1), item(2)
		w.carried[0] = []ItemStack{StackItem(item(3), 1), StackItem(item(4), 1)}
		return w
	}
	var w *World
	order := func(action HandSetAction, set, hand int) {
		Step(w, []Command{HandSetOrder(SelfSlot, hero.ID, action, set, hand)})
	}
	sets := func() [2]HandSetView {
		return w.HandSets(hero.ID)
	}
	for _, action := range []HandSetAction{HandSetTake, HandSetSwap} {
		w = start()
		order(HandSetPrevious, 1, 0)
		order(action, 1, 0)
		if s := sets(); !s[0].Worn || s[1].Recorded {
			t.Fatal("an ordinary order recorded the other set", action, s)
		}
	}
	w = start()
	order(HandSetReserveNext, 2, 0)
	if s := sets(); !s[0].Worn || s[0].Weapon.Code != 1 || s[0].Shield.Code != 2 || s[1].Weapon.Code != 3 || !s[1].Ready {
		t.Fatal("first reserve choice", s)
	}
	order(HandSetReservePrevious, 2, 1)
	if s := sets(); s[1].Shield.kit == 0 || s[1].Shield.kit != s[0].Shield.kit {
		t.Fatal("one shield should serve both sets", s)
	}
	order(HandSetReserveNext, 2, 0)
	order(HandSetReserveNext, 2, 1)
	if s := sets(); !s[0].Worn || s[1].Weapon.Code != 4 || !s[1].Shield.Empty() {
		t.Fatal("two-handed reserve", s)
	}
	order(HandSetReserveNext, 2, 0)
	if s := sets(); !s[0].Worn || s[1].Recorded {
		t.Fatal("empty reserve", s)
	}
	order(HandSetReservePrevious, 2, 0)
	order(HandSetReverse, 1, 0)
	if s := sets(); !s[1].Worn || s[0].Weapon.Code != 4 || w.equipment[0][0].Code != 1 {
		t.Fatal("renumbering changed equipment", s)
	}
	order(HandSetReserveTake, 1, 0)
	order(HandSetReserveNext, 1, 0)
	if s := sets(); !s[0].Worn || s[1].Weapon.Code != 1 {
		t.Fatal("a stale reserve order changed the active set", s)
	}
	order(HandSetRecord, 2, 0)
	order(HandSetReserveNext, 2, 0)
	if s := sets(); !s[0].Worn || s[1].Worn || !s[1].Ready {
		t.Fatal("duplicate records prevented editing the spare", s)
	}

	w = start()
	order(HandSetPrevious, 1, 0)
	order(HandSetReserveTake, 1, 0)
	if s := sets(); !s[0].Worn || s[0].Weapon.Code != 4 || s[1].Weapon.Code != 1 || s[1].Shield.Code != 2 {
		t.Fatal("a single saved reserve lost the old hands", s)
	}
	w = start()
	order(HandSetPrevious, 1, 0)
	order(HandSetPrevious, 2, 0)
	order(HandSetPrevious, 2, 0)
	order(HandSetReservePrevious, 2, 0)
	order(HandSetReserveNext, 2, 1)
	if s := sets(); !s[1].Worn || s[0].Weapon.Code != 4 {
		t.Fatal("neither record matched the current hands and the arrows could not select them", s)
	}
	order(HandSetNext, 2, 0)
	order(HandSetReserveTake, 1, 0)
	if s := sets(); !s[0].Worn || s[1].Weapon.Code != 3 {
		t.Fatal("taking a saved set overwrote another", s)
	}
	innate := item(1)
	innate.SourceEquipment.Class = SourceWeapon
	innate.SourceEquipment.Definition.Present = true
	for _, bare := range []ItemInstance{{}, innate} {
		w = start()
		w.equipment[0][0], w.equipment[0][1] = bare, ItemInstance{}
		order(HandSetReserveNext, 2, 0)
		order(HandSetReserveTake, 2, 0)
		order(HandSetReserveNext, 1, 0)
		if s := sets(); !s[1].Worn || s[1].Weapon.Code != 3 || s[0].Weapon.Code != 4 {
			t.Fatal("first weapon from the pack", s)
		}
	}
}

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
	w.SetWearRule(func(_ bool, item ItemInstance) WearItem {
		return WearItem{Slot: map[uint16]int{1: 1, 2: 2, 3: 1}[item.Code], TwoHanded: item.Code == 3}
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
	w.SetWearRule(func(_ bool, item ItemInstance) WearItem {
		return WearItem{Slot: map[uint16]int{1: 1, 2: 2, 3: 1}[item.Code], TwoHanded: item.Code == 3}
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

func TestWeaponChoiceForAnOrderedFlyer(t *testing.T) {
	for _, second := range []bool{false, true} {
		var asked []RuleEvent
		var refused []string
		answer := int64(2)
		onlyIfNeeded := false
		bind := func(w *World, heroes []EntityID) {
			w.SetMainHeroes(heroes)
			w.SetWearRule(func(_ bool, item ItemInstance) WearItem { return WearItem{Slot: 1, TwoHanded: item.Code == 3} })
			w.SetHandCombat(func(_ Entity, items [EquipSlots]ItemInstance) (CombatBlock, bool) {
				r := uint8(1)
				if items[0].Code == 3 {
					r = 6
				}
				return CombatBlock{Reach: r, AttackCharge: 3, AttackRelax: 3, DamageBase: 1}, true
			})
			w.SetRules(w.Rules().WithDecision(ruleWeapon, RuleDecision{Calls: handRuleBatch, Reject: func(_ RuleEvent, reason string) {
				refused = append(refused, reason)
			}, Decide: func(e RuleEvent, over bool) int64 {
				if over {
					t.Fatal("call limit")
				}
				asked = append(asked, e)
				if e.WeaponPhase == "attack" {
					if onlyIfNeeded && (e.Held.Allowed || !e.Sets[1].Allowed) {
						return 0
					}
					return answer
				}
				return 0
			}}))
		}
		makeWorld := func(sets bool, others ...EntityID) *World {
			h, ground, air := spEnt(1, 5, 5), spEnt(2, 5, 6), spEnt(3, 8, 5)
			h.Owner, h.ScanRange, h.Reach, h.Humanoid = SelfSlot, sightRings, 1, true
			h.AttackCharge, h.AttackRelax, h.DamageBase = 3, 3, 1
			ground.Owner, air.Owner, air.Domain = 2, 2, DomainAir
			var script *Script
			if second {
				var err error
				script, err = newScript(ScriptROM2, nil, nil, nil)
				if err != nil {
					t.Fatal(err)
				}
			}
			actors := []Entity{h, ground, air}
			for _, id := range others {
				member := h
				member.ID, member.X, member.Y = id, int32(id), 4
				actors = append(actors, member)
			}
			w, err := NewStockedSpelledWorld(5, Bounds{Width: 16, Height: 16}, ModeCanonical, Terrain{}, actors, script, acEnemies(t), nil, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			heroes := append([]EntityID{1}, others...)
			if sets {
				bind(w, heroes)
			}
			for _, id := range heroes {
				i := indexOfEntity(w.entities, id)
				w.equipment[i][0] = ItemInstance{Code: 1, Kind: 2}
				w.carried[i] = []ItemStack{StackItem(ItemInstance{Code: 3, Kind: 2}, 1)}
				if !sets {
					continue
				}
				w.applyHandSet(HandSetOrder(SelfSlot, id, HandSetRecord, 1, 0))
				for range 2 {
					w.applyHandSet(HandSetOrder(SelfSlot, id, HandSetNext, 2, 0))
				}
				if !w.HandSets(id)[1].Ready {
					t.Fatal("no bow")
				}
			}
			asked, refused = nil, nil
			return w
		}
		check := func(w *World) {
			t.Helper()
			h := w.entities[0]
			if !h.HasAttackTarget || h.AttackTarget != 3 || h.Reach != 6 || !w.HandSets(1)[1].Worn {
				t.Fatalf("second %v target %d reach %d sets %+v", second, h.AttackTarget, h.Reach, w.HandSets(1))
			}
		}
		reload := func(w *World, form []byte) *World {
			t.Helper()
			loaded := makeWorld(true)
			if err := loaded.UnmarshalBinary(form); err != nil {
				t.Fatal(err)
			}
			bind(loaded, []EntityID{1})
			if err := loaded.RestoreActions(actionCopy(t, w.Actions()), nil); err != nil {
				t.Fatal(err)
			}
			return loaded
		}
		onlyIfNeeded = true
		for _, route := range []string{"single", "party", "script", "transfer", "pass"} {
			for _, pair := range [][2]EntityID{{2, 3}, {3, 2}} {
				first, last := pair[0], pair[1]
				var others []EntityID
				if route == "party" || route == "script" {
					others = []EntityID{4, 5}
				}
				answer = 2
				if route == "pass" {
					answer = 0
				}
				w := makeWorld(true, others...)
				if route == "transfer" {
					h := &w.entities[0]
					h.HasAttackTarget, h.AttackTarget, h.AttackPhase = true, first, AttackBoundaryTwo
				}
				checkCalls := func(target EntityID) []EntityID {
					t.Helper()
					var seen []EntityID
					for _, e := range asked {
						id := EntityID(e.Hero.ID)
						if !slices.Contains(w.mainHeroes, id) || slices.Contains(seen, id) || e.WeaponPhase != "attack" || e.Enemy.ID != uint32(target) {
							t.Fatal("wrong weapon call", second, route, w.Tick(), target, asked)
						}
						seen = append(seen, id)
					}
					asked = nil
					return seen
				}
				if route == "script" {
					w.beginWeaponTurn(nil)
					for _, target := range pair {
						w.cmdGroupAttack(ScriptInstant{HasUnit: true, Unit: target, Group: partyGroup})
					}
				} else {
					var orders []Command
					for _, target := range pair {
						for _, id := range w.mainHeroes {
							orders = append(orders, Attack(id, target))
						}
					}
					Step(w, orders)
				}
				if calls := checkCalls(first); len(calls) != len(w.mainHeroes) {
					t.Fatal("missing initial weapon call", second, route, first, calls)
				}
				for _, id := range w.mainHeroes {
					h, _ := w.Entity(id)
					if got, kind, ok := h.RequestedAttackTarget(); !ok || kind != AttackTargetUnit || got != last {
						t.Fatal("lost last order", second, route, id, first, last, got, ok)
					}
				}
				if last == 2 {
					continue
				}
				var peer *World
				if route == "single" {
					form, err := w.MarshalBinary()
					if err != nil {
						t.Fatal(err)
					}
					peer = reload(w, form)
					if peer.Hash() != w.Hash() {
						t.Fatal("restoring deferred attack", second)
					}
				}
				called := make(map[EntityID]bool)
				for range 12 {
					Step(w, nil)
					calls := checkCalls(last)
					for _, id := range calls {
						called[id] = true
					}
					if peer != nil {
						Step(peer, nil)
						if !slices.Equal(checkCalls(last), calls) || peer.Hash() != w.Hash() {
							t.Fatal("deferred attack diverged after load", second, w.Tick())
						}
					}
					if route == "pass" {
						if got, _, ok := w.entities[0].RequestedAttackTarget(); !ok || got != last {
							break
						}
					} else if len(called) == len(w.mainHeroes) {
						break
					}
				}
				for _, id := range w.mainHeroes {
					if !called[id] {
						t.Fatal("missing deferred weapon call", second, route, id, last, w.Tick())
					}
					h, _ := w.Entity(id)
					got, _, ok := h.RequestedAttackTarget()
					if (ok && got == last) != (answer == 2) || w.HandSets(id)[1].Worn != (answer == 2) {
						t.Fatal("deferred weapon", second, route, id, got, ok, answer)
					}
				}
			}
		}
		answer = 2
		for _, replacement := range []string{"missing", "dead", "off map", "invisible", "wrong player", "self", "script"} {
			ordinary := makeWorld(true)
			bow := ordinary.weaponOptions(0)[1]
			ordinary.applyHandSet(HandSetOrder(SelfSlot, 1, HandSetTake, 2, 0))
			ordinary.SetRules(ordinary.Rules().WithDecision(ruleWeapon, RuleDecision{}))
			if !ordinary.HandSets(1)[1].Worn || !ordinary.SetCombat(1, bow.combat) {
				t.Fatal("control fighter could not equip the bow")
			}
			listener := makeWorld(true)
			for _, w := range []*World{ordinary, listener} {
				next := Attack(1, 2)
				switch replacement {
				case "missing":
					next = Attack(1, 99)
				case "dead":
					w.entities[1].HP = -1
				case "off map", "script":
					w.entities[1].OffMap = true
				case "invisible":
					if !w.attachEffect(2, 2, SpellRule{ID: w.hidingSpell()}, EffectInvisible, 1, 30, EffectDuration) || !w.invisibleToActor(0, 1) {
						t.Fatal("visible second victim")
					}
				case "wrong player":
					next.Player = 2
				case "self":
					next = Attack(1, 1)
				}
				if replacement == "script" {
					if w.rules.Listens(ruleWeapon) {
						w.beginWeaponTurn(nil)
					}
					w.cmdGroupAttack(ScriptInstant{HasUnit: true, Unit: 3, Group: partyGroup})
					w.cmdGroupAttack(ScriptInstant{HasUnit: true, Unit: 2, Group: partyGroup})
				} else {
					Step(w, []Command{Attack(1, 3), next})
				}
			}
			want, wantKind, present := ordinary.entities[0].RequestedAttackTarget()
			got, kind, ok := listener.entities[0].RequestedAttackTarget()
			if ok != present || ok && (got != want || kind != wantKind) {
				t.Fatal("weapon choice changed the order", second, replacement, got, kind, ok, want, wantKind, present)
			}
			if len(asked) != 1 || asked[0].WeaponPhase != "attack" || asked[0].Enemy.ID != 3 || !listener.HandSets(1)[1].Worn {
				t.Fatal("lost weapon choice", second, replacement, asked)
			}
		}
		for _, manual := range []Command{HandSetOrder(SelfSlot, 1, HandSetTake, 1, 0), Unequip(1, 1), Equip(1, 0, 1)} {
			w := makeWorld(true)
			Step(w, []Command{Attack(1, 2), Attack(1, 3), manual})
			if got, _, ok := w.entities[0].RequestedAttackTarget(); len(asked) != 0 || ok && got == 3 {
				t.Fatal("manual change deferred a weapon choice", second, manual, asked)
			}
		}
		for _, automatic := range []string{"ranking", "reacquire"} {
			w := makeWorld(true)
			answer = 0
			w.entities[0].HasAttackTarget, w.entities[0].AttackTarget = true, 3
			w.entities[1].Y, w.entities[1].Domain = 7, DomainAir
			w.entities[2].X = 12
			w.beginWeaponTurn(nil)
			if automatic == "ranking" {
				w.chooseTarget(0, []int{1}, orderStandGround, targetGroupScore)
			} else {
				w.reacquisitionVictim(0)
			}
			w.advanceAttack(0, nil)
			if len(asked) != 1 || asked[0].Enemy.ID != 2 || w.entities[0].HasAttackTarget {
				t.Fatal("automatic choice kept an unusable order", second, automatic, asked)
			}
		}
		answer = 2
		onlyIfNeeded = false
		w := makeWorld(true)
		Step(w, []Command{Attack(1, 3)})
		check(w)
		if len(asked) != 1 || asked[0].Enemy.ID != 3 || asked[0].Distance != 3 || asked[0].Held.Allowed ||
			asked[0].Sets[0].Allowed || asked[0].Sets[0].Reach != 1 || !asked[0].Sets[1].Allowed || asked[0].Sets[1].Reach != 6 {
			t.Fatal("ordered enemy", asked)
		}
		nextSwing := false
		for range 120 {
			before := w.entities[0]
			asked = nil
			Step(w, nil)
			if len(asked) > 1 || before.swingBegun() && len(asked) > 0 {
				t.Fatal("decision during swing", asked)
			}
			if before.AttackPhase == AttackBoundaryTwo && len(asked) == 1 && asked[0].Enemy.ID == 3 {
				nextSwing = true
				break
			}
		}
		if !nextSwing || asked[0].WeaponPhase != "attack" {
			t.Fatal("no next swing", asked)
		}
		for _, transfer := range []bool{false, true} {
			w = makeWorld(true, 4, 5, 6, 7)
			orders := []Command{Attack(1, 3), Attack(4, 3), Attack(5, 3), Attack(6, 3)}
			if transfer {
				last := &w.entities[indexOfEntity(w.entities, 7)]
				last.HasAttackTarget, last.AttackTarget, last.AttackPhase = true, 2, AttackBoundaryTwo
				last.HasPendingAttackTarget, last.PendingAttackTarget = true, 3
			} else {
				orders = append(orders, Attack(7, 3))
			}
			Step(w, orders)
			if len(asked) != 5 {
				t.Fatal("group calls", transfer, asked)
			}
			for _, id := range w.mainHeroes {
				member, ok := w.Entity(id)
				if !ok || !member.HasAttackTarget || member.AttackTarget != 3 || member.HasPendingAttackTarget || !w.HandSets(id)[1].Worn {
					t.Fatal("group lost flyer", transfer, id, member.AttackTarget, asked)
				}
			}
		}
		w = makeWorld(true)
		w.bookCasts = []bookCast{{Caster: 3, Target: 1, Phase: bookCharging}}
		w.beginWeaponTurn(nil)
		w.attackVeto(0, 1, true)
		if len(asked) != 1 || asked[0].Enemy.ID != 2 || !asked[0].Casting {
			t.Fatal("caster behind the enemy", asked)
		}
		w = makeWorld(true)
		w.entities[0].HasAttackTarget, w.entities[0].AttackTarget, w.entities[0].PursuitIdle = true, 2, true
		w.entities[1].Y = 9
		w.beginWeaponTurn(nil)
		w.advanceAttack(0, nil)
		if len(asked) != 1 || asked[0].Enemy.ID != 2 || asked[0].WeaponPhase != "attack" || !w.HandSets(1)[1].Worn {
			t.Fatal("idle pursuit", asked)
		}
		for _, busy := range []string{"stone", "book", "scroll"} {
			w = makeWorld(true)
			switch busy {
			case "stone":
				w.attached = []ActiveEffect{{Target: 1, Spell: w.stoneCurseSpell(), Kind: EffectAbsorption, Mode: EffectDuration, Remaining: 200}}
			case "book":
				w.bookCasts = []bookCast{{Caster: 1, Target: 2, Phase: bookCharging}}
			case "scroll":
				w.scrollCasts = []ScrollCast{{Caster: 1, Target: 2, Started: true}}
			}
			w.beginWeaponTurn(nil)
			w.applyCommands([]Command{Attack(1, 3)}, nil)
			if !w.entities[0].HasAttackTarget || w.entities[0].AttackTarget != 3 || len(asked) != 0 {
				t.Fatal("order while busy", busy, asked)
			}
			w.attached, w.bookCasts, w.scrollCasts = nil, nil, nil
			for range 32 {
				Step(w, nil)
				if len(asked) != 0 {
					break
				}
			}
			check(w)
		}
		w = makeWorld(true)
		Step(w, []Command{Attack(1, 3), HandSetOrder(SelfSlot, 1, HandSetTake, 1, 0)})
		if len(asked) != 0 || !w.HandSets(1)[0].Worn {
			t.Fatal("manual choice", asked)
		}
		w = makeWorld(true)
		w.entities[1].OffMap = true
		w.beginWeaponTurn(nil)
		if got := w.reacquisitionVictim(0); got != 2 || !w.HandSets(1)[1].Worn {
			t.Fatal("extended reach", got, asked)
		}
		w = makeWorld(true)
		w.beginWeaponTurn(nil)
		w.attackVeto(0, 0, true)
		w.entities[2].Owner = SelfSlot
		w.attackVeto(0, 2, true)
		if len(asked) != 0 {
			t.Fatal("friendly target", asked)
		}
		for _, reply := range []int64{0, 1, 2} {
			answer = reply
			w = makeWorld(true)
			Step(w, []Command{Attack(1, 3)})
			if len(asked) != 1 || asked[0].Enemy.ID != 3 || (w.entities[0].HasAttackTarget && w.entities[0].AttackTarget == 3) != (reply == 2) {
				t.Fatal("order and fallback", reply, asked, w.entities[0].AttackTarget)
			}
			if reply == 1 && !slices.Equal(refused, []string{"set cannot hit this enemy"}) {
				t.Fatal("unusable sword", refused)
			}

			w = makeWorld(true)
			w.beginWeaponTurn(nil)
			at := w.chooseTarget(0, []int{2}, orderStandGround, targetGroupScore)
			if len(asked) != 1 || (at == 2) != (answer == 2) || w.HandSets(1)[1].Worn != (answer == 2) {
				t.Fatal("standing choice", answer, at, asked)
			}
		}
		w = makeWorld(true)
		w.beginWeaponTurn(nil)
		w.cmdGroupAttack(ScriptInstant{HasUnit: true, Unit: 3, Group: partyGroup})
		check(w)
		if len(asked) != 1 {
			t.Fatal("group", asked)
		}
		w = makeWorld(true)
		if second {
			weapon := w.carried[0][0].Instance()
			weapon.SourceEquipment.Definition.Present = true
			weapon.SourceEquipment.Definition.AttackType = 1
			if w.weaponAllowed(0, 2, weapon, 6) {
				t.Fatal("reach alone admitted a sword")
			}
		}
		if !w.orderAttack(0, 2) {
			t.Fatal("first victim")
		}
		w.entities[0].AttackPhase, w.entities[0].AttackCountdown = AttackRelaxing, 3
		Step(w, []Command{Attack(1, 3)})
		if !w.entities[0].HasPendingAttackTarget || w.entities[0].PendingAttackTarget != 3 || len(asked) != 0 || !w.HandSets(1)[0].Worn {
			t.Fatal("no pending victim", w.entities[0].PendingAttackTarget, asked)
		}
		form, err := w.MarshalBinary()
		if err != nil {
			t.Fatal(err)
		}
		joined := makeWorld(true)
		if err := joined.RestoreSession(form, w.SessionWords()); err != nil {
			t.Fatal(err)
		}
		bind(joined, []EntityID{1})
		loaded := reload(w, form)
		if w.Hash() != joined.Hash() || w.Hash() != loaded.Hash() {
			t.Fatal("restoring the pending attack", second)
		}
		for range 16 {
			for _, peer := range []*World{w, joined, loaded} {
				Step(peer, nil)
			}
			if w.Hash() != joined.Hash() || w.Hash() != loaded.Hash() {
				t.Fatal("continuation diverged", second, w.Tick())
			}
		}
		check(w)
		plain, other := makeWorld(false), makeWorld(false)
		other.SetWearRule(w.wearRule)
		other.SetHandCombat(w.handCombat)
		for n := range 120 {
			var cmds []Command
			if n == 0 {
				cmds = []Command{Attack(1, 3)}
			}
			Step(plain, cmds)
			Step(other, cmds)
			if plain.Hash() != other.Hash() {
				t.Fatal("without a listener", second, n)
			}
		}
	}
}
