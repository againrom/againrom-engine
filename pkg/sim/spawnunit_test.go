package sim

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"slices"
	"testing"
)

type spawnWords struct{ ScriptWords }

func (spawnWords) StructureSight(uint16) uint8 { return 0 }

func (spawnWords) Creature(name unitName) (SpellCreature, error) {
	e := asFighter(0, 0, 0, 0)
	e.HP, e.MaxHP, e.DamageBase, e.XPValue, e.AttackCharge, e.TokenSize = 40, 40, 1, 10, 2, 1
	switch name.Name {
	case "walker":
	case "person":
		e.Humanoid, e.TypeID = true, HumanTypeID
	case "flyer":
		e.Domain = DomainAir
	case "large":
		e.TokenSize = 2
	default:
		return SpellCreature{}, errors.New("no such unit")
	}
	return SpellCreature{Name: name.Name, Actor: e}, nil
}

// inEvent runs one function of an event as a step does.
func inEvent(t *testing.T, w *World, run func(RuleEvent)) {
	t.Helper()
	asked := false
	w.scripted.inStep = true
	defer func() { w.scripted.inStep = false }()
	w.ruleCalls = RuleCalls{}
	w.askRule(RuleKill, RuleDecision{Calls: 1, Decide: func(e RuleEvent, _ bool) int64 {
		asked = true
		run(e)
		return 0
	}}, RuleEvent{Hero: ruleUnit(&w.entities[0]), Enemy: ruleUnit(&w.entities[0])}, nil)
	if !asked {
		t.Fatal("the function was not asked")
	}
}

func spawnAt(t *testing.T, w *World, name string, at cell, owner int64) (id EntityID, refused string) {
	t.Helper()
	inEvent(t, w, func(e RuleEvent) {
		n, why, err := e.Act.SpawnUnit(unitName{Name: name}, at.x, at.y, unitOwnerChoice{Player: owner, Named: owner != 0})
		if err != nil {
			t.Fatal(err)
		}
		id, refused = EntityID(n), why
	})
	return id, refused
}

// spawnAlways makes up to two units in every kind of event on the first cell
// that takes them from row on.
func spawnAlways(w *World, made map[ruleEventKind]int, row int32) {
	w.scripted.words = spawnWords{}
	r := w.Rules()
	for kind := RuleTraining; kind <= ruleMissionSecond; kind++ {
		r = r.WithDecision(kind, RuleDecision{Calls: 60, Decide: func(e RuleEvent, over bool) int64 {
			if made[kind] < 2 && !over && e.Act != nil {
				spawnFree(w, e, row)
				made[kind]++
			}
			return actingAnswer(kind, e)
		}})
	}
	w.SetRules(r)
}

// spawnFree makes a unit on the first free cell from row on.
func spawnFree(w *World, e RuleEvent, row int32) (id uint32, at cell) {
	name := unitName{Name: "walker"}
	for y := row; y < w.bounds.Height; y++ {
		for x := int32(0); x < w.bounds.Width; x++ {
			if s, err := e.Units.Cell(cellAsk{X: x, Y: y, Name: name}); err != nil || !s.Passable || !s.Free {
				continue
			}
			id, why, err := e.Act.SpawnUnit(name, x, y, unitOwnerChoice{})
			if id == 0 || why != "" || err != nil {
				panic("a free cell refused: " + why)
			}
			return id, cell{x, y}
		}
	}
	panic("no free cell")
}

// actingAnswer keeps the fight of an event going by the scripts' choice.
func actingAnswer(kind ruleEventKind, e RuleEvent) int64 {
	switch {
	case kind == RuleExperience && e.Current != nil:
		e.Current()
	case kind == RuleTraining:
		return 5
	case kind == ruleClearPath:
		return 1
	case kind == ruleWeapon && e.WeaponPhase == "attack":
		return 2
	}
	return 0
}

// actingScene is a World whose play asks the scripts in the events of kinds.
// From row on its map has room for new units.
type actingScene struct {
	name  string
	world func(*testing.T, bool) (*World, []Command)
	row   int32
	kinds []ruleEventKind
}

func actingScenes(second bool) []actingScene {
	scenes := []actingScene{
		{"fight", spawnFight, 2, []ruleEventKind{RuleAttackStarted, RuleAttackFinished, RuleTraining, RuleExperience, RuleDamage, RuleKill, ruleMissionStarted, ruleMissionWon, ruleMissionSecond}},
		{"lane", spawnLane, 14, []ruleEventKind{ruleClearPath}},
		{"archer", spawnArcher, 9, []ruleEventKind{ruleWeapon}},
	}
	if second {
		return append(scenes, actingScene{"mages", spawnMages, 9, []ruleEventKind{ruleWalkCasting}}, actingScene{"healer", spawnHealer, 14, []ruleEventKind{ruleCasting, RuleSpellHit}})
	}
	return append(scenes, actingScene{"mages", spawnMages, 9, []ruleEventKind{ruleWalkCasting, ruleCasting, RuleSpellHit}})
}

