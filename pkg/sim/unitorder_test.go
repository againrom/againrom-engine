package sim

import (
	"encoding/binary"
	"fmt"
	"slices"
	"testing"
)

func oneRuleCall(run func(RuleEvent)) RuleDecision {
	return RuleDecision{Calls: 1, Decide: func(e RuleEvent, _ bool) int64 {
		run(e)
		return 0
	}}
}

type stepItemWords struct{ eventWords }

func (stepItemWords) ItemWord(item *ItemInstance) string {
	if item.Code == 5 && len(item.Effects) != 0 {
		return "enchanted sabre"
	}
	return map[uint16]string{
		1: "sword", 2: "shield", 3: "bow", 4: "ring", 5: "sabre", 0x101: "axe", 0x102: "claws",
		0xe07: "potion", 0xe10: "teleport", 0xe12: "scroll", 0xe17: "book",
	}[item.Code]
}

type stepItemLog []string

func (log *stepItemLog) listen(t *testing.T, w *World, kind ruleEventKind, calls uint16) {
	*log = nil
	w.SetScriptWords(stepItemWords{})
	w.SetRules(w.Rules().WithDecision(kind, RuleDecision{Calls: calls, Decide: func(e RuleEvent, over bool) int64 {
		if over {
			*log = append(*log, "over")
			return 0
		}
		if e.NoHero || !e.NoEnemy || len(e.Party) != 0 || e.Act == nil {
			t.Fatal("wrong item event", e)
		}
		if kind == ruleItemUsed {
			*log = append(*log, fmt.Sprint(e.Hero.ID, " ", e.Item, " ", e.Healed))
		} else {
			*log = append(*log, fmt.Sprint(e.Hero.ID, " ", e.PutOn, " ", e.TakenOff))
		}
		return 0
	}}))
}

