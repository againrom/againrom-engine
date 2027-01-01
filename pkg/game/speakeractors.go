package game

import (
	"cmp"
	"image"
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// WHICH LIVE ACTOR A DIALOGUE IS ABOUT.
//
// `DLG-SPEAKER-022` splits the dialogue's speaker into two arms: the original
// searches the client actor list for one matching the section, and only when
// that search finds nothing does it synthesise a drawable whose twelve
// equipment slots are cleared and never written. This file is the first arm.
// The second is the record's own bare figure (speakers.go).
//
// `DLG-SPEAKER-023` reads the search: it walks the actor list, filters by
// runtime class, and combines ONE TERM PER TOKEN the section's `Flags`
// states, over seventeen tokens, plus the record's `Face` and `Picture`
// comparisons and a state gate; the FIRST survivor is returned. The token
// set is carried on the record (pkg/data/npcface.go) and the terms are
// evaluated here, because every one of them reads a live actor and pkg/data
// holds none.

// speakerActor is one candidate: a person the current mission holds, and the
// things the predicate compares against.
//
// IT IS IDENTITY AND NOT APPEARANCE. What the candidate is WEARING is
// deliberately absent: `DLG-SPEAKER-022` states that a live speaker's slots
// change by re-send and that its figure follows, so the worn set is read
// from the world when the picture is asked for and never cached here.
type speakerActor struct {
	id         sim.EntityID
	me         bool
	hero       bool
	tavernType uint8

	// fig is the figure directory and sheet this person draws with, the same
	// pair entityFigures resolves for the doll — so a speaker's dialogue
	// picture and his world picture are one figure by construction.
	fig figureID

	// face is the face number the person's drawable carries, the value
	// `DLG-SPEAKER-023`'s `Face` term compares the record's `Face` against
	// (`actor+0x24`, `REG-NPC-088`). It is fig.Face: the row's column for a
	// person whose spawner writes no face byte, the low seven bits of the byte
	// it writes otherwise. Mission 40's `npc25` states `Face = 1`.
	face int32

	// typeID is the row's own `TypeID` column, the right-hand side of the
	// `Picture` term (`actor+0x20`, `REG-NPC-088`). It is the DRAWN class id of
	// a zero-mode person — 3, 14, 24 on the four shipped archetype rows — and
	// not the hero-range id a Hero-mode placement's constructor writes there
	// (`ALM-CLS-054`).
	typeID int32

	// npc is the campaign npc record this person joined as, 0 for none.
	npc int32

	// word is the NPC word of a person placed by server id, or the number of a
	// placed creature's Units row; 0 for any other.
	word uint16

	// creature answers its number alone and shows the info window's picture,
	// cut by window (the zero rectangle is the pane's own).
	creature bool
	window   image.Rectangle
}

// creatureSpeakers are the placed creatures of m that carry a number, by
// placement index: the second game's lookup meets every unit, creature or
// person (R2-ENGINE-5254), and a creature's number is its Units row's
// (R2-ENGINE-5258).
func creatureSpeakers(m *alm.Map, t *mapload.Table) map[int]speakerActor {
	out := map[int]speakerActor{}
	if m == nil || t == nil || !t.ActorKindWords || t.Units == nil {
		return out
	}
	files := tableFiles(t)
	for i, u := range m.Units {
		r := mapload.Resolve(u, t)
		if r.Arm != mapload.ArmUnits || !r.Found() {
			continue
		}
		params := t.Units.EntryParams(r.Index)
		id, ok := data.UnitServerID(params)
		def, err := data.NewUnitDef(t.Units.EntryName(r.Index), params)
		if !ok || id <= 0 || err != nil {
			continue
		}
		a := speakerActor{id: sim.EntityID(i), word: uint16(id), typeID: def.TypeID, creature: true}
		a.window, _ = unitPortraitWindow(files, def.TypeID)
		out[i] = a
	}
	return out
}

// entitySpeakers is every placed person of m, in ascending entity id: the
// candidate list the predicate walks.
//
// IT IS entityFigures' OWN WALK over the same placements and the same table
// (figures.go), and it is a second walk rather than a widening of that one for
// that function's own stated reason: a placement resolves down one of two
// bands, and a creature contributes no figure and no candidate. The row's
// `TypeID` column, which this list needs, reaches no figure, so folding it into
// figureID would widen the composed-picture cache key with a value the composer
// never reads.
//
// The list is in the order the map states its placements. Which candidate
// answers is resolve's: a world's cast takes the original's order
// (speakerBefore), a cast without a world the list's.
//
// It is TOTAL and reports nothing: a row this build cannot parse contributes no
// candidate, exactly as it contributes no figure.
func entitySpeakers(m *alm.Map, t *mapload.Table) []speakerActor {
	if m == nil || t == nil || t.Humans == nil {
		return nil
	}
	out := make([]speakerActor, 0, len(m.Units))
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
		a := speakerActor{
			id: sim.EntityID(i), hero: r.BuiltAsHero(u, t),
			fig:  figureID{Dir: dir, Face: face},
			face: int32(face), typeID: d.TypeID,
		}
		if r.Arm == mapload.ArmServerID {
			a.word = mapload.PersonNPCWord(int32(u.ServerID))
		}
		if identity, companion := mapload.RegistryNPC(u, t); companion {
			a.hero = true
			if r.Arm != mapload.ArmNPC {
				a.npc = int32(identity)
			}
		}
		out = append(out, a)
	}
	return out
}

