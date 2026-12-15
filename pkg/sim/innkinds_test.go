package sim

import (
	"slices"
	"testing"
)

// A kind that exists only as a table row is offered by the offer builder,
// accepted, finished by the death check, validated by the store and paid
// through the reward list like any other kind.
func TestInnKindAddedAsRowIsOfferedDrawnAndPaid(t *testing.T) {
	const added = 14
	saved := innKinds
	killRow, _ := innKindOf(innKill)
	killRow.kind, killRow.scale, killRow.card.Slot = added, 3, 13
	innKinds = append(slices.Clone(saved), killRow)
	t.Cleanup(func() { innKinds = saved })

	unit := func(id EntityID) Entity {
		return Entity{ID: id, Owner: 5, X: 10, Y: 10, HP: 40, MaxHP: 40, Class: 0x55, TypeID: 0x55, XPValue: 9}
	}
	hero := Entity{ID: 1, Owner: SelfSlot, X: 2, Y: 2, HP: 40, MaxHP: 40, MainSkill: 1, Speed: 10, NativeClass: NativeClass{Present: true}}
	buildings := []Structure{{ID: 0, Kind: 67, Col: 2, Row: 2, Width: 1, Height: 1, Owner: 4}}
	w, err := NewStructuredWorld(7, Bounds{Width: 20, Height: 20}, ModeCanonical, Terrain{}, []Entity{hero, unit(6)}, secondGameScript(t, nil, nil, nil), Relations{}, nil, nil, nil, GhostTemplate{}, buildings)
	if err != nil {
		t.Fatal(err)
	}
	InnMap{Sites: []InnSite{{Structure: 0, Key: 7, Col: 2, Row: 2, Flags: innGateHigh}}, Targets: []EntityID{6}, Levels: []uint8{6: 3}}.Bind(w)
	w.SetMainHeroes([]EntityID{1})
	w.SetBuildingVisits(true, nil)
	v := BuildingVisit{Entity: 1, Class: VisitInn, Structure: 0}
	options := enterQuestInn(t, w, v, 0)
	at := slices.IndexFunc(options, func(o InnOption) bool { return o.Kind == added })
	if at < 0 {
		t.Fatalf("offers %+v, want one of the added kind", options)
	}
	row := w.rom2.InnQuests[options[at].quest]
	base := w.rom2.InnQuests[options[slices.IndexFunc(options, func(o InnOption) bool { return o.Kind == innKill })].quest]
	if row.Subject != 6 || row.Count != 1 || 2*row.Reward != 3*base.Reward || !validInnQuest(row) {
		t.Fatalf("added offer %+v beside the kill %+v, want unit 6 paying 3 against 2 times its value", row, base)
	}
	if _, ok := InnCardOf(added); !ok {
		t.Fatal("the page found no card row for the added kind")
	}
	if !chooseInn(v, w, options[at].Request) {
		t.Fatal("the added kind's offer was refused")
	}
	killInnUnit(w, 6, 1)
	finished := slices.IndexFunc(w.rom2.InnQuests, func(q InnQuest) bool { return q.Kind == added && q.State == innFinished })
	if finished < 0 {
		t.Fatalf("quests %+v, want the added kind finished by the unit's death", w.rom2.InnQuests)
	}
	before := w.Purse(1)
	paid := w.rom2.InnQuests[finished].payment()
	list := enterQuestInn(t, w, v, 0)
	money := slices.IndexFunc(list, func(o InnOption) bool { return o.Key == "treasuremoney" })
	if money < 0 || !chooseInn(v, w, list[money].Request) || w.Purse(1) != before+uint32(paid) {
		t.Fatalf("reward list %+v, purse %d -> %d, want %d paid", list, before, w.Purse(1), paid)
	}
}

