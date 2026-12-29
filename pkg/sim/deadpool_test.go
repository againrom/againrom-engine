package sim

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"reflect"
	"testing"
)

// A body joins the dead list at its teardown, so the earlier teardown stands
// first. An order other than id order enters the byte form and the hash and
// survives a cold load and LoadDeadList; a malformed order is refused with
// the World unchanged.
func TestSecondDeadRankByteForm(t *testing.T) {
	w := animateWorld(t, fallenBody(2, 16, 16, -15, 6), fallenBody(3, 16, 16, -15, 3))
	w.entities[0].KnownSpells = 0
	for range 8 {
		Step(w, nil)
	}
	// The tick register is non-default after a step and would add its own
	// wrapper; this test reads the dead-rank wrapper outermost.
	w.setRegisterAt(999, 0)
	w.sessionExtras = SessionExtras{}
	if got := w.DeadList(); !reflect.DeepEqual(got, []EntityID{3, 2}) {
		t.Fatalf("dead list %v, want [3 2]", got)
	}
	ranked, err := w.MarshalBinary()
	if err != nil || ranked[0] != deadRankFormVersion {
		t.Fatalf("the order did not enter the byte form: %v", err)
	}
	cold := cloneWorld(t, w)
	if !reflect.DeepEqual(cold.DeadList(), w.DeadList()) || cold.Hash() != w.Hash() {
		t.Fatal("the order was lost across a cold load")
	}
	unranked := cloneWorld(t, w)
	unranked.entities[1].deadRank, unranked.entities[2].deadRank = 0, 0
	plain, err := unranked.MarshalBinary()
	if err != nil || plain[0] == deadRankFormVersion || unranked.Hash() == w.Hash() {
		t.Fatalf("id order wrote a form or the order left the hash: %v", err)
	}
	unranked.LoadDeadList([]EntityID{1, 3, 2})
	if unranked.Hash() != w.Hash() {
		t.Fatal("the loaded order differs")
	}
	for _, words := range [][]uint32{{}, {1}, {1, 2}, {3, 1}, {0, 2, 1}, {2, 2}, {2, 1, 1}} {
		ws := beginWrapper(plain)
		bad := bytes.Clone(plain)
		for _, v := range words {
			bad = binary.LittleEndian.AppendUint32(bad, v)
		}
		bad = endWrapper(bad, ws, deadRankFormVersion)
		if err := cold.UnmarshalBinary(bad); err == nil || cold.Hash() != w.Hash() {
			t.Fatalf("order words %v accepted or changed the World: %v", words, err)
		}
	}
	good := endWrapper(binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(bytes.Clone(plain), 2), 1), beginWrapper(plain), deadRankFormVersion)
	if err := cold.UnmarshalBinary(good); err != nil || cold.Hash() != w.Hash() {
		t.Fatalf("the written order was refused: %v", err)
	}
}

// fallenBody is a body lying where it fell at health hp; its teardown comes
// on the tick its dwell of dwell ticks ends.
func fallenBody(id EntityID, x, y, hp int32, dwell uint16) Entity {
	e := animateCorpse(id, DecayFallen)
	e.X, e.Y, e.HP, e.Dwell = x, y, hp, dwell
	return e
}

// goneBody is a body past the ladder's last rung: the next decay pass, or a
// direct removal, leaves its terminal row.
func goneBody(id EntityID, x, y int32) Entity {
	e := animateCorpse(id, decayLast)
	e.X, e.Y, e.HP = x, y, decayGoneHP-100
	return e
}

// actorKinds names each actor by id, decay stage and health.
func actorKinds(w *World) []string {
	var out []string
	for _, e := range w.entities {
		out = append(out, fmt.Sprintf("%d:k%d:hp%d", e.ID, e.Decay, e.HP))
	}
	return out
}

func terminalIDs(w *World) []EntityID {
	var ids []EntityID
	for _, r := range w.CurrentTerminalActors() {
		ids = append(ids, r.ID)
	}
	return ids
}