// placedEntity is one placement of the mission's map and the entity it became.
// index is -1 for a roster person whose placement the load did not keep.
type placedEntity struct {
	index  int
	id     sim.EntityID
	typeID int32
}

// placedEntities pairs the placements of m with their entities, in ascending
// entity id.
//
// A FRESH MAP MINTS PLACEMENT i AS ENTITY i, so the index is the pairing. A SAV
// LOAD KEEPS THE SAVED IDS BUT WITHDRAWS THE PLACEMENTS OF ACTORS THAT ARE GONE
// (retainSavedActorPlacements): after one withdrawal every later index names
// the next entity, and the highest ids name no placement at all. With a saved
// document an entity pairs with the placement at its own index only while that
// placement carries the entity's MapUnitID, and otherwise with the one
// placement that carries it; a MapUnitID the map holds twice pairs nothing, as
// in savedActorFigures. A roster person left unpaired is still a live person
// and keeps its native drawing class.
func placedEntities(m *alm.Map, entities []sim.Entity, roster map[sim.EntityID]mapload.PartyMember,
	state *SnapshotSAVDocument) []placedEntity {
	if m == nil {
		return nil
	}
	out := make([]placedEntity, 0, len(m.Units))
	if state == nil {
		for i := range m.Units {
			out = append(out, placedEntity{index: i, id: sim.EntityID(i)})
		}
		return out
	}
	byMapID := placementByNumber(m.Units)
	paired := make(map[sim.EntityID]bool, len(entities))
	types := make(map[sim.EntityID]int32, len(entities))
	for _, e := range entities {
		types[e.ID] = e.TypeID
		if e.MapUnitID == 0 {
			continue
		}
		i, found := byMapID[e.MapUnitID]
		if int(e.ID) < len(m.Units) && m.Units[e.ID].UnitID == e.MapUnitID {
			i, found = int(e.ID), true
		}
		if !found || i < 0 {
			continue
		}
		out = append(out, placedEntity{index: i, id: e.ID, typeID: e.TypeID})
		paired[e.ID] = true
	}
	for id := range roster {
		if !paired[id] {
			out = append(out, placedEntity{index: -1, id: id, typeID: types[id]})
		}
	}
	slices.SortFunc(out, func(a, b placedEntity) int { return cmp.Compare(a.id, b.id) })
	return out
}

// placementByNumber is the place in units of each unit number, -1 for a number
// several placements hold. Number 0 names none.
func placementByNumber(units []alm.Unit) map[uint16]int {
	out := make(map[uint16]int, len(units))
	for i, u := range units {
		if u.UnitID == 0 {
			continue
		}
		if _, found := out[u.UnitID]; found {
			out[u.UnitID] = -1
		} else {
			out[u.UnitID] = i
		}
	}
	return out
}