func spawnFight(t *testing.T, second bool) (*World, []Command) {
	var levels [skillSlots]int32
	levels[1] = 20
	hero, foe := awardHero(true, 24, 1, levels), awardVictim(asSide)
	for _, e := range []*Entity{&hero, &foe} {
		e.Reach, e.AttackCharge, e.AttackRelax, e.AlwaysHits, e.ScanRange, e.Speed = 1, 2, 1, true, 8, 10
	}
	hero.HP, hero.MaxHP, hero.DamageBase, foe.DamageBase = 1000, 1000, 15, 2
	w := asWorld(t, second, hero, foe)
	w.SetMainHeroes([]EntityID{1})
	return w, []Command{cbOrder(1, 2), cbOrder(2, 1)}
}

func spawnLane(t *testing.T, second bool) (*World, []Command) {
	grid := bytes.Repeat([]byte{blockGround}, 24*24)
	clear(grid[10*24 : 11*24])
	clear(grid[14*24 : 18*24])
	a, body, foe := puFighter(1, 10, 10), cbEnt(2, 11, 10), cbEnt(3, 12, 10)
	a.TypeID, a.Owner, a.Group, a.TokenSize, a.ScanRange, a.Reach, a.Speed = 1, 2, 1, 1, 8, 1, 16
	a.Facing, a.AttackCharge, a.AttackRelax = DirectionFacing(2), 3, 4
	body.Owner, body.TypeID, body.DyingTime, body.HP = 2, 1, 16, 0
	foe.Owner, foe.TypeID = SelfSlot, HumanTypeID
	var script *Script
	if second {
		script = secondGameScript(t, nil, nil, nil)
	}
	w, err := NewRelatedWorld(7, Bounds{Width: 24, Height: 24}, ModeCanonical, Terrain{Block: grid}, []Entity{a, body, foe}, script, acEnemies(t))
	if err != nil {
		t.Fatal(err)
	}
	if !w.attachAttack(0, 3, AttackTargetUnit, false) {
		t.Fatal("pursuit refused")
	}
	return w, nil
}

func spawnMages(t *testing.T, second bool) (*World, []Command) {
	heal := hlHeal()
	heal.ManaCost, heal.DamageMin, heal.DamageMax = 2, 10, 11
	if second {
		heal.ID = 24
	}
	spells := []SpellRule{hlArrow(), heal}
	if second {
		AssignSecondGameArms(spells)
	}
	mage, foe := acCaster(1, 3, 4, 50, 1<<1|1<<heal.ID, 0), spEnt(3, 6, 6)
	mage.Owner, mage.Speed, mage.MaxHP, foe.Owner = SelfSlot, 16, 1000, 2
	mage.Skill[heal.School], mage.AttackCharge, mage.AttackRelax = 15, 5, 3
	mage.HP = 300
	w := hlWorld(t, 7, acEnemies(t), spells, mage, foe)
	setTestGame(w, second)
	w.SetMainHeroes([]EntityID{1})
	w.SetAutoCast(SelfSlot, AutoCastMinimum|AutoCastOwn)
	return w, []Command{acMove(1, 7, 4)}
}

// spawnHealer is a mage of the second game who heals his friend and then
// stands free: there a hurt party member keeps the question away.
func spawnHealer(t *testing.T, _ bool) (*World, []Command) {
	heal := hlHeal()
	heal.ID = 24
	mage, friend, foe := acCaster(1, 4, 8, 50, 1<<1|1<<24, 0), spEnt(2, 5, 8), spEnt(3, 9, 8)
	mage.Owner, friend.Owner, foe.Owner = SelfSlot, SelfSlot, 2
	friend.HP, friend.HealthRegenPeriod = 95, 100
	w := hlWorld(t, 3, acEnemies(t), []SpellRule{secondRow(hlArrow()), secondRow(heal)}, mage, friend, foe)
	setTestGame(w, true)
	w.SetMainHeroes([]EntityID{1})
	w.SetAutoCast(SelfSlot, AutoCastMinimum|AutoCastOwn)
	return w, nil
}