// Kind-2 bodies 2 and 3 lie on 16,16 and 3 tears down first; kind-3 body 4
// there joins before both. The arm takes 3, which no spell built, so the
// creature is a new unit with the corpse's numbers and 3 keeps its terminal
// row (R2-ENGINE-780, R2-ENGINE-781). Once that creature has died and its
// body finished, the next raise takes it again.
func TestSecondAnimateTakesTheFirstCorpseOfTheDeadList(t *testing.T) {
	w := animateWorld(t, fallenBody(2, 16, 16, -15, 6), fallenBody(3, 16, 16, -15, 3), fallenBody(4, 16, 16, -25, 1), fallenBody(5, 18, 16, -15, 2))
	w.entities[0].KnownSpells = 0
	for range 8 {
		Step(w, nil)
	}
	for i, kind := range []DecayStage{2, 2, 3, 2} {
		if e := w.entities[i+1]; e.Decay != kind || e.Alive() {
			t.Fatalf("body %d: kind %d alive %v before the cast", e.ID, e.Decay, e.Alive())
		}
	}
	if !w.ordinaryEffectPayload(0, 1, w.spells[0], 17) {
		t.Fatal("Animate Dead did not raise a corpse")
	}
	if len(w.entities) != 5 || w.entities[1].ID != 2 || w.entities[1].Decay != 2 || w.entities[2].Decay != 3 || w.entities[3].Decay != 2 {
		t.Fatalf("the arm took another body than 3: %+v", actorKinds(w))
	}
	got, template := w.entities[4], w.spellCreatures[0].Actor
	if got.ID != 6 || !got.Alive() || got.TypeID != template.TypeID || got.X != 16 || got.Y != 16 {
		t.Fatalf("raised actor %d type %d at %d,%d, want id 6 type %d at 16,16", got.ID, got.TypeID, got.X, got.Y, template.TypeID)
	}
	if got.MaxHP != 121 || got.HP != 121 || got.NativeBasis.Body != 65 ||
		got.Reaction != 24 || got.Mind != 39 || got.Spirit != 31 || got.ToHit != 73 || got.Defence != 81 {
		t.Fatalf("the copies did not read the corpse: health %d/%d body %d reaction %d", got.HP, got.MaxHP, got.NativeBasis.Body, got.Reaction)
	}
	if ids := terminalIDs(w); !reflect.DeepEqual(ids, []EntityID{3}) {
		t.Fatalf("terminal rows %v, want the consumed corpse 3", ids)
	}
	w.entities[4].setCurrentHealth(decayGoneHP - 100)
	w.entities[4].Decay = decayLast
	w.clearFelled(4)
	w.remove([]EntityID{6})
	w = cloneWorld(t, w)
	if !w.ordinaryEffectPayload(0, 1, w.spells[0], 17) {
		t.Fatal("the second raise did not land")
	}
	if i := indexOfEntity(w.entities, 6); i < 0 || !w.entities[i].Alive() || w.entities[i].MaxHP != 121 {
		t.Fatalf("the second raise did not take the finished creature 6: %+v", actorKinds(w))
	}
	if ids := terminalIDs(w); !reflect.DeepEqual(ids, []EntityID{2, 3}) {
		t.Fatalf("terminal rows %v, want the consumed corpses 2 and 3", ids)
	}
	cloneWorld(t, w)
}