// missionSpeakers is the complete live client-actor population available to a
// mission dialogue. Map placements retain their ascending entity-id order;
// party actors follow in start order, paired with the ids the start minted for
// them. The latter are essential after a companion crosses a mission boundary:
// Brian in mission 70, for example, is no longer a placement in that map but is
// still a live actor and must not fall through to the bare synthetic arm.
func missionSpeakers(m *alm.Map, t *mapload.Table, roster map[sim.EntityID]mapload.PartyMember,
	party []mapload.PartyMember, ids []sim.EntityID, placed []placedEntity) []speakerActor {
	persons := entitySpeakers(m, t)
	byIndex := make(map[int]speakerActor, len(persons))
	for _, a := range persons {
		byIndex[int(a.id)] = a
	}
	creatures := creatureSpeakers(m, t)
	out := make([]speakerActor, 0, len(placed)+len(party))
	for _, pe := range placed {
		if a, ok := creatures[pe.index]; ok {
			a.id = pe.id
			out = append(out, a)
			continue
		}
		if p, ok := roster[pe.id]; ok {
			hero := pe.index < 0 && data.FigureIsHero(pe.typeID)
			if m != nil && pe.index >= 0 && pe.index < len(m.Units) {
				u := m.Units[pe.index]
				hero = t != nil && (u.Flags&1 != 0 && t.NPC.Hero(int32(u.ClassSubID)) || mapload.Resolve(u, t).HeroName)
			}
			dir, face := memberFigure(p)
			// A scenario-placed human's drawn class is his row's own TypeID
			// (UNIT-APPEAR-030). The roster template's class is not: the
			// equipment law rewrites it to a body class when the mission opens
			// and a SAV load replaces it with the class the entity was placed
			// with, so a horse read from it followed the SAVE and the LOAD. A
			// Hero-mode placement, built in the player-character class range
			// (ALM-CLS-054), and a person no placement pairs keep the
			// template's class.
			class := p.Class
			npc, word := int32(p.CompanionID()), uint16(0)
			if placement, paired := byIndex[pe.index]; paired {
				word = placement.word
				if !hero {
					class = placement.typeID
				}
				// A placement of the row a companion is built from is that
				// companion standing in the map.
				if placement.npc != 0 {
					npc, hero = placement.npc, true
				}
			}
			out = append(out, speakerActor{
				id: pe.id, hero: hero, npc: npc, word: word, tavernType: p.TavernType(),
				fig: figureID{Dir: dir, Face: face}, face: int32(face), typeID: class,
			})
			continue
		}
		if a, ok := byIndex[pe.index]; ok {
			a.id = pe.id
			out = append(out, a)
		}
	}
	n := len(party)
	if len(ids) < n {
		n = len(ids)
	}
	for i := 0; i < n; i++ {
		out = append(out, partyActor(ids[i], party[i]))
	}
	return out
}

// playerCharacter is the one hero predicate: a full player character, not a
// hired unit. PlayerCharacter separates a character from a mercenary and
// MercenaryType is the hire's own type; the two fields are written by
// different constructors, so both are tested.
func playerCharacter(p mapload.PartyMember) bool {
	return p.PlayerCharacter && !p.Membership().Is(mapload.TavernMember)
}

// partyActor is the speaker candidate a party member is.
func partyActor(id sim.EntityID, p mapload.PartyMember) speakerActor {
	dir, face := memberFigure(p)
	return speakerActor{
		id: id, me: primaryPlayerHero(p), hero: playerCharacter(p), npc: int32(p.CompanionID()), tavernType: p.TavernType(),
		fig: figureID{Dir: dir, Face: face}, face: int32(face), typeID: p.Class,
	}
}

// playerDirection is the figure directory of the player's own character, the
// party member the start marked, or no answer for a party without one.
func playerDirection(party []mapload.PartyMember) (data.FigureDir, bool) {
	if i, ok := startingHeroIndex(party); ok {
		dir, _ := memberFigure(party[i])
		return dir, true
	}
	return "", false
}

// speakerWorld is a live world's answer to the cast: the candidates it holds
// (placements and party actors), whether each is alive and what each wears.
//
// hero is the mission's hero record. When it is absent from the party its kind
// stands for the player in the `MySex` and `MyClass` terms, so a guest mission
// speaks for the hero the player chose.
type speakerWorld struct {
	actors []speakerActor
	alive  func(sim.EntityID) bool
	worn   func(sim.EntityID) data.Equipment
	layers func(sim.EntityID) []figureLayer
	hero   missionHero
	// key is the runtime id the live-actor map holds a unit under; nil takes
	// the entity id.
	key func(sim.EntityID) uint32
	// place is where a unit stands in the order the units entered the map.
	place map[sim.EntityID]int
	// named reports a unit the trigger of the open message names; nil names
	// none.
	named func(sim.EntityID) bool
	// drawn is the figure a unit is drawn in now, given its own.
	drawn func(sim.EntityID, figureID) figureID
	// units are the units of the map a mod's record can be bound to.
	units *speakerUnits
	// picture is the info window's picture of a creature.
	picture func(sim.EntityID) *image.RGBA
}

