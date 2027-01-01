package sim

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func innVisitWorld(t *testing.T) (*World, InnMap, BuildingVisit) {
	t.Helper()
	entities := []Entity{{ID: 1, Owner: SelfSlot, X: 2, Y: 2, HP: 40, MaxHP: 40, MainSkill: 1, TypeID: HumanTypeID}, {ID: 2, Owner: SelfSlot, X: 3, Y: 2, HP: 40, MaxHP: 40, MainSkill: 1}, {ID: 3, Owner: 2, X: 14, Y: 14, HP: 40, MaxHP: 40}}
	entities[0].NativeBasis.ScalarsPresent = true
	entities[0].NativeBasis.ScalarKnown = 1 << ScalarU130
	entities[0].NativeBasis.Scalars[ScalarU130] = 124900
	buildings := []Structure{{ID: 0, Kind: 67, Col: 2, Row: 2, Width: 1, Height: 1, Owner: 1}, {ID: 1, Kind: 68, Col: 14, Row: 14, Width: 1, Height: 1, Owner: 2}}
	w, err := NewStructuredWorld(7, Bounds{Width: 20, Height: 20}, ModeCanonical, Terrain{}, entities, secondGameScript(t, nil, nil, nil), Relations{}, nil, nil, nil, GhostTemplate{}, buildings)
	if err != nil {
		t.Fatal(err)
	}
	sites := InnMap{Sites: []InnSite{{Structure: 0, Key: 7, Col: 2, Row: 2, Word: 3}, {Structure: 1, Key: 9, Col: 14, Row: 14}}, Escorts: []EntityID{2, 3}}
	sites.Bind(w)
	w.SetMainHeroes([]EntityID{1, 3})
	return w, sites, BuildingVisit{Entity: 1, Class: VisitInn, Structure: 0}
}

func enterQuestInn(t *testing.T, w *World, v BuildingVisit, privilege byte) []InnOption {
	t.Helper()
	if !w.entities[indexOfEntity(w.entities, v.Entity)].OffMap {
		w.enterBuilding(indexOfEntity(w.entities, v.Entity), w.structures[v.Structure], VisitInn)
	}
	v.OpenInn(w, privilege)
	return v.InnOptions(w)
}

func chooseInn(v BuildingVisit, w *World, request uint32) bool {
	_, ok := v.ChooseInn(w, request)
	return ok
}

func TestInnQuestOfferUsesMapAndVisitor(t *testing.T) {
	w, m, v := innVisitWorld(t)
	if chooseInn(v, w, 0) || len(v.InnOptions(w)) != 0 {
		t.Fatal("outside visitor was admitted")
	}
	choices := enterQuestInn(t, w, v, 0)
	if len(choices) != 2 || choices[0].Key != "quest4" || choices[1].Key != "quest5" || choices[1].Target != 9 || w.inn.InnQuests[0].Subject != 2 {
		t.Fatalf("offers %+v, entries %+v", choices, w.inn.InnQuests)
	}
	v.OpenInn(w, 0)
	if len(w.inn.InnQuests) != 2 {
		t.Fatal("repeated entry duplicated an offer")
	}
	m.Sites[1].Key = 7
	m.Bind(w)
	w.inn.InnQuests = nil
	if got := enterQuestInn(t, w, v, 0); len(got) != 0 {
		t.Fatal("duplicate key counted as another inn", got)
	}
}

func TestInnQuestDisabledParcelDrawsUntilAnotherInn(t *testing.T) {
	w, m, v := innVisitWorld(t)
	m.Escorts, m.Sites[0].Word = nil, 0
	m.Bind(w)
	// The Inn added last is counted first.
	draws := &scriptedDraws{answers: map[int32][]int32{1: {1, 1, 0}}}
	w.rng.scripted = draws
	if opts := enterQuestInn(t, w, v, 0); len(opts) != 0 {
		t.Fatal("disabled parcel offered", opts)
	}
	if !slices.Equal(draws.widths, []int32{1, 1, 1}) {
		t.Fatalf("destination draws %v, want two giver draws then the other inn", draws.widths)
	}
}

func TestInnQuestDeadEscortOfferLapses(t *testing.T) {
	w, _, v := innVisitWorld(t)
	enterQuestInn(t, w, v, 0)
	w.leaveBuilding(0)
	w.placeAt(1, 13, 14)
	w.entities[1].setCurrentHealth(-1)
	awardKills(w, 2)
	enterQuestInn(t, w, v, 0)
	rep := StepHeld(w, []Command{ChooseInn(v, InnOfferKey)}, nil)
	if len(rep.Settled) != 1 || rep.Settled[0].InnOwner != SelfSlot || rep.Settled[0].Choice.Subject != 2 {
		t.Fatalf("dead escort choice: %+v", rep.Settled)
	}
	accepted := rep.Settled[0].OK
	w.checkInnArrivalsAt(w.innTime())
	v.OpenInn(w, 0)
	for i, o := range v.InnOptions(w) {
		if o.Key == "treasuremoney" {
			chooseInn(v, w, uint32(i))
			break
		}
	}
	if accepted || w.Purse(1) != 0 || slices.ContainsFunc(w.inn.InnQuests, func(q InnQuest) bool { return q.Kind == innEscort }) {
		t.Fatalf("dead escort accepted %t, purse %d, entries %+v", accepted, w.Purse(1), w.inn.InnQuests)
	}
	if options := v.InnOptions(w); len(options) != 1 || options[0].Key != "quest5" {
		t.Fatalf("other offer lost: %+v", options)
	}
}

func TestInnQuestSourceKillGuard(t *testing.T) {
	w, _, v := innVisitWorld(t)
	enterQuestInn(t, w, v, 0)
	if !chooseInn(v, w, 0) {
		t.Fatal("escort missing")
	}
	e := &w.entities[1]
	e.SourceBinding = SourceBinding{Class: 1, ArchiveIndex: 1, DisplayBacking: 1}
	e.ActorLoad.Present, e.ActorLoad.Source.Class = true, 1
	if err := e.SourceBinding.Validate(*e); err != nil {
		t.Fatal(err)
	}
	w.placeAt(1, 13, 14)
	e.setCurrentHealth(-1)
	awardKills(w, e.ID)
	if got := w.inn.InnQuests[0].State; got != innActive {
		t.Fatalf("source U148=1 reached state %d on kill", got)
	}
	w.checkInnArrivalsAt(w.innTime())
	if got := w.inn.InnQuests[0].State; got != innActive {
		t.Fatalf("dead escort at destination reached state %d", got)
	}
}

func TestInnQuestRegisteredEscortExcludesEveryState(t *testing.T) {
	for _, state := range []uint8{innActive, innFinished, innFailed} {
		w, m, v := innVisitWorld(t)
		w.structures[1].Owner = w.structures[0].Owner
		m.Escorts = []EntityID{2}
		m.Bind(w)
		w.inn.InnQuests = []InnQuest{{Kind: innEscort, State: state, Subject: 2, Owner: 1, Giver: 7, Target: 9}}
		v.Structure = 1
		for _, o := range enterQuestInn(t, w, v, 0) {
			if o.Key == "quest4" {
				t.Errorf("second inn repeated escort 2 while state %d was registered", state)
			}
		}
	}
}

func TestInnQuestStoredMessageUsesLowWordAndFullEventKey(t *testing.T) {
	w, _, v := innVisitWorld(t)
	p := w.currentROM2Policy()
	p.InnQuests = []InnQuest{{Kind: innMessage, State: innOffered, Owner: 1, Giver: 7, Target: 9, Subject: 0x10001, Duration: 160}}
	if err := w.restoreCurrentROM2Policy(p); err != nil {
		t.Fatal(err)
	}
	enterQuestInn(t, w, v, 0)
	if !chooseInn(v, w, 0) {
		t.Fatal("stored message refused")
	}
	q := &w.inn.InnQuests[0]
	w.arriveInnQuest(q, innArrival{target: 9, subject: 1, unitAlive: true}, w.innTime())
	if q.State != innActive {
		t.Fatal("an event with only the matching low word ended the message")
	}
	w.leaveBuilding(0)
	w.placeAt(0, 13, 14)
	w.checkInnArrivalsAt(w.innTime())
	if q := w.inn.InnQuests[0]; q.State != innFinished || q.Subject != 0x10001 {
		t.Fatalf("unit 1 at the destination for full message key: %+v", q)
	}
}