// An older raised unit of kind 5 stands on the reuse list, so the pool
// returns it: the creature takes its id and copies the corpse, and the corpse
// stays consumed at kind 5.
func TestSecondAnimateReusesTheOlderPooledUnit(t *testing.T) {
	w := animateWorld(t, goneBody(2, 10, 10), animateCorpse(3, 2))
	w.remove([]EntityID{2})
	w.joinReuseList(2, false)
	if ids := terminalIDs(w); !reflect.DeepEqual(ids, []EntityID{2}) {
		t.Fatalf("pooled rows %v, want [2]", ids)
	}
	if !w.ordinaryEffectPayload(0, 1, w.spells[0], 17) {
		t.Fatal("Animate Dead did not raise the corpse")
	}
	if len(w.entities) != 2 {
		t.Fatalf("actors=%d, want caster and raised actor", len(w.entities))
	}
	got := w.entities[1]
	if got.ID != 2 || got.X != 16 || got.Y != 16 || got.MaxHP != 121 || got.HP != 121 || got.Reaction != 24 || got.Mind != 39 || got.NativeBasis.Body != 65 {
		t.Fatalf("raised actor %d at %d,%d health %d/%d reaction %d, want id 2 copying corpse 3 at 16,16", got.ID, got.X, got.Y, got.HP, got.MaxHP, got.Reaction)
	}
	terminal := w.CurrentTerminalActors()
	if len(terminal) != 1 || terminal[0].ID != 3 || terminal[0].HP != controlSpiritCorpseHP || terminal[0].Stage != consumedCorpseStage {
		t.Fatalf("terminal rows %+v, want the consumed corpse 3 alone", terminal)
	}
	cloneWorld(t, w)
}

// A blocked cell fails the placement after the pool took its unit, which
// leaves; the corpse stays consumed (R2-ENGINE-782).
func TestSecondAnimateFailedPlacementLeavesTheTakenUnitGone(t *testing.T) {
	blocker := spEnt(9, 16, 16)
	blocker.TokenSize = 1
	w := animateWorld(t, animateCorpse(2, 2), blocker)
	w.ordinaryEffectPayload(0, 1, w.spells[0], 17)
	if len(w.entities) != 2 || w.entities[1].ID != 9 {
		t.Fatalf("failed placement left actors %+v", actorKinds(w))
	}
	if ids := terminalIDs(w); !reflect.DeepEqual(ids, []EntityID{2}) {
		t.Fatalf("terminal rows %v, want the consumed corpse 2", ids)
	}
	cloneWorld(t, w)

	w = animateWorld(t, goneBody(2, 10, 10), animateCorpse(3, 2), blocker)
	w.remove([]EntityID{2})
	w.joinReuseList(2, false)
	w.ordinaryEffectPayload(0, 1, w.spells[0], 17)
	if len(w.entities) != 2 || w.entities[1].ID != 9 {
		t.Fatalf("failed placement left actors %+v", actorKinds(w))
	}
	terminal := w.CurrentTerminalActors()
	if len(terminal) != 1 || terminal[0].ID != 3 || terminal[0].HP != controlSpiritCorpseHP || terminal[0].Stage != consumedCorpseStage {
		t.Fatalf("terminal rows %+v, want the consumed corpse 3 alone", terminal)
	}
	cloneWorld(t, w)
}

// Once the first Summon's unit has died and its body finished, the second
// Summon takes it from the pool and keeps its id (R2-ENGINE-455).
func TestSecondSummonReusesTheIdOfAFinishedUnit(t *testing.T) {
	w := summonWorld(t, 0x25, 0)
	if !w.ordinaryEffectPayload(0, 0, w.spells[0], 50) || len(w.entities) != 2 || w.entities[1].ID != 2 {
		t.Fatalf("first Summon built %+v", actorKinds(w))
	}
	const casterDoll, creatureDoll int32 = 1001, 2002
	w.setMissionDoll(1, casterDoll)
	w.setMissionDoll(2, creatureDoll)
	w.entities[1].setCurrentHealth(decayGoneHP - 100)
	w.entities[1].Decay = decayLast
	w.clearFelled(1)
	w.remove([]EntityID{2})
	if ids := terminalIDs(w); !reflect.DeepEqual(ids, []EntityID{2}) {
		t.Fatalf("pooled rows %v, want [2]", ids)
	}
	if !w.ordinaryEffectPayload(0, 0, w.spells[0], 50) {
		t.Fatal("second Summon did not land")
	}
	if len(w.entities) != 2 || w.entities[1].ID != 2 || !w.entities[1].Alive() || w.entities[1].Owner != w.entities[0].Owner {
		t.Fatalf("second Summon built %+v, want id 2 reused", actorKinds(w))
	}
	if got := w.MissionDollOf(2); got != 0 {
		t.Fatalf("reused unit 2 wears doll %d, want its own 0", got)
	}
	if got := w.MissionDollOf(1); got != casterDoll {
		t.Fatalf("unit 1 wears doll %d, want %d", got, casterDoll)
	}
	if ids := terminalIDs(w); len(ids) != 0 {
		t.Fatalf("the reused unit kept a terminal row: %v", ids)
	}
	if !w.ordinaryEffectPayload(0, 0, w.spells[0], 50) || len(w.entities) != 3 || w.entities[2].ID != 3 {
		t.Fatalf("third Summon with an empty pool built %+v, want id 3", actorKinds(w))
	}
	cold := cloneWorld(t, w)
	Step(w, nil)
	Step(cold, nil)
	if w.Hash() != cold.Hash() {
		t.Fatal("next tick differs after a cold load")
	}
}

