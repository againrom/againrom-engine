package sim

import (
	"reflect"
	"slices"
	"testing"
)

func init() {
	worldMethods = append(worldMethods, "SetBuildingVisits", "VisitsBuildings", "StructureUsable", "AtShop", "AfterPage",
		"ShopStock", "StockShop", "AgeShops", "ShopsToRefill", "ShopCustomer")
	slices.Sort(worldMethods)
	worldWriters = append(worldWriters, "SetBuildingVisits", "StockShop", "AgeShops")
	worldArgReaders["ShopStock"] = []reflect.Value{reflect.ValueOf(StructureID(0))}
	worldArgReaders["ShopCustomer"] = []reflect.Value{reflect.ValueOf(EntityID(0))}
	worldArgReaders["AfterPage"] = []reflect.Value{reflect.ValueOf([]Command(nil)), reflect.Zero(reflect.TypeFor[DealSource]())}
	worldArgReaders["AtShop"] = []reflect.Value{reflect.ValueOf(EntityID(0))}
	worldArgReaders["StructureUsable"] = []reflect.Value{reflect.ValueOf(Structure{})}
}

func visitWorld(t *testing.T, d ScriptDialect, kind uint16, visits bool) *World {
	t.Helper()
	w := structureUseWorld(t, kind)
	w.game.buildings = newGameProfile(d).buildings
	w.SetBuildingVisits(visits, []EntityID{0})
	return w
}

func TestOnlyAVisitorEntersAShopOrAnInn(t *testing.T) {
	for _, tc := range []struct {
		d    ScriptDialect
		kind uint16
	}{{ScriptROM1, 34}, {ScriptROM2, 34}, {ScriptROM2, 67}} {
		w := visitWorld(t, tc.d, tc.kind, true)
		w.SetBuildingVisits(true, []EntityID{7})
		if got := visitUse(t, w); len(got) != 0 || w.entities[0].OffMap {
			t.Fatalf("dialect %d kind %d: a unit that is no visitor entered: visits %+v off map %v", tc.d, tc.kind, got, w.entities[0].OffMap)
		}
	}
}

func visitUse(t *testing.T, w *World) []BuildingVisit {
	t.Helper()
	var seen []BuildingVisit
	seen = append(seen, StepReported(w, []Command{UseStructure(0, 0)}).Visits...)
	for range 400 {
		if len(seen) != 0 || len(w.StructureUses()) == 0 && w.entities[0].OffMap {
			return seen
		}
		seen = append(seen, StepReported(w, nil).Visits...)
	}
	return seen
}

func reach(a, b int32) int32 {
	if a < 0 {
		a = -a
	}
	if b < 0 {
		b = -b
	}
	return max(a, b)
}

func TestVisitTakesTheUserOffTheMapAndLeaveBringsItBack(t *testing.T) {
	for _, tc := range []struct {
		name  string
		d     ScriptDialect
		kind  uint16
		class VisitClass
		town  int
	}{
		{"first game Shop", ScriptROM1, 34, VisitShop, 0},
		{"first game Shop 2", ScriptROM1, 35, VisitShop, 0},
		{"first game Inn of a mod", ScriptROM1, 67, VisitInn, 0},
		{"second game Shop", ScriptROM2, 34, VisitShop, 1},
		{"second game Kaarg Shop", ScriptROM2, 93, VisitShop, 2},
		{"second game Druid Shop", ScriptROM2, 107, VisitShop, 3},
		{"second game Inn", ScriptROM2, 67, VisitInn, 1},
		{"second game Kaarg Inn", ScriptROM2, 100, VisitInn, 2},
		{"second game Druid Inn", ScriptROM2, 113, VisitInn, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := visitWorld(t, tc.d, tc.kind, true)
			// The byte form holds a unit on its way to the building.
			if !w.beginStructureUse(0, 0) {
				t.Fatal("the use was refused")
			}
			raw, err := w.MarshalBinary()
			game := w.game
			cold := World{formGame: &game}
			if err == nil {
				err = cold.UnmarshalBinary(raw)
			}
			if err != nil || len(cold.StructureUses()) != 1 {
				t.Fatalf("the form of the way to the building: %v, uses %v", err, cold.StructureUses())
			}
			got := visitUse(t, w)
			if len(got) != 1 || got[0] != (BuildingVisit{Entity: 0, Structure: 0, Class: tc.class, Town: tc.town}) {
				t.Fatalf("visits %+v, want one of class %d", got, tc.class)
			}
			e := w.entities[0]
			if !e.OffMap {
				t.Fatal("the visitor is still on the map")
			}
			at := [2]int32{e.X, e.Y}
			if w.returnToMap(0) || !w.entities[0].OffMap || !w.visitingBuilding(e.ID) {
				t.Fatal("a script returned the visitor before departure")
			}
			Step(w, []Command{LeaveBuilding(0)})
			if e = w.entities[0]; e.OffMap || e.X != at[0] || e.Y != at[1] {
				t.Fatalf("left at %d,%d off map %v, want its own cell %v", e.X, e.Y, e.OffMap, at)
			}
		})
	}
}

