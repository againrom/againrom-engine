package game

import (
	"againrom/pkg/data"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
	"testing"
)

func positionRow(key, slot, standIn, position string) mod.ItemRow {
	r := testRow(key, slot, standIn)
	r.Position = position
	return r
}

func TestSetModItemsCarriesThePosition(t *testing.T) {
	tab := fixtureItemTable(30, 5, 5)
	rows := []mod.ItemRow{positionRow("g", "body", "Soft Mail", "gambeson"), positionRow("c", "shield", "Buckler", "cloak"), testRow("p", "head", "Cap")}
	if err := itemFront(tab).SetModItems(mod.ItemData{Rows: rows}); err != nil {
		t.Fatal(err)
	}
	for i, r := range rows {
		got, ok := mapload.PositionFor(tab, tab.Mods.Items[i].Code)
		if ok != (r.Position != "") || got.Position.Key != r.Position {
			t.Fatalf("row %d: %+v", i, got)
		}
	}
}

func TestTheModMarkCarriesPositionsAndRefusesBadOnes(t *testing.T) {
	doc, err := sav.DecodeDocumentData(modTestSAV(t))
	if err != nil {
		t.Fatal(err)
	}
	tab := fixtureItemTable(30, 5, 5)
	if err := itemFront(tab).SetModItems(mod.ItemData{Rows: []mod.ItemRow{positionRow("g", "body", "Soft Mail", "gambeson"), positionRow("c", "shield", "Buckler", "cloak")}}); err != nil {
		t.Fatal(err)
	}
	m, n := tab.Mods.Items[0], tab.Mods.Items[1]
	p := sim.Position{Key: m.Position.Key, Slot: m.Position.Slot, Item: sim.PlainItem(m.Code)}
	q := sim.Position{Key: n.Position.Key, Slot: n.Position.Slot, Item: sim.PlainItem(n.Code).WithInnMarked(true)}
	party := []mapload.PartyMember{{ID: "hero", Positions: []sim.Position{p, q}}}
	list := modMarkPositions(party, tab)
	if err := markDocumentForMods(&doc, modTestSet(150), tab.Mods.Items, list, nil, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	mark, present, err := readModMark(doc)
	if err != nil || !present || len(mark.Positions) != 2 || !markHoldsOwnItems(doc) {
		t.Fatalf("%+v %v", mark, err)
	}
	party[0].Positions = nil
	if _, err := applyModPositions(party, mark.Positions, tab.Mods.Items, false); err != nil || !sim.SamePositions(party[0].Positions, []sim.Position{p, q}) {
		t.Fatal(err)
	}
	if _, err := applyModPositions(nil, list, tab.Mods.Items, true); err == nil {
		t.Fatal("accepted missing member")
	}
	if _, err := applyModPositions(party, list, nil, false); err == nil {
		t.Fatal("accepted missing item")
	}
	if _, err := applyModPositions(party, append(list, list...), tab.Mods.Items, false); err == nil {
		t.Fatal("accepted duplicate position")
	}
	// An edited mod swaps the numbers of the places and later drops the first.
	m.Position.Slot, n.Position.Slot = n.Position.Slot, m.Position.Slot
	if _, err := applyModPositions(party, list, []mapload.ModItem{m, n}, true); err != nil || len(party[0].Positions) != 2 ||
		sim.Positioned(party[0].Positions, m.Position.Slot).Code != m.Code || !sim.Positioned(party[0].Positions, n.Position.Slot).InnMarked() {
		t.Fatalf("renumbered places: %v %+v", err, party[0].Positions)
	}
	m.Position = mod.WearPosition{}
	off, err := applyModPositions(party, list, []mapload.ModItem{m, n}, true)
	if err != nil || len(off) != 1 || len(party[0].Positions) != 1 || party[0].Positions[0].Key != q.Key || len(party[0].CarriedItems) != 1 || party[0].CarriedItems[0].Code != m.Code {
		t.Fatalf("removed position: %v %+v", err, party)
	}
}

// Two party members wear one object of the town in added places. The mission's
// graph holds one object with an occurrence for each, and the way back to the
// town keeps it one.
func TestTownAndMissionKeepOneObjectWornTwice(t *testing.T) {
	tab := fixtureItemTable(30, 5, 5)
	if err := itemFront(tab).SetModItems(mod.ItemData{Rows: []mod.ItemRow{positionRow("g", "body", "Soft Mail", "gambeson")}}); err != nil {
		t.Fatal(err)
	}
	m := tab.Mods.Items[0]
	place := sim.Position{Key: m.Position.Key, Slot: m.Position.Slot, Item: mapload.MakeItem(data.ItemCode(m.Code), tab), Reference: 4}
	party := []mapload.PartyMember{{ID: "hero", Positions: []sim.Position{place}}, {ID: "friend", Positions: []sim.Position{place}}}
	ids := []sim.EntityID{7, 8}
	w, err := sim.NewStockedWorld(17, sim.Bounds{Width: 16, Height: 16}, sim.ModeCanonical, sim.Terrain{},
		[]sim.Entity{{ID: 7, HP: 10, MaxHP: 10}, {ID: 8, X: 3, HP: 10, MaxHP: 10}}, nil, sim.Relations{}, nil,
		[]sim.Stock{{ID: 7, Positions: party[0].Positions}, {ID: 8, Positions: party[1].Positions}})
	if err != nil {
		t.Fatal(err)
	}
	ms := &Mission{World: w, Party: party}
	ms.Start.IDs = ids
	if err := seedCurrentCityObjects(ms, nil, tab, nil); err != nil {
		t.Fatal(err)
	}
	a, b := w.Positions(7), w.Positions(8)
	if len(a) != 1 || len(b) != 1 || a[0].Reference == 0 || a[0].Reference != b[0].Reference || a[0].Handle == 0 || a[0].Handle == b[0].Handle {
		t.Fatalf("the mission holds %+v and %+v", a, b)
	}
	if _, _, err := savedDetachedObjects(w, w.SavedObjects()); err != nil {
		t.Fatal("SAVE refuses the worn objects:", err)
	}
	back, graph, err := currentMissionCityParty(w, nil, party, ids, nil, tab)
	if err != nil || len(graph.Items) != 1 || back[0].Positions[0].Reference != graph.Items[0].ID || back[1].Positions[0].Reference != graph.Items[0].ID {
		t.Fatalf("the town holds %+v, %+v: %v", graph, back, err)
	}
}

func TestClonedPartyOwnsItsPositions(t *testing.T) {
	in := []mapload.PartyMember{{ID: "hero", Positions: []sim.Position{{Key: "cloak", Slot: 16, Item: sim.PlainItem(1)}}}}
	out := mapload.CloneParty(in)
	out[0].Positions[0].Item.Code = 9
	if in[0].Positions[0].Item.Code != 1 {
		t.Fatal("shared item")
	}
}