// A kind added as a row that recombines values no shipped row combines, a
// unit of the Inn owner's escorts led to another Inn within a time limit,
// is offered, taken, delivered and shown through the one path of each step.
func TestInnKindAddedAsTimedEscortRowIsOfferedTakenAndDelivered(t *testing.T) {
	const added = 14
	saved := innKinds
	innKinds = append(slices.Clone(saved), innKind{kind: added, place: placeOther, subject: InnSubjectUnit, list: listEscorts, admit: admitOwn,
		gates: gateSettled | gateUnoffered, timed: true, share: true, scale: 40,
		card: InnCard{Slot: 13, Args: []InnCardArg{InnCardArgMinutes, InnCardArgRegionDest}, Shows: true}})
	t.Cleanup(func() { innKinds = saved })

	w, _, v := innVisitWorld(t)
	w.entities[0].Speed = 10
	options := enterQuestInn(t, w, v, 0)
	at := slices.IndexFunc(options, func(o InnOption) bool { return o.Kind == added })
	if at < 0 {
		t.Fatalf("offers %+v, want one of the added kind", options)
	}
	q := w.rom2.InnQuests[options[at].quest]
	if q.Subject != 2 || q.Target != 9 || q.Reward != 124900/40 || q.Duration == 0 || !validInnQuest(q) {
		t.Fatalf("added offer %+v, want escort 2 to Inn 9 paying a fortieth within a time limit", q)
	}
	if card, ok := InnCardOf(added); !ok || card.Subject != InnSubjectUnit {
		t.Fatalf("card %+v %v, want the page to find the unit", card, ok)
	}
	if !chooseInn(v, w, options[at].Request) {
		t.Fatal("the added kind's offer was refused")
	}
	taken := w.rom2.InnQuests[slices.IndexFunc(w.rom2.InnQuests, func(q InnQuest) bool { return q.Kind == added })]
	if taken.State != innActive || taken.Start != w.innTime() {
		t.Fatalf("taken %+v, want active with its clock started", taken)
	}
	w.entities[1].X, w.entities[1].Y = 12, 12
	w.checkInnArrivalsAt(taken.Start)
	if !slices.ContainsFunc(w.rom2.InnQuests, func(q InnQuest) bool { return q.Kind == added && q.State == innFinished }) {
		t.Fatalf("quests %+v, want the added kind finished on the escort's arrival in time", w.rom2.InnQuests)
	}
}

// A delivery kind added as a row with its own card line and its own arrival
// form (no time limit) is offered by the one delivery builder, settled by
// the one arrival check and paid through the reward list.
func TestInnKindAddedAsDeliveryRowCarriesItsOwnForms(t *testing.T) {
	const added = 15
	saved := innKinds
	row, _ := innKindOf(innMessage)
	row.kind, row.scale, row.timed = added, 20, false
	row.card = InnCard{Slot: 14, Args: []InnCardArg{InnCardArgRegionDest, InnCardArgCount}}
	innKinds = append(slices.Clone(saved), row)
	t.Cleanup(func() { innKinds = saved })

	w, _, v := innVisitWorld(t)
	w.SetBuildingVisits(true, nil)
	options := enterQuestInn(t, w, v, 0)
	at := slices.IndexFunc(options, func(o InnOption) bool { return o.Kind == added })
	if at < 0 {
		t.Fatalf("offers %+v, want one of the added kind", options)
	}
	q := w.rom2.InnQuests[options[at].quest]
	if q.Subject != 1 || q.Target != 9 || q.Reward != 124900/20 || q.Duration != 0 || !validInnQuest(q) {
		t.Fatalf("added offer %+v, want the hero to Inn 9 paying a twentieth with no time limit", q)
	}
	if card, ok := InnCardOf(added); !ok || card.Slot != 14 || len(card.Args) != 2 {
		t.Fatalf("card %+v %v, want the added row's own line", card, ok)
	}
	if !chooseInn(v, w, options[at].Request) {
		t.Fatal("the added kind's offer was refused")
	}
	w.leaveBuilding(0)
	w.placeAt(0, 10, 10)
	w.checkInnArrivalsAt(1 << 30)
	finished := slices.IndexFunc(w.rom2.InnQuests, func(q InnQuest) bool { return q.Kind == added && q.State == innFinished })
	if finished < 0 {
		t.Fatalf("quests %+v, want the added kind finished on arrival long past any limit", w.rom2.InnQuests)
	}
	before := w.Purse(1)
	paid := w.rom2.InnQuests[finished].payment()
	list := enterQuestInn(t, w, v, 0)
	money := slices.IndexFunc(list, func(o InnOption) bool { return o.Key == "treasuremoney" })
	if money < 0 || !chooseInn(v, w, list[money].Request) || w.Purse(1) != before+uint32(paid) {
		t.Fatalf("reward list %+v, purse %d -> %d, want %d paid", list, before, w.Purse(1), paid)
	}
}