func TestInnQuestParcelConsumesOneFromEachHumanAndLastDecides(t *testing.T) {
	w, _, v := innVisitWorld(t)
	enterQuestInn(t, w, v, 0)
	if !chooseInn(v, w, 1) {
		t.Fatal("parcel refused")
	}
	w.leaveBuilding(0)
	for _, id := range []EntityID{1, 3} {
		if !w.TradeCarried(id, nil, []ItemStack{StackItem(PlainItem(0xe03), 2)}, 0) {
			t.Fatal("bag refused", id)
		}
	}
	players := []SavedGroupPlayer{{Slot: 1, ID: 41}, {Slot: 2, ID: 42}}
	if err := w.RestoreCurrentPlayers(players, []PlayerParticipant{{PlayerID: 41}, {PlayerID: 42}}, true); err != nil {
		t.Fatal(err)
	}
	w.placeAt(0, 9, 10)
	w.placeAt(2, 8, 9)
	w.checkInnArrivalsAt(w.innTime())
	if w.inn.InnQuests[0].State != innActive {
		t.Fatal("accepted at distance five")
	}
	w.placeAt(0, 10, 10)
	w.placeAt(2, 13, 14)
	w.checkInnArrivalsAt(w.innTime())
	a, _ := w.Carried(1)
	b, _ := w.Carried(3)
	if len(a) != 2 || len(b) != 1 || w.inn.InnQuests[0].State != innFailed {
		t.Fatalf("remaining %x %x state %d", a, b, w.inn.InnQuests[0].State)
	}
	w.checkInnArrivalsAt(w.innTime())
	again, _ := w.Carried(1)
	if !slices.Equal(a, again) {
		t.Fatal("failed entry consumed a second time")
	}
	late := w.inn.InnQuests[0]
	late.State, late.Owner = innFinished, 2
	w.arriveInnQuest(&late, innArrival{target: late.Target, subject: late.Subject, carrier: 1, parcel: true}, 0)
	if late.State != innFailed {
		t.Fatal("another player's parcel kept a finished delivery")
	}
	w.innMap.Sites = []InnSite{{Key: 0x21}, {Key: 0x110}, {Key: 5}, {Key: 9}}
	var order []uint32
	for _, s := range w.innVisitOrder() {
		order = append(order, s.Key)
	}
	if !slices.Equal(order, []uint32{9, 5, 0x110, 0x21}) {
		t.Fatalf("inns visited in order %x", order)
	}
}

func TestInnQuestMessageComparesWrappedDeadlineOnlyOnArrival(t *testing.T) {
	w, _, _ := innVisitWorld(t)
	for _, tc := range []struct {
		start, duration, now uint32
		want                 uint8
	}{{0xfffffff0, 16, 0xfffffff0, innFailed}, {0xfffffff0, 16, 983, innFinished}, {0xfffffff0, 16, 984, innFailed},
		{100, 4294968, 143, innFinished}, {100, 4294968, 144, innFailed}} {
		w.inn.InnQuests = []InnQuest{{Kind: innMessage, Owner: 1, Giver: 7, Target: 9, Subject: 1, Start: tc.start, Duration: tc.duration}}
		w.placeAt(0, 2, 2)
		w.checkInnArrivalsAt(tc.now)
		if w.inn.InnQuests[0].State != innActive {
			t.Fatal("expired outside radius")
		}
		w.placeAt(0, 10, 10)
		w.checkInnArrivalsAt(tc.now)
		if got := w.inn.InnQuests[0].State; got != tc.want {
			t.Fatalf("clock %d state %d want %d", tc.now, got, tc.want)
		}
	}
	// 12 and 8 cells at speed 32 under a draw of 19009 are 240.00007 ticks:
	// only the last division drops a fraction (R2-ENGINE-5074).
	const factor = 2*19009 + 3*0x7fff
	if got := innScaledRoot((12*12+8*8)*factor*factor) / (32 * 0x7fff); got != 240 {
		t.Fatalf("time limit %d ticks, want 240", got)
	}
}

func TestInnQuestEscortPositionAndConditionalDeath(t *testing.T) {
	w, _, v := innVisitWorld(t)
	enterQuestInn(t, w, v, 0)
	if !chooseInn(v, w, 0) {
		t.Fatal("escort refused")
	}
	w.leaveBuilding(0)
	w.placeAt(0, 12, 12)
	w.checkInnArrivalsAt(w.innTime())
	unrelated := w.entities[0]
	w.innEscortDeath(unrelated)
	guarded := w.entities[1]
	guarded.NativeBasis.ScalarsPresent = true
	guarded.NativeBasis.ScalarKnown |= 1 << ScalarU148
	guarded.NativeBasis.Scalars[ScalarU148] = 1
	w.innEscortDeath(guarded)
	if w.inn.InnQuests[0].State != innActive {
		t.Fatal("wrong actor or exempt death ended escort")
	}
	dead := cheatCold(t, w)
	dead.entities[1].setCurrentHealth(-1)
	awardKills(dead, 2)
	if dead.inn.InnQuests[0].State != innFailed {
		t.Fatal("matching death did not fail escort")
	}
	w.placeAt(1, 10, 10)
	w.checkInnArrivalsAt(w.innTime())
	if w.inn.InnQuests[0].State != innFinished {
		t.Fatal("escort at diagonal radius four did not arrive")
	}
	w.innEscortDeath(w.entities[1])
	if w.inn.InnQuests[0].State != innFinished {
		t.Fatal("a delivered escort's death failed the quest without the build rule")
	}
	w.build.InnEscortLateDeath = true
	w.innEscortDeath(w.entities[1])
	if w.inn.InnQuests[0].State != innFailed {
		t.Fatal("a delivered escort's death kept the unpaid quest")
	}
}

func TestADeliveredEscortKeepsTheListOfGroupsShortAndALongOneSaves(t *testing.T) {
	w, _, v := innVisitWorld(t)
	w.build.InnEscortStepHandover = true
	enterQuestInn(t, w, v, 0)
	if !chooseInn(v, w, 0) {
		t.Fatal("escort refused")
	}
	w.leaveBuilding(0)
	w.placeAt(1, 10, 10)
	pass := func(n int) int {
		for range n {
			w.checkInnArrivalsAt(w.innTime())
		}
		return len(w.savedGroups.Groups)
	}
	settled := pass(4)
	if e := w.entities[1]; w.inn.InnQuests[0].State != innFinished || e.Owner != 2 {
		t.Fatalf("escort of player %d not delivered: %+v", e.Owner, w.inn.InnQuests)
	}
	if got := pass(20); got != settled {
		t.Fatalf("the list went from %d to %d groups in 20 passes", settled, got)
	}
	s := w.savedGroups
	at := slices.IndexFunc(s.Groups, func(g SavedGroup) bool { return g.Authored && len(g.Members) == 0 && g.Owner.Owner == 2 })
	if at < 0 {
		t.Fatal("no emptied group stands in the list")
	}
	grown := make([]SavedGroup, 65536)
	for i := range grown {
		s.HighWater++
		grown[i] = s.Groups[at]
		grown[i].ID = s.HighWater
	}
	s.Groups = slices.Insert(s.Groups, at, grown...)
	cheatCold(t, w)
	if got := pass(1); got != settled {
		t.Fatalf("a grown list keeps %d groups after a pass, want %d", got, settled)
	}
}

func TestInnQuestCleanupKeepsTheParcelAndOtherOwner(t *testing.T) {
	w, _, v := innVisitWorld(t)
	enterQuestInn(t, w, v, 0)
	if !chooseInn(v, w, 1) {
		t.Fatal("parcel refused")
	}
	other := w.inn.InnQuests[0]
	other.Owner = 2
	w.inn.InnQuests = append(w.inn.InnQuests, other)
	if !chooseInn(v, w, 0xaaaaaaaa) || w.inn.InnQuests[0].State != innFailed || w.inn.InnQuests[1].State != innActive {
		t.Fatal("special request selected wrong entries")
	}
	pack, _ := w.Carried(1)
	if !slices.Contains(pack, 0xe03) {
		t.Fatal("failure removed the parcel")
	}
}

func TestInnQuestVacantInnClearsOnlyItsOffers(t *testing.T) {
	w, _, v := innVisitWorld(t)
	enterQuestInn(t, w, v, 0)
	q := w.inn.InnQuests[0]
	q.State, q.Owner = innActive, 2
	w.inn.InnQuests = append(w.inn.InnQuests, q)
	for range 121 {
		w.ageInnOffers()
	}
	if len(w.inn.InnQuests) != 3 {
		t.Fatal("occupied inn lost offers")
	}
	w.leaveBuilding(0)
	w.ageInnOffers()
	if len(w.inn.InnQuests) != 1 || w.inn.InnQuests[0].State != innActive {
		t.Fatal("cleanup removed active work or retained offers")
	}
	// Inn 7 starts again at 0; Inn 9, empty all along, did one pass before.
	if want := []InnPasses{{Inn: 9, Passes: 1}}; !slices.Equal(w.inn.InnPasses, want) {
		t.Fatalf("counters %v, want %v", w.inn.InnPasses, want)
	}
	// The count runs from the Inn's making, not from its first offers.
	w, _, v = innVisitWorld(t)
	for range 100 {
		w.ageInnOffers()
	}
	enterQuestInn(t, w, v, 0)
	w.leaveBuilding(0)
	for range 20 {
		w.ageInnOffers()
	}
	if len(w.inn.InnQuests) != 2 {
		t.Fatalf("%d offers at pass 120, want 2", len(w.inn.InnQuests))
	}
	var peer World
	if err := peer.UnmarshalBinary(mustMarshal(t, w)); err != nil || peer.Hash() != w.Hash() || !slices.Equal(peer.inn.InnPasses, w.inn.InnPasses) {
		t.Fatalf("the byte form lost the counters: %v", err)
	}
	// A LOAD starts the counters again (R2-ENGINE-5676).
	if err := peer.restoreCurrentROM2Policy(w.currentROM2Policy()); err != nil || len(peer.inn.InnPasses) != 0 || len(peer.inn.InnQuests) != 2 {
		t.Fatalf("after a LOAD: counters %v, %d offers, %v", peer.inn.InnPasses, len(peer.inn.InnQuests), err)
	}
	if w.ageInnOffers(); len(w.inn.InnQuests) != 0 {
		t.Fatal("pass 121 of an empty Inn kept its offers")
	}
}