func TestSecondSummonTakesThePoolInListOrder(t *testing.T) {
	w := summonWorld(t, 0x25, 0, goneBody(2, 3, 3), goneBody(3, 4, 3))
	w.remove([]EntityID{3, 2})
	w.joinReuseList(3, false)
	w.joinReuseList(2, false)
	for _, want := range []EntityID{3, 2, 4} {
		if !w.ordinaryEffectPayload(0, 0, w.spells[0], 50) || indexOfEntity(w.entities, want) < 0 {
			t.Fatalf("Summon did not build id %d: %+v", want, actorKinds(w))
		}
	}
	if ids := terminalIDs(w); len(ids) != 0 {
		t.Fatalf("pool rows %v left", ids)
	}
	cloneWorld(t, w)
}

// A Summon whose placement fails has taken its pooled unit, which leaves
// play (R2-ENGINE-791).
func TestSecondSummonFailedPlacementLeavesTheTakenUnitGone(t *testing.T) {
	var ring []Entity
	id := EntityID(2)
	for y := int32(13); y <= 19; y++ {
		for x := int32(13); x <= 19; x++ {
			if x != 16 || y != 16 {
				ring = append(ring, spEnt(id, x, y))
				id++
			}
		}
	}
	w := summonWorld(t, 0x25, 0, append(ring, goneBody(id, 3, 3))...)
	w.remove([]EntityID{id})
	w.joinReuseList(id, false)
	if w.ordinaryEffectPayload(0, 0, w.spells[0], 50) {
		t.Fatal("Summon landed with no free cell")
	}
	if len(w.entities) != len(ring)+1 {
		t.Fatalf("aborted Summon left %d actors", len(w.entities))
	}
	if ids := terminalIDs(w); len(ids) != 0 {
		t.Fatalf("the taken unit kept its terminal row: %v", ids)
	}
	cloneWorld(t, w)
}

// csTwoTeardownsWorld is csItemWorld with bodies 4 and 5 fallen on 5,5 after
// six ticks: 5 tears down first, so the dead list is 3, 5, 4.
func csTwoTeardownsWorld(t *testing.T) *World {
	t.Helper()
	w := csItemWorld(t, DomainAir)
	a, b := spEnt(4, 5, 5), spEnt(5, 5, 5)
	a.HP, a.Decay, a.Dwell = -15, DecayFallen, 4
	b.HP, b.Decay, b.Dwell = -15, DecayFallen, 2
	w2, err := NewSummoningWorld(30, Bounds{Width: 16, Height: 16}, ModeCanonical, Terrain{}, append(w.Entities(), a, b), nil, Relations{}, nil, nil, []SpellRule{csRule()}, hlGhostTemplate())
	if err != nil {
		t.Fatal(err)
	}
	w2.entities[2].HP, w2.entities[2].Decay = -10, DecayBones
	for range 6 {
		Step(w2, nil)
	}
	if got := w2.DeadList(); !reflect.DeepEqual(got, []EntityID{3, 5, 4}) {
		t.Fatalf("dead list %v, want [3 5 4]", got)
	}
	return w2
}