func (c speakerCast) layersOf(id sim.EntityID) []figureLayer {
	if c.layers == nil {
		return nil
	}
	return c.layers(id)
}

// newSpeakerCast is the one constructor of a cast. The player's direction is
// the party's marked hero. Without a world the candidates are the party
// members in party order, all alive, each id its index; with a world they are
// the world's.
func newSpeakerCast(party []mapload.PartyMember, w *speakerWorld) speakerCast {
	c := speakerCast{}
	c.playerDir, c.hasPlayer = playerDirection(party)
	if w != nil {
		c.mapOrder = true
		c.actors, c.alive, c.key, c.place, c.worn, c.drawn, c.units, c.picture = w.actors, w.alive, w.key, w.place, w.worn, w.drawn, w.units, w.picture
		c.named, c.layers = w.named, w.layers
		if w.hero.Absent {
			c.playerDir, c.hasPlayer = w.hero.Dir, true
			// The party leaves the player's character out, so no live actor is
			// the main hero role: it is synthesised from the chosen kind.
			c.hero = w.hero
			c.actors = append([]speakerActor(nil), w.actors...)
			for i := range c.actors {
				c.actors[i].me = false
			}
		}
		return c
	}
	c.alive = func(sim.EntityID) bool { return true }
	for i, p := range party {
		c.actors = append(c.actors, partyActor(sim.EntityID(i), p))
	}
	return c
}

// speakerCast is the live half of speaker resolution: the candidates, the two
// world questions the predicate and the composition ask of each, and the
// player's own figure for the two terms that compare against it.
//
// A ZERO CAST RESOLVES NOTHING, which is the town screen's own state outside
// the tavern: it holds a party and no world, so a shop or school speaker takes
// the original's bare synthesised arm. The tavern's cast is its stock units
// (tavernSpeakerCast).
type speakerCast struct {
	actors []speakerActor

	// alive is the state gate: a candidate at corpse stage 0 or 1 still
	// answers and one past it is skipped (DLG-PARTY-087).
	alive func(sim.EntityID) bool

	// mapOrder marks a world's cast: the candidates are met in the order of
	// the original's live-actor map (DLG-ORDER-085, speakerBefore). key and
	// named are speakerWorld's.
	mapOrder bool
	key      func(sim.EntityID) uint32
	place    map[sim.EntityID]int
	named    func(sim.EntityID) bool

	// worn is what the world says a candidate is wearing right now.
	worn func(sim.EntityID) data.Equipment
	// layers is what it wears in added places; nil is nothing.
	layers func(sim.EntityID) []figureLayer

	// drawn is speakerWorld's; nil draws every unit in its own figure. It
	// answers the picture alone: the search compares a unit's own figure.
	drawn func(sim.EntityID, figureID) figureID

	// playerDir is the player's own figure directory, the right-hand side of
	// the `MySex` and `MyClass` terms — `[this+0x3f54]+0x18c` bits 2 and 1 in
	// `DLG-SPEAKER-023`, which are the two axes a figure directory IS
	// (`HERO-DOLL-078`). hasPlayer is false for a driver with no party
	// subject, and both terms then reject rather than guess.
	playerDir data.FigureDir
	hasPlayer bool

	// hero is the mission's hero record. When it is absent from the party,
	// playerDir is its kind and the main hero role is that kind's starting
	// hero, whoever stands on the map.
	hero missionHero

	// units are the units of the map a mod's record can be bound to; nil
	// where no map is open.
	units *speakerUnits

	// picture is speakerWorld's.
	picture func(sim.EntityID) *image.RGBA
}

// drawnAs is the figure unit id is drawn in, given its own.
func (c speakerCast) drawnAs(id sim.EntityID, own figureID) figureID {
	if c.drawn == nil {
		return own
	}
	return c.drawn(id, own)
}

// actor is the candidate with entity id, false when the cast holds none.
func (c speakerCast) actor(id sim.EntityID) (speakerActor, bool) {
	for _, a := range c.actors {
		if a.id == id {
			return a, true
		}
	}
	return speakerActor{}, false
}

// resolve is the first candidate the record's own predicate admits that passes
// the state gate, or no speaker at all.
//
// NO LIVENESS TEST IS NO WORLD. A cast that cannot say whether a candidate is
// alive is not holding a world, and it resolves nobody rather than admitting a
// candidate it cannot gate.
//
// Without a matching hire, mod maps use the first person in placement
// order before the party for a mercenary record (DIV-7586).
func (c speakerCast) resolve(rec data.NPCFace) (speakerActor, bool) {
	if c.alive == nil {
		return speakerActor{}, false
	}
	var first speakerActor
	found, ordered := false, c.mapOrder && !mercenaryRecord(rec)
	for _, a := range c.actors {
		if !a.creature && c.alive(a.id) && c.matches(rec, a) && (!found || ordered && c.meets(a.id, first.id)) {
			first, found = a, true
		}
	}
	return first, found
}