func TestScriptUnitOrders(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		world := func(t *testing.T) *World {
			hero := asFighter(1, SelfSlot, 20, 20)
			hero.TypeID = 1
			return scriptCastWorld(t, second, false, hero, asFoe(2, 22, 20), asFoe(3, 50, 50))
		}
		actor := onUnit(2).Unit
		aim := func(word string, at spellPlace) scriptUnitOrder {
			return scriptUnitOrder{Word: word, At: at, Aimed: true}
		}
		// The item handler runs after the units and before closeStep.
		atFacts := func(w *World, decision RuleDecision) {
			w.SetScriptWords(stepItemWords{})
			w.SetRules(w.Rules().WithDecision(ruleItemUsed, decision))
			w.carried[0] = []ItemStack{StackItem(testPotion(), 1)}
			Step(w, []Command{UsePotion(1, 0)})
		}
		for _, tc := range []struct {
			order  scriptUnitOrder
			number int32
			target EntityID
			x, y   int32
		}{
			{scriptUnitOrder{Word: "none"}, 0, 0, 0, 0},
			{scriptUnitOrder{Word: "guard"}, 1, 0, 0, 0},
			{scriptUnitOrder{Word: "stand"}, 3, 0, 0, 0},
			{scriptUnitOrder{Word: "roam"}, 17, 0, 0, 0},
			{aim("move", onCell(27, 21)), 4, 0, 27, 21},
			{aim("attack_move", onCell(27, 21)), 5, 0, 27, 21},
			{aim("patrol", onCell(27, 21)), 14, 0, 27, 21},
			{aim("move", onUnit(3)), 4, 0, 50, 50},
			{aim("attack_move", onUnit(3)), 5, 0, 50, 50},
			{aim("patrol", onUnit(3)), 14, 0, 50, 50},
			{aim("attack", onUnit(1)), 10, 1, 0, 0},
			{aim("defend", onUnit(3)), 11, 3, 0, 0},
			{aim("follow", onUnit(3)), 15, 3, 0, 0},
		} {
			t.Run(tc.order.Word, func(t *testing.T) {
				w, ref := world(t), world(t)
				for _, v := range []*World{w, ref} {
					atFacts(v, oneRuleCall(func(e RuleEvent) {
						if v == w {
							before := w.Hash()
							if why, err := e.Act.OrderUnit(actor, tc.order); err != nil || why != "" || w.Hash() != before || len(w.scripted.orders) != 1 {
								t.Fatalf("order in handler: %q, %v, queued %d", why, err, len(w.scripted.orders))
							}
						}
						if tc.order.At.OnUnit && tc.target == 0 {
							v.teleportUnit(2, 42, 45, nil)
						}
						// The map order goes through the normal close. The queued one runs after it.
						if v == ref {
							v.cmdGroupOrder(ScriptInstant{Op: unitOrderOp, Unit: 2, HasUnit: true, Unit2: tc.target, HasUnit2: tc.target != 0,
								Args: [scriptParams]int32{tc.number, tc.x, tc.y}})
						}
					}))
				}
				if len(w.scripted.orders) != 0 || w.Hash() != ref.Hash() || w.entities[1].CommandGroup == 0 {
					t.Fatal("the state available to save differs from the map order")
				}
				for step := 1; step <= 50; step++ {
					Step(w, nil)
					Step(ref, nil)
					if (step == 1 || step == 50) && w.Hash() != ref.Hash() {
						t.Fatalf("differs from the map after %d steps", step)
					}
				}
			})
		}

		t.Run("attack replaces idle residue", func(t *testing.T) {
			w := world(t)
			const key = 0x3000
			atFacts(w, oneRuleCall(func(e RuleEvent) {
				w.entities[0].SourceBinding = SourceBinding{Class: 1, ArchiveIndex: 1, Identity: key}
				w.entities[0].ActorLoad = ActorLoad{Present: true, Source: SourceActor{Class: 1}}
				w.entities[1].clearAttack()
				w.entities[1].HeldOrder = HeldOrder{Kind: HeldOrderResidue, Countdown: 5}
				if why, err := e.Act.OrderUnit(actor, aim("attack", onUnit(1))); why != "" || err != nil {
					t.Fatal(why, err)
				}
			}))
			o := w.savedOrder(2)
			if o == nil || binary.LittleEndian.Uint32(o.Raw[0xc:]) != key || w.entities[1].HeldOrder.Kind != HeldOrderNone {
				t.Fatal("stale attack target or idle residue", o, w.entities[1].HeldOrder)
			}
			if cold := mustUnmarshal(t, mustMarshal(t, w)); cold.Hash() != w.Hash() {
				t.Fatal("attack changed across an immediate reload")
			}
		})
		if second {
			t.Run("stand replaces loaded cast", func(t *testing.T) {
				w := world(t)
				atFacts(w, oneRuleCall(func(e RuleEvent) {
					row := SavedCommand{Entity: 2, Bytes: make([]byte, SavedCommandLen)}
					row.Bytes[8] = CastOrderKind(false)
					if err := w.ImportSavedCommands([]SavedCommand{row}); err != nil {
						t.Fatal(err)
					}
					w.entities[1].PendingOrder = PendingOrder{Kind: PendingActorCast, Target: 1, Spell: 1}
					if why, err := e.Act.OrderUnit(actor, scriptUnitOrder{Word: "stand"}); why != "" || err != nil {
						t.Fatal(why, err)
					}
				}))
				if w.entities[1].PendingOrder.Kind != PendingNone || !w.savedCommands[0].Ordered {
					t.Fatal("stand left a loaded cast")
				}
			})
			t.Run("stop releases the next cell", func(t *testing.T) {
				foe := footprintUnit(2, 14, 10, 1, DomainGround)
				foe.Owner = asSide
				w := footprintWorld(t, footprintUnit(1, 10, 10, 1, DomainGround), foe)
				atFacts(w, oneRuleCall(func(e RuleEvent) {
					mover := &w.entities[1]
					mover.HasTarget, mover.TargetX, mover.TargetY = true, 16, 10
					mover.Walk.list(cell{15, 10})
					if why, err := e.Act.OrderUnit(actor, scriptUnitOrder{Word: "none"}); why != "" || err != nil {
						t.Fatal(why, err)
					}
				}))
				if w.entities[1].HasTarget || w.entities[1].CommandGroup == 0 {
					t.Fatal("the walker did not stop")
				}
				checkFootprints(t, w, "after the stop")
			})
		}

		t.Run("refusals", func(t *testing.T) {
			w := world(t)
			event := eventAct{w: w, event: &RuleEvent{}}
			press := eventAct{w: w, player: SelfSlot, event: &RuleEvent{Units: &ScriptUnits{w: w, viewer: SelfSlot, player: SelfSlot}}}
			refuse := func(a eventAct, unit eventTarget, o scriptUnitOrder, want string) {
				t.Helper()
				before := w.Hash()
				why, err := a.OrderUnit(unit, o)
				if err != nil {
					why = "error"
				}
				if why != want || len(w.scripted.orders) != 0 || w.Hash() != before {
					t.Fatalf("%+v for %+v: %q %v, want %q without a change", o, unit, why, err, want)
				}
			}
			guard := scriptUnitOrder{Word: "guard"}
			party := eventTarget{Recipient: RuleRecipient{ID: 2, Party: true}}
			refuse(event, actor, scriptUnitOrder{Word: "unknown"}, "error")
			refuse(event, actor, scriptUnitOrder{Word: "move"}, "error")
			refuse(event, actor, aim("guard", onUnit(1)), "error")
			refuse(event, actor, aim("attack", onCell(22, 21)), "error")
			refuse(event, party, guard, "unit")
			refuse(event, onUnit(99).Unit, guard, "unit")
			refuse(press, onUnit(3).Unit, guard, "unit")
			refuse(press, onUnit(1).Unit, guard, "owner")
			refuse(event, actor, aim("attack", onUnit(2)), "target")
			refuse(event, actor, aim("follow", onUnit(99)), "target")
			refuse(press, actor, aim("move", onUnit(3)), "target")
			refuse(press, actor, aim("move", onCell(50, 50)), "cell")
			refuse(event, actor, aim("patrol", onCell(-1, 4)), "cell")
			w.entities[2].OffMap = true
			refuse(event, onUnit(3).Unit, guard, "unit")
			refuse(event, actor, aim("defend", onUnit(3)), "target")
			w.entities[2].OffMap, w.entities[2].HP = false, 0
			refuse(event, onUnit(3).Unit, guard, "unit")
			refuse(event, actor, aim("move", onUnit(3)), "target")
			w.entities[1].Group, w.entities[1].CommandGroup = 7, 9
			for _, group := range []uint32{7, 9} {
				w.script = &Script{checks: []ScriptCheck{groupCheck(0, group)}}
				refuse(event, actor, aim("attack", onUnit(99)), "mission")
			}
			w.script = &Script{checks: []ScriptCheck{{HasUnit: true, Unit: 2}}}
			if why, err := press.OrderUnit(actor, guard); why != "" || err != nil {
				t.Fatal("visible unit named by a check", why, err)
			}
		})

		for _, tc := range []struct {
			change string
			id     uint32
		}{{"fall", 2}, {"fall", 3}, {"remove", 2}, {"remove", 3}, {"owner", 2}, {"leave", 3}} {
			t.Run(fmt.Sprint(tc.change, tc.id), func(t *testing.T) {
				w, ref := world(t), world(t)
				for _, v := range []*World{w, ref} {
					v.SetRules(v.Rules().WithDecision(ruleMissionStarted, oneRuleCall(func(e RuleEvent) {
						if v == w {
							for _, word := range []string{"follow", "move"} {
								if why, err := e.Act.OrderUnit(actor, aim(word, onUnit(3))); why != "" || err != nil {
									t.Fatal(word, why, err)
								}
							}
						}
						switch tc.change {
						case "fall":
							if n, why := harmUnit(t, e.Act, tc.id, harmOf(3000, 0)); why != "" || n == 0 {
								t.Fatal(n, why)
							}
						case "remove":
							if why, err := e.Act.RemoveUnit(onUnit(tc.id).Unit); why != "" || err != nil {
								t.Fatal(why, err)
							}
						case "owner":
							v.handOverSaved(1, SelfSlot)
						case "leave":
							v.takeOffMap(2)
						}
					})))
					Step(v, nil)
				}
				if w.Hash() != ref.Hash() || len(w.scripted.orders) != 0 {
					t.Fatal("an order survived the change")
				}
			})
		}

		t.Run("replay", func(t *testing.T) {
			w, peer := world(t), world(t)
			call := oneRuleCall(func(e RuleEvent) {
				for _, o := range []scriptUnitOrder{{Word: "guard"}, aim("move", onCell(25, 30))} {
					if why, err := e.Act.OrderUnit(actor, o); why != "" || err != nil {
						t.Fatal(o, why, err)
					}
				}
			})
			r := w.Rules().WithDecision(ruleMissionSecond, call)
			w.SetRules(r)
			peer.SetRules(r)
			atFacts(w, call)
			atFacts(peer, call)
			ref := world(t)
			atFacts(ref, oneRuleCall(func(RuleEvent) {
				for _, args := range [][scriptParams]int32{{1}, {4, 25, 30}} {
					ref.cmdGroupOrder(ScriptInstant{Op: unitOrderOp, Unit: 2, HasUnit: true, Args: args})
				}
			}))
			if w.Hash() != ref.Hash() {
				t.Fatal("guard and move did not run in call order")
			}
			loaded := mustUnmarshal(t, mustMarshal(t, w))
			loaded.SetMainHeroes([]EntityID{1})
			loaded.SetRules(w.Rules())
			loaded.SetScriptWords(stepItemWords{})
			for step := 0; step <= 200; step++ {
				if step > 0 {
					Step(w, nil)
					Step(peer, nil)
					Step(loaded, nil)
				}
				if h := w.Hash(); peer.Hash() != h || loaded.Hash() != h {
					t.Fatalf("peers or reload differ after %d steps", step)
				}
			}
		})

		t.Run("unbound source", func(t *testing.T) {
			w := eventActWorld(t, second, true)
			w.sourceDerive = nil
			w.scripted.orders = []pendingUnitOrder{{unit: 2, number: 1}}
			before := w.Hash()
			Step(w, nil)
			if w.Hash() != before || w.scripted.orders != nil {
				t.Fatal("an unbound step carried an order")
			}
		})
	})
}

