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
	if !v.ChooseInn(w, options[at].Request) {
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
	if money < 0 || !v.ChooseInn(w, list[money].Request) || w.Purse(1) != before+uint32(paid) {
		t.Fatalf("reward list %+v, purse %d -> %d, want %d paid", list, before, w.Purse(1), paid)
	}
}
