package sim

import (
	"slices"
	"testing"
)

func innVisitWorld(t *testing.T) (*World, InnMap, BuildingVisit) {
	t.Helper()
	entities := []Entity{{ID: 1, Owner: SelfSlot, X: 2, Y: 2, HP: 40, MaxHP: 40, MainSkill: 1}, {ID: 2, Owner: SelfSlot, X: 3, Y: 2, HP: 40, MaxHP: 40, MainSkill: 1}, {ID: 3, Owner: 2, X: 14, Y: 14, HP: 40, MaxHP: 40}}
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

func TestInnQuestOfferUsesMapAndVisitor(t *testing.T) {
	w, m, v := innVisitWorld(t)
	if v.ChooseInn(w, 0) || len(v.InnOptions(w)) != 0 {
		t.Fatal("outside visitor was admitted")
	}
	choices := enterQuestInn(t, w, v, 0)
	if len(choices) != 2 || choices[0].Key != "quest4" || choices[1].Key != "quest5" || choices[1].Target != 9 || w.rom2.InnQuests[0].Subject != 2 {
		t.Fatalf("offers %+v, entries %+v", choices, w.rom2.InnQuests)
	}
	v.OpenInn(w, 0)
	if len(w.rom2.InnQuests) != 2 {
		t.Fatal("repeated entry duplicated an offer")
	}
	m.Sites[1].Key = 7
	m.Bind(w)
	w.rom2.InnQuests = nil
	if got := enterQuestInn(t, w, v, 0); len(got) != 0 {
		t.Fatal("duplicate key counted as another inn", got)
	}
}

func TestInnQuestDisabledParcelDrawsUntilAnotherInn(t *testing.T) {
	w, m, v := innVisitWorld(t)
	m.Escorts, m.Sites[0].Word = nil, 0
	m.Bind(w)
	draws := &scriptedDraws{answers: map[int32][]int32{1: {0, 0, 1}}}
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
	w.processNewKillCredits(map[EntityID]bool{2: true})
	enterQuestInn(t, w, v, 0)
	accepted := v.ChooseInn(w, 0)
	w.checkInnArrivalsAt(w.innTime())
	v.OpenInn(w, 0)
	for i, o := range v.InnOptions(w) {
		if o.Key == "treasuremoney" {
			v.ChooseInn(w, uint32(i))
			break
		}
	}
	if accepted || w.Purse(1) != 0 || slices.ContainsFunc(w.rom2.InnQuests, func(q InnQuest) bool { return q.Kind == innEscort }) {
		t.Fatalf("dead escort accepted %t, purse %d, entries %+v", accepted, w.Purse(1), w.rom2.InnQuests)
	}
	if options := v.InnOptions(w); len(options) != 1 || options[0].Key != "quest5" {
		t.Fatalf("other offer lost: %+v", options)
	}
}

func TestInnQuestSourceKillGuard(t *testing.T) {
	w, _, v := innVisitWorld(t)
	enterQuestInn(t, w, v, 0)
	if !v.ChooseInn(w, 0) {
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
	w.processNewKillCredits(map[EntityID]bool{e.ID: true})
	if got := w.rom2.InnQuests[0].State; got != innActive {
		t.Fatalf("source U148=1 reached state %d on kill", got)
	}
	w.checkInnArrivalsAt(w.innTime())
	if got := w.rom2.InnQuests[0].State; got != innActive {
		t.Fatalf("dead escort at destination reached state %d", got)
	}
}

func TestInnQuestRegisteredEscortExcludesEveryState(t *testing.T) {
	for _, state := range []uint8{innOffered, innActive, innFinished, innFailed} {
		w, m, v := innVisitWorld(t)
		w.structures[1].Owner = w.structures[0].Owner
		m.Escorts = []EntityID{2}
		m.Bind(w)
		w.rom2.InnQuests = []InnQuest{{Kind: innEscort, State: state, Subject: 2, Owner: 1, Giver: 7, Target: 9}}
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
	if !v.ChooseInn(w, 0) {
		t.Fatal("stored message refused")
	}
	q := &w.rom2.InnQuests[0]
	q.arrive(innArrival{target: 9, subject: 1, unitAlive: true}, w.innTime())
	if q.State != innActive {
		t.Fatal("an event with only the matching low word ended the message")
	}
	w.leaveBuilding(0)
	w.placeAt(0, 13, 14)
	w.checkInnArrivalsAt(w.innTime())
	if q := w.rom2.InnQuests[0]; q.State != innFinished || q.Subject != 0x10001 {
		t.Fatalf("unit 1 at the destination for full message key: %+v", q)
	}
}

func TestInnQuestParcelConsumesOneFromEachHumanAndLastDecides(t *testing.T) {
	w, _, v := innVisitWorld(t)
	enterQuestInn(t, w, v, 0)
	if !v.ChooseInn(w, 1) {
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
	if w.rom2.InnQuests[0].State != innActive {
		t.Fatal("accepted at distance five")
	}
	w.placeAt(0, 10, 10)
	w.placeAt(2, 13, 14)
	w.checkInnArrivalsAt(w.innTime())
	a, _ := w.Carried(1)
	b, _ := w.Carried(3)
	if len(a) != 2 || len(b) != 1 || w.rom2.InnQuests[0].State != innFailed {
		t.Fatalf("remaining %x %x state %d", a, b, w.rom2.InnQuests[0].State)
	}
	w.checkInnArrivalsAt(w.innTime())
	again, _ := w.Carried(1)
	if !slices.Equal(a, again) {
		t.Fatal("failed entry consumed a second time")
	}
}

func TestInnQuestMessageComparesWrappedDeadlineOnlyOnArrival(t *testing.T) {
	w, _, _ := innVisitWorld(t)
	for _, tc := range []struct {
		start, duration, now uint32
		want                 uint8
	}{{0xfffffff0, 16, 0xfffffff0, innFailed}, {0xfffffff0, 16, 983, innFinished}, {0xfffffff0, 16, 984, innFailed},
		{100, 4294968, 143, innFinished}, {100, 4294968, 144, innFailed}} {
		w.rom2.InnQuests = []InnQuest{{Kind: innMessage, Owner: 1, Giver: 7, Target: 9, Subject: 1, Start: tc.start, Duration: tc.duration}}
		w.placeAt(0, 2, 2)
		w.checkInnArrivalsAt(tc.now)
		if w.rom2.InnQuests[0].State != innActive {
			t.Fatal("expired outside radius")
		}
		w.placeAt(0, 10, 10)
		w.checkInnArrivalsAt(tc.now)
		if got := w.rom2.InnQuests[0].State; got != tc.want {
			t.Fatalf("clock %d state %d want %d", tc.now, got, tc.want)
		}
	}
}

func TestInnQuestEscortPositionAndConditionalDeath(t *testing.T) {
	w, _, v := innVisitWorld(t)
	enterQuestInn(t, w, v, 0)
	if !v.ChooseInn(w, 0) {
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
	if w.rom2.InnQuests[0].State != innActive {
		t.Fatal("wrong actor or exempt death ended escort")
	}
	dead := cheatCold(t, w)
	dead.entities[1].setCurrentHealth(-1)
	dead.processNewKillCredits(map[EntityID]bool{2: true})
	if dead.rom2.InnQuests[0].State != innFailed {
		t.Fatal("matching death did not fail escort")
	}
	w.placeAt(1, 10, 10)
	w.checkInnArrivalsAt(w.innTime())
	if w.rom2.InnQuests[0].State != innFinished {
		t.Fatal("escort at diagonal radius four did not arrive")
	}
}

func TestInnQuestCleanupKeepsTheParcelAndOtherOwner(t *testing.T) {
	w, _, v := innVisitWorld(t)
	enterQuestInn(t, w, v, 0)
	if !v.ChooseInn(w, 1) {
		t.Fatal("parcel refused")
	}
	other := w.rom2.InnQuests[0]
	other.Owner = 2
	w.rom2.InnQuests = append(w.rom2.InnQuests, other)
	if !v.ChooseInn(w, 0xaaaaaaaa) || w.rom2.InnQuests[0].State != innFailed || w.rom2.InnQuests[1].State != innActive {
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
	q := w.rom2.InnQuests[0]
	q.State, q.Owner = innActive, 2
	w.rom2.InnQuests = append(w.rom2.InnQuests, q)
	for range 121 {
		w.ageInnOffers()
	}
	if len(w.rom2.InnQuests) != 3 {
		t.Fatal("occupied inn lost offers")
	}
	w.leaveBuilding(0)
	w.ageInnOffers()
	if len(w.rom2.InnQuests) != 1 || w.rom2.InnQuests[0].State != innActive {
		t.Fatal("cleanup removed active work or retained offers")
	}
}

func TestInnQuestRewardUsesTheVisitingUnitOnce(t *testing.T) {
	for _, key := range []string{"treasuremoney", "treasureitem", "treasurexp"} {
		t.Run(key, func(t *testing.T) {
			w, _, v := innVisitWorld(t)
			v.Entity = 2
			q := InnQuest{Kind: innEscort, State: innFinished, Giver: 7, Target: 9, Owner: 1, Subject: 2}
			w.rom2.InnQuests = []InnQuest{q}
			if got := enterQuestInn(t, w, v, 50); len(got) != 0 {
				t.Fatal("zero reward below privilege gate", got)
			}
			v.OpenInn(w, 51)
			if got := v.InnOptions(w); len(got) != 2 || got[0].Amount != 250 {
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
			w.rom2.InnQuests = []InnQuest{q}
			v.OpenInn(w, 0)
			v.OpenInn(w, 0)
			want := []DeathItemRoll{{Min: 1249, Max: 2498, Mask: 0x1b7fffff}, {Min: 936, Max: 1873, Mask: 0x2bffffff}}
			if !slices.Equal(rolls, want) {
				t.Fatalf("reward generator calls %v", rolls)
			}
			opts := v.InnOptions(w)
			i := slices.IndexFunc(opts, func(o InnOption) bool { return o.Key == key })
			if !v.ChooseInn(w, uint32(i)) || v.ChooseInn(w, uint32(i)) || len(w.rom2.InnQuests) != 0 {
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
				if got := w.entities[1].SkillXP; got != [6]int32{0, 200, 25, 25, 25, 200} || w.entities[0].SkillXP[1] != 0 || w.entities[1].SkillExperienceTotal() != 0 {
					t.Fatal(got)
				}
			}
		})
	}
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
	w.entities[i].setCurrentHealth(-1)
	w.processNewKillCredits(map[EntityID]bool{id: true})
}

func TestSessionInnKillQuestFinishesAndPaysOnce(t *testing.T) {
	w, _, v := innVisitWorld(t)
	w.SetBuildingVisits(true, nil)
	enterQuestInn(t, w, v, 0)
	w.rom2.InnQuests = []InnQuest{{Kind: innKill, State: innActive, Owner: 1, Giver: 7, Subject: 3, Count: 1, Reward: 1249}, {Kind: innHunt, State: innActive, Owner: 1, Giver: 9, Subject: 0, Count: 2, Reward: 500}}
	killInnUnit(w, 3, 1)
	if got := w.rom2.InnQuests[1]; got.State != innActive || got.Progress != 1 {
		t.Fatalf("hunt of two after one kill: %+v", got)
	}
	if got := w.rom2.InnQuests[0]; got.State != innFinished || got.Progress != 1 {
		t.Fatalf("kill quest after its target died: %+v", got)
	}
	before := w.Purse(1)
	v.OpenInn(w, 0)
	paid, ok := v.InnHandIn(w)
	if !ok || paid.Gold != 1000 || paid.Experience != 1000 || w.Purse(1) != before+1000 {
		t.Fatalf("hand-in %+v %v, purse %d from %d", paid, ok, w.Purse(1), before)
	}
	if _, again := v.InnHandIn(w); again || w.Purse(1) != before+1000 {
		t.Fatal("the reward was paid twice")
	}
	v.OpenInn(w, 0)
	if len(v.InnOptions(w)) == 0 {
		t.Fatal("the Inn offered nothing after the quest was paid")
	}
	w.rom2.InnQuests = []InnQuest{
		{Kind: innHunt, State: innFinished, Owner: 1, Giver: 7, Count: 2, Progress: 2},
		{Kind: innHunt, State: innFinished, Owner: 1, Giver: 9, Count: 2, Progress: 2},
	}
	if s := v.InnSettled(w, 1); len(s) != 2 || s[0].Giver == s[1].Giver {
		t.Fatalf("two hunts of one type name %+v, want one entry per giving Inn", s)
	}
	before = w.Purse(1)
	v.OpenInn(w, 0)
	if _, ok := v.InnHandIn(w); ok || len(w.rom2.InnQuests) != 2 || w.rom2.InnQuests[0].State != innFinished || w.Purse(1) != before {
		t.Fatalf("a zero reward was handed in: %+v", w.rom2.InnQuests)
	}
}

func TestSessionInnFailedEscortPaysNothingAndOffersAgain(t *testing.T) {
	w, _, v := innVisitWorld(t)
	w.SetBuildingVisits(true, nil)
	enterQuestInn(t, w, v, 0)
	if !v.ChooseInn(w, 0) || w.rom2.InnQuests[0].Kind != innEscort {
		t.Fatal("escort not taken")
	}
	before := w.Purse(1)
	killInnUnit(w, 2, 3)
	if got := w.rom2.InnQuests[0].State; got != innFailed {
		t.Fatalf("escort death left state %d", got)
	}
	if _, ok := v.InnHandIn(w); ok || w.Purse(1) != before {
		t.Fatal("a failed quest paid")
	}
	v.OpenInn(w, 0)
	if len(v.InnOptions(w)) == 0 || slices.ContainsFunc(w.rom2.InnQuests, func(q InnQuest) bool { return q.State == innFailed }) {
		t.Fatalf("no new offer after failure: %+v", w.rom2.InnQuests)
	}
}
