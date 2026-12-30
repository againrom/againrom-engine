package sim

import "slices"

type VisitClass uint8

const (
	VisitNone VisitClass = iota
	VisitShop
	VisitInn
)

type buildingKind struct {
	kind  uint16
	class VisitClass
	town  int
}

type buildingKinds []buildingKind

var secondGameBuildings = buildingKinds{
	{34, VisitShop, 1}, {35, VisitShop, 1}, {93, VisitShop, 2}, {94, VisitShop, 2}, {95, VisitShop, 2},
	{105, VisitShop, 3}, {106, VisitShop, 3}, {107, VisitShop, 3},
	{67, VisitInn, 1}, {68, VisitInn, 1}, {69, VisitInn, 1}, {99, VisitInn, 2}, {100, VisitInn, 2}, {101, VisitInn, 2},
	{111, VisitInn, 3}, {112, VisitInn, 3}, {113, VisitInn, 3},
}

// firstGameBuildings are the first game's two shops and, past its 66 kinds
// (DAT-BLD-005), the second game's Inn kinds, which only a map whose author
// placed one through a mod carries (DIV-5312).
var firstGameBuildings = buildingKinds{{34, VisitShop, 0}, {35, VisitShop, 0},
	{67, VisitInn, 0}, {68, VisitInn, 0}, {69, VisitInn, 0}, {99, VisitInn, 0}, {100, VisitInn, 0}, {101, VisitInn, 0},
	{111, VisitInn, 0}, {112, VisitInn, 0}, {113, VisitInn, 0}}

type BuildingVisit struct {
	Entity    EntityID
	Structure StructureID
	Class     VisitClass
	Town      int
}

func (w *World) SetBuildingVisits(on bool, visitors []EntityID) {
	w.visits, w.visitors = on, slices.Clone(visitors)
}

func (w *World) VisitsBuildings() bool { return w.visits }

func (k buildingKinds) of(kind uint16) buildingKind {
	for _, b := range k {
		if b.kind == kind {
			return b
		}
	}
	return buildingKind{}
}

func (k buildingKinds) class(kind uint16) VisitClass { return k.of(kind).class }

// BuiltClass is the map object the world's game constructs for a structure
// kind (R2-ENGINE-512); the first game has none.
func (w *World) BuiltClass(kind uint16) VisitClass { return w.game.buildings.class(kind) }

func (w *World) visitClass(kind uint16) VisitClass {
	class := w.game.buildings.class(kind)
	if !w.visits && !(class == VisitInn && len(w.innMap.Sites) > 0) {
		return VisitNone
	}
	return class
}

// shopReach is how far from its cell, less one on each axis, a unit's
// nearby building may stand (SHOP-202).
const shopReach = 2

// AtShop reports whether a Shop trades with the unit id: the first building
// near its cell is a Shop (SHOP-202, SHOP-213).
func (w *World) AtShop(id EntityID) bool {
	i := indexOfEntity(w.entities, id)
	if i < 0 {
		return false
	}
	at := cellOf(&w.entities[i])
	at.x--
	at.y--
	for _, s := range w.structures {
		if at.chebyshevTo(cell{s.Col, s.Row}) <= shopReach {
			return w.game.buildings.class(s.Kind) == VisitShop
		}
	}
	return false
}

func (w *World) StructureUsable(s Structure) bool {
	if w.game.buildings.class(s.Kind) != VisitNone {
		return w.visitClass(s.Kind) != VisitNone
	}
	return w.takesUse(s)
}

// takesUse is Usable in this World's game: the second game admits every
// Pointer, also one without an action (R2-ENGINE-5135). The first game's
// Buildings table ends at kind 66 and holds no Pointer (DAT-BLD-005).
func (w *World) takesUse(s Structure) bool {
	return s.Usable() || w.game.everyPointerUsable && PointerKind(s.Kind) && s.Width != 0 && s.Height != 0
}

// holdsUse reports a structure a unit may be on its way to. The byte form does
// not say whether units visit buildings, so it takes a Shop and an Inn too; where
// they do not, the unit's next step ends the use.
func (w *World) holdsUse(s Structure) bool {
	return w.takesUse(s) || w.game.buildings.class(s.Kind) != VisitNone
}

func (w *World) enterBuilding(i int, s Structure, class VisitClass) {
	if !w.takeOffMap(i) {
		return
	}
	v := BuildingVisit{Entity: w.entities[i].ID, Structure: s.ID, Class: class, Town: w.game.buildings.of(s.Kind).town}
	switch class {
	case VisitInn:
		w.inn.InnGuests = append(w.inn.InnGuests, v)
	case VisitShop:
		owner := uint32(w.entities[i].Owner)
		w.editShop(s.ID, func(shop *ShopStock) {
			if w.game.keepsEmptyShopPlaces && !w.shopGuest(*shop, owner) {
				shop.enter(owner)
			}
			shop.Town, shop.Guests = v.Town, append(slices.Clone(shop.Guests), v.Entity)
		})
	}
	if o := w.castObservation; o != nil {
		o.visits = append(o.visits, v)
	}
}

func (w *World) visitingBuilding(id EntityID) bool {
	return w.inShop(id) || slices.ContainsFunc(w.inn.InnGuests, func(v BuildingVisit) bool { return v.Entity == id })
}

func (w *World) leaveBuilding(i int) {
	e := w.entities[i]
	w.inn.InnGuests = slices.DeleteFunc(w.inn.InnGuests, func(v BuildingVisit) bool { return v.Entity == e.ID })
	w.leaveShops(e.ID)
	search := placeSearch{}
	if w.visits {
		search = w.game.sessionLeave
	}
	if !e.OffMap || w.returnBy(i, search) {
		return
	}
	if x, y, ok := nearestFreeCell(e.X, e.Y)(w, i); ok {
		w.placeAt(i, x, y)
	}
}