// The first game ranks a body at its teardown, and Control Spirit takes the
// first stage-2 body of the dead list on the cell, not the target and not the
// lowest id (MAGIC-539, TRIG-REAP-017). The order crosses a cold load.
func TestFirstGameRaiseTakesTheEarlierTeardownOnTheCell(t *testing.T) {
	w := csTwoTeardownsWorld(t)
	if cold := cloneWorld(t, w); !reflect.DeepEqual(cold.DeadList(), w.DeadList()) || cold.Hash() != w.Hash() {
		t.Fatal("the first-game order was lost across a cold load")
	}
	if !w.ordinaryEffectPayload(0, indexOfEntity(w.entities, 4), w.spells[0], 17) {
		t.Fatal("first-game raise refused")
	}
	if indexOfEntity(w.entities, 5) >= 0 || indexOfEntity(w.entities, 4) < 0 || indexOfEntity(w.entities, 3) < 0 {
		t.Fatalf("actors %v, want body 5 consumed and 3, 4 kept", actorKinds(w))
	}
	g := w.entities[len(w.entities)-1]
	if g.Class != hlGhostTemplate().Class || g.Owner != 7 || g.X != 5 || g.Y != 5 {
		t.Fatalf("raised actor %+v, want the owner-7 Ghost on 5,5", g)
	}
	cloneWorld(t, w)
}

// The first game pools no unit: a cheat summon mints a fresh id and leaves
// a finished unit's terminal row in place.
func TestFirstGameCheatSummonTakesNoPooledUnit(t *testing.T) {
	w := csTwoTeardownsWorld(t)
	i := indexOfEntity(w.entities, 4)
	w.entities[i].setCurrentHealth(decayGoneHP - 100)
	w.entities[i].Decay = decayLast
	w.clearFelled(i)
	w.remove([]EntityID{4})
	if ids := terminalIDs(w); !reflect.DeepEqual(ids, []EntityID{4}) {
		t.Fatalf("terminal rows %v, want [4]", ids)
	}
	summoned := spEnt(0, 0, 0)
	summoned.Owner, summoned.TokenSize, summoned.Reach = 7, 1, 1
	id, err := w.CheatSummon(summoned, nil, [EquipSlots]ItemInstance{}, 8, 8)
	if err != nil {
		t.Fatalf("cheat summon: %v", err)
	}
	if id <= 5 {
		t.Fatalf("cheat summon took id %d, want a fresh one", id)
	}
	if ids := terminalIDs(w); !reflect.DeepEqual(ids, []EntityID{4}) {
		t.Fatalf("terminal rows %v after the summon, want [4]", ids)
	}
	cloneWorld(t, w)
}

