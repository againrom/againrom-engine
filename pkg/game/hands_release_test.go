package game

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
)

func TestReleaseHandsExampleInTheFirstMission(t *testing.T) {
	entries, err := mod.Resolve(filepath.Join("..", "..", "docs", "mods", "examples"), []string{"hands"})
	if err != nil {
		t.Fatal(err)
	}
	for _, queued := range []bool{false, true} {
		t.Run(fmt.Sprintf("queued=%t", queued), func(t *testing.T) {
			fightWithHands(t, entries, queued)
		})
	}
}

func fightWithHands(t *testing.T, entries []mod.Entry, queued bool) {
	t.Helper()
	var trace []string
	f, app := startCombatExample(t, entries, func(s string) { trace = append(trace, s) })
	t.Cleanup(app.StopAudio)
	mw := f.live
	w, id := mw.world, mw.mission.ids[0]
	var loaded *mapWorld
	step := func(cmds ...sim.Command) {
		t.Helper()
		mw.pending = append(mw.pending, cmds...)
		mw.tickStep(nil, false)
		if loaded != nil {
			loaded.pending = append(loaded.pending, cmds...)
			loaded.tickStep(nil, false)
			if a, b := w.Hash(), loaded.world.Hash(); a != b {
				t.Fatalf("tick %d after LOAD: %x / %x", w.Tick(), a, b)
			}
		}
	}
	sets := func() [2]sim.HandSetView {
		defer mw.bindHandRule()()
		return w.HandSets(id)
	}
	give := func(code uint16) sim.ItemInstance {
		t.Helper()
		// Like the console, supply the numbers for codes the map never declared.
		item := mapload.SourceConstructedItem(mapload.ItemInstanceFromCode(code, f.Table), f.Table)
		if item.SourceEquipment.Class == 0 || !w.CheatAddItem(id, sim.StackItem(item, 1)) {
			t.Fatalf("cannot give hero %d item %#x", id, code)
		}
		return item
	}
	for k, code := range []uint16{witnessSword, witnessBow} {
		give(code)
		stacks, _ := w.CarriedStacks(id)
		for range len(stacks) + 2 {
			step(sim.HandSetOrder(mw.localSlot, id, sim.HandSetNext, k+1, 0))
			if sets()[k].Weapon.Code == code {
				break
			}
		}
		if v := sets()[k]; !v.Ready || v.Weapon.Code != code {
			t.Fatalf("set %d: %+v", k+1, v)
		}
	}
	step(sim.HandSetOrder(mw.localSlot, id, sim.HandSetTake, 1, 0))
	h := releaseEntity(t, mw, id)
	if !sets()[0].Worn || h.Reach != 1 {
		t.Fatalf("sword reach %d sets %+v", h.Reach, sets())
	}
	// letGo ends the hold of a change by hand, as the end of the fight does.
	letGo := func() {
		t.Helper()
		rows := w.SavedHandSets()
		if len(rows) == 0 || rows[0].Hold == 0 {
			t.Fatal("a change by hand is not held", rows)
		}
		for i := range rows {
			rows[i].Hold = 0
		}
		if err := w.SeatHandSets(rows); err != nil {
			t.Fatal(err)
		}
	}
	// The hero may have held this sword before the order, which then changed
	// nothing and holds nothing.
	if rows := w.SavedHandSets(); len(rows) != 0 && rows[0].Hold != 0 {
		letGo()
	}
	var owner uint32
	relations := w.Relations()
	for _, e := range w.Entities() {
		if e.Owner != 0 && relations.Hostile(h.Owner, e.Owner) {
			owner = e.Owner
			break
		}
	}
	if owner == 0 {
		t.Fatal("no hostile owner")
	}
	summon := func(domain sim.Domain, dx int32) sim.Entity {
		t.Helper()
		var foe sim.SpellCreature
		units := f.Table.Units
		for row := 1; row < units.Len() && row <= 255; row++ {
			name := units.EntryName(row)
			c, err := mapload.CheatCreature(name, false, f.Table, mapload.DifficultyNormal)
			e := c.Actor
			if err != nil || e.Domain != domain || !e.Alive() || e.HP <= 0 || e.Undying || e.TokenSize > 1 || e.Humanoid {
				continue
			}
			if foe.Actor.HP == 0 || e.Absorption < foe.Actor.Absorption || e.Absorption == foe.Actor.Absorption && e.Defence < foe.Actor.Defence {
				foe = c
			}
		}
		if foe.Actor.HP == 0 {
			t.Fatalf("no installed foe for domain %d", domain)
		}
		foe.Actor.Owner, foe.Actor.ActorLoad.Source.HasOwner = owner, true
		hero := releaseEntity(t, mw, id)
		target, err := w.ChatSummon(foe.Actor, foe.Pack, foe.Worn, hero.X, hero.Y, foe.Positions...)
		if err != nil {
			t.Fatal(err)
		}
		mw.rememberCreatedActor(target, foe.Name)
		if err := w.HeadlessPlace(target, hero.X+dx, hero.Y); err != nil {
			t.Fatal(err)
		}
		return releaseEntity(t, mw, target)
	}
	click := func(foe sim.Entity) {
		t.Helper()
		mw.push()
		mw.view.ClearMissionTip()
		mw.stopped = true
		before := w.Tick()
		minimapDismissNotices(t, app)
		if w.Tick() != before {
			t.Fatalf("closing notices advanced the fight from tick %d to %d", before, w.Tick())
		}
		clickMissionAttack(t, app, mw, id, foe)
		mw.stopped = false
		if cmd := mw.pending[0]; cmd.Entity != id || sim.EntityID(cmd.X) != foe.ID {
			t.Fatalf("click missed %d: %+v", foe.ID, cmd)
		}
		step()
	}
	var shield sim.ItemInstance
	if queued {
		shield = give(0x0222)
		ground := summon(sim.DomainGround, -1)
		click(ground)
		h = releaseEntity(t, mw, id)
		for n := 0; n < 240 && h.AttackPhase != sim.AttackCharging; n++ {
			step()
			h = releaseEntity(t, mw, id)
		}
		if !h.HasAttackTarget || h.AttackPhase != sim.AttackCharging || h.AttackTarget != ground.ID || !sets()[0].Worn {
			t.Fatalf("no sword swing at %d, target %d phase %d", ground.ID, h.AttackTarget, h.AttackPhase)
		}
	}
	air := summon(sim.DomainAir, 3)
	target := air.ID
	trace = nil
	click(air)
	h = releaseEntity(t, mw, id)
	if queued {
		if !h.HasPendingAttackTarget || h.PendingAttackTarget != target || !sets()[0].Worn {
			t.Fatalf("pending flyer %d, want %d with sword still worn", h.PendingAttackTarget, target)
		}
		store := SaveStore{Dir: t.TempDir()}
		save, _, _ := f.SaveSeams(store, OriginalStore{}, nil)
		name, err := save(true)
		if err != nil {
			t.Fatal("SAVE", err)
		}
		cold := combatExampleFront(t, entries, nil)
		_, _, load := cold.SaveSeams(store, OriginalStore{}, nil)
		open, town, err := load(localOriginalSaveToken(name))
		if err != nil || town {
			t.Fatalf("LOAD town=%t error=%v", town, err)
		}
		back := cold.App("hands loaded")
		t.Cleanup(back.StopAudio)
		back.Layout(1024, 768)
		if err := back.OpenMission(open); err != nil {
			t.Fatal(err)
		}
		loaded = cold.live
		if got := releaseEntity(t, loaded, id); !got.HasPendingAttackTarget || got.PendingAttackTarget != target {
			t.Fatalf("LOAD lost queued flyer %d", target)
		}
		if a, b := w.Hash(), loaded.world.Hash(); a != b {
			t.Fatalf("LOAD changed the World with the queued flyer: %x / %x", a, b)
		}
	} else if !h.HasAttackTarget || h.AttackTarget != target || !sets()[1].Worn {
		t.Fatalf("click lost flyer %d: target %d, sets %+v", target, h.AttackTarget, sets())
	}
	match := fmt.Sprintf("on_weapon hero %d enemy %d ", id, target)
	for range 1200 {
		h = releaseEntity(t, mw, id)
		shot := h.HasAttackTarget && h.AttackTarget == target && h.AttackPhase == sim.AttackCharging &&
			h.AttackCountdown <= 1 && h.Reach > 1 && sets()[1].Worn
		hp := releaseEntity(t, mw, target).HP
		if loaded != nil && shot {
			shooter := releaseEntity(t, loaded, id)
			items, ok := loaded.world.EquippedItems(id)
			if !ok || items[0].Code != witnessBow || !shooter.HasAttackTarget || shooter.AttackTarget != target {
				t.Fatal("loaded hero lost bow or flyer")
			}
		}
		step()
		if after := releaseEntity(t, mw, target).HP; shot && after < hp {
			if !slices.ContainsFunc(trace, func(s string) bool { return strings.Contains(s, match) && strings.HasSuffix(s, "-> set 2") }) {
				t.Fatal("missing bow decision", trace)
			}
			t.Logf("mission 10 hero %d hit flyer %d with bow, HP %d to %d", id, target, hp, after)
			if loaded != nil {
				step(sim.HandSetOrder(mw.localSlot, id, sim.HandSetTake, 1, 0))
				if !sets()[0].Worn {
					t.Fatal("hero did not return to set 1")
				}
				at := mw.packIndex(id, shield)
				if at < 0 {
					t.Fatal("shield missing from pack")
				}
				step(sim.Equip(id, sim.ItemSlot(at), 2))
				for _, world := range []*sim.World{w, loaded.world} {
					items, ok := world.EquippedItems(id)
					if !ok || items[0].Code != witnessSword || items[1].Code != shield.Code {
						t.Fatalf("expected sword and shield, got %#x and %#x", items[0].Code, items[1].Code)
					}
				}
				return
			}
			// By his own hand he takes the sword in the fight. A flyer that the
			// sword cannot reach leaves it there until the hold ends.
			next := summon(sim.DomainAir, 3).ID
			step(sim.HandSetOrder(mw.localSlot, id, sim.HandSetTake, 1, 0))
			step(sim.Attack(id, next))
			for n := range 40 {
				if !sets()[0].Worn {
					t.Fatalf("the mod took the sword %d steps after the hand", n)
				}
				step()
			}
			letGo()
			step(sim.Attack(id, next))
			for n := 0; n < 240 && !sets()[1].Worn; n++ {
				step()
			}
			if !sets()[1].Worn {
				t.Fatal("the mod chose no bow after the hold", trace)
			}
			return
		}
	}
	t.Fatal("no bow damage", trace)
}
