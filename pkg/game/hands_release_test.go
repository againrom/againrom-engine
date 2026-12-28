package game

import (
	"fmt"
	"path/filepath"
	"reflect"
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
	step := func(cmd sim.Command) {
		mw.pending = append(mw.pending, cmd)
		mw.tickStep(nil, false)
	}
	sets := func() [2]sim.HandSetView {
		defer mw.bindHandRule()()
		return w.HandSets(id)
	}
	for k, code := range []uint16{witnessSword, witnessBow} {
		item := mapload.ItemInstanceFromCode(code, f.Table)
		if !w.CheatAddItem(id, sim.StackItem(item, 1)) {
			t.Fatalf("cannot give hero %d item %#x", id, code)
		}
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
		mw.tickStep(nil, false)
	}
	if queued {
		ground := summon(sim.DomainGround, -1)
		click(ground)
		h = releaseEntity(t, mw, id)
		for n := 0; n < 240 && h.AttackPhase != sim.AttackCharging; n++ {
			mw.tickStep(nil, false)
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
	var loaded *mapWorld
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
		assertCurrentWorldEqual(t, w, loaded.world, "pending flyer")
	} else if !h.HasAttackTarget || h.AttackTarget != target || !sets()[1].Worn {
		t.Fatalf("click lost flyer %d: target %d, sets %+v", target, h.AttackTarget, sets())
	}
	match := fmt.Sprintf("on_weapon hero %d enemy %d ", id, target)
	switched := false
	for range 1200 {
		h = releaseEntity(t, mw, id)
		shot := h.HasAttackTarget && h.AttackTarget == target && h.AttackPhase == sim.AttackCharging &&
			h.AttackCountdown <= 1 && h.Reach > 1 && sets()[1].Worn
		hp := releaseEntity(t, mw, target).HP
		mw.tickStep(nil, false)
		if loaded != nil {
			if shot {
				shooter := releaseEntity(t, loaded, id)
				items, ok := loaded.world.EquippedItems(id)
				if !ok || items[0].Code != witnessBow || !shooter.HasAttackTarget || shooter.AttackTarget != target {
					t.Fatal("loaded hero lost bow or flyer")
				}
			}
			loaded.tickStep(nil, false)
			switched = switched || sets()[1].Worn
			if switched {
				// Only the loaded hero records the weapon modifier in NativeBasis when switching sets.
				for _, actor := range []sim.EntityID{id, target} {
					want := releaseEntity(t, mw, actor)
					got := releaseEntity(t, loaded, actor)
					got.NativeBasis = want.NativeBasis
					if !reflect.DeepEqual(want, got) {
						t.Fatalf("tick %d after LOAD: actor %d differs outside NativeBasis", w.Tick(), actor)
					}
				}
			} else if a, b := w.Hash(), loaded.world.Hash(); a != b {
				t.Fatalf("tick %d after LOAD: %x / %x", w.Tick(), a, b)
			}
		}
		if after := releaseEntity(t, mw, target).HP; shot && after < hp {
			if !slices.ContainsFunc(trace, func(s string) bool { return strings.Contains(s, match) && strings.HasSuffix(s, "-> set 2") }) {
				t.Fatal("missing bow decision", trace)
			}
			t.Logf("mission 10 hero %d hit flyer %d with bow, HP %d to %d", id, target, hp, after)
			return
		}
	}
	t.Fatal("no bow damage", trace)
}