// meets reports whether unit a answers a line before unit b when both pass
// its record: a unit the message's own trigger names comes first (DIV-7587),
// then the original's order.
func (c speakerCast) meets(a, b sim.EntityID) bool {
	if c.named != nil {
		if na, nb := c.named(a), c.named(b); na != nb {
			return na
		}
	}
	return c.before(a, b)
}

// mercenaryRecord is the record of a mercenary kind: it states `Platoon` and no term
// of a person. The original compares its number with a hire's type
// (TAVERN-066).
func mercenaryRecord(rec data.NPCFace) bool {
	return rec.Tokens == data.NPCTokens(data.NPCTokenPlatoon)
}

// before reports whether the original's lookup meets unit a before unit b, each
// under its runtime id (MOVE-ID-016). In one bucket the one that entered the map
// later is first, where both are on it.
func (c speakerCast) before(a, b sim.EntityID) bool {
	ka, kb := uint32(a), uint32(b)
	if c.key != nil {
		ka, kb = c.key(a), c.key(b)
	}
	if pa, pb := c.place[a], c.place[b]; pa != 0 && pb != 0 && ka/16%17 == kb/16%17 {
		return pa > pb
	}
	return speakerBefore(ka, kb)
}

// speakerBefore reports whether the original's lookup meets key a before b:
// by bucket key/16 mod 17, the newest first in a bucket, where the higher key
// is taken as the newer (DLG-ORDER-085, R2-ENGINE-5254).
func speakerBefore(a, b uint32) bool {
	ba, bb := a/16%17, b/16%17
	return ba < bb || ba == bb && a > b
}

func (c speakerCast) compare(a, b sim.EntityID) int {
	switch {
	case c.before(a, b):
		return -1
	case c.before(b, a):
		return 1
	}
	return 0
}

func (mw *mapWorld) unitWalk() speakerCast {
	return speakerCast{key: mw.speakerKey, place: mw.entryPlaces()}
}

// walkSelection gives both voice readers the same bucket and entry order
// as walkOrders (UNIT-1011, VIDEO-068). A reply can borrow the selection
// itself, so sorting must leave the caller's slice intact.
func (mw *mapWorld) walkSelection(ids []uint32) []uint32 {
	if len(ids) < 2 {
		return ids
	}
	walk := mw.unitWalk()
	ordered := slices.Clone(ids)
	slices.SortStableFunc(ordered, func(a, b uint32) int {
		return walk.compare(sim.EntityID(a), sim.EntityID(b))
	})
	return ordered
}

// walkOrders puts the units of each player order in cmds in the order the
// original lists them, its walk of the unit map: the first one leads the order
// and those past the list's end stay (AI-1828, R2-ENGINE-3815).
func (mw *mapWorld) walkOrders(cmds []sim.Command) {
	var walk speakerCast
	for first, end := 0, 0; first < len(cmds); first = end {
		c := cmds[first]
		for end = first + 1; end < len(cmds) && sim.SameOrder(c, cmds[end]); end++ {
		}
		if end-first < 2 {
			continue
		}
		if walk.key == nil {
			walk = mw.unitWalk()
		}
		slices.SortStableFunc(cmds[first:end], func(a, b sim.Command) int {
			return walk.compare(a.Entity, b.Entity)
		})
	}
}

// entryPlaces is each unit's place, from 1, in the World's list, which a unit
// joins at its tail as it enters the map and a LOAD builds from the file.
func (mw *mapWorld) entryPlaces() map[sim.EntityID]int {
	at := make(map[sim.EntityID]int)
	if mw.world == nil {
		return at
	}
	for i, id := range mw.world.ActorTraversal() {
		at[id] = i + 1
	}
	return at
}

// speakerKey is unit id's runtime id, or the entity id of a unit that has
// none.
func (mw *mapWorld) speakerKey(id sim.EntityID) uint32 {
	if e, ok := mw.world.Entity(id); ok && e.SourceBinding.RuntimeID != 0 {
		return e.SourceBinding.RuntimeID
	}
	return uint32(id)
}