func TestRaiseKeepsTheUnplacedBodyInItsSavedSlot(t *testing.T) {
	for _, game := range []string{"Control Spirit", "Animate Dead"} {
		t.Run(game, func(t *testing.T) {
			var w *World
			var spell SpellID
			var cell uint16
			var want int32
			if game == "Control Spirit" {
				w = hlGhostWorld(t, 34, []SpellRule{csRule()}, hlGhostTemplate(), effectMage(1, 1, 1, 1<<25))
				spell, cell, want = 25, 0x0202, 60
			} else {
				w = animateWorld(t, animateCorpse(2, 3), animateCorpse(3, 2))
				spell, cell, want = 22, 0x1010, 121
			}
			earlier, chosen := deadInput(10, 2, -14), deadInput(9, 2, -14)
			earlier.Source.MapUnitID, earlier.Source.State.Cell = 0, cell
			earlier.Raise.TypeID = 82
			chosen.Source.State.Cell = cell
			chosen.Source.MaxHP, chosen.Source.MaxHPPresent = 121, true
			chosen.Raise = DeadRaise{TypeID: 35, Body: 65, Reaction: 47, Mind: 39, Spirit: 31, ToHit: 73, Defence: 81}
			if game == "Control Spirit" {
				earlier.Source.State.Stage, earlier.Source.State.HP = 3, -28
				chosen.Source.MapUnitID = 0
			}
			if err := w.ImportOriginalDeadActors([]OriginalDeadActor{earlier, chosen}); err != nil {
				t.Fatal(err)
			}
			if err := w.RestoreDeadBodies([]DeadBody{{ID: 9, Carried: []ItemStack{StackItem(PlainItem(0x1234), 2)}}}); err != nil {
				t.Fatal(err)
			}
			w.LoadDeadList([]EntityID{2, 10, 9, 3})
			before := w.DeadBodies()
			w = cloneWorld(t, w)
			if game == "Animate Dead" && !reflect.DeepEqual(w.DeadList(), []EntityID{2, 10, 9, 3}) {
				t.Fatalf("mixed dead list %v", w.DeadList())
			}
			if why := w.BookSpellRefusal(1, 9, uint32(spell)); why != "" {
				t.Fatal(why)
			}
			scroll := cloneWorld(t, w)
			scroll.releaseScroll(0, ScrollCast{Caster: 1, AtCell: true, X: int32(cell & 255), Y: int32(cell >> 8)}, scroll.spells[0], 17, nil)
			if scroll.OriginalDeadActors()[1].Current.Stage != 5 {
				t.Fatal("scroll missed the unplaced body")
			}
			stepRead(w, []Command{Cast(1, 9, spell)})
			e, ok := w.Entity(11)
			for n := 0; !ok && n < 255; n++ { // the turn, then the wind-up
				StepObserved(w, nil)
				e, ok = w.Entity(11)
			}
			if !ok || e.MaxHP != want || e.Reaction != 24 || e.Mind != 39 || e.Spirit != 31 || e.ToHit != 73 || e.Defence != 81 {
				t.Fatalf("wrong raised creature %v", actorKinds(w))
			}
			w = cloneWorld(t, w)
			rows := w.OriginalDeadActors()
			if len(rows) != 2 || rows[0].ID != 10 || rows[0].Current.Stage == 5 || rows[1].ID != 9 ||
				rows[1].Source.MapUnitID != chosen.Source.MapUnitID || rows[1].Source.Identity != chosen.Source.Identity ||
				rows[1].Current.Stage != 5 || rows[1].Current.HP != controlSpiritCorpseHP || rows[1].Current.RuntimeID != 0 ||
				!reflect.DeepEqual(before, w.DeadBodies()) {
				t.Fatalf("body or contents changed: %+v", rows)
			}
		})
	}
}

func TestSecondSummonTakesDepartedUnitsInPlayerOrder(t *testing.T) {
	a, b, body := spEnt(2, 4, 4), spEnt(3, 5, 5), animateCorpse(4, 2)
	a.Owner, b.Owner, body.Owner = 2, 2, 2
	a.Group, b.Group = 8, 8
	body.X, body.Y = 10, 10
	w := summonWorld(t, 0x25, 0, a, b, body)
	groups := []SavedGroup{
		{ID: 1, Owner: SavedGroupReference{Class: 1, Owner: SelfSlot}, Members: []SavedGroupMember{{Entity: 1, Bound: true}}},
		{ID: 2, Owner: SavedGroupReference{Class: 1, Owner: 2}, Members: []SavedGroupMember{{Entity: 3, Bound: true}, {Entity: 2, Bound: true}}},
	}
	if err := w.ImportSavedGroups(groups, nil); err != nil {
		t.Fatal(err)
	}
	if err := w.ImportSavedGroupPlayers([]SavedGroupPlayer{{ID: 1, Slot: SelfSlot}, {ID: 2, Slot: 2}},
		[]SavedGroupContainer{{GroupID: 1, PlayerID: 1}, {GroupID: 2, PlayerID: 2}}); err != nil {
		t.Fatal(err)
	}
	if !w.castSummon(0) {
		t.Fatal("first summon failed")
	}
	w.removePlayerUnits(2)
	order := []EntityID{5, 3, 2}
	if !reflect.DeepEqual(w.ReuseList(), order) || !reflect.DeepEqual(w.DeadList(), []EntityID{4}) || len(w.CurrentTerminalActors()) != 0 {
		t.Fatalf("reuse %v, bodies %v, terminal %v", w.ReuseList(), w.DeadList(), terminalIDs(w))
	}
	w = cloneWorld(t, w)
	for _, id := range []EntityID{3, 2} {
		if !w.castSummon(0) {
			t.Fatal("summon failed")
		}
		if e, ok := w.Entity(id); !ok || !e.Alive() || e.Owner != SelfSlot || !reflect.DeepEqual(w.ReuseList(), order) {
			t.Fatalf("wanted id %d, actors %v, reuse %v", id, actorKinds(w), w.ReuseList())
		}
	}
	cloneWorld(t, w)
}