func TestScriptItemUses(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		var got stepItemLog
		potion := testPotion(ItemEffect{Kind: 6, Operand: 45})
		scroll := ItemInstance{Code: 0xe12, Kind: 4, Effects: []ItemEffect{{Kind: 6, Operand: 25}}}
		for _, saved := range []bool{false, true} {
			t.Run(fmt.Sprint("pack saved ", saved), func(t *testing.T) {
				hero := weakUnit(1, SelfSlot, 20, 20, 40)
				hero.MaxMana = 50
				w := scriptCastWorld(t, second, false, hero)
				w.carried[0] = []ItemStack{StackItem(potion, 1), StackItem(scroll, 2), StackItem(testSpellBook(1), 1)}
				if saved {
					bindOperationsPack(t, w, 0)
				}
				got.listen(t, w, ruleItemUsed, 8)
				Step(w, []Command{ReadBook(1, 0), UsePotion(1, 0), UsePotion(1, 0), UseScroll(1, 0, 1), ReadBook(1, 0)})
				want := []string{"1 potion 45", "1 scroll 15", "1 scroll 0", "1 book 0"}
				if !slices.Equal(got, want) || len(w.carried[0]) != 0 {
					t.Fatalf("uses %v, want %v, pack %v", got, want, w.carried[0])
				}
				w = scrollQueueWorld(t, second, 2)
				if saved {
					bindOperationsPack(t, w, 0)
				}
				got.listen(t, w, ruleItemUsed, 8)
				Step(w, []Command{UseScrollAt(1, 0, CellPoint{X: -1}), UseScrollAt(1, 0, CellPoint{X: 6, Y: 5})})
				asRun(w, 4)
				if !slices.Equal(got, []string{"1 teleport 0"}) || teleportStack(w) != 1 {
					t.Fatal("cast scroll", got, teleportStack(w))
				}
			})
		}
		t.Run("take and refusal", func(t *testing.T) {
			w := eventActWorld(t, second, false)
			w.carried[0] = []ItemStack{StackItem(PlainItem(0x101), 1), StackItem(testSpellBook(1), 1)}
			got.listen(t, w, ruleItemUsed, 1)
			w.SetRules(w.Rules().WithDecision(ruleMissionStarted, oneRuleCall(func(e RuleEvent) {
				if ok, err := e.Act.TakeItem(onUnit(1).Unit, "axe", 1); !ok || err != nil {
					t.Fatal(ok, err)
				}
			})))
			Step(w, []Command{UsePotion(1, 0), ReadBook(1, 99)})
			if len(got) != 0 || len(w.carried[0]) != 1 || w.carried[0][0].Kind != 5 {
				t.Fatal("take or refusal", got, w.carried[0])
			}
		})
		t.Run("call limit", func(t *testing.T) {
			for _, limit := range []uint16{0, 1} {
				w := eventActWorld(t, second, false)
				got.listen(t, w, ruleItemUsed, limit)
				w.carried[0] = []ItemStack{StackItem(potion, 3)}
				Step(w, slices.Repeat([]Command{UsePotion(1, 0)}, 3))
				Step(w, nil)
				if len(got) != int(limit)+1 || got[limit] != "over" {
					t.Fatal("limit", limit, got)
				}
			}
		})
		t.Run("fallen and removed", func(t *testing.T) {
			w := scriptCastWorld(t, second, true, weakUnit(1, SelfSlot, 20, 20, 60), weakUnit(2, asSide, 25, 20, 60))
			got.listen(t, w, ruleItemUsed, 4)
			for i := range w.entities {
				w.carried[i] = []ItemStack{StackItem(potion, 1)}
			}
			w.SetRules(w.Rules().WithDecision(ruleMissionStarted, oneRuleCall(func(e RuleEvent) {
				if !w.usePotion(0, 0) || !w.usePotion(1, 0) {
					t.Fatal("potion refused")
				}
				harmUnit(t, e.Act, 1, harmOf(200, 0))
				if why, err := e.Act.RemoveUnit(onUnit(2).Unit); why != "" || err != nil {
					t.Fatal(why, err)
				}
			})))
			Step(w, nil)
			if !slices.Equal(got, []string{"1 potion 40"}) || w.entities[0].Alive() {
				t.Fatal("uses", got)
			}
		})
	})
}