// resolveNPC tries the first living hire of the requested type in map order
// for a mission's mercenary record (TAVERN-066). Without one it keeps the
// map's choice (DIV-7586).
//
// A companion who joined as npc takes precedence over other people who
// pass the same terms, so npc23 shows Danath or Naira (DIV-3150).
//
// A record found by its number is the first actor with that NPC word, dead or
// alive, and nobody else, in the same order (R2-ENGINE-5254).
func (c speakerCast) resolveNPC(npc int32, rec data.NPCFace) (speakerActor, bool) {
	if c.alive == nil || rec.ByNumber && npc == 0 {
		return speakerActor{}, false
	}
	byHire := c.mapOrder && npc > 0 && !mapload.OwnHire(int(npc)) && mercenaryRecord(rec) && rec.Kind != data.NPCModPicture
	if rec.ByNumber || byHire {
		var first speakerActor
		found := false
		for _, a := range c.actors {
			match := int32(a.word) == npc
			if !rec.ByNumber {
				match = int32(a.tavernType) == npc && c.alive(a.id)
			}
			if match && (!found || c.before(a.id, first.id)) {
				first, found = a, true
			}
		}
		if found || rec.ByNumber || crewRecord(rec) {
			return first, found
		}
	}
	if npc != 0 {
		for _, a := range c.actors {
			if a.npc == npc && c.alive(a.id) && c.matches(rec, a) {
				return a, true
			}
		}
	}
	return c.resolve(rec)
}

// matches is `DLG-SPEAKER-023`'s conjunction over one candidate: one term per
// token the record states, and nothing at all for a token it does not. A record
// stating no token narrows nothing and the first live candidate answers it.
//
// `Human` is satisfied by every candidate that is not a hero: each is either a
// placement resolved down the humans band or a party member minted from one. `Hero` is the
// registry's exact Hero-mode bit for a placement and the persistent-player mode
// for a party member. This distinction is load-bearing in mission 70: npc23's
// Hero token must skip ordinary female fighters before it reaches Naira.
//
// `Me` is the party member explicitly marked StartingHero. It is identity and
// not party order: a joined companion is still a live candidate, but never the
// player's own character merely because another transition moved it in the
// slice.
//
// `Platoon` compares the record's id with a mercenary type (TAVERN-066): no
// person answers a siege engine's record. On other records it narrows nothing.
func (c speakerCast) matches(rec data.NPCFace, a speakerActor) bool {
	if rec.Kind == data.NPCModPicture || crewRecord(rec) {
		return false // the record is its picture
	}
	t := rec.Tokens
	if t.Has(data.NPCTokenHero) && !a.hero {
		return false
	}
	if t.Has(data.NPCTokenNotHero) && a.hero {
		return false
	}
	if t.Has(data.NPCTokenNotHuman) {
		return false
	}
	// A hero's class setter stores 9, a human class 0x18, so the Human bit
	// 0x10 is never set on a hero (TAVERN-TALKSTATS-017).
	if t.Has(data.NPCTokenHuman) && a.hero {
		return false
	}
	if t.Has(data.NPCTokenMe) && !a.me {
		return false
	}
	if t.Has(data.NPCTokenNotMe) && a.me {
		return false
	}
	if t.Has(data.NPCTokenMage) && !a.fig.Dir.Mage() {
		return false
	}
	if t.Has(data.NPCTokenNotMage) && a.fig.Dir.Mage() {
		return false
	}
	if t.Has(data.NPCTokenFemale) && !a.fig.Dir.Female() {
		return false
	}
	if t.Has(data.NPCTokenNotFemale) && a.fig.Dir.Female() {
		return false
	}
	if t.Has(data.NPCTokenMySex) || t.Has(data.NPCTokenNotMySex) {
		if !c.hasPlayer {
			return false
		}
		if same := a.fig.Dir.Female() == c.playerDir.Female(); same != t.Has(data.NPCTokenMySex) {
			return false
		}
	}
	if t.Has(data.NPCTokenMyClass) || t.Has(data.NPCTokenNotMyClass) {
		if !c.hasPlayer {
			return false
		}
		if same := a.fig.Dir.Mage() == c.playerDir.Mage(); same != t.Has(data.NPCTokenMyClass) {
			return false
		}
	}
	if t.Has(data.NPCTokenFace) && int32(rec.Face) != a.face {
		return false
	}
	if t.Has(data.NPCTokenPicture) && (!rec.HasClass || rec.Class != a.typeID) {
		return false
	}
	return true
}