func TestInnQuestRewardUsesTheVisitingUnitOnce(t *testing.T) {
	for _, key := range []string{"treasuremoney", "treasureitem", "treasurexp"} {
		t.Run(key, func(t *testing.T) {
			w, _, v := innVisitWorld(t)
			v.Entity = 2
			q := InnQuest{Kind: innEscort, State: innFinished, Giver: 7, Target: 9, Owner: 1, Subject: 2}
			w.inn.InnQuests = []InnQuest{q}
			if got := enterQuestInn(t, w, v, 50); len(got) != 0 {
				t.Fatal("zero reward below privilege gate", got)
			}
			v.OpenInn(w, 51)
			// The privilege also passes the stat potion's gate: a hero of
			// stats 0 is offered one, then the gold and the experience.
			if got := v.InnOptions(w); len(got) != 3 || got[0].Key != "treasureitem" || got[0].Item < 0xe41 || got[0].Item > 0xe44 || got[1].Amount != 250 {
				t.Fatal("zero reward gate", got)
			}
			q.Reward = 1249
			var rolls []DeathItemRoll
			w.SetDeathItemDraw(func(roll DeathItemRoll, _ func() int) []ItemInstance {
				rolls = append(rolls, roll)
				if len(rolls) == 1 {
					return []ItemInstance{PlainItem(0xe05)}
				}
				return nil
			})
			w.inn.InnQuests = []InnQuest{q}
			v.OpenInn(w, 0)
			v.OpenInn(w, 0)
			want := []DeathItemRoll{{Min: 1249, Max: 2498, Mask: 0x1b7fffff, Use: 1}, {Min: 936, Max: 1873, Mask: 0x2bffffff, Use: 1}}
			if !slices.Equal(rolls, want) {
				t.Fatalf("reward generator calls %v", rolls)
			}
			opts := v.InnOptions(w)
			i := slices.IndexFunc(opts, func(o InnOption) bool { return o.Key == key })
			pools := [4]int32{w.entities[1].HP, w.entities[1].MaxHP, w.entities[1].Mana, w.entities[1].MaxMana}
			if !chooseInn(v, w, uint32(i)) || chooseInn(v, w, uint32(i)) || len(w.inn.InnQuests) != 0 {
				t.Fatal("payment missing or repeated", opts)
			}
			switch key {
			case "treasuremoney":
				if w.Purse(1) != 1000 {
					t.Fatal(w.Purse(1))
				}
			case "treasureitem":
				items, _ := w.Carried(2)
				if !slices.Equal(items, []uint16{0xe05}) {
					t.Fatal(items)
				}
			case "treasurexp":
				e := w.entities[1]
				if got := e.SkillXP; got != [6]int32{0, 200, 25, 25, 25, 200} || w.entities[0].SkillXP[1] != 0 || e.SkillExperienceTotal() != 0 {
					t.Fatal(got)
				}
				if got := [4]int32{e.HP, e.MaxHP, e.Mana, e.MaxMana}; got != pools {
					t.Fatalf("pools %v changed from %v", got, pools)
				}
			}
		})
	}
	// A mage's reward draws keep the mage's items, a fighter's the fighter's
	// (R2-ENGINE-3970): the draw gets the class bit of the owner's hero.
	w, _, v := innVisitWorld(t)
	w.entities[0].NativeBasis.ScalarKnown |= 1 << ScalarU4C
	w.entities[0].NativeBasis.Scalars[ScalarU4C] = 4
	var rolls []DeathItemRoll
	w.SetDeathItemDraw(func(roll DeathItemRoll, _ func() int) []ItemInstance {
		rolls = append(rolls, roll)
		return nil
	})
	w.inn.InnQuests = []InnQuest{{Kind: innEscort, State: innFinished, Giver: 7, Target: 9, Owner: 1, Subject: 2, Reward: 1249}}
	v.Entity = 2
	enterQuestInn(t, w, v, 0)
	if len(rolls) != 2 || rolls[0].Use != 2 || rolls[1].Use != 2 {
		t.Fatalf("a mage's reward draws %v, want the mage's bit 2", rolls)
	}
}

// The stat potion joins the reward list after the bag items when the hero's
// experience total is above 18,000,000 and the reward at least 1,000,000,
// or the privilege allows, and a stat is below its cap; the draw retries
// until it names a stat below its cap (R2-ENGINE-3970, R2-ENGINE-4233).
func TestInnRewardListHoldsAStatPotionBelowTheCap(t *testing.T) {
	potions := func(w *World, v BuildingVisit, reward int32, privilege byte) []uint16 {
		w.inn.InnQuests = []InnQuest{{Kind: innEscort, State: innFinished, Giver: 7, Target: 9, Owner: 1, Subject: 2, Reward: reward}}
		v.Entity = 2
		var codes []uint16
		for _, o := range enterQuestInn(t, w, v, privilege) {
			if o.Key == "treasureitem" {
				codes = append(codes, o.Item)
			}
		}
		return codes
	}
	for _, c := range []struct {
		name      string
		total     uint32
		reward    int32
		privilege byte
		stats     [4]int32
		want      []uint16
	}{
		{"experience and reward", 18000001, 1000000, 0, [4]int32{52, 50, 48, 0}, []uint16{0xe44}},
		{"experience at the bound", 18000000, 1000000, 0, [4]int32{}, nil},
		{"reward below the bound", 18000001, 999999, 0, [4]int32{}, nil},
		{"privilege", 0, 250, 51, [4]int32{52, 0, 48, 46}, []uint16{0xe42}},
		{"every stat at its cap", 18000001, 1000000, 51, [4]int32{52, 50, 48, 46}, nil},
		{"own Mind below its cap", 18000001, 1000000, 0, [4]int32{52, 50, 48, 46}, []uint16{0xe43}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, _, v := innVisitWorld(t)
			w.SetRules(w.rules.WithClassStatCaps())
			e := &w.entities[0]
			// One point of the 48 is worn: the Russian build does not count it.
			if c.name == "own Mind below its cap" {
				w.build.InnPotionOwnStats, e.PotionHeadroom = true, [4]int32{2: 1}
			}
			e.NativeBasis.Scalars[ScalarU130] = c.total
			e.NativeBasis.Body, e.Reaction, e.Mind, e.Spirit = c.stats[0], c.stats[1], c.stats[2], c.stats[3]
			if got := potions(w, v, c.reward, c.privilege); !slices.Equal(got, c.want) {
				t.Fatalf("items %#x, want %#x", got, c.want)
			}
		})
	}
}