func spawnArcher(t *testing.T, second bool) (*World, []Command) {
	h, air := spEnt(1, 5, 5), spEnt(3, 8, 5)
	h.Owner, h.ScanRange, h.Reach, h.Humanoid = SelfSlot, sightRings, 1, true
	h.AttackCharge, h.AttackRelax, h.DamageBase = 3, 3, 1
	air.Owner, air.Domain = 2, DomainAir
	var script *Script
	if second {
		script = secondGameScript(t, nil, nil, nil)
	}
	w, err := NewStockedSpelledWorld(5, Bounds{Width: 16, Height: 16}, ModeCanonical, Terrain{}, []Entity{h, air}, script, acEnemies(t), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	w.SetMainHeroes([]EntityID{1})
	w.SetWearRule(func(_ bool, item ItemInstance) WearItem { return WearItem{Slot: 1, TwoHanded: item.Code == 3} })
	w.SetHandCombat(func(_ Entity, items [EquipSlots]ItemInstance) (CombatBlock, bool) {
		reach := uint8(1)
		if items[0].Code == 3 {
			reach = 6
		}
		return CombatBlock{Reach: reach, AttackCharge: 3, AttackRelax: 3, DamageBase: 1}, true
	})
	// Without a rule for weapons no set is recorded.
	w.SetRules(w.Rules().WithDecision(ruleWeapon, RuleDecision{Calls: 1, Decide: func(RuleEvent, bool) int64 { return 0 }}))
	w.equipment[0][0] = ItemInstance{Code: 1, Kind: 2}
	w.carried[0] = []ItemStack{StackItem(ItemInstance{Code: 3, Kind: 2}, 1)}
	w.applyHandSet(HandSetOrder(SelfSlot, 1, HandSetRecord, 1, 0))
	for range 2 {
		w.applyHandSet(HandSetOrder(SelfSlot, 1, HandSetNext, 2, 0))
	}
	if !w.HandSets(1)[1].Ready {
		t.Fatal("no bow")
	}
	return w, []Command{Attack(1, 3)}
}

// A unit made in any event leaves every array the passes hold references into
// where it was, and nothing reads what it did replace.
func TestScriptsPutUnitsOnTheMap(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		for _, tc := range actingScenes(second) {
			run := func(spoil bool) (hashes []uint64, made map[ruleEventKind]int) {
				defer func() { afterSpawn = nil }()
				moved := false
				if spoil {
					afterSpawn = func(was, now *World) {
						moved = moved || &was.entities[0] != &now.entities[0] || &was.carried[0] != &now.carried[0] ||
							&was.equipment[0] != &now.equipment[0] || &was.routes[0] != &now.routes[0]
						if g := was.savedGroups; g != nil && len(g.Groups) != 0 && &g.Groups[0] != &now.savedGroups.Groups[0] {
							clear(g.Groups)
						}
						if moved {
							clear(was.entities)
						}
					}
				}
				w, cmds := tc.world(t, second)
				made = map[ruleEventKind]int{}
				spawnAlways(w, made, tc.row)
				var cold *World
				for step := range 400 {
					if tc.name == "fight" && step >= 300 {
						w.won = 1
						if cold != nil {
							cold.won = 1
						}
					}
					Step(w, cmds)
					if cold != nil {
						Step(cold, cmds)
						if cold.Hash() != w.Hash() {
							t.Fatalf("%s: the loaded World differs at step %d", tc.name, step)
						}
					}
					cmds = nil
					hashes = append(hashes, w.Hash())
					// The load comes while some kinds have units left to make.
					if tc.name == "fight" && !spoil && cold == nil && made[RuleAttackFinished] > 0 {
						cold = mustUnmarshal(t, mustMarshal(t, w))
						cold.SetMainHeroes([]EntityID{1})
						spawnAlways(cold, maps.Clone(made), tc.row)
					}
				}
				if moved {
					t.Fatal(tc.name, "a new unit moved the arrays of the others")
				}
				return hashes, made
			}
			plain, made := run(false)
			spoiled, _ := run(true)
			for _, kind := range tc.kinds {
				if made[kind] == 0 {
					t.Fatal(tc.name, "no unit was made in event", kind)
				}
			}
			for i := range plain {
				if plain[i] != spoiled[i] {
					t.Fatal(tc.name, "a pass read what a spawn had replaced, step", i)
				}
			}
		}

		w, _ := spawnFight(t, second)
		w.scripted.words = spawnWords{}
		before, draws := mustMarshal(t, w), w.RandomState()
		refuse := func(want, name string, at cell, owner int64) {
			t.Helper()
			id, why := spawnAt(t, w, name, at, owner)
			if id != 0 || why != want || w.RandomState() != draws || !bytes.Equal(before, mustMarshal(t, w)) {
				t.Fatalf("%s at %v for %d: id %d, %q, want %q and nothing changed", name, at, owner, id, why, want)
			}
		}
		for _, at := range []cell{{-1, 4}, {4, 64}, {0, 0}, {1, 0}} {
			refuse("cell", "walker", at, 0)
		}
		refuse("cell", "large", cell{63, 20}, 0)
		for _, owner := range []int64{-1, 9, 1 << 40} {
			refuse("owner", "walker", cell{9, 9}, owner)
		}
		w.scripted.spawned = spawnLimit
		refuse("limit", "walker", cell{9, 9}, 0)
		w.scripted.spawned = 0
		inEvent(t, w, func(e RuleEvent) {
			if id, why, err := e.Act.SpawnUnit(unitName{Name: "absent"}, 9, 9, unitOwnerChoice{}); id != 0 || why != "" || err == nil {
				t.Fatal("an unknown name", id, why, err)
			}
		})

		// A window counts no unit its player is not shown, an event every one.
		// The fog walk lights nothing near the edge, so they stand inside.
		field := asWorld(t, second, asFighter(1, SelfSlot, 20, 20), asFoe(2, 23, 20))
		field.attached = []ActiveEffect{{Target: 2, Spell: field.hidingSpell(), Kind: EffectInvisible, Mode: EffectDuration, Remaining: 500}}
		seen := NewScriptUnits(field, nil)
		for viewer, free := range map[uint32]bool{0: false, SelfSlot: true, asSide: false} {
			seen.SetViewer(viewer)
			if s, err := seen.Cell(cellAsk{X: 23, Y: 20}); err != nil || s != (cellState{Passable: true, Free: free}) {
				t.Fatalf("viewer %d reads the cell of an invisible unit as %+v %v", viewer, s, err)
			}
		}
		for viewer, want := range map[uint32][]uint32{0: {1, 2}, SelfSlot: {1}, asSide: {2}} {
			seen.SetViewer(viewer)
			if viewer == asSide {
				field.entities[0].X = 50
			}
			got, err := seen.UnitsNear(unitsAsk{Reach: 255})
			if field.entities[0].X = 20; err != nil || !slices.Equal(got, want) {
				t.Fatalf("viewer %d is shown units %v %v, want %v", viewer, got, err, want)
			}
			seen.places = nil
		}
		nearUnits(t, second)

		// The hostile side guards and fights, a person's unit is hired.
		w.castObservation = &castObs{}
		foe, _ := spawnAt(t, w, "walker", cell{4, 1}, 0)
		person, _ := spawnAt(t, w, "person", cell{9, 9}, SelfSlot)
		if got := w.castObservation.createdActors; len(got) != 2 || got[1] != (CreatedActor{ID: person, Name: "person"}) {
			t.Fatal("the created units are not reported", got)
		}
		w.castObservation = nil
		units := NewScriptUnits(w, nil)
		a, b := entityAt(t, w, foe), entityAt(t, w, person)
		if a.Owner != asSide || a.SuppressRewards || a.summonKey != 0 || a.MapUnitID != 0 || a.XPValue != 10 ||
			b.Owner != SelfSlot || units.Number(uint32(person), unitHired) != 1 || w.IsMainHero(person) {
			t.Fatalf("made %+v and %+v", a, b)
		}
		fights := false
		for range 200 {
			Step(w, nil)
			i := indexOfEntity(w.entities, foe)
			fights = fights || i >= 0 && w.entities[i].HasAttackTarget
		}
		if !fights || w.scripted.spawned != 0 {
			t.Fatal("the new unit does not fight what it sees", w.scripted.spawned)
		}
	})

	var crowd []Entity
	for i := range int32(spawnCrowd) {
		crowd = append(crowd, gmUnit(EntityID(i+1), i%64, i/64))
	}
	w := gmWorld(t, false, crowd...)
	w.scripted.words = spawnWords{}
	if _, why := spawnAt(t, w, "walker", cell{20, 40}, SelfSlot); why != "limit" {
		t.Fatalf("a full map took a unit: %q", why)
	}
	if _, why := spawnAt(t, w, "walker", cell{20, 40}, 0); why != "owner" {
		t.Fatalf("a map with no hostile side answered %q", why)
	}

	// A hostile player the map declares is taken without a unit of his, named
	// or not; a number the map does not declare is not.
	bare := gmWorld(t, false, gmUnit(1, 3, 3))
	bare.scripted.words = spawnWords{}
	bare.relations.Set(SelfSlot, 5, 1)
	for _, owner := range []int64{0, 5} {
		if _, why := spawnAt(t, bare, "walker", cell{20, 40}, owner); why != "owner" {
			t.Fatalf("an undeclared player %d answered %q", owner, why)
		}
	}
	bare.relations.Set(5, 5, 2)
	for x, owner := range []int64{0, 5} {
		id, why := spawnAt(t, bare, "walker", cell{20 + int32(x), 40}, owner)
		if why != "" || entityAt(t, bare, id).Owner != 5 {
			t.Fatalf("a declared player with no unit, asked %d, answered %q", owner, why)
		}
	}
}

