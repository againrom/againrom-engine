package sim

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"testing"
)

func actionCopy(t *testing.T, a ActionContinuations) ActionContinuations {
	t.Helper()
	b, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	var v ActionContinuations
	if err = json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestCurrentActionComponentsUseCurrentOperands(t *testing.T) {
	w := scrollFixtureWorld(t, 12, 1)
	w.entities[0].HealthRegenPeriod, w.entities[0].ManaRegenPeriod = 0, 0
	w.entities[0].Withdraw, w.entities[0].Wimpy = 7, 3
	Step(w, []Command{UseScroll(1, 0, 2)})
	w.casts = append(w.casts, scriptCast{FromX: 3, FromY: 4, ToX: 5, ToY: 6, Spell: 1, Power: 17, AtUnit: true, Target: 999})
	a := actionCopy(t, w.Actions())
	if len(a.Scrolls) != 1 || len(a.Scripts) != 1 || a.Actors[0].ActionClock.Known {
		t.Fatal("missing reserved/moving/zero-regen cut")
	}
	data, err := w.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	var cold World
	if err = cold.UnmarshalBinary(data); err != nil {
		t.Fatal(err)
	}
	// Different donor action values cannot win over the explicitly supplied
	// current component. Terrain, actors, items and rules are separate owners.
	for i := range cold.entities {
		e := &cold.entities[i]
		e.X, e.Y = 7, 7
		e.Transit, e.TransitTotal = 0, 0
		e.clearStride()
		e.clearTurn()
		e.ActionClock = ActionClock{Known: true, End: 123}
		e.Withdraw, e.Wimpy = 0, 0
	}
	cold.bookCasts, cold.scrollCasts, cold.casts = nil, nil, nil
	if err := cold.RestoreActions(a, nil); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(w.Actions(), cold.Actions()) {
		t.Fatal("current actions used donor operands")
	}
	for i := 0; i < 70; i++ {
		Step(w, nil)
		Step(&cold, nil)
		if w.Hash() != cold.Hash() {
			t.Fatalf("current action continuation differs at %d", i)
		}
	}
}

func TestCurrentActionAbsentMotionDoesNotCreateProvenance(t *testing.T) {
	for _, issue := range []string{"", "explicit superseded source motion"} {
		w := mustWorld(t, 91, Bounds{8, 8}, []Entity{{ID: 1, HP: 10, MaxHP: 10}})
		w.savedMotion = &savedActorMotionState{}
		if issue != "" {
			w.savedMotion.Motions = []SavedActorMotion{{Entity: 1, Issue: issue}}
		}
		a := actionCopy(t, w.Actions())
		cold := *w
		cold.savedMotion = &savedActorMotionState{Motions: []SavedActorMotion{{Entity: 1, Current: true}}}
		if err := cold.RestoreActions(a, nil); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(cold.Actions(), a) || cold.Hash() != w.Hash() {
			t.Fatal("ordinary load fabricated motion provenance", issue, cold.Actions())
		}
		if issue == "" && len(cold.savedMotion.Motions) != 0 {
			t.Fatal("absent motion retained an inactive synthetic record")
		}
	}
}

func TestCurrentActionImportedMotionKeepsExplicitIssue(t *testing.T) {
	w := mustWorld(t, 91, Bounds{8, 8}, []Entity{{ID: 1, HP: 10, MaxHP: 10}})
	w.savedMotion = &savedActorMotionState{Motions: []SavedActorMotion{{Entity: 1, Current: true, Issue: "original boundary speed callback is not executed"}}}
	a := actionCopy(t, w.Actions())
	cold := *w
	cold.savedMotion = &savedActorMotionState{Motions: []SavedActorMotion{{Entity: 1, Current: true}}}
	if err := cold.RestoreActions(a, nil); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(cold.Actions(), a) || cold.Hash() != w.Hash() {
		t.Fatal("ordinary motion import erased current explicit issue")
	}
}

func TestCurrentReservedScrollKeepsSharedChildAndRefund(t *testing.T) {
	w := scrollFixtureWorld(t, 2, 1)
	r := bindOperationsPack(t, w, 0)
	r.Effects[0].ExternalReferences = 1
	Step(w, []Command{UseScroll(1, 0, 2)})
	a := actionCopy(t, w.Actions())
	if len(a.Reservations.Items) != 1 || len(a.Reservations.Effects) != 1 {
		t.Fatal("bound reservation absent")
	}
	data, _ := w.MarshalBinary()
	var cold World
	if err := cold.UnmarshalBinary(data); err != nil {
		t.Fatal(err)
	}
	cold.scrollCasts = nil
	cold.savedObjects.Items = slices.DeleteFunc(cold.savedObjects.Items, func(v SavedItemObject) bool { return v.ID == a.Reservations.Items[0].ID })
	cold.savedObjects.ItemRoots = slices.DeleteFunc(cold.savedObjects.ItemRoots, func(v SavedItemRoot) bool { return v.Owner.Kind == SavedOwnerSession })
	child := a.Reservations.Effects[0].ID
	if err := cold.RestoreActions(a, map[SavedObjectID]SavedObjectID{child: child}); err != nil {
		t.Fatal(err)
	}
	refund := roundTripSharedItems(t, &cold)
	Step(refund, []Command{GroupStance(1, int32(OrderStandGround), 0)})
	p, _ := refund.CarriedStacks(1)
	if len(refund.ScrollCasts()) != 0 || len(p) != 1 || p[0].Count != 1 || p[0].ObjectID == 0 || refund.savedObjects.Items[len(refund.savedObjects.Items)-1].Effects[0] != child {
		t.Fatal("refund lost exact ownership or shared child")
	}
	for range 20 {
		Step(w, nil)
		Step(&cold, nil)
	}
	if len(cold.ScrollCasts()) != 0 || len(cold.savedObjects.Effects) != 1 || cold.savedObjects.Effects[0].ID != child || cold.savedObjects.Effects[0].Retired || cold.entities[1].HP != w.entities[1].HP {
		t.Fatal("completed reservation lost its surviving shared child")
	}
}

func TestCurrentActionMalformedImportIsAtomic(t *testing.T) {
	w := scrollFixtureWorld(t, 2, 1)
	Step(w, []Command{UseScroll(1, 0, 2)})
	before := w.Hash()
	for _, which := range []string{"actor", "turn", "clock", "scroll", "target"} {
		a := actionCopy(t, w.Actions())
		switch which {
		case "actor":
			a.Actors = append(a.Actors, a.Actors[0])
		case "turn":
			a.Actors[0].TurnRemaining = 255
		case "clock":
			a.Actors[0].ActionClock = ActionClock{End: 1}
		case "scroll":
			a.Scrolls[0].Caster = 999
		case "target":
			a.Actors[0].AttackTargetKind = 255
		}
		if err := w.RestoreActions(a, nil); err == nil {
			t.Fatalf("accepted %s", which)
		}
		if w.Hash() != before {
			t.Fatalf("partial import after %s", which)
		}
	}
}

func restoreActionCut(t *testing.T, w *World) *World {
	t.Helper()
	a := actionCopy(t, w.Actions())
	var cold World
	if err := cold.UnmarshalBinary(mustMarshal(t, w)); err != nil {
		t.Fatal(err)
	}
	// Deliberately erase the donor's action fields before the component import.
	for i := range cold.entities {
		e := &cold.entities[i]
		e.clearStride()
		e.clearTurn()
		e.Transit, e.TransitTotal = 0, 0
		e.HasTarget = false
		e.AttackCountdown = 0
		e.ActionClock = ActionClock{Known: true, End: 99}
	}
	cold.bookCasts, cold.casts = nil, nil
	if err := cold.RestoreActions(a, nil); err != nil {
		t.Fatal(err)
	}
	return &cold
}

func TestCurrentBookAllPhasesAndTypedEndpoints(t *testing.T) {
	for _, mode := range []string{"unit", "self", "cell", "removed"} {
		t.Run(mode, func(t *testing.T) {
			w := manualCastWorld(t)
			cmd := spCast(1, 2, 1)
			if mode == "self" {
				cmd.X = 1
				cmd.Y = 6
				w.entities[0].KnownSpells = 1 << 6
				w.entities[0].HP = 30
				w.spells = []SpellRule{{ID: 6, ManaCost: 5, MaxRange: 10, TargetsUnit: true, Restorative: true, Defensive: true, DamageMin: 4, DamageMax: 4}}
			}
			if mode == "cell" {
				cmd = CastAt(1, 26, CellPoint{X: 6, Y: 3})
			}
			if mode != "removed" {
				Step(w, []Command{cmd})
			} else {
				orderAndBegin(w, []Command{cmd})
				w.bookCasts[0].Target = 999
				before, mana := w.Hash(), w.entities[0].Mana
				if _, err := w.MarshalBinary(); err == nil || w.Hash() != before {
					t.Fatal("missing cast target was serialized or changed the World")
				}
				w.normaliseSavedTargetOrders()
				if len(w.bookCasts) != 0 || w.entities[0].Mana != mana {
					t.Fatal("missing cast cleanup kept the producer or refunded paid mana")
				}
			}
			phases := map[bookPhase]bool{}
			for sample := 0; sample < 40; sample++ {
				for _, c := range w.bookCasts {
					phases[c.Phase] = true
				}
				cold := restoreActionCut(t, w)
				for n := 0; n < 45; n++ {
					Step(cold, nil)
				}
				control := worldRoundTripForTest(t, w)
				for n := 0; n < 45; n++ {
					Step(control, nil)
				}
				if control.Hash() != cold.Hash() {
					t.Fatalf("%s cut%d changed next cast", mode, sample)
				}
				Step(w, nil)
			}
			if mode != "removed" && !phases[bookCharging] {
				t.Fatalf("missing actual commanded charge: %v", phases)
			}
		})
	}
	for _, state := range []bookCast{
		{Caster: 1, Target: 2, Spell: 1, Phase: bookPending, Retained: true},
		{Caster: 1, Target: 2, Spell: 1, Phase: bookCharging, Remaining: 2, Retained: true, Paid: true},
		{Caster: 1, Target: 2, Spell: 1, Phase: bookRelaxing, Remaining: 2, Complete: true, Retained: true},
		{Caster: 1, Target: 2, Spell: 1, Phase: bookBoundaryOne, Complete: true, Retained: true},
		{Caster: 1, Target: 2, Spell: 1, Phase: bookBoundaryTwo, Complete: true, Retained: true},
		{Caster: 1, Target: 2, Spell: 1, Phase: bookPending, Progress: 1, Complete: true, Retained: true},
		{Caster: 1, Target: 2, Spell: 1, Phase: bookPending, Progress: 2, Complete: true, Retained: true},
		{Caster: 1, Target: 2, Spell: 1, Phase: bookPending, Progress: 3, Complete: true, Retained: true},
	} {
		w := cadenceFormWorld(t, state)
		w.entities[0].Mana = 0
		cold := restoreActionCut(t, w)
		if !reflect.DeepEqual(w.Actions(), cold.Actions()) {
			t.Fatal("retained book boundary changed before tick")
		}
		for n := 0; n < 40; n++ {
			if n == 8 {
				w.entities[0].Mana, cold.entities[0].Mana = 30, 30
			}
			a, b := StepObserved(w, nil), StepObserved(cold, nil)
			if !reflect.DeepEqual(a, b) || w.Hash() != cold.Hash() {
				t.Fatalf("retained phase%d progress%d next tick%d differs", state.Phase, state.Progress, n)
			}
		}
	}
	// Colliding integer labels in actor and structure namespaces must not join.
	a := ActionContinuations{Actors: []ActorContinuation{{Entity: 1, AttackTarget: 1, HasAttackTarget: true, AttackTargetKind: AttackTargetStructure, HasEscortTarget: true, EscortTarget: 1}}, Books: []BookContinuation{{Caster: 1, Target: 1}}, Scripts: []ScriptCast{{Target: 1, AtUnit: true}}, StructureUses: []StructureUse{{Entity: 1, Structure: 1}}}
	if err := a.RemapActors(func(id EntityID, s bool) (EntityID, error) {
		if s {
			return id + 100, nil
		}
		return id + 10, nil
	}); err != nil {
		t.Fatal(err)
	}
	if a.Actors[0].Entity != 11 || a.Actors[0].AttackTarget != 101 || a.Actors[0].EscortTarget != 11 || a.Books[0].Target != 11 || a.Scripts[0].Target != 11 || a.StructureUses[0] != (StructureUse{Entity: 11, Structure: 101}) {
		t.Fatal("typed action identities conflated")
	}
}

func TestCurrentActionMotionAndClockCuts(t *testing.T) {
	for _, mode := range []string{"accepted-rate", "turn", "unrated", "offmap", "zero-regen", "first-tick", "wrap"} {
		t.Run(mode, func(t *testing.T) {
			e := nativeStrideActorForTest()
			e.HealthRegenPeriod = 100
			e.HP = 50
			switch mode {
			case "accepted-rate":
				e.Speed = 1 // admitted rate16 remains authoritative
			case "turn":
				e.Transit, e.TransitTotal = 0, 0
				e.clearStride()
				e.RotationSpeed = 32
				e.DesiredFacing, e.TurnRemaining, e.TurnTotal = 192, 3, 4
			case "unrated":
				e.clearStride()
			case "offmap":
				e.Transit, e.TransitTotal = 0, 0
				e.clearStride()
				e.OffMap = true
			case "zero-regen":
				e.Transit, e.TransitTotal = 0, 0
				e.clearStride()
				e.HealthRegenPeriod = 0
			case "first-tick":
				e.Transit, e.TransitTotal = 0, 0
				e.clearStride()
			case "wrap":
				e.Transit, e.TransitTotal = 0, 0
				e.clearStride()
				e.ActionClock = ActionClock{Known: true, End: 0xfffffff0}
			}
			w := mustWorld(t, 1218, Bounds{20, 20}, []Entity{e})
			cold := restoreActionCut(t, w)
			if !reflect.DeepEqual(w.Actions(), cold.Actions()) {
				t.Fatal("component changed pre-tick action")
			}
			for tick := 0; tick < 165; tick++ {
				Step(w, nil)
				Step(cold, nil)
				if w.Hash() != cold.Hash() {
					t.Fatalf("cut differs at%d", tick)
				}
			}
			if mode == "zero-regen" && cold.entities[0].ActionClock.Known {
				t.Fatal("zero regen initialized idle clock")
			}
			if mode == "first-tick" && !cold.entities[0].ActionClock.Known {
				t.Fatal("first tick failed to initialize idle clock")
			}
		})
	}
}

// The summoner and a withdrawn stand-down mark are words no SAV record holds:
// the actor rows state both, over what a LOAD took from the records.
func TestActionRowsStateTheSummonerAndTheWithdrawnStandDown(t *testing.T) {
	w := refusedMove(t, 3)
	for k := 0; k < 20*scriptCycle && !w.savedOrder(1).stoodDown; k++ {
		Step(w, nil)
	}
	o, i := w.savedOrder(1), indexOfEntity(w.entities, 1)
	if !o.stoodDown || !w.savedGroups.atStandDown(o) {
		t.Fatal("the walker never stood down")
	}
	o.stoodDown, w.entities[i].summonKey = false, summonKeyOf(3)
	a := actionCopy(t, w.Actions())
	data, err := w.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	var cold World
	if err = cold.UnmarshalBinary(data); err != nil {
		t.Fatal(err)
	}
	cold.entities[i].summonKey, cold.savedOrder(1).stoodDown = 0, true
	if err := cold.RestoreActions(a, nil); err != nil {
		t.Fatal(err)
	}
	if got := cold.savedOrder(1); got.stoodDown || cold.entities[i].summonKey != summonKeyOf(3) {
		t.Fatalf("stood down %v, summon key %d", got.stoodDown, cold.entities[i].summonKey)
	}
	// A mark the order gives no more is stated too, with a Bless mark past its
	// pause.
	w.savedOrder(1).State, w.savedOrder(1).stoodDown = uint32(actorStateGuard), true
	w.entities[i].blessPrepared = 1
	for w.blessPaused(i) {
		w.tick++
	}
	cold.tick, cold.savedOrder(1).State, cold.savedOrder(1).stoodDown = w.tick, uint32(actorStateGuard), false
	if w.savedGroups.atStandDown(w.savedOrder(1)) {
		t.Fatal("a guard's order gives the stand-down mark")
	}
	if err := cold.RestoreActions(actionCopy(t, w.Actions()), nil); err != nil {
		t.Fatal(err)
	}
	if !cold.savedOrder(1).stoodDown || cold.entities[i].blessPrepared != 1 {
		t.Fatalf("stood down %v, Bless mark %d", cold.savedOrder(1).stoodDown, cold.entities[i].blessPrepared)
	}
	b := actionCopy(t, a)
	if err := b.RemapActors(func(id EntityID, _ bool) (EntityID, error) { return id + 100, nil }); err != nil {
		t.Fatal(err)
	}
	if got := b.Actors[i].Summoner; got == nil || *got != 103 || *a.Actors[i].Summoner != 3 {
		t.Fatalf("remapped summoner %v, source %v", got, a.Actors[i].Summoner)
	}
}

// The rows of a mission file state both words too, and a creature whose caster
// no record holds stays a summoned one with his orders.
func TestMissionRowsStateTheSummonerAndTheWithdrawnStandDown(t *testing.T) {
	recorded := func(EntityID) SavedActorOrder { return SavedActorOrder{} }
	w := refusedMove(t, 3)
	for k := 0; k < 20*scriptCycle && !w.savedOrder(1).stoodDown; k++ {
		Step(w, nil)
	}
	i := indexOfEntity(w.entities, 1)
	w.entities[i].summonKey = summonKeyOf(3)
	for _, down := range []bool{true, false} {
		w.savedOrder(1).stoodDown = down
		rows := w.MissionActions(recorded)
		cold := *w
		cold.entities = append([]Entity(nil), w.entities...)
		cold.entities[i].summonKey = 0
		if err := cold.restoreMissionActions(rows, recorded); err != nil {
			t.Fatal(err)
		}
		if got := cold.savedOrder(1); got == nil || got.stoodDown != down || cold.entities[i].summonKey != summonKeyOf(3) {
			t.Fatalf("order %+v, summon key %d, want stood down %v", got, cold.entities[i].summonKey, down)
		}
	}
	other := *w
	other.savedGroups, other.entities = cloneSavedGroups(w.savedGroups), slices.Clone(w.entities)
	other.savedOrder(1).State, other.savedOrder(1).stoodDown, other.entities[i].blessPrepared = uint32(actorStateGuard), true, 1
	other.tick += blessPauseTicks + 1
	cold := other
	cold.savedGroups, cold.entities = cloneSavedGroups(other.savedGroups), slices.Clone(other.entities)
	cold.savedOrder(1).stoodDown, cold.entities[i].blessPrepared = false, 0
	if err := cold.restoreMissionActions(other.MissionActions(recorded), recorded); err != nil {
		t.Fatal(err)
	}
	if got := cold.savedOrder(1); got == nil || !got.stoodDown || cold.entities[i].blessPrepared != 1 {
		t.Fatalf("order %+v, Bless mark %d", got, cold.entities[i].blessPrepared)
	}
	gone := w.MissionActions(recorded).Remapped(func(id EntityID, _ bool) (EntityID, error) {
		if id == 3 {
			return 0, errors.New("no record")
		}
		return id, nil
	})
	at := slices.IndexFunc(gone.Units, func(m MissionAction) bool { return m.Actor.Entity == 1 })
	if at < 0 || gone.Units[at].Actor.Order == nil || gone.Units[at].Actor.Summoner == nil || *gone.Units[at].Actor.Summoner != goneSummoner {
		t.Fatalf("the creature of a caster without a record: %+v", gone.Units)
	}

	// The creatures of two such casters do not count against one limit.
	one, two := EntityID(3), EntityID(4)
	var units []MissionAction
	for i, by := range []*EntityID{&one, &two, &one} {
		units = append(units, MissionAction{Actor: ActorContinuation{Entity: EntityID(10 + i), Summoner: by}})
	}
	apart := MissionActions{Units: units}.Remapped(func(id EntityID, _ bool) (EntityID, error) {
		if id < 10 {
			return 0, errors.New("no record")
		}
		return id, nil
	})
	if len(apart.Units) != 3 {
		t.Fatalf("%d creatures, want 3", len(apart.Units))
	}
	if a, b, c := *apart.Units[0].Actor.Summoner, *apart.Units[1].Actor.Summoner, *apart.Units[2].Actor.Summoner; a == b || a != c {
		t.Errorf("the creatures count against %d, %d and %d, want the first and the last against one", a, b, c)
	}
}

// Each part of the unfinished actions stands in the rows of a mission of the
// second game, whose LOAD reads the records and the rows alone, or needs none.
func TestMissionRowsNameEveryUnfinishedAction(t *testing.T) {
	stands := map[string]string{
		"SessionVersion": "none: the version of this form",
		"ActorTraversal": "MissionContinuation.Traversal",
		"Actors":         "MissionActions.Units and MissionContinuation.Motions",
		"Books":          "MissionAction.Book and Flight",
		"Scrolls":        "MissionAction.Scrolls",
		"Scripts":        "MissionActions.Scripts",
		"Reservations":   "none: a scroll of the rows holds its item itself",
		"Healing":        "none: the Player's record and the row NoHealing",
		"EffectCasters":  "MissionActions.Casters",
		"StructureUses":  "MissionAction.Use",
		"AutoCast":       "none: the Player's record",
	}
	for _, f := range reflect.VisibleFields(reflect.TypeFor[ActionContinuations]()) {
		if stands[f.Name] == "" {
			t.Errorf("ActionContinuations.%s: a mission saved with it loses it on LOAD; give it a row and name it here", f.Name)
		}
		delete(stands, f.Name)
	}
	for name := range stands {
		t.Errorf("ActionContinuations has no field %s", name)
	}
}