// The reward list takes a named Scroll or SuperScroll whose value lies in
// the window and a mage's school book whose spell bit is clear in the book,
// in that order before the potion (R2-ENGINE-3970, R2-ENGINE-4466,
// R2-ENGINE-4467).
func TestInnRewardListTakesNamedAndSpellItems(t *testing.T) {
	named := func(name string) (ItemInstance, bool) {
		switch name {
		case "Scroll Fire Ball":
			return ItemInstance{Code: 0x0e06, Kind: 4, Price: 100}, true
		case "SuperScroll Heal":
			return ItemInstance{Code: 0x0e3a, Kind: 4, Price: 1000}, true
		}
		return ItemInstance{}, false
	}
	t.Run("named item count and window", func(t *testing.T) {
		w, m, v := innVisitWorld(t)
		m.Rewards = InnRewardItems{Named: named}
		m.Bind(w)
		draws := &scriptedDraws{answers: map[int32][]int32{1: {0}}}
		w.rng.scripted = draws
		w.inn.InnQuests = []InnQuest{{Kind: innEscort, State: innFinished, Giver: 7, Target: 9, Owner: 1, Subject: 2, Reward: 1249}}
		v.Entity = 2
		list := enterQuestInn(t, w, v, 0)
		var items []uint16
		for _, o := range list {
			if o.Key == "treasureitem" {
				items = append(items, o.Item)
			}
		}
		if !slices.Equal(items, []uint16{0x0e06}) || !slices.Equal(draws.widths, []int32{1}) {
			t.Fatalf("items %#x draws %v, want the named scroll and one pick", items, draws.widths)
		}
		if list[0].Amount != 11 {
			t.Fatalf("offered %d scrolls, want 11", list[0].Amount)
		}
		if counts := w.inn.InnQuests[0].PrizeCounts; !slices.Equal(counts, []uint16{11}) {
			t.Fatalf("prize counts %v, want 11", counts)
		}
		if !chooseInn(v, w, 0) {
			t.Fatal("named item refused")
		}
		if got, _ := w.Carried(2); len(got) != 11 {
			t.Fatalf("carried %d units, want 11", len(got))
		}
	})
	t.Run("mage book skips a held spell bit", func(t *testing.T) {
		w, m, v := innVisitWorld(t)
		m.Rewards = InnRewardItems{Book: func(base, teach string) (ItemInstance, bool) {
			switch {
			case base == "Book Fire" && teach == "Fire_Arrow":
				return ItemInstance{Code: 0x0e81, Price: 700, Effects: []ItemEffect{{Kind: 42, Operand: 1}}}, true
			case base == "Book Fire" && teach == "Fire_Ball":
				return ItemInstance{Code: 0x0e82, Price: 700, Effects: []ItemEffect{{Kind: 42, Operand: 2}}}, true
			}
			return ItemInstance{}, false
		}}
		m.Bind(w)
		e := &w.entities[0]
		e.NativeBasis.ScalarKnown |= 1 << ScalarU4C
		e.NativeBasis.Scalars[ScalarU4C] = 4
		e.Book = Spellbook{State: BookPresent}
		e.Book.Slots[0] = BookSpell{Range: 1}
		draws := &scriptedDraws{}
		w.rng.scripted = draws
		w.inn.InnQuests = []InnQuest{{Kind: innEscort, State: innFinished, Giver: 7, Target: 9, Owner: 1, Subject: 2, Reward: 1249}}
		v.Entity = 2
		list := enterQuestInn(t, w, v, 0)
		var items []uint16
		for _, o := range list {
			if o.Key == "treasureitem" {
				items = append(items, o.Item)
			}
		}
		if !slices.Equal(items, []uint16{0x0e82}) || !slices.Equal(draws.widths, []int32{0}) {
			t.Fatalf("items %#x draws %v, want Fire Ball's book and one pick", items, draws.widths)
		}
	})
	t.Run("fighter has no spell item", func(t *testing.T) {
		w, m, v := innVisitWorld(t)
		m.Rewards = InnRewardItems{Book: func(string, string) (ItemInstance, bool) {
			t.Fatal("a fighter's reward read a spell row")
			return ItemInstance{}, false
		}}
		m.Bind(w)
		w.inn.InnQuests = []InnQuest{{Kind: innEscort, State: innFinished, Giver: 7, Target: 9, Owner: 1, Subject: 2, Reward: 1249}}
		v.Entity = 2
		for _, o := range enterQuestInn(t, w, v, 0) {
			if o.Key == "treasureitem" {
				t.Fatalf("fighter received item %#x", o.Item)
			}
		}
	})
}

func TestSkillGainCapCarryAndRaise(t *testing.T) {
	rule := SpellRule{ID: 1, School: 1, MaxRange: 10}
	newWorld := func() *World {
		t.Helper()
		w, _, _ := innVisitWorld(t)
		w.spells = []SpellRule{rule}
		e := &w.entities[1]
		e.TypeID, e.GainsXP, e.Mind, e.MaxMana, e.Mana = HeroTypeID(true, false), true, 30, 50, 50
		e.KnownSpells = 1 << 1
		e.Book = Spellbook{State: BookPresent}
		e.Book.Slots[0] = BookSpell{Range: 1, ManaCost: 5}
		return w
	}

	t.Run("below cap with raise keeps book and total", func(t *testing.T) {
		w := newWorld()
		w.innTraining(1, 1000)
		e := w.entities[1]
		if e.SkillXP != [6]int32{0, 200, 25, 25, 25, 200} {
			t.Fatalf("SkillXP = %v", e.SkillXP)
		}
		if e.Skill != [6]int32{0, 1, 0, 0, 0, 1} {
			t.Fatalf("Skill = %v, want [0 1 0 0 0 1]", e.Skill)
		}
		if e.SkillExperienceTotal() != 0 {
			t.Fatalf("total = %d, want 0", e.SkillExperienceTotal())
		}
		if e.Book.Slots[0].Range != 1 {
			t.Fatalf("book range = %d, want untouched 1", e.Book.Slots[0].Range)
		}
	})

	t.Run("at cap carries excess and skips capped raise", func(t *testing.T) {
		w := newWorld()
		capXP := w.rules.SkillXP(100)
		e := &w.entities[1]
		e.Skill[1], e.SkillXP[1] = 90, capXP-40
		e.Skill[4], e.SkillXP[4] = 95, capXP+50
		w.innTraining(1, 1000)
		e = &w.entities[1]
		wantXP := [6]int32{0, capXP, 45, 25, capXP, 225}
		if e.SkillXP != wantXP {
			t.Fatalf("SkillXP = %v, want %v", e.SkillXP, wantXP)
		}
		if e.Skill[1] != 90 || e.Skill[4] != 95 || e.Skill[5] != 2 {
			t.Fatalf("Skill = %v, want slot1=90 slot4=95 slot5=2", e.Skill)
		}
	})

	t.Run("award row pays one slot raises and refreshes book", func(t *testing.T) {
		w := newWorld()
		if !w.awardSkill(1, 1, 500, -1) {
			t.Fatal("awardSkill did not raise slot 1")
		}
		e := w.entities[1]
		wantGain := w.rules.SkillXP(1) - w.rules.SkillXP(0)
		if e.SkillXP != [6]int32{0, wantGain, 0, 0, 0, 0} || e.Skill[1] != 1 {
			t.Fatalf("SkillXP=%v Skill=%v", e.SkillXP, e.Skill)
		}
		if e.SkillExperienceTotal() != uint32(wantGain) {
			t.Fatalf("total = %d, want %d", e.SkillExperienceTotal(), wantGain)
		}
		if e.Book.Slots[0].Range == 1 {
			t.Fatalf("awardSkill did not refresh book range")
		}
		w.writeTrainedSkill(1, &w.entities[1], 1, w.rules.SkillCap())
		before := w.entities[1].SkillXP
		if w.awardSkill(1, 1, 500, -1) || w.entities[1].SkillXP != before {
			t.Fatalf("awardSkill paid at cap: %v", w.entities[1].SkillXP)
		}
	})
}

func killInnUnit(w *World, id, killer EntityID) {
	i := indexOfEntity(w.entities, id)
	w.entities[i].HasKillCredit, w.entities[i].KillCreditSource = true, killer
	w.entities[i].setCurrentHealth(-11)
	w.entities[i].CorpseDecayed = true
	awardKills(w, id)
}

func TestSessionInnKillQuestFinishesAndPaysOnce(t *testing.T) {
	w, _, v := innVisitWorld(t)
	w.SetBuildingVisits(true, nil)
	enterQuestInn(t, w, v, 0)
	w.inn.InnQuests = []InnQuest{{Kind: innKill, State: innActive, Owner: 1, Giver: 7, Subject: 3, Count: 1, Reward: 1249}, {Kind: innHunt, State: innActive, Owner: 1, Giver: 9, Subject: 0, Count: 2, Reward: 500}}
	killInnUnit(w, 3, 1)
	w.drainInnKills()
	if got := w.inn.InnQuests[1]; got.State != innActive || got.Progress != 1 {
		t.Fatalf("hunt of two after one kill: %+v", got)
	}
	if got := w.inn.InnQuests[0]; got.State != innFinished || got.Progress != 1 {
		t.Fatalf("kill quest after its target died: %+v", got)
	}
	before := w.Purse(1)
	v.OpenInn(w, 0)
	list := v.InnOptions(w)
	if len(list) != 2 || list[0].Key != "treasuremoney" || list[0].Amount != 1000 || list[1].Key != "treasurexp" || list[1].Request != 1 {
		t.Fatalf("reward list %+v, want gold then experience of 1000", list)
	}
	if chooseInn(v, w, 0xffffffff) || w.Purse(1) != before || len(v.InnOptions(w)) != 2 || w.inn.InnQuests[0].State != innFinished {
		t.Fatalf("no cell chosen changed the list or the quest: %+v", w.inn.InnQuests)
	}
	xp := w.entities[0].SkillXP
	if !chooseInn(v, w, 0) || w.Purse(1) != before+1000 || w.entities[0].SkillXP != xp {
		t.Fatalf("the gold cell paid purse %d from %d, experience %v from %v", w.Purse(1), before, w.entities[0].SkillXP, xp)
	}
	if chooseInn(v, w, 1) || len(v.InnOptions(w)) != 0 || w.Purse(1) != before+1000 || w.inn.InnQuests[0].Kind != innHunt {
		t.Fatalf("the rest of the list outlived the chosen cell: %+v", w.inn.InnQuests)
	}
	rest := w.inn.InnQuests
	w.inn.InnQuests = []InnQuest{{Kind: innKill, State: innFinished, Owner: 1, Giver: 7, Subject: 3, Count: 1, Progress: 1, Reward: 1249, Ready: true, Enchant: 1,
		Prizes: []ItemInstance{PlainItem(3661), PlainItem(3662)}}}
	if list := v.InnOptions(w); len(list) != 4 || list[0].Key != "treasureitem" || list[1].Key != "treasuremoney" || list[2].Key != "treasurexp" || list[3].Key != "treasureenchant" || list[3].Item != 3662 {
		t.Fatalf("reward list %+v, want an item, gold, experience and the enchant entry last", list)
	}
	w.inn.InnQuests = rest
	v.OpenInn(w, 0)
	if len(v.InnOptions(w)) == 0 {
		t.Fatal("the Inn offered nothing after the quest was paid")
	}
	w.inn.InnQuests = []InnQuest{
		{Kind: innHunt, State: innFinished, Owner: 1, Giver: 7, Count: 2, Progress: 2},
		{Kind: innHunt, State: innFinished, Owner: 1, Giver: 9, Count: 2, Progress: 2},
	}
	if s := v.InnSettled(w, 1); len(s) != 2 || s[0].Giver == s[1].Giver {
		t.Fatalf("two hunts of one type name %+v, want one entry per giving Inn", s)
	}
	before = w.Purse(1)
	v.OpenInn(w, 0)
	if len(v.InnOptions(w)) != 0 || chooseInn(v, w, 0) || len(w.inn.InnQuests) != 2 || w.inn.InnQuests[0].State != innFinished || w.Purse(1) != before {
		t.Fatalf("a zero reward was handed in: %+v", w.inn.InnQuests)
	}
}