// nearUnits asks for units by place: the nearest first, one distance by id, the
// distance from edge to edge, and never a body, a unit off the map or himself.
func nearUnits(t *testing.T, second bool) {
	t.Helper()
	big := asFoe(6, 26, 20)
	big.TokenSize = 2
	w := asWorld(t, second, asFighter(1, SelfSlot, 20, 20), asFoe(2, 23, 20), asFoe(3, 21, 21), asFighter(4, SelfSlot, 20, 23),
		asFoe(5, 19, 20), big, asFoe(7, 20, 19), asFoe(8, 21, 20))
	w.entities[6].OffMap, w.entities[7].HP = true, 0
	w.scripted.words = spawnWords{}
	near := func(u interface {
		UnitsNear(unitsAsk) ([]uint32, error)
	}, ask unitsAsk, want ...uint32) {
		t.Helper()
		if got, err := u.UnitsNear(ask); err != nil || !slices.Equal(got, want) {
			t.Fatalf("%+v gives %v %v, want %v", ask, got, err, want)
		}
	}
	inEvent(t, w, func(e RuleEvent) {
		u := e.Units.Open()
		defer u.Close()
		near(u, unitsAsk{Reach: 255}, 1, 2, 3, 4, 5, 6)
		near(u, unitsAsk{From: nearUnit, Unit: 1, Reach: 255}, 3, 5, 2, 4, 6)
		near(u, unitsAsk{From: nearUnit, Unit: 1, Reach: 1}, 3, 5)
		near(u, unitsAsk{From: nearUnit, Unit: 1, Reach: 6, Owned: true, Owner: int64(asSide)}, 3, 5, 2, 6)
		near(u, unitsAsk{From: nearUnit, Unit: 1, Reach: 5, Owned: true, Owner: int64(asSide)}, 3, 5, 2)
		near(u, unitsAsk{From: nearCell, X: 27, Y: 23, Reach: 2}, 6)
		near(u, unitsAsk{From: nearCell, X: -1, Y: 20, Reach: 255})
		near(u, unitsAsk{From: nearUnit, Unit: 7, Reach: 255})
		for _, n := range []int64{-1, 0, 9} {
			if _, err := u.UnitsNear(unitsAsk{Reach: 255, Owned: true, Owner: n}); err == nil {
				t.Fatal("units of no player", n)
			}
		}
		id, why, err := e.Act.SpawnUnit(unitName{Name: "walker"}, 20, 21, unitOwnerChoice{})
		if why != "" || err != nil {
			t.Fatal(why, err)
		}
		near(u, unitsAsk{From: nearUnit, Unit: 1, Reach: 1}, 3, 5, id)
	})
	var crowd []Entity
	for i := range int32(200) {
		crowd = append(crowd, gmUnit(EntityID(i+1), i%64, i/64))
	}
	full := &ScriptUnits{w: gmWorld(t, second, crowd...)}
	if got, err := full.UnitsNear(unitsAsk{From: nearCell, X: 0, Y: 0, Reach: 255}); err != nil || len(got) != unitsNearest || !slices.Equal(got[:5], []uint32{1, 2, 65, 66, 3}) {
		t.Fatal("the nearest of a crowd", got, err)
	}
}