// TestSecondPoolSkipsPeopleOnlyInRussianBuild runs Summon and Control Spirit
// on a pool holding a departed Human and a plain Unit, before and after the
// world byte form and on an older form without the class section
// (R2-ENGINE-459, R2-ENGINE-7142). Its fixtures are those of
// TestSecondSummonTakesDepartedUnitsInPlayerOrder.
func TestSecondPoolSkipsPeopleOnlyInRussianBuild(t *testing.T) {
	for _, tc := range []struct {
		name    string
		russian bool
		wantNew EntityID
	}{
		{"English", false, 2},
		{"Russian", true, 3},
	} {
		for _, arm := range []string{"Summon", "Control Spirit"} {
			t.Run(tc.name+"/"+arm, func(t *testing.T) {
				person, unit := spEnt(2, 4, 4), spEnt(3, 5, 5)
				person.Humanoid, person.Owner = true, 2
				unit.Owner = 2
				var w *World
				cast := func(w *World) bool {
					if arm == "Summon" {
						return w.ordinaryEffectPayload(0, 0, w.spells[0], 50)
					}
					return w.ordinaryEffectPayload(0, indexOfEntity(w.entities, 6), w.spells[0], 17)
				}
				if arm == "Summon" {
					w = summonWorld(t, 0x25, 0, person, unit)
				} else {
					w = animateWorld(t, person, unit, animateCorpse(6, 2))
				}
				w.removePlayerUnits(2)
				if got := w.ReuseList(); !reflect.DeepEqual(got, []EntityID{2, 3}) {
					t.Fatalf("departed pool %v, want [2 3]", got)
				}
				raw, err := w.MarshalBinary()
				if err != nil {
					t.Fatal(err)
				}
				env, ok := readWrapper(raw, reuseClassFormVersion)
				if !ok {
					t.Fatalf("mixed pool form begins with %d, want the class section", raw[0])
				}
				w = cloneWorld(t, w)
				w.SetBuildRules(BuildRules{PoolUnitOnly: tc.russian})
				if !cast(w) {
					t.Fatalf("%s did not land", arm)
				}
				got, ok := w.Entity(tc.wantNew)
				other := EntityID(3)
				if tc.wantNew == 3 {
					other = 2
				}
				if !ok || !got.Alive() || got.Humanoid {
					t.Fatalf("%s: actor %d = %+v, %v; want the plain creature", arm, tc.wantNew, got, ok)
				}
				if _, still := w.Entity(other); still {
					t.Fatalf("%s: other departed unit %d still stands", arm, other)
				}
				old := &World{spellCreatures: w.spellCreatures, ghost: w.ghost}
				old.SetBuildRules(BuildRules{PoolUnitOnly: tc.russian})
				if err := old.UnmarshalBinary(env.base()); err != nil {
					t.Fatalf("old form: %v", err)
				}
				if !cast(old) {
					t.Fatalf("%s did not land from the old form", arm)
				}
				if _, ok := old.Entity(2); !ok {
					t.Fatalf("%s old form passed over the first pool id", arm)
				}
			})
		}
	}
}