func TestSessionInnFailedEscortPaysNothingAndOffersAgain(t *testing.T) {
	w, _, v := innVisitWorld(t)
	w.SetBuildingVisits(true, nil)
	enterQuestInn(t, w, v, 0)
	if !chooseInn(v, w, 0) || w.inn.InnQuests[0].Kind != innEscort {
		t.Fatal("escort not taken")
	}
	before := w.Purse(1)
	killInnUnit(w, 2, 3)
	if got := w.inn.InnQuests[0].State; got != innFailed {
		t.Fatalf("escort death left state %d", got)
	}
	if chooseInn(v, w, 0) || w.Purse(1) != before {
		t.Fatal("a failed quest paid")
	}
	v.OpenInn(w, 0)
	if len(v.InnOptions(w)) == 0 || slices.ContainsFunc(w.inn.InnQuests, func(q InnQuest) bool { return q.State == innFailed }) {
		t.Fatalf("no new offer after failure: %+v", w.inn.InnQuests)
	}
}

func TestSessionInnBlocksOfferAndSettleEveryKind(t *testing.T) {
	unit := func(id EntityID, owner uint32, x, y int32, group uint32, class, value int32) Entity {
		return Entity{ID: id, Owner: owner, X: x, Y: y, HP: 40, MaxHP: 40, Group: group, Class: class, TypeID: class, XPValue: value}
	}
	hero := Entity{ID: 1, Owner: SelfSlot, X: 2, Y: 2, HP: 40, MaxHP: 40, MainSkill: 1, Speed: 10, TypeID: HumanTypeID, NativeClass: NativeClass{Present: true}, KnownSpells: 1 << innSummonsSpell}
	hero.NativeBasis.ScalarsPresent, hero.NativeBasis.ScalarKnown = true, 1<<ScalarU130
	hero.NativeBasis.Scalars[ScalarU130] = 124900
	entities := []Entity{hero, unit(5, 4, 10, 10, 2, 0x41, 40), unit(6, 4, 11, 10, 2, 0x41, 70), unit(7, 4, 12, 12, 3, 0x42, 30), unit(8, 4, 15, 5, 0, 0x43, 25)}
	// Unit 5, the first of group 2, has a defence above the Inn's level
	// window, so the group's tests are passed by unit 6.
	entities[1].Defence = 200
	values := map[uint32]int32{0x141: 40, 0x242: 30, 0x143: 25}
	buildings := []Structure{{ID: 0, Kind: 67, Col: 2, Row: 2, Width: 1, Height: 1, Owner: 1}, {ID: 1, Kind: 68, Col: 14, Row: 14, Width: 1, Height: 1, Owner: 2},
		{ID: 2, Kind: 68, Col: 17, Row: 17, Width: 1, Height: 1, Owner: 4}}
	var relations Relations
	relations.Set(SelfSlot, 4, 1)
	w, err := NewStructuredWorld(7, Bounds{Width: 20, Height: 20}, ModeCanonical, Terrain{}, entities, secondGameScript(t, nil, nil, nil), relations, nil, nil, nil, GhostTemplate{}, buildings)
	if err != nil {
		t.Fatal(err)
	}
	InnMap{Sites: []InnSite{{Structure: 0, Key: 7, Col: 2, Row: 2, Word: 3, Flags: innSummonsFlag | innGateMid}, {Structure: 1, Key: 9, Col: 14, Row: 14}},
		Intercepts: []EntityID{8}, GroupTargets: []uint32{2}, Raiders: []uint32{3}, Levels: []uint8{5: 1, 6: 1, 7: 2, 8: 1}, Flagged: []uint32{4},
		UnitValue: func(class int32, level uint8) (int32, bool) {
			v, ok := values[uint32(class)|uint32(level)<<8]
			return v, ok
		}}.Bind(w)
	w.SetMainHeroes([]EntityID{1})
	w.SetBuildingVisits(true, nil)
	v := BuildingVisit{Entity: 1, Class: VisitInn, Structure: 0}
	enterQuestInn(t, w, v, 0)
	var kinds []uint8
	byKind := map[uint8]*InnQuest{}
	for i := range w.inn.InnQuests {
		q := &w.inn.InnQuests[i]
		kinds = append(kinds, q.Kind)
		byKind[q.Kind] = q
	}
	summons := kinds[4]
	if len(kinds) != 8 || kinds[0] != innHunt || kinds[1] != innGroupKill || kinds[2] != innIntercept || kinds[3] != innRaid ||
		summons < innZombies || summons > innGhosts || kinds[5] != innRival || kinds[6] != innMessage || kinds[7] != innParcel {
		t.Fatalf("offer kinds %v, want blocks 1, 3, 4, 5, 7, 8, 9 and 10 in order", kinds)
	}
	if q := byKind[innGroupKill]; q.Subject != 2 || q.Party != 4 || q.Target != 0 || q.Reward != 5*70 {
		t.Fatalf("group kill %+v, want group 2 of owner 4 paying 5 x 70", q)
	}
	if q := byKind[innIntercept]; q.Subject != 8 || q.Target != 7 || q.Reward != 3*25 {
		t.Fatalf("intercept %+v, want unit 8 at the giving Inn paying 3 x 25", q)
	}
	if q := byKind[innRaid]; q.Subject != 3 || q.Party != 4 || q.Target != 7 || q.Reward != 6*30 {
		t.Fatalf("raid %+v, want group 3 at the giving Inn paying 6 x 30", q)
	}
	if q := byKind[summons]; q.Target != 7 || q.Reward != 0 || q.Count < 3 || q.Count > 9 {
		t.Fatalf("summons %+v, want a threshold of 3..9 at the giving Inn and no reward", q)
	}
	if q := byKind[innRival]; q.Subject != 4 || q.Reward != 10*70 {
		t.Fatalf("rival %+v, want owner 4 paying 10 x 70", q)
	}
	if q := byKind[innMessage]; q.Subject != 1 || q.Target != 9 || q.Reward != 124900/50 || q.Duration < 651 || q.Duration > 1087 {
		t.Fatalf("message %+v, want the hero to Inn 9 within 17 x 256 x 1.5..2.5 / 10 ticks paying a fiftieth", q)
	}
	if q := byKind[innHunt]; values[q.Subject] == 0 || q.Reward != int32(q.Count)*values[q.Subject] {
		t.Fatalf("hunt %+v, want a class and level key and its count times that row's value", q)
	}
	for i := range w.inn.InnQuests {
		w.inn.InnQuests[i].State = innActive
	}
	row := innSummons[slices.IndexFunc(innSummons[:], func(r innSummonsRow) bool { return r.kind == summons })]
	count := int(byKind[summons].Count)
	for n := range count {
		w.entities = append(w.entities, unit(EntityID(20+n), SelfSlot, 3, 2, 0, row.tally.class, 0))
	}
	w.checkInnPosts()
	h := int32(40 * count)
	want := h * h >> 3
	if row.tally.reward == tallyFifth {
		want = h * h / 5
	}
	if q := byKind[summons]; q.State != innFinished || q.Reward != want || w.entities[len(w.entities)-1].HP != -50 {
		t.Fatalf("summons after %d units came %+v, want finished paying %d and the units at -50", count, q, want)
	}
	w.innSendTargets(*byKind[innRaid])
	if raider := w.entities[indexOfEntity(w.entities, 7)]; w.savedRoute(w.savedGroupFor(7)) != orderSwarm || raider.Group != 3 ||
		len(w.innMembers(4, 3)) != 1 || !slices.Contains((BuildingVisit{}).InnTargets(w, InnOption{Kind: innRaid, Subject: 3, Party: 4}), EntityID(7)) {
		t.Fatalf("the ordered raider %+v is not under programme 2 or left its raid group", raider)
	}
	w.entities[indexOfEntity(w.entities, 7)].X, w.entities[indexOfEntity(w.entities, 7)].Y = 4, 4
	w.checkInnPosts()
	if byKind[innRaid].State != innFailed {
		t.Fatal("a raider within the Inn's radius left the raid open")
	}
	killInnUnit(w, 8, 7)
	w.drainInnKills()
	if slices.ContainsFunc(w.inn.InnQuests, func(q InnQuest) bool { return q.Kind == innIntercept }) {
		t.Fatal("an intercept target killed by another player left the quest")
	}
	find := func(kind uint8) InnQuest {
		return w.inn.InnQuests[slices.IndexFunc(w.inn.InnQuests, func(q InnQuest) bool { return q.Kind == kind })]
	}
	// Unit 6 lies fallen, not torn down: it is a member still.
	w.entities[indexOfEntity(w.entities, 6)].setCurrentHealth(-1)
	killInnUnit(w, 5, 1)
	w.drainInnKills()
	if find(innGroupKill).State != innActive {
		t.Fatal("a group kill finished with a member still listed")
	}
	killInnUnit(w, 6, 1)
	w.drainInnKills()
	if find(innGroupKill).State != innFinished || find(innRival).State != innActive {
		t.Fatal("the group's last death did not finish the group kill, or finished the rival early")
	}
	killInnUnit(w, 7, 1)
	w.drainInnKills()
	if find(innRival).State != innFinished || find(innRaid).State != innFailed {
		t.Fatal("the owner's last death did not finish the rival quest")
	}
}