// A unit a script removes leaves without a death, in whatever event he leaves:
// no body, no loot, and no event of the rest of the step is about him. His cell
// is free at once and the unit made on it stays. Two machines stay equal, and
// so does a World loaded after it. A refusal changes nothing.
func TestScriptsTakeUnitsOffTheMap(t *testing.T) {
	remove := func(e RuleEvent, id uint32) string {
		why, err := e.Act.RemoveUnit(eventTarget{Recipient: RuleRecipient{ID: id}})
		if err != nil {
			t.Fatal(err)
		}
		return why
	}
	eachGame(t, func(t *testing.T, second bool) {
		for _, tc := range actingScenes(second) {
			kinds := tc.kinds
			if tc.name == "fight" {
				kinds = append(slices.Clone(kinds), RuleBeforeDamage)
			}
			for _, kind := range kinds {
				name := fmt.Sprintf("%s, event %d", tc.name, kind)
				// play is one machine. gone are the units its script removed.
				play := func() (w *World, gone []uint32, hashes []uint64) {
					w, cmds := tc.world(t, second)
					w.scripted.words = spawnWords{}
					var next uint32
					var freed cell
					rulesOf := func(w *World) Rules {
						r := w.Rules()
						for k := RuleTraining; k <= ruleMissionSecond; k++ {
							if k == RuleBeforeDamage && kind != k {
								continue
							}
							r = r.WithDecision(k, RuleDecision{Calls: 200, Decide: func(e RuleEvent, over bool) int64 {
								if over {
									return 0
								}
								if !e.NoHero && slices.Contains(gone, e.Hero.ID) || !e.NoEnemy && slices.Contains(gone, e.Enemy.ID) {
									t.Fatalf("%s: event %d tells of a removed unit", name, k)
								}
								if k != kind || gone != nil || e.Act == nil || k == ruleWeapon && e.WeaponPhase != "attack" ||
									tc.name == "fight" && !e.NoEnemy && e.Enemy.ID == 1 {
									return actingAnswer(k, e)
								}
								spawnFree(w, e, tc.row)
								answer := actingAnswer(k, e)
								id := e.Enemy.ID
								if len(e.Spells) != 0 {
									id = e.Spells[0].Targets[0].ID
									answer = castAnswer(e.Spells[0].ID, id)
								}
								at := indexOfEntity(w.entities, EntityID(id))
								stands := at >= 0 && w.entities[at].HP > 0
								if why := remove(e, id); why == "" {
									gone = append(gone, id)
								} else if (why == "unit") == stands || stands && why != "hero" {
									t.Fatalf("%s: unit %d is refused with %q", name, id, why)
								}
								first, was := spawnFree(w, e, tc.row)
								gone = append(gone, first)
								if remove(e, first) != "" || remove(e, first) != "unit" {
									t.Fatal(name, "a new unit stays")
								}
								w.runInstant(ScriptInstant{Op: ScriptInstantReturnToMap, Unit: EntityID(first), HasUnit: true})
								if i := indexOfEntity(w.entities, EntityID(first)); w.returnToMap(i) || !w.entities[i].OffMap {
									t.Fatal(name, "an instant puts a removed unit back")
								}
								if next, freed = spawnFree(w, e, tc.row); freed != was {
									t.Fatal(name, "the cell of a removed unit is not free", freed, was)
								}
								return answer
							}})
						}
						return r
					}
					w.SetRules(rulesOf(w))
					var cold *World
					for step := 0; step < 400 && len(hashes) < 60; step++ {
						if kind == ruleMissionWon && step == 20 {
							w.won = 1
						}
						Step(w, cmds)
						cmds = nil
						if gone == nil {
							continue
						}
						if hashes = append(hashes, w.Hash()); cold != nil {
							Step(cold, nil)
							if cold.Hash() != w.Hash() {
								t.Fatalf("%s: the loaded World differs %d steps later", name, len(hashes))
							}
							continue
						}
						for _, id := range gone {
							if indexOfEntity(w.entities, EntityID(id)) >= 0 || slices.ContainsFunc(w.deadBodies, func(b DeadBody) bool { return b.ID == EntityID(id) }) {
								t.Fatalf("%s: unit %d has not left", name, id)
							}
						}
						// Later in the play the new unit walks, fights and may fall.
						if len(hashes) == 1 {
							if len(w.scripted.leaving) != 0 || kind != RuleKill && len(w.Sacks()) != 0 {
								t.Fatal(name, "the step leaves", w.scripted.leaving, w.Sacks())
							}
							e := entityAt(t, w, EntityID(next))
							if e.OffMap || e.X != freed.x || e.Y != freed.y {
								t.Fatalf("%s: the unit made on %v stands on %d,%d, off the map %t", name, freed, e.X, e.Y, e.OffMap)
							}
							for _, o := range w.entities {
								if o.ID != e.ID && o.Alive() && !o.OffMap && o.Domain.layer() == e.Domain.layer() && footprintsOverlap(o.X, o.Y, o.TokenSize, e.X, e.Y, e.TokenSize) {
									t.Fatalf("%s: unit %d holds the cell of the new one", name, o.ID)
								}
							}
						}
						// The second game's mages play without a script: that World has no form.
						if w.rom2ScriptStateFault() != nil && tc.name != "fight" {
							continue
						}
						// The World form takes no reference to a unit that has gone.
						loaded := mustUnmarshal(t, mustMarshal(t, w))
						if tc.name == "fight" {
							soleCells(t, w, name)
							cold = loaded
							cold.SetMainHeroes([]EntityID{1})
							cold.scripted.words = spawnWords{}
							cold.SetRules(rulesOf(cold))
						}
					}
					return w, gone, hashes
				}
				_, gone, one := play()
				_, _, two := play()
				if gone == nil || !slices.Equal(one, two) {
					t.Fatal(name, "two machines differ, or nobody left:", gone)
				}
			}
		}

		// The mission names unit 2, a quest of an Inn names unit 3, and a check
		// that counts the Group of unit 4 keeps nobody.
		group := uint32(4)
		ents := []Entity{asFighter(1, SelfSlot, 20, 20), asFoe(2, 21, 20), asFoe(3, 22, 20), asFoe(4, 23, 20), asFoe(5, 24, 20), asFoe(6, 25, 20), asFoe(7, 26, 20), asFoe(8, 27, 20)}
		ents[3].Group, ents[4].Group = group, group
		checks := []ScriptCheck{
			{Op: ScriptCheckAlive, Register: 1, Unit: 2, HasUnit: true},
			{Op: ScriptCheckGroupCount, Register: 2, Group: group, HasGroup: true},
			constCheck(3, 0),
		}
		wins := []ScriptTrigger{{Pairs: [3]ScriptPair{pair(2, 3, ScriptCmpEQ)}, Instants: acts(0), Once: true}}
		script := mustScript(t, checks, []ScriptInstant{{Op: ScriptInstantWin}}, wins)
		if second {
			script = secondGameScript(t, checks, []ScriptInstant{{Op: ScriptInstantWin}}, wins)
		}
		w, err := NewStockedSpelledWorld(1, Bounds{Width: 64, Height: 64}, ModeCanonical, Terrain{}, ents, script,
			engRel(t, [3]uint32{asSide, SelfSlot, 1}, [3]uint32{SelfSlot, asSide, 1}), nil, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		w.SetMainHeroes([]EntityID{1})
		w.entities[5].OffMap, w.entities[6].HP = true, 0
		w.inn.InnQuests = []InnQuest{{Kind: innKill, State: innActive, Owner: SelfSlot, Subject: 3, Count: 1}, {Kind: innKill, State: innFailed, Owner: SelfSlot, Subject: 8, Count: 1}}
		before := w.Hash()
		for id, want := range map[uint32]string{1: "hero", 2: "mission", 3: "mission", 6: "unit", 7: "unit", 99: "unit"} {
			inEvent(t, w, func(e RuleEvent) {
				if why := remove(e, id); why != want || w.Hash() != before || len(w.scripted.leaving) != 0 {
					t.Fatalf("unit %d: %q, want %q and nothing changed", id, why, want)
				}
			})
		}
		press := eventAct{w: w, event: &RuleEvent{}, player: SelfSlot}
		if why, err := press.RemoveUnit(eventTarget{Recipient: RuleRecipient{ID: 5}}); why != "unit" || err != nil || w.Hash() != before {
			t.Fatal("a press takes the unit of another player", why, err)
		}

		// What still runs in the step finds nobody to hit, order or count.
		inEvent(t, w, func(e RuleEvent) {
			e.Units.UnitsNear(unitsAsk{Reach: 255})
			if remove(e, 8) != "" || remove(e, 4) != "" || remove(e, 5) != "" {
				t.Fatal("the units of a Group are refused")
			}
			if near, err := e.Units.UnitsNear(unitsAsk{Reach: 255}); err != nil || !slices.Equal(near, []uint32{1, 2, 3}) {
				t.Fatal("a list of units still holds a removed one", near, err)
			}
		})
		i := indexOfEntity(w.entities, 4)
		hp := w.entities[i].HP
		w.resolveBlow(0, i, nil)
		if left, missed := w.dealt(0, i, harm{amount: 5}); left != 0 || !missed || w.entities[i].HP != hp || w.entities[i].HasKillCredit || w.reachesUnit(&w.entities[i]) {
			t.Fatal("a removed unit is harmed", left, missed)
		}
		w.applyCommands([]Command{Attack(1, 4), MoveTo(4, CellPoint{X: 30, Y: 30})}, nil)
		if w.entities[0].HasAttackTarget || w.entities[i].HasTarget {
			t.Fatal("an order reaches a removed unit")
		}
		w.takeLeaving()
		if won, _ := w.ScriptCounters(); won != 0 || len(w.entities) != 5 {
			t.Fatal("before the script runs", won, len(w.entities))
		}
		for range 40 {
			Step(w, nil)
		}
		if won, _ := w.ScriptCounters(); won != 1 {
			t.Fatal("a mission to clear a Group is not won by its removal", won)
		}
	})
}

// soleCells fails when two units of one layer stand on one cell.
func soleCells(t *testing.T, w *World, what string) {
	t.Helper()
	for i := range w.entities {
		for j := range i {
			a, b := &w.entities[i], &w.entities[j]
			if a.Domain.layer() == b.Domain.layer() && footprintsOverlap(a.X, a.Y, a.TokenSize, b.X, b.Y, b.TokenSize) {
				t.Fatalf("%s: units %d and %d stand on one cell at tick %d", what, a.ID, b.ID, w.tick)
			}
		}
	}
}

func TestACellSomebodyStepsIntoTakesNoUnit(t *testing.T) {
	cellIs := func(t *testing.T, w *World, name string, at cell) (out cellState) {
		t.Helper()
		inEvent(t, w, func(e RuleEvent) {
			var err error
			if out, err = e.Units.Cell(cellAsk{X: at.x, Y: at.y, Name: unitName{Name: name}}); err != nil {
				t.Fatal(err)
			}
		})
		return out
	}
	loaded := func(t *testing.T, w *World) *World {
		t.Helper()
		cold := mustUnmarshal(t, mustMarshal(t, w))
		cold.scripted.words = spawnWords{}
		return cold
	}
	// held checks one cell of a running step against units of both sizes.
	held := func(t *testing.T, w *World, at cell, same string) {
		t.Helper()
		names := []string{same}
		if same == "walker" {
			names = append(names, "large")
		}
		for _, name := range names {
			if s := cellIs(t, w, name, at); !s.Passable || s.Free {
				t.Fatalf("%s: cell %v answers %+v while a unit steps into it", name, at, s)
			}
			if id, why := spawnAt(t, w, name, at, SelfSlot); id != 0 || why != "cell" {
				t.Fatalf("%s: put on cell %v a unit steps into: %d %q", name, at, id, why)
			}
		}
		other := map[string]string{"walker": "flyer", "flyer": "walker"}[same]
		above := loaded(t, w)
		if s := cellIs(t, above, other, at); !s.Free {
			t.Fatalf("%s: the other layer is not free: %+v", other, s)
		}
		if id, why := spawnAt(t, above, other, at, SelfSlot); id == 0 {
			t.Fatalf("%s: refused over the other layer: %q", other, why)
		}
		for range 100 {
			Step(above, nil)
			soleCells(t, above, "two layers")
		}
	}

	eachGame(t, func(t *testing.T, second bool) {
		for _, tc := range []struct {
			name, same string
			domain     Domain
			side       uint8
		}{{"walker", "walker", DomainGround, 1}, {"flyer", "flyer", DomainAir, 1}, {"large", "walker", DomainGround, 2}} {
			t.Run(tc.name, func(t *testing.T) {
				start := func() *World {
					e := gmUnit(1, 10, 20)
					e.Domain, e.TokenSize = tc.domain, tc.side
					w := gmWorld(t, second, e)
					w.scripted.words = spawnWords{}
					Step(w, []Command{MoveTo(1, CellPoint{X: 20, Y: 20})})
					return w
				}
				w, steps := start(), 0
				for range 400 {
					e := entityAt(t, w, 1)
					if x, y := e.StepCell(); e.Transit != 0 && (x != e.X || y != e.Y) {
						if steps++; steps == 1 || steps == 5 {
							far := int32(tc.side) - 1
							held(t, w, cell{x + far, y + far}, tc.same)
							held(t, loaded(t, w), cell{x + far, y + far}, tc.same)
						}
					}
					Step(w, nil)
				}
				if e := entityAt(t, w, 1); steps < 5 || e.X != 20 || e.Y != 20 {
					t.Fatalf("the refused calls stopped the mover at %d,%d after %d looks", e.X, e.Y, steps)
				}

				// Only the end of the order: the cell takes the unit.
				for _, name := range []string{tc.same, "large"} {
					if name == "large" && tc.domain == DomainAir {
						continue
					}
					w, twin := start(), start()
					goal := cell{20, 20}
					for _, on := range []*World{w, twin} {
						if s := cellIs(t, on, name, goal); !s.Free || !s.Passable {
							t.Fatalf("%s: the end of an order is held: %+v", name, s)
						}
						if id, why := spawnAt(t, on, name, goal, SelfSlot); id == 0 {
							t.Fatal("the end of an order refused a unit:", why)
						}
					}
					var cold *World
					for n := range 800 {
						var cmds []Command
						if n == 350 {
							e := entityAt(t, w, 1)
							if d := cellOf(&e).chebyshevTo(goal); d == 0 || d > 3 {
								t.Fatalf("%s: the mover ended at %d,%d, not beside the unit on its goal", name, e.X, e.Y)
							}
							cmds = []Command{MoveTo(1, CellPoint{X: 10, Y: 30})}
						}
						Step(w, cmds)
						Step(twin, cmds)
						if cold != nil {
							Step(cold, cmds)
						}
						soleCells(t, w, name)
						if w.Hash() != twin.Hash() || cold != nil && w.Hash() != cold.Hash() {
							t.Fatalf("%s: two equal Worlds differ at step %d", name, n)
						}
						if e := entityAt(t, w, 1); cold == nil && e.Transit != 0 {
							cold = loaded(t, w)
						}
					}
					if e := entityAt(t, w, 1); cold == nil || e.X != 10 || e.Y != 30 {
						t.Fatalf("%s: the mover is stuck at %d,%d", name, e.X, e.Y)
					}
				}
			})
		}
	})

	t.Run("original save", func(t *testing.T) {
		w, m, cells, blocks := savedMotionFixture(t, 224, 128, 32, 0, 2, 3, 8)
		importSavedMotion(t, w, m, cells, blocks)
		w.scripted.words = spawnWords{}
		held(t, w, cell{16, 16}, "walker")
		if id, why := spawnAt(t, w, "walker", cell{20, 16}, SelfSlot); id == 0 {
			t.Fatal("the end of a loaded order refused a unit:", why)
		}
		cold := loaded(t, w)
		for n := range 300 {
			Step(w, nil)
			Step(cold, nil)
			soleCells(t, w, "loaded step")
			if w.Hash() != cold.Hash() {
				t.Fatal("the loaded World differs at step", n)
			}
		}
	})
}
