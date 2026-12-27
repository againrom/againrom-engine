package game

import (
	"crypto/sha256"
	"fmt"
	"image"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// Which figure each PLACED HUMAN composes its doll from: the directory and the
// face (`HERO-APPEAR-041`, `HERO-DOLL-078`), resolved once when a map opens.
//
// IT IS entityTiers' OWN SHAPE FOR THE OTHER BAND, and the two are deliberately
// separate walks over the same placements. A placement resolves down one of two
// bands — the units collection or the humans one — and each band's picture is
// decided by different columns of a different record. tiers.go answers the
// creature band's tier; this answers the human band's figure. One walk carrying
// both would have to branch on the arm twice and would hold two kinds of nothing
// in one map.
//
// LIKE THE TIER, IT IS PRESENTATION AND IT LIVES BESIDE THE WORLD. No field of
// a world or of an entity carries a figure directory, so none of this enters a
// byte form or a digest, and pkg/sim is untouched.

// figureID is one composing actor's own figure: which of the four shipped
// directories its sheets live under, and which face inside it.
//
// IT IS COMPARABLE AND THAT IS LOAD-BEARING: it is half of the key the composed
// picture is cached under, the other half being the equipment.
type figureID struct {
	Dir   data.FigureDir
	Face  int
	Horse bool
	Hero  bool
}

// entityFigures is the figure every HUMAN placement of m resolves to, keyed by
// the entity id the world builder mints for it.
//
// THE KEY IS THE MINTED ID, on entityTiers' own ground: the i-th unit record
// takes id i, counting from zero, and both this lookup and the world beside it
// are built from the same decoded map in the same call.
//
// ONLY THE HUMAN BAND CONTRIBUTES. A placement that resolved down the units
// collection is a creature: it has no figure at all, it has a flat portrait, and
// it is ABSENT here rather than present with a zero — absent being the answer,
// exactly as tiers.go says of a creature with no tier.
//
// It is TOTAL and reports nothing, and it is a pure function of the map and the
// table — tiers.go's own two properties, for its own two reasons.
func entityFigures(m *alm.Map, t *mapload.Table) map[sim.EntityID]figureID {
	if m == nil || t == nil || t.Humans == nil {
		return nil
	}
	out := make(map[sim.EntityID]figureID, len(m.Units))
	for i, u := range m.Units {
		r := mapload.Resolve(u, t)
		if r.Arm == mapload.ArmUnits || !r.Found() {
			continue
		}
		d, err := data.NewHumanDef(t.Humans.EntryName(r.Index), t.Humans.EntryParams(r.Index))
		if err != nil {
			continue
		}
		dir, face, _ := mapload.PlacedFigure(u, t)
		out[sim.EntityID(i)] = figureID{Dir: dir, Face: face, Horse: data.FigureHasHorse(d.TypeID),
			Hero: r.BuiltAsHero(u, t)}
	}
	return out
}

func savedActorFigures(m *alm.Map, t *mapload.Table, entities []sim.Entity, state *SnapshotSAVDocument) map[sim.EntityID]figureID {
	placed := entityFigures(m, t)
	if state == nil || len(placed) == 0 {
		return placed
	}
	byMapID := make(map[uint16]int, len(m.Units))
	for i, unit := range m.Units {
		if unit.UnitID == 0 {
			continue
		}
		if _, found := byMapID[unit.UnitID]; found {
			byMapID[unit.UnitID] = -1
		} else {
			byMapID[unit.UnitID] = i
		}
	}
	figures := make(map[sim.EntityID]figureID, len(placed))
	for _, entity := range entities {
		if !entity.Humanoid || entity.MapUnitID == 0 {
			continue
		}
		i, found := byMapID[entity.MapUnitID]
		if !found || i < 0 {
			continue
		}
		if figure, found := placed[sim.EntityID(i)]; found {
			figures[entity.ID] = figure
		}
	}
	return figures
}

// partyFigures adds party portrait identities to the map-placement identities.
// Human hires have read-only composed portraits; their world sprites and
// inventory eligibility are controlled separately.
func partyFigures(out map[sim.EntityID]figureID, party []mapload.PartyMember, ids []sim.EntityID) map[sim.EntityID]figureID {
	n := len(party)
	if len(ids) < n {
		n = len(ids)
	}
	if n == 0 {
		return out
	}
	if out == nil {
		out = make(map[sim.EntityID]figureID, n)
	}
	for i := 0; i < n; i++ {
		if !data.ComposesFigure(party[i].Class) {
			continue
		}
		out[ids[i]] = memberFigureID(party[i])
	}
	return out
}

// rosterFigureID is a placed person's figure. Its roster template supplies the
// directory and face. The hero background and the horse follow the live actor's
// own type id (UNIT-APPEAR-030, HERO-DOLL-078): the loader marks every template
// a PlayerCharacter, and the class a template carries is not the actor's drawn
// class, because the equipment law rewrites it to a body class when the mission
// opens and a SAV load replaces it with the class the entity was placed with.
func rosterFigureID(m mapload.PartyMember, w *sim.World, id sim.EntityID) figureID {
	dir, face := memberFigure(m)
	fig := figureID{Dir: dir, Face: face}
	if w != nil {
		if e, ok := w.Entity(id); ok {
			fig.Hero = data.FigureIsHero(e.TypeID)
			fig.Horse = data.FigureHasHorse(e.TypeID)
		}
	}
	return fig
}

// figureCacheKey is what a composed figure is cached under: whose figure it is
// and what that actor is wearing.
//
// THE EQUIPMENT IS IN THE KEY BECAUSE THE PICTURE IS A FUNCTION OF IT. A doll is
// a base sheet with one layer per occupied slot painted over it, so two actors
// of one figure wearing different things are two pictures — and one actor whose
// worn set changes mid-mission is a third. data.Equipment is a plain comparable
// array, which is what lets it be half a map key rather than a revision counter
// somebody has to remember to bump.
type figureCacheKey struct {
	fig figureID
	eq  data.Equipment
	// layers are the items of added places, each its slot and picture code.
	layers string
}

func figureKey(fig figureID, eq data.Equipment, layers []figureLayer) figureCacheKey {
	key := figureCacheKey{fig: fig, eq: eq}
	for _, l := range layers {
		key.layers += fmt.Sprintf("%d:%x ", l.Slot, uint32(l.Code))
	}
	return key
}

// LiveDollEvidence is the no-window measurement of the actual unit-figure
// compositor. Full is the live worn set; Bare, Weapon and Shield are controlled
// recompositions of the same actor figure and installed archive. A digest
// difference proves that the corresponding live layer changed compositor
// output without committing or exporting game pixels.
type LiveDollEvidence struct {
	Equipment                  [sim.EquipSlots]uint16
	Full, Bare, Weapon, Shield [sha256.Size]byte
	FullDrawn, BareDrawn       bool
	WeaponDrawn, ShieldDrawn   bool
}

func figureDigest(pic *image.RGBA) ([sha256.Size]byte, bool) {
	if pic == nil {
		return [sha256.Size]byte{}, false
	}
	return sha256.Sum256(pic.Pix), true
}

func composeDollEvidence(src entrySource, slots [sim.EquipSlots]uint16, fig figureID) LiveDollEvidence {
	full := equipmentFromSlots(slots)
	var weapon, shield data.Equipment
	if slots[0] != 0 {
		weapon.SetCode(1, data.ItemCode(slots[0]))
	}
	if slots[1] != 0 {
		shield.SetCode(2, data.ItemCode(slots[1]))
	}
	out := LiveDollEvidence{Equipment: slots}
	fullPic, _ := composeUnitFigure(src, full, fig)
	barePic, _ := composeUnitFigure(src, data.Equipment{}, fig)
	weaponPic, _ := composeUnitFigure(src, weapon, fig)
	shieldPic, _ := composeUnitFigure(src, shield, fig)
	out.Full, out.FullDrawn = figureDigest(fullPic)
	out.Bare, out.BareDrawn = figureDigest(barePic)
	out.Weapon, out.WeaponDrawn = figureDigest(weaponPic)
	out.Shield, out.ShieldDrawn = figureDigest(shieldPic)
	return out
}

func composeUnitFigure(src entrySource, eq data.Equipment, fig figureID, layers ...figureLayer) (*image.RGBA, *ui.SlotMask) {
	subject, _ := composeFigure(src, figureOptions{Equipment: eq, Layers: layers, Fig: fig, Background: true})
	return subject.Figure, subject.SlotMask
}

// unitFigure is the composed doll for one entity, or nil for one this build
// cannot compose a figure for — resolved through the cache the caller holds.
//
// A CACHED MISS IS A CACHED ANSWER, classPortrait's own convention: an actor
// whose base sheet the install does not carry costs one read per (figure,
// equipment) pair rather than one per frame.
func (mw *mapWorld) unitFigure(id sim.EntityID) *image.RGBA {
	fig, ok := mw.figures[id]
	if !ok {
		return nil
	}
	fig = mw.drawnFigure(id, fig)
	layers := mw.wornLayers(id)
	key := figureKey(fig, mw.equipmentOf(id), layers)
	if pic, tried := mw.figurePics[key]; tried {
		return pic
	}
	pic, mask := composeUnitFigure(mw.archive(), key.eq, fig, layers...)
	if mw.figurePics == nil {
		mw.figurePics = make(map[figureCacheKey]*image.RGBA)
	}
	mw.figurePics[key] = pic
	// THE MASK IS CACHED UNDER THE SAME KEY THE PICTURE IS (1005 contract,
	// item 1) — a sibling map rather than a struct value, so unitFigure's own
	// callers (portrait.go's classPortrait, among others) keep reading a bare
	// *image.RGBA and never learn this story added a second cache. Round 1
	// wires no consumer to unitFigureMask: only the party's own doll subject
	// (composeInventorySubject) is interactive this round, and this map exists
	// so a later round asking "which slot did THIS unit's doll pixel belong
	// to" is a cache lookup, not a second compositor pass.
	if mw.figureMasks == nil {
		mw.figureMasks = make(map[figureCacheKey]*ui.SlotMask)
	}
	mw.figureMasks[key] = mask
	return pic
}

// equipmentOf is one entity's worn set as this package's own record, or the
// zero value for an entity the world no longer holds — currentEquipment's own
// reading (world.go), for an id that is not the inventory subject's.
func (mw *mapWorld) equipmentOf(id sim.EntityID) data.Equipment {
	worn, ok := mw.world.EquippedItems(id)
	if !ok {
		return data.Equipment{}
	}
	eq := mapload.EquipmentOf(worn)
	if mw.mission == nil {
		return eq
	}
	return mapload.WithFaces(eq, worn, mw.mission.table)
}