func TestInnEnchantRewardCopiesWornItemAndWearsIt(t *testing.T) {
	w, _, v := innVisitWorld(t)
	w.innMap.Enchant = InnEnchantData{
		Capacity: func(ItemInstance) int32 { return 1000 },
		Row:      func(uint8) (int32, int32, bool) { return 2, 100, true },
	}
	worn := ItemInstance{Code: 0x1001, Kind: 2, Effects: []ItemEffect{{Kind: 0x14, Operand: 10}}}
	w.equipment[0][0] = worn
	w.inn.InnQuests = []InnQuest{{Kind: innKill, State: innFinished, Owner: 1, Giver: 7, Subject: 3, Count: 1, Progress: 1, Reward: 8000000}}
	enterQuestInn(t, w, v, 51)
	list := v.InnOptions(w)
	if len(list) == 0 || list[len(list)-1].Key != "treasureenchant" {
		t.Fatalf("reward list %+v, want the enchant entry last", list)
	}
	if !chooseInn(v, w, list[len(list)-1].Request) {
		t.Fatal("the enchant entry was refused")
	}
	got := w.equipment[0][0]
	if len(got.Effects) != 1 || got.Effects[0].Kind != 0x14 || got.Effects[0].Operand != 15 {
		t.Fatalf("worn item %+v, want the copy with its first effect raised by 5", got)
	}
	if items, _ := w.Carried(1); len(items) != 0 {
		t.Fatalf("the replaced piece stayed in the pack: %v", items)
	}
	// The step at the maximum, 100 here (R2-ENGINE-4234): the Russian build
	// brings a piece above it back to it and skips one at it; the English
	// build skips a piece at it and passes it by up to cap - 1 below it.
	for _, c := range []struct {
		value     uint32
		overshoot bool
		want      uint32
		raised    bool
	}{{150, false, 100, true}, {100, false, 0, false}, {98, false, 100, true}, {98, true, 103, true}, {100, true, 0, false}, {150, true, 0, false}} {
		w.build.InnEnchantOvershoot = c.overshoot
		w.equipment[0][0] = ItemInstance{Code: 0x1001, Kind: 2, Effects: []ItemEffect{{Kind: 0x14, Operand: c.value}}}
		piece, _, ok := w.innEnchantCopy(0, 8000000, 51)
		if ok != c.raised || ok && piece.Effects[0].Operand != c.want {
			t.Fatalf("value %d overshoot %v: got %v %+v, want raised %v to %d", c.value, c.overshoot, ok, piece.Effects, c.raised, c.want)
		}
	}
	// The gate counts the effective skill words above 75, not the trained
	// bases (R2-ENGINE-3890).
	w.build.InnEnchantOvershoot = false
	w.equipment[0][0] = ItemInstance{Code: 0x1001, Kind: 2, Effects: []ItemEffect{{Kind: 0x14, Operand: 98}}}
	for _, c := range []struct {
		skill int32
		want  bool
	}{{80, true}, {70, false}} {
		w.entities[0].Skill = [skillSlots]int32{0, c.skill, c.skill, c.skill, c.skill, 10}
		if _, _, ok := w.innEnchantCopy(0, 1000000, 0); ok != c.want {
			t.Fatalf("effective skill %d: enchant entry %v, want %v", c.skill, ok, c.want)
		}
	}
	// The Russian build marks the worn candidates and keeps the copy only
	// when the displaced piece carries the mark (R2-ENGINE-3891).
	applyWorld := func() (*World, BuildingVisit) {
		w, _, v := innVisitWorld(t)
		w.innMap.Enchant = InnEnchantData{
			Capacity: func(ItemInstance) int32 { return 1000 },
			Row:      func(uint8) (int32, int32, bool) { return 2, 100, true },
		}
		w.build.InnEnchantMark = true
		w.equipment[0][0] = ItemInstance{Code: 0x1001, Kind: 2, Effects: []ItemEffect{{Kind: 0x14, Operand: 10}}}
		w.inn.InnQuests = []InnQuest{{Kind: innKill, State: innFinished, Owner: 1, Giver: 7, Subject: 3, Count: 1, Progress: 1, Reward: 8000000}}
		return w, v
	}
	w, v = applyWorld()
	list = enterQuestInn(t, w, v, 51)
	if len(list) == 0 || !chooseInn(v, w, list[len(list)-1].Request) {
		t.Fatal("the Russian enchant entry was not taken")
	}
	if got := w.equipment[0][0]; len(got.Effects) != 1 || got.Effects[0].Operand != 15 {
		t.Fatalf("Russian marked piece: worn item %+v, want the raised copy", got)
	}
	w, v = applyWorld()
	list = enterQuestInn(t, w, v, 51)
	w.equipment[0][0] = ItemInstance{Code: 0x1001, Kind: 2, Effects: []ItemEffect{{Kind: 0x14, Operand: 20}}}
	if !chooseInn(v, w, list[len(list)-1].Request) {
		t.Fatal("the Russian enchant entry was refused after a swap")
	}
	if !w.equipment[0][0].Empty() {
		t.Fatalf("Russian unmarked displaced piece left %+v in the slot", w.equipment[0][0])
	}
	if items, _ := w.Carried(1); len(items) != 0 {
		t.Fatalf("Russian unmarked swap left %v in the pack", items)
	}
}