func TestLeaveStandsOnAFreeCellWithinThreeWhenItsCellIsTaken(t *testing.T) {
	for _, d := range []ScriptDialect{ScriptROM1, ScriptROM2} {
		w := visitWorld(t, d, 34, true)
		if len(visitUse(t, w)) != 1 {
			t.Fatal("no visit")
		}
		e := w.entities[0]
		if _, err := w.CheatSummon(Entity{Owner: 3, HP: 50, MaxHP: 50}, nil, [EquipSlots]ItemInstance{}, e.X, e.Y); err != nil {
			t.Fatalf("the visitor's cell blocks a summon while it is inside: %v", err)
		}
		Step(w, []Command{LeaveBuilding(0)})
		after := w.entities[0]
		if after.OffMap || after.X == e.X && after.Y == e.Y || reach(after.X-e.X, after.Y-e.Y) > 3 {
			t.Fatalf("dialect %d: left at %d,%d off map %v, want a free cell within 3 of %d,%d", d, after.X, after.Y, after.OffMap, e.X, e.Y)
		}
	}
}

func TestChurchAndTheFirstGamesNoInnBuildNoVisit(t *testing.T) {
	for _, tc := range []struct {
		d    ScriptDialect
		kind uint16
	}{{ScriptROM2, 66}, {ScriptROM1, 66}, {ScriptROM1, 93}} {
		w := visitWorld(t, tc.d, tc.kind, true)
		if got := visitUse(t, w); len(got) != 0 || w.entities[0].OffMap {
			t.Fatalf("dialect %d kind %d: visits %+v off map %v", tc.d, tc.kind, got, w.entities[0].OffMap)
		}
	}
}

func TestFirstGameSessionInnOffersPaysAndKeepsItsQuestsInTheWorld(t *testing.T) {
	entities := []Entity{{ID: 1, Owner: SelfSlot, X: 2, Y: 2, HP: 40, MaxHP: 40, MainSkill: 1, TypeID: HumanTypeID}, {ID: 2, Owner: SelfSlot, X: 3, Y: 2, HP: 40, MaxHP: 40, MainSkill: 1}, {ID: 3, Owner: 2, X: 14, Y: 14, HP: 40, MaxHP: 40}}
	buildings := []Structure{{ID: 0, Kind: 67, Col: 2, Row: 2, Width: 1, Height: 1, Owner: 1}, {ID: 1, Kind: 68, Col: 14, Row: 14, Width: 1, Height: 1, Owner: 2}}
	w, err := NewStructuredWorld(7, Bounds{Width: 20, Height: 20}, ModeCanonical, Terrain{}, entities, nil, Relations{}, nil, nil, nil, GhostTemplate{}, buildings)
	if err != nil || w.script.Dialect() != ScriptROM1 {
		t.Fatalf("first-game world: %v", err)
	}
	InnMap{Sites: []InnSite{{Structure: 0, Key: 7, Col: 2, Row: 2, Word: 3}, {Structure: 1, Key: 9, Col: 14, Row: 14}}, Escorts: []EntityID{2, 3}}.Bind(w)
	w.SetMainHeroes([]EntityID{1, 3})
	w.SetBuildingVisits(true, []EntityID{1})
	v := BuildingVisit{Entity: 1, Class: VisitInn, Structure: 0}
	if c := w.visitClass(67); c != VisitInn {
		t.Fatalf("an author-placed Inn kind on a first-game session map visits as %d", c)
	}
	if offers := enterQuestInn(t, w, v, 0); len(offers) != 2 || !chooseInn(v, w, offers[0].Request) {
		t.Fatalf("the first-game Inn offered %+v, want the second game's two offers and a taken one", offers)
	}
	raw, err := w.MarshalBinary()
	var cold World
	if err == nil {
		err = cold.UnmarshalBinary(raw)
	}
	if err != nil || cold.Hash() != w.Hash() || len(cold.inn.InnQuests) != len(w.inn.InnQuests) {
		t.Fatalf("the first-game byte form lost the Inn records: %v, %d of %d quests", err, len(cold.inn.InnQuests), len(w.inn.InnQuests))
	}
	w.inn.InnQuests = append(w.inn.InnQuests, InnQuest{Kind: innKill, State: innActive, Owner: 1, Giver: 7, Subject: 3, Count: 1, Reward: 1249})
	killInnUnit(w, 3, 1)
	before := w.Purse(1)
	v.OpenInn(w, 0)
	if list := v.InnOptions(w); len(list) == 0 || list[0].Key != "treasuremoney" || !chooseInn(v, w, 0) || w.Purse(1) != before+1000 {
		t.Fatalf("the finished kill paid purse %d from %d over list %+v, want 1000 gold", w.Purse(1), before, list)
	}
}

func TestVisitsOffLeaveShopsAndInnsAsTheyWere(t *testing.T) {
	w := visitWorld(t, ScriptROM1, 34, false)
	var visits []BuildingVisit
	cmds := []Command{UseStructure(0, 0)}
	for range 400 {
		visits = append(visits, StepReported(w, cmds).Visits...)
		cmds = nil
	}
	if len(w.StructureUses()) != 0 || len(visits) != 0 || w.entities[0].OffMap {
		t.Fatalf("uses %d visits %d off map %v, want the use ended and no visit", len(w.StructureUses()), len(visits), w.entities[0].OffMap)
	}
	inn := visitWorld(t, ScriptROM2, 67, false)
	Step(inn, []Command{UseStructure(0, 0)})
	if len(inn.StructureUses()) != 0 || inn.StructureUsable(inn.structures[0]) {
		t.Fatal("an Inn is usable on a map whose entry sets no visits")
	}
}