func TestScriptGearChanges(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		var got stepItemLog
		item := func(code uint16) ItemInstance { return ItemInstance{Code: code, Kind: 2} }
		armed := func(t *testing.T) *World {
			hero := weakUnit(1, SelfSlot, 20, 20, 100)
			hero.ScanRange = sightRings
			w := scriptCastWorld(t, second, false, hero, weakUnit(2, asSide, 22, 24, 5000))
			w.SetWearRule(func(_ bool, item ItemInstance) WearItem {
				return WearItem{Slot: map[uint16]int{1: 1, 2: 2, 3: 1}[item.Code], TwoHanded: item.Code == 3}
			})
			w.equipment[0][0], w.equipment[0][1] = item(1), item(2)
			w.carried[0] = []ItemStack{StackItem(item(3), 1)}
			got.listen(t, w, ruleGearChanged, 4)
			return w
		}
		t.Run("two hands and reload", func(t *testing.T) {
			w := armed(t)
			Step(w, []Command{EquipDisplacing(1, 0, 1, 2)})
			if !slices.Equal(got, []string{"1 [bow] [sword shield]"}) {
				t.Fatal("two hands", got)
			}
			loaded := mustUnmarshal(t, mustMarshal(t, w))
			loaded.SetMainHeroes([]EntityID{1})
			got.listen(t, loaded, ruleGearChanged, 4)
			Step(loaded, nil)
			if len(got) != 0 || loaded.wornItem(0, 1).Code != 3 {
				t.Fatal("first step after load", got)
			}
		})
		enchant := func(t *testing.T) RuleDecision {
			return oneRuleCall(func(e RuleEvent) {
				ref := itemRef{Unit: 1, Worn: true, Change: enchantment{Effect: 15, Amount: 2}}
				if !e.Act.EnchantItem(onUnit(1).Unit, ref, e.Units) {
					t.Fatal("enchant refused")
				}
			})
		}
		t.Run("enchantment in an item handler", func(t *testing.T) {
			w := armed(t)
			w.carried[0] = []ItemStack{StackItem(testPotion(), 1)}
			w.SetRules(w.Rules().WithDecision(ruleItemUsed, enchant(t)))
			Step(w, []Command{UsePotion(1, 0)})
			Step(w, nil)
			if len(got) != 0 || len(w.equipment[0][0].Effects) != 1 {
				t.Fatal("enchantment", got)
			}
		})
		for _, tc := range []struct {
			name string
			slot int
			cmds []Command
			want []string
		}{
			{"replacement", 1, []Command{Equip(1, 0, 1)}, []string{"1 [enchanted sabre] [sword]"}},
			{"moved piece", 5, []Command{Unequip(1, 4), Equip(1, 0, 5)}, nil},
		} {
			t.Run("enchant "+tc.name+" on damage", func(t *testing.T) {
				w := armed(t)
				if tc.slot == 1 {
					w.carried[0] = []ItemStack{StackItem(item(5), 1)}
				} else {
					w.equipment[0] = [EquipSlots]ItemInstance{3: item(4)}
					w.carried[0] = nil
				}
				start := oneRuleCall(func(RuleEvent) { w.hurt(1, 0, harm{cause: lossBlow, amount: 1}) })
				w.SetRules(w.Rules().WithDecision(ruleMissionStarted, start).WithDecision(RuleDamage, enchant(t)))
				Step(w, tc.cmds)
				if !slices.Equal(got, tc.want) || len(w.wornItem(0, tc.slot).Effects) != 1 {
					t.Fatal("gear after enchantment", got, "want", tc.want)
				}
			})
		}
		t.Run("innate weapon", func(t *testing.T) {
			w := armed(t)
			body := PlainItem(0x102)
			body.SourceEquipment.Class, body.SourceEquipment.Definition.Present = SourceWeapon, true
			w.equipment[0][0] = body
			w.carried[0] = []ItemStack{StackItem(item(1), 1)}
			Step(w, []Command{Equip(1, 0, 1)})
			if !slices.Equal(got, []string{"1 [sword] []"}) {
				t.Fatal("innate weapon", got)
			}
		})
		t.Run("added place and effects", func(t *testing.T) {
			w := armed(t)
			const slot = EquipSlots + 4
			w.equipment[0][3], w.carried[0] = item(4), nil
			w.SetPositionRule(func(EntityID, ItemInstance) (string, int) { return "extra", slot })
			Step(w, []Command{Unequip(1, 4), Equip(1, 0, slot)})
			if len(got) != 0 || w.wornItem(0, slot).Code != 4 {
				t.Fatal("ring moved", got)
			}
			ring := item(4)
			ring.Price = 20
			w.carried[0] = []ItemStack{StackItem(ring, 1)}
			Step(w, []Command{Equip(1, 0, slot)})
			if len(got) != 0 || w.wornItem(0, slot).Price != 20 {
				t.Fatal("same word and effects", got)
			}
			ring.Effects = []ItemEffect{{Kind: 15, Operand: 3}}
			w.carried[0] = []ItemStack{StackItem(ring, 1)}
			Step(w, []Command{Equip(1, 0, slot)})
			if !slices.Equal(got, []string{"1 [ring] [ring]"}) {
				t.Fatal("different effects", got)
			}
		})
		t.Run("hand rule", func(t *testing.T) {
			w := armed(t)
			var answer int64
			w.SetRules(w.Rules().WithDecision(ruleWeapon, RuleDecision{Calls: handRuleBatch, Decide: func(e RuleEvent, _ bool) int64 {
				return answer
			}}))
			for _, c := range []Command{HandSetOrder(SelfSlot, 1, HandSetRecord, 1, 0),
				HandSetOrder(SelfSlot, 1, HandSetNext, 2, 0), HandSetOrder(SelfSlot, 1, HandSetNext, 2, 0)} {
				Step(w, []Command{c})
			}
			answer = 2
			Step(w, nil)
			Step(w, nil)
			if w.equipment[0][0].Code != 3 || len(got) != 0 {
				t.Fatal("automatic hand change", w.equipment[0][0].Code, got)
			}
		})
		t.Run("later heroes", func(t *testing.T) {
			w := scriptCastWorld(t, second, false, weakUnit(1, SelfSlot, 20, 20, 100), weakUnit(2, SelfSlot, 25, 20, 100),
				weakUnit(3, SelfSlot, 30, 20, 100), weakUnit(4, SelfSlot, 35, 20, 100), asFoe(5, 50, 50))
			w.SetMainHeroes([]EntityID{1, 2, 3, 4})
			w.SetScriptWords(stepItemWords{})
			w.takeOffMap(2)
			var cmds []Command
			for i, id := range w.mainHeroes {
				w.equipment[i][3] = item(4)
				cmds = append(cmds, Unequip(id, 4))
			}
			start := oneRuleCall(func(RuleEvent) {
				if !w.placeAt(2, 30, 20) {
					t.Fatal("hero did not enter")
				}
			})
			gear := oneRuleCall(func(e RuleEvent) {
				if e.Hero.ID != 1 {
					t.Fatal("unexpected gear event", e.Hero.ID)
				}
				harmUnit(t, e.Act, 2, harmOf(200, 0))
				w.takeOffMap(3)
				if why, err := e.Act.OrderUnit(onUnit(5).Unit, scriptUnitOrder{Word: "stand"}); why != "" || err != nil {
					t.Fatal(why, err)
				}
			})
			w.SetRules(w.Rules().WithDecision(ruleMissionStarted, start).WithDecision(ruleGearChanged, gear))
			Step(w, cmds)
			if w.entities[1].Alive() || !w.wornItem(2, 4).Empty() || !w.entities[3].OffMap || w.entities[4].CommandGroup == 0 {
				t.Fatal("the gear handler or the arriving hero did not act")
			}
		})
		t.Run("call limit", func(t *testing.T) {
			w := scriptCastWorld(t, second, false, weakUnit(1, SelfSlot, 20, 20, 100), weakUnit(2, SelfSlot, 25, 20, 100), weakUnit(3, SelfSlot, 30, 20, 100))
			w.SetMainHeroes([]EntityID{1, 2, 3})
			got.listen(t, w, ruleGearChanged, 1)
			for i := range w.entities {
				w.equipment[i][3] = item(4)
			}
			Step(w, []Command{Unequip(3, 4), Unequip(2, 4), Unequip(1, 4)})
			if !slices.Equal(got, []string{"1 [] [ring]", "over"}) {
				t.Fatal("limit", got)
			}
		})
	})
}