// The ally entry is built from the Units rows the chooser keeps, only while
// the owner holds no unsummoned unit of a chooser class, and joins the
// visitor's player on selection (R2-ENGINE-4230, R2-ENGINE-4231).
func TestInnAllyEntryChoosesByExperienceAndJoinsThePlayer(t *testing.T) {
	w, _, v := innVisitWorld(t)
	rows := []InnAllyRow{
		{Name: "Over", TypeID: 0x41, Face: 1, ExperienceVal: 60}, {Name: "Low", TypeID: 0x42, Face: 1, ExperienceVal: 40},
		{Name: "Half.5", TypeID: 0x43, Face: 1, ExperienceVal: 49}, {Name: "Zombie", TypeID: 0x52, Face: 1, ExperienceVal: 50},
		{Name: "Ghost", TypeID: 0x45, Face: 1, ExperienceVal: 48}, {Name: "Tie", TypeID: 0x44, Face: 2, ExperienceVal: 40},
		{Name: "", TypeID: 0x44, Face: 1, ExperienceVal: 47}, {Name: "High", TypeID: 0x63, Face: 1, ExperienceVal: 45},
	}
	w.innMap.AllyRows = func() []InnAllyRow { return rows }
	w.innMap.AllyCreature = func(class, face int32) (SpellCreature, bool) {
		return SpellCreature{Name: "Low", Actor: Entity{HP: 30, MaxHP: 30, TypeID: class}}, class == 0x42 && face == 1
	}
	if got := w.innAlly(1, 800); got != 0x142 {
		t.Fatalf("ally word %#x for reward 800, want the first row of the highest value at most 50, %#x", got, 0x142)
	}
	if got := w.innAlly(1, 12); got != 0 {
		t.Fatalf("ally word %#x for reward 12, want none", got)
	}
	hold := Entity{ID: 30, Owner: 1, HP: 20, MaxHP: 20, TypeID: 0x41}
	w.entities = append(w.entities, hold)
	if got := w.innAlly(1, 800); got != 0 {
		t.Fatalf("ally word %#x with an unsummoned unit held, want none", got)
	}
	w.entities[len(w.entities)-1].summonKey = 2
	if got := w.innAlly(1, 800); got == 0 {
		t.Fatal("a summoned unit held the ally entry")
	}
	w.entities[len(w.entities)-1].summonKey, w.entities[len(w.entities)-1].HP = 0, -10
	if got := w.innAlly(1, 800); got == 0 {
		t.Fatal("a unit at -10 health held the ally entry")
	}
	w.entities = w.entities[:len(w.entities)-1]
	w.inn.InnQuests = []InnQuest{{Kind: innKill, State: innFinished, Owner: 1, Giver: 7, Subject: 3, Count: 1, Progress: 1, Reward: 800}}
	list := enterQuestInn(t, w, v, 0)
	ally := slices.IndexFunc(list, func(o InnOption) bool { return o.Key == "treasureally" })
	if ally < 0 || list[ally-1].Key != "treasurexp" || list[ally].Subject != 0x142 {
		t.Fatalf("reward list %+v, want the ally entry after the experience entry", list)
	}
	before := len(w.entities)
	created, ok := v.ChooseInn(w, list[ally].Request)
	if !ok || len(w.entities) != before+1 {
		t.Fatalf("selecting the ally left %d units, want %d", len(w.entities), before+1)
	}
	got := w.entities[len(w.entities)-1]
	if got.Owner != 1 || got.summonKey != 0 || got.TypeID != 0x42 {
		t.Fatalf("ally %+v, want an unsummoned unit of the visitor's player", got)
	}
	if len(created) != 1 || created[0] != (CreatedActor{ID: got.ID, Name: "Low"}) {
		t.Fatalf("created actors %+v, want [%+v]", created, CreatedActor{ID: got.ID, Name: "Low"})
	}
}

func TestSessionInnGatesRefuseOffersAndHuntCountsEveryKill(t *testing.T) {
	unit := func(id EntityID, class, defence int32) Entity {
		return Entity{ID: id, Owner: 4, X: 10, Y: 10, HP: 40, MaxHP: 40, Class: class, TypeID: class, Defence: defence, XPValue: 9}
	}
	hero := Entity{ID: 1, Owner: SelfSlot, X: 2, Y: 2, HP: 40, MaxHP: 40, MainSkill: 1, Speed: 10, TypeID: HumanTypeID, NativeClass: NativeClass{Present: true}}
	entities := []Entity{hero, unit(5, 0x41, 0), unit(6, 0x55, 0), unit(7, 0x56, 200), unit(8, 0x55, 0)}
	entities[2].Owner, entities[1].Group = 5, 2
	buildings := []Structure{{ID: 0, Kind: 67, Col: 2, Row: 2, Width: 1, Height: 1, Owner: 4}}
	w, err := NewStructuredWorld(7, Bounds{Width: 20, Height: 20}, ModeCanonical, Terrain{}, entities, secondGameScript(t, nil, nil, nil), Relations{}, nil, nil, nil, GhostTemplate{}, buildings)
	if err != nil {
		t.Fatal(err)
	}
	InnMap{Sites: []InnSite{{Structure: 0, Key: 7, Col: 2, Row: 2, Flags: innSummonsFlag | innGateHigh}}, Targets: []EntityID{5, 6, 7}, GroupTargets: []uint32{2},
		Levels: []uint8{5: 3, 6: 3, 7: 3, 8: 2, 9: 3, 10: 3, 11: 3}, UnitValue: func(class int32, level uint8) (int32, bool) { return class + int32(level), true }}.Bind(w)
	w.SetMainHeroes([]EntityID{1})
	w.SetBuildingVisits(true, nil)
	v := BuildingVisit{Entity: 1, Class: VisitInn, Structure: 0}
	enterQuestInn(t, w, v, 0)
	// Unit 5's class needs flag 0x20, unit 7's defence is above the level
	// window, unit 8's level makes another key, and a hero without spell 22
	// gets no summons offer. The English build offers the Inn owner's group.
	rows := w.inn.InnQuests
	if len(rows) != 3 || rows[0].Kind != innHunt || rows[0].Subject != 0x355 && rows[0].Subject != 0x255 || rows[1].Kind != innKill || rows[1].Subject != 6 ||
		rows[2].Kind != innGroupKill || rows[2].Party != 4 {
		t.Fatalf("offers %+v, want one hunt of class 0x55, the kill of unit 6 and the Inn owner's group", rows)
	}
	if q := rows[0]; q.Count < 1 || q.Count > 4 || q.Reward != int32(q.Count)*(0x55+int32(q.Subject>>8)) {
		t.Fatalf("hunt %+v, want 1..4 of a key held by one unit, paying the count times its row's value", q)
	}
	hunts := 0
	for _, o := range v.InnOptions(w) {
		if o.Kind == innHunt {
			hunts++
			if o.Level != uint8(rows[0].Subject>>8) || o.Level == 0 {
				t.Fatalf("hunt option level %d, want the key's level byte %d", o.Level, rows[0].Subject>>8)
			}
		}
	}
	if hunts != 1 {
		t.Fatalf("the Inn lists %d hunt options, want 1", hunts)
	}
	rows[0].Subject, rows[0].State, rows[0].Count = 0x355, innActive, 3
	pet := unit(12, 0x41, 0)
	pet.Owner = SelfSlot
	w.entities = append(w.entities, unit(9, 0x55, 0), unit(10, 0x55, 0), unit(11, 0x55, 0), pet)
	killInnUnit(w, 8, 1)
	killInnUnit(w, 9, 12)
	w.drainInnKills()
	if q := w.inn.InnQuests[0]; q.State != innActive || q.Progress != 0 {
		t.Fatalf("hunt %+v after a kill of another level and one by the player's creature, want open at 0", q)
	}
	for _, id := range []EntityID{6, 10, 11} {
		killInnUnit(w, id, 1)
	}
	w.drainInnKills()
	if q := w.inn.InnQuests[0]; q.State != innFinished || q.Progress != 3 {
		t.Fatalf("hunt %+v after three kills of its key with one at generation, want finished at 3", q)
	}
	for _, russian := range []bool{true, false} {
		w.inn.InnQuests, w.build.InnOwnerGroups = nil, russian
		v.OpenInn(w, 0)
		if slices.ContainsFunc(w.inn.InnQuests, func(q InnQuest) bool { return q.Kind == innGroupKill }) == russian {
			t.Fatalf("Russian build %v offered %+v; only the English build offers the Inn owner's group", russian, w.inn.InnQuests)
		}
	}
	// The undead window (R2-ENGINE-4232): the hunt's gate ends at 0x62, the
	// wider gates at 0x63.
	g := innGates{site: InnSite{Flags: innGateHigh}}
	if !g.classGate(0x52, false) || !g.classGate(0x62, false) || g.classGate(0x63, false) || !g.classGate(0x63, true) || g.classGate(0x64, true) || g.classGate(0x51, true) {
		t.Fatal("the class gates do not take 0x52..0x62 and 0x52..0x63")
	}
	// The level window reads the effective skill word, not the trained base
	// (R2-ENGINE-320, R2-ENGINE-536).
	if !w.SetNativeTraining(1, NativeTraining{Present: true, Levels: [skillSlots]int32{0, 10, 10, 10, 10, 10}}) {
		t.Fatal("native training refused")
	}
	w.entities[0].Skill = [skillSlots]int32{0, 10, 10, 80, 10, 10}
	if got := w.innGates(w.innMap.Sites[0], w.entities[0]); got.m != 80 {
		t.Fatalf("offer skill %d, want the effective 80 over the trained 10", got.m)
	}
}

// A unit made after the map loaded holds level 1 for the Inn hunt, a placed
// unit its map value, and the map's level list is never written in place
// (R2-ENGINE-3973).
func TestInnLevelOfUnitsMadeAfterTheMapLoaded(t *testing.T) {
	w, _, _ := innVisitWorld(t)
	placed := []uint8{0, 3, 3, 3}
	w.innMap.Levels = placed
	if got := w.innLevel(w.entities[1]); got != 3 {
		t.Fatalf("placed unit level %d, want its map value 3", got)
	}
	template := w.entities[2]
	id, err := w.createActor(template, nil, [EquipSlots]ItemInstance{}, 6, 6, nearestFreeCell(6, 6), false)
	if err != nil {
		t.Fatal(err)
	}
	if got := w.innLevel(w.entities[indexOfEntity(w.entities, id)]); got != 1 {
		t.Fatalf("created unit level %d, want 1", got)
	}
	e := w.entities[indexOfEntity(w.entities, id)]
	for _, face := range []uint8{5, 0xff} {
		e.SourceBinding.Class, e.SourceBinding.Face = 4, face
		if got, want := w.innLevel(e), map[uint8]uint8{5: 5, 0xff: 1}[face]; got != want {
			t.Fatalf("a creature of a Units row with face %d has level %d, want %d", face, got, want)
		}
	}
	w.setInnLevel(id, 4)
	if got := w.innLevel(w.entities[indexOfEntity(w.entities, id)]); got != 4 || len(placed) != 4 || placed[3] != 3 {
		t.Fatalf("a rebuilt unit level %d, map list %v: want 4 and the map's list unchanged", got, placed)
	}
}

func TestSecondGameInnKillQueueWaitsForTheBuildingPassThroughSaveAndDropsOnNewMap(t *testing.T) {
	entities := []Entity{
		{ID: 1, Owner: SelfSlot, X: 2, Y: 2, HP: 40, MaxHP: 40, MainSkill: 1, TypeID: HumanTypeID},
		{ID: 2, Owner: 3, X: 3, Y: 2, HP: 40, MaxHP: 40, MainSkill: 1, TypeID: HumanTypeID},
		{ID: 3, Owner: 2, X: 14, Y: 14, HP: 40, MaxHP: 40},
		{ID: 4, Owner: 2, X: 15, Y: 14, HP: 40, MaxHP: 40},
		{ID: 5, Owner: 2, X: 16, Y: 14, HP: 40, MaxHP: 40},
	}
	buildings := []Structure{{ID: 0, Kind: 67, Col: 2, Row: 2, Width: 1, Height: 1, Owner: 1}}
	w, err := NewStructuredWorld(7, Bounds{Width: 20, Height: 20}, ModeCanonical, Terrain{}, entities, secondGameScript(t, nil, nil, nil), Relations{}, nil, nil, nil, GhostTemplate{}, buildings)
	if err != nil {
		t.Fatal(err)
	}
	InnMap{Sites: []InnSite{{Structure: 0, Key: 7, Col: 2, Row: 2, Word: 3}}}.Bind(w)
	w.SetMainHeroes([]EntityID{1})
	w.SetBuildingVisits(true, nil)
	w.inn.InnQuests = []InnQuest{
		{Kind: innKill, State: innActive, Owner: 1, Giver: 7, Subject: 3, Count: 1, Reward: 1249},
		{Kind: innHunt, State: innActive, Owner: 1, Giver: 9, Subject: 0, Count: 2, Reward: 500},
		{Kind: innIntercept, State: innActive, Owner: 1, Giver: 7, Target: 7, Subject: 5, Reward: 300},
	}

	killInnUnit(w, 3, 1)
	Step(w, nil)
	killInnUnit(w, 5, 2)
	Step(w, nil)
	killInnUnit(w, 4, 1)
	Step(w, nil)

	if len(w.inn.InnKills) != 3 || w.inn.InnKills[0].Unit != 3 || w.inn.InnKills[1].Unit != 5 || w.inn.InnKills[2].Unit != 4 {
		t.Fatalf("pending kills %+v, want units 3, 5, 4 in arrival order", w.inn.InnKills)
	}
	if w.inn.InnQuests[0].State != innActive || w.inn.InnQuests[1].Progress != 0 || len(w.inn.InnQuests) != 3 {
		t.Fatalf("kills counted before phase 12: %+v", w.inn.InnQuests)
	}

	raw, err := w.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	var cold World
	if err := cold.UnmarshalBinary(raw); err != nil {
		t.Fatal(err)
	}
	InnMap{Sites: []InnSite{{Structure: 0, Key: 7, Col: 2, Row: 2, Word: 3}}}.Bind(&cold)
	cold.SetMainHeroes([]EntityID{1})
	cold.SetBuildingVisits(true, nil)
	if cold.Hash() != w.Hash() || !slices.Equal(cold.inn.InnKills, w.inn.InnKills) {
		t.Fatalf("save/load lost pending kills: %+v vs %+v", cold.inn.InnKills, w.inn.InnKills)
	}
	policyBytes, err := json.Marshal(w.currentROM2Policy())
	if err != nil {
		t.Fatal(err)
	}
	var policy CurrentROM2Policy
	if err := json.Unmarshal(policyBytes, &policy); err != nil || len(policy.InnKills) != 0 ||
		len(policy.InnQuests) != 2 || policy.InnQuests[0].State != innFinished || policy.InnQuests[1].Progress != 2 {
		t.Fatalf("a SAV holds the waiting kills counted: %v, %+v", err, policy.innRecords)
	}

	for w.tick < worldPassPhase {
		Step(w, nil)
		Step(&cold, nil)
		if w.Hash() != cold.Hash() {
			t.Fatalf("tick %d: reloaded world diverged before phase 12", w.tick)
		}
		if w.inn.InnQuests[0].State != innActive || w.inn.InnQuests[1].Progress != 0 || len(w.inn.InnKills) != 3 {
			t.Fatalf("tick %d: kills drained before phase 12: quests %+v kills %+v", w.tick, w.inn.InnQuests, w.inn.InnKills)
		}
	}

	Step(w, nil)
	Step(&cold, nil)
	if w.Hash() != cold.Hash() {
		t.Fatal("reloaded world diverged at phase 12")
	}
	if len(w.inn.InnKills) != 0 {
		t.Fatalf("phase 12 left pending kills: %+v", w.inn.InnKills)
	}
	if len(w.inn.InnQuests) != 2 || w.inn.InnQuests[0].State != innFinished || w.inn.InnQuests[1].State != innFinished || w.inn.InnQuests[1].Progress != 2 {
		t.Fatalf("quests after phase 12 = %+v, want kill and hunt finished and intercept withdrawn", w.inn.InnQuests)
	}
	afterPolicy, err := json.Marshal(w.currentROM2Policy())
	if err != nil || strings.Contains(string(afterPolicy), `"InnKills"`) {
		t.Fatalf("empty pending kills appeared in policy JSON: %v %s", err, afterPolicy)
	}

	nextMap, _, _ := innVisitWorld(t)
	nextMap.SetBuildingVisits(true, nil)
	nextMap.inn.InnKills = []InnKill{{Killer: 1, HasUnit: true, Unit: 3}}
	for range worldPassPhase + 1 {
		Step(nextMap, nil)
	}
	if len(nextMap.inn.InnKills) != 0 || len(nextMap.inn.InnQuests) != 0 {
		t.Fatalf("new map kept waiting kills or quests: kills %+v quests %+v", nextMap.inn.InnKills, nextMap.inn.InnQuests)
	}
}

// A worn Weapon holds the Spell its equip built; taken off, it leaves the Spell
// behind. The enchant entry still destroys the piece it replaces, and the copy's
// equip builds the Spell anew.
func TestInnEnchantDestroysTheReplacedWeaponThatHoldsASpell(t *testing.T) {
	for _, swapped := range []bool{false, true} {
		w, _, v := innVisitWorld(t)
		w.innMap.Enchant = InnEnchantData{
			Capacity: func(ItemInstance) int32 { return 1000 },
			Row:      func(uint8) (int32, int32, bool) { return 2, 100, true },
		}
		rule := SpellRule{ID: 1, ManaCost: 3, MaxRange: 4}
		w.spells = []SpellRule{rule}
		old := SourceItemSpell{Present: true, ID: 1, Range: 200}
		worn := ItemInstance{Code: 0x1001, Kind: 1, Effects: []ItemEffect{{Kind: ItemEffectCast, Operand: 10<<16 | 1}},
			SourceEquipment: SourceEquipment{Class: SourceWeapon, Spell: old}}
		w.equipment[0][0] = worn
		w.inn.InnQuests = []InnQuest{{Kind: innKill, State: innFinished, Owner: 1, Giver: 7, Subject: 3, Count: 1, Progress: 1, Reward: 8000000}}
		enterQuestInn(t, w, v, 51)
		list := v.InnOptions(w)
		if swapped {
			w.equipment[0][0] = worn.Clone()
			w.equipment[0][0].innMarked = false
		}
		if !chooseInn(v, w, list[len(list)-1].Request) {
			t.Fatal("the enchant entry was refused")
		}
		got := w.equipment[0][0]
		if items, _ := w.Carried(1); len(items) != 0 {
			t.Fatalf("swapped %v: the replaced weapon stayed in the pack: %v", swapped, items)
		}
		if swapped != got.Empty() || !swapped && got.SourceEquipment.Spell != SourceSpellOf(rule) {
			t.Fatalf("swapped %v: worn %+v", swapped, got)
		}
	}
}
