package game

import (
	"againrom/pkg/intmath"
	"againrom/pkg/rowtable"
	"againrom/pkg/savedclass"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"

	"againrom/pkg/base"
	"againrom/pkg/data"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/rules"
	"againrom/pkg/secondshop"
	"againrom/pkg/sim"
)

// savedForm is how one game writes one document kind: the records its
// original reads, built from the engine's own document. The producer
// applies it (ExportCurrentSave); a form whose records are the engine's own
// is the identity form.
type savedForm struct {
	// records is the SAV profile whose record programmes and form rows the
	// records take (sav.DocumentInProfile).
	records *sav.Profile
	// holders are the fields the profile's records hold that the engine's
	// records keep elsewhere, each with its source, written in this order
	// before the form rows.
	holders []savedFormHolder
	// keeps is what the profile's records hold that the engine's do not; a
	// town's w is nil.
	keeps func(w *sim.World, doc *sav.DocumentData) (sav.ProfileKeeps, error)
	// tail writes the campaign tail after the state store; nil writes none.
	tail func(s Snapshot) (*sav.SecondTail, error)
	// players is each Player's tables in the profile's records; nil writes
	// none.
	players func(s Snapshot, w *sim.World, doc *sav.DocumentData, table *mapload.Table) (map[archiveIndex]sav.PlayerKeep, error)
	// rows puts in out, the profile's document, what its records cannot hold
	// of w and of s's party; a town's rows come after its records are encoded.
	// nil writes none.
	rows func(s Snapshot, w *sim.World, table *mapload.Table, doc, out *sav.DocumentData)
	// leaf is that the engine's own document travels in the AgainromForm
	// leaf, which a LOAD reads.
	leaf bool
}

// savedForms is a game's saved form of each document kind: missionRecord
// and townRecord.
type savedForms map[campaignRecordKind]savedForm

// firstSavedForms: the first game's original reads the engine's own records.
var firstSavedForms = savedForms{
	missionRecord: {records: sav.FirstGame},
	townRecord:    {records: sav.FirstGame},
}

// secondSavedForms: the second game's original reads its own records, and
// the engine's own document travels beside them. A town
// SAVE has no World (exportable refuses one); its records keep the members'
// orders.
var secondSavedForms = savedForms{
	missionRecord: {records: sav.SecondGame, holders: secondFormHolders, keeps: secondFormKeeps, tail: secondCampaignTail, players: secondPlayerTables, rows: stateMissionRows, leaf: true},
	townRecord:    {records: sav.SecondGame, holders: secondFormHolders, keeps: secondTownKeeps, tail: secondCampaignTail, players: secondPlayerTables, leaf: true},
}

// savedFormRows are the games' saved forms by the name an edition's Save
// field gives.
var savedFormRows = rowtable.New("saved form", "Save",
	rowtable.Row[savedForms]{Name: "rom1", Value: firstSavedForms}, rowtable.Row[savedForms]{Name: "rom2", Value: secondSavedForms})

// editionSavedForms are the saved forms edition e names; a name without a
// row panics. A SAVE's engine document is written in the records the game's
// original reads by the row of the document's kind.
func editionSavedForms(e base.Edition) savedForms { return savedFormRows.Of(e.Save) }

// savedFormKind is the document kind a snapshot writes.
func savedFormKind(s Snapshot) campaignRecordKind {
	if s.Mission == 0 {
		return townRecord
	}
	return missionRecord
}

// write is doc in the form's records, and whether the engine's own document
// travels in the form's leaf: false, and doc, for the identity form.
func (form savedForm) write(f *FrontEnd, s Snapshot, doc sav.DocumentData) (sav.DocumentData, bool, error) {
	if form.records == nil {
		return sav.DocumentData{}, false, fmt.Errorf("no saved form for the document kind")
	}
	var keeps sav.ProfileKeeps
	var w *sim.World
	if form.keeps != nil && len(s.World) != 0 {
		w = new(sim.World)
		if err := w.UnmarshalBinary(s.World); err != nil {
			return sav.DocumentData{}, false, err
		}
	}
	if len(form.holders) != 0 {
		if err := writeSecondTownHolders(&doc, form.holders, s, w, f.Table); err != nil {
			return sav.DocumentData{}, false, err
		}
	}
	if form.keeps != nil && (w != nil || s.Mission == 0) {
		var err error
		if keeps, err = form.keeps(w, &doc); err != nil {
			return sav.DocumentData{}, false, err
		}
	}
	if form.players != nil {
		var err error
		if keeps.Players, err = form.players(s, w, &doc, f.Table); err != nil {
			return sav.DocumentData{}, false, err
		}
	}
	if form.records.DamageFifteens() {
		a, err := readCurrentActions(&doc)
		if err != nil {
			return sav.DocumentData{}, false, err
		}
		keeps.Damage = savedCreatureDamage(&doc, a)
	}
	out, formed, err := sav.DocumentInProfile(doc, form.records, keeps)
	if err != nil {
		return sav.DocumentData{}, false, err
	}
	if formed != form.leaf {
		return sav.DocumentData{}, false, fmt.Errorf("the saved form's records and its engine leaf disagree")
	}
	if form.tail != nil {
		if out.SecondTail, err = form.tail(s); err != nil {
			return sav.DocumentData{}, false, err
		}
	}
	if form.rows != nil && w != nil {
		// The records above are written without what the byte form leaves out.
		w.SetIdleMarks(s.idleMarks)
		w.SetScriptNamesLeftOut(s.scriptNames)
		form.rows(s, w, f.Table, &doc, &out)
	}
	return out, form.leaf, nil
}

// secondShopWord is the +0xc0 each Shop constructor stores; no read path
// changes it in play (R2-ENGINE-2456).
const secondShopWord = 10000000

// secondFormKeeps is what the second game's records hold that a mission's
// World keeps beside the engine's records: the word of each structure of a
// Pointer kind, its action slot, by its Token key, the Inns, the Shops with
// their word, the fog's owner gate for the session matrix's sight, the whole
// relation for its stances, and each actor's command fields by its record's
// key (secondCommands).
func secondFormKeeps(w *sim.World, doc *sav.DocumentData) (sav.ProfileKeeps, error) {
	keeps := sav.ProfileKeeps{
		Sees:           w.RevealsOwner,
		BuildingPlanes: w.BuildingCellPlanes,
		SessionResults: w.ScriptRegistersBeyond(),
		Stances:        w.Relations().Cells(),
		CellOrder:      w.SavedCellOrder(),
	}
	if ex, ok := w.SessionExtras(); ok {
		keeps.DiplomacyOwner = ex.DiplomacyOwner
	}
	actions, err := readCurrentActions(doc)
	if err != nil {
		return sav.ProfileKeeps{}, err
	}
	objects := map[sim.EntityID]archiveIndex{}
	if actions != nil {
		for _, b := range actions.Bindings {
			if _, seen := objects[b.ID]; !seen && !b.Structure && !b.Missing && b.Object != 0 {
				objects[b.ID] = b.Object
			}
		}
	}
	keeps.CellFootprints = w.CellFootprints(savedRecordKeys(doc, objects))
	for _, row := range w.SavedCellRecords() {
		if row.HasEmbeddedKey {
			if keeps.CellEmbeddedKeys == nil {
				keeps.CellEmbeddedKeys = map[uint16]uint16{}
			}
			keeps.CellEmbeddedKeys[row.Cell] = row.EmbeddedKey
		}
	}
	casters, err := virtualCasterRecords(w, doc)
	if err != nil {
		return sav.ProfileKeeps{}, err
	}
	keeps.Extra = casters
	source, _, _ := w.SavedStructures()
	live := w.Structures()
	for _, st := range source {
		at := slices.IndexFunc(live, func(l sim.Structure) bool { return l.ID == st.ID })
		if at < 0 || savedStructureClass(st.Class) != "Building" {
			continue
		}
		if word, ok := live[at].PointerWord(); ok {
			if keeps.Pointers == nil {
				keeps.Pointers = map[uint32]uint32{}
			}
			keeps.Pointers[st.SourceKey] = word
		} else if built := w.BuiltClass(live[at].Kind); built == sim.VisitInn || st.Class == sim.SavedInn {
			if keeps.Inns == nil {
				keeps.Inns = map[uint32]uint32{}
			}
			keeps.Inns[st.SourceKey] = 0
		} else if built == sim.VisitShop {
			if keeps.Shops == nil {
				keeps.Shops = map[uint32]uint32{}
			}
			keeps.Shops[st.SourceKey] = secondShopWord
		}
	}
	if keeps.Commands, err = secondCommands(w, doc); err != nil {
		return keeps, err
	}
	keeps.Movers, err = secondMovers(w, doc)
	return keeps, err
}

// secondTownKeeps is each town actor's command block: the one his mission
// left, with the Order his record holds (R2-ENGINE-6253, R2-ENGINE-6254).
func secondTownKeeps(_ *sim.World, doc *sav.DocumentData) (sav.ProfileKeeps, error) {
	keeps := sav.ProfileKeeps{Commands: map[uint32]sav.CommandKeep{}}
	left, err := townCommands(doc)
	if err != nil {
		return keeps, err
	}
	for i := range doc.Objects {
		r := &doc.Objects[i]
		if r.Class != "Human" && r.Class != "Unit" {
			continue
		}
		order, err := savedMotionRaw(r, "U158", 148)
		if err != nil {
			return keeps, err
		}
		identity, err := savedStructureValue(r, "Identity")
		if err != nil {
			return keeps, err
		}
		k := sav.CommandKeep{Loaded: sav.CommandOfOrder(order), Post: binary.LittleEndian.Uint16(order)}
		if command := left[archiveIndex(i+1)]; len(command) == len(k.Loaded) {
			k.Loaded = sav.CommandWithOrder(command, order)
			k.AutoSpell, k.CommandStrike = sav.CommandCurrent(command)
		}
		keeps.Commands[identity] = k
	}
	return keeps, nil
}

// townCommands is the command block a mission left each member of a town
// document, by his record.
func townCommands(doc *sav.DocumentData) (map[archiveIndex][]byte, error) {
	a, err := readCurrentActions(doc)
	if err != nil || a == nil {
		return nil, err
	}
	objects := map[sim.EntityID]archiveIndex{}
	for _, b := range a.Bindings {
		if !b.Structure && !b.Missing {
			objects[b.ID] = b.Object
		}
	}
	out := map[archiveIndex][]byte{}
	for _, p := range a.Party {
		if p.City != nil && len(p.City.Command) != 0 {
			out[objects[p.Entity]] = p.City.Command
		}
	}
	return out, nil
}

// secondActorRecords is each actor's record in doc by the current action
// data's bindings; nil when doc holds none.
func secondActorRecords(doc *sav.DocumentData) (map[sim.EntityID]*sav.DocumentRecordData, error) {
	a, err := readCurrentActions(doc)
	if err != nil || a == nil {
		return nil, err
	}
	records := map[sim.EntityID]*sav.DocumentRecordData{}
	for _, b := range a.Bindings {
		if _, seen := records[b.ID]; !seen && !b.Structure && !b.Missing && b.Object != 0 && int(b.Object) <= len(doc.Objects) {
			records[b.ID] = &doc.Objects[b.Object-1]
		}
	}
	return records, nil
}

// secondActorKey is the Token Identity of actor id's record, 0 for none.
func secondActorKey(records map[sim.EntityID]*sav.DocumentRecordData, id sim.EntityID) uint32 {
	if records[id] == nil {
		return 0
	}
	v, _ := savedStructureValue(records[id], "Identity")
	return v
}

// secondMovers is the movement of each actor whose walk or pursuit w holds
// (sim.World.ProjectRecordedWalk), by the Token Identity of its record.
func secondMovers(w *sim.World, doc *sav.DocumentData) (map[uint32]sav.MoverKeep, error) {
	records, err := secondActorRecords(doc)
	if err != nil || records == nil {
		return nil, err
	}
	key := func(id sim.EntityID) uint32 { return secondActorKey(records, id) }
	names := map[uint32]bool{}
	for id := range records {
		names[key(id)] = true
	}
	known := func(k uint32) bool { return k != 0 && names[k] }
	out := map[uint32]sav.MoverKeep{}
	for _, e := range w.EntityView() {
		identity := key(e.ID)
		if identity == 0 {
			continue
		}
		m, err := readSavedActorMotion(records[e.ID], e.ID)
		if err != nil {
			return nil, err
		}
		m, held := w.ProjectRecordedWalk(e, m, key, known)
		if held {
			position := make([]byte, 12)
			putSavedPosition(position, m.Position)
			k := sav.MoverKeep{Position: position, Mover: m.Mover[:], Static: m.StaticRoute, Local: m.DynamicRoute,
				Moves: e.HasTarget || e.Transit != 0,
				Walk: e.HasTarget && w.HumanOwner(e.Owner) && !e.HasAttackTarget && !e.HasEscortTarget &&
					!e.Retreat.Known && e.PendingOrder.Kind == sim.PendingNone && w.PendingCastKind(e.ID) == 0,
				Holds: e.Alive() && !e.HasTarget && e.Transit == 0 && !e.Turning() && !e.HasAttackTarget && !e.Retreat.Known && e.CastWait == 0 && e.PendingOrder.Kind == sim.PendingNone}
			if id, kind, attacks := e.RequestedAttackTarget(); attacks && kind == sim.AttackTargetUnit && id != e.ID {
				k.Target = key(id)
			}
			out[identity] = k
		}
	}
	return out, nil
}

// secondCommands is each actor's kept command fields in w, by the Token
// Identity of its record in doc: an order's blow record and stamp
// (R2-ENGINE-845, R2-ENGINE-846), +0x94 the striker's record key, 0 when doc
// holds no record of it; the range, post, area hits and a creature's
// detection radius; and the block a LOAD held, each reference slot keyed by
// the record it names now.
func secondCommands(w *sim.World, doc *sav.DocumentData) (map[uint32]sav.CommandKeep, error) {
	records, err := secondActorRecords(doc)
	if err != nil || records == nil {
		return nil, err
	}
	key := func(id sim.EntityID) uint32 { return secondActorKey(records, id) }
	source := newSecondCommandSource(w, key, func(id sim.EntityID, slot uint16) (to uint32) {
		if spells, ok := savedObjectRefs(records[id], "Spells"); ok {
			if at := int(slot); at <= len(spells) && spells[at-1] != 0 && int(spells[at-1]) <= len(doc.Objects) {
				to, _ = savedStructureValue(&doc.Objects[spells[at-1]-1], "This")
			}
		}
		return to
	})
	out := map[uint32]sav.CommandKeep{}
	// A body in the dead list keeps what the LOAD held.
	for id, row := range source.loaded {
		e, entity := w.Entity(id)
		if identity := key(id); identity != 0 && (!entity || row.Body && !e.Alive()) {
			source.resolve(id, row)
			out[identity] = sav.CommandKeep{Loaded: row.Bytes, Ordered: row.Ordered, Body: true}
		}
	}
	for _, e := range w.EntityView() {
		if identity := key(e.ID); identity != 0 && !out[identity].Body {
			out[identity] = source.keep(e)
		}
	}
	return out, nil
}

// secondCommandSource is what w holds of its actors' command blocks: the last
// cast prepared at each, its order and the block a LOAD held. key and spell
// are the record keys of an actor and of a Spell in an actor's own book.
type secondCommandSource struct {
	w        *sim.World
	key      func(sim.EntityID) uint32
	spell    func(id sim.EntityID, slot uint16) uint32
	prepared map[sim.EntityID]sim.PreparedCast
	orders   map[sim.EntityID]sim.SavedActorOrder
	loaded   map[sim.EntityID]sim.SavedCommand
}

func newSecondCommandSource(w *sim.World, key func(sim.EntityID) uint32, spell func(sim.EntityID, uint16) uint32) secondCommandSource {
	s := secondCommandSource{w: w, key: key, spell: spell, prepared: map[sim.EntityID]sim.PreparedCast{},
		orders: map[sim.EntityID]sim.SavedActorOrder{}, loaded: map[sim.EntityID]sim.SavedCommand{}}
	for _, c := range w.PreparedCasts() {
		if s.prepared[c.Target].Clock <= c.Clock {
			s.prepared[c.Target] = c
		}
	}
	_, orders, _ := w.SavedGroups()
	for _, o := range orders {
		s.orders[o.Entity] = o
	}
	for _, row := range w.SavedCommands() {
		s.loaded[row.Entity] = row
	}
	return s
}

// resolve writes the key each reference slot of actor id's loaded block names.
func (s secondCommandSource) resolve(id sim.EntityID, row sim.SavedCommand) {
	for _, ref := range row.Refs {
		to := uint32(0)
		if ref.Spell == 0 {
			to = s.key(ref.Entity)
		} else {
			to = s.spell(id, ref.Spell)
		}
		if to != 0 {
			sav.PutCommandRef(row.Bytes, int(ref.Slot), to)
		}
	}
}

// keep is the command of the living actor e.
func (s secondCommandSource) keep(e sim.Entity) sav.CommandKeep {
	c := sav.CommandKeep{Reach: e.Reach, Post: uint16(uint8(e.PostX)) | uint16(uint8(e.PostY))<<8}
	c.AutoSpell = uint8(e.AutoSpells.First())
	c.AreaHits, c.CellMove = e.AreaHitCount, e.CellMoveWord
	c.Range, _ = s.w.CommandRange(e.ID)
	c.Detector = &e.SeeInvisible
	c.Pickup = secondCollectOrder(e.PendingOrder)
	c.PreparedSpell, c.PreparedAt = uint8(s.prepared[e.ID].Spell), s.prepared[e.ID].Clock
	o, ordered := s.orders[e.ID]
	c.Order = ordered
	if ordered && e.Alive() && e.ComputerMove(s.w) {
		c.MoveOrder = true
		c.MoveLatch = binary.LittleEndian.Uint32(o.Raw[0x50:])
		c.MovePrepared = o.Raw[8]
		if c.MovePrepared == 6 {
			if target, kind, ok := e.RequestedAttackTarget(); ok && kind == sim.AttackTargetUnit {
				c.MoveVictim = s.key(target)
			}
		}
	}
	if !e.Alive() && o.FallenSlot != 0 {
		c.FallenSlot, c.FallenTarget, c.EscortRange = o.FallenSlot, s.key(o.FallenTarget), o.Raw[0x70]
		c.Pickup = nil
	}
	if k := o.Strike; k != (sim.SavedStrike{}) {
		c.Struck, c.Stamp, c.Clock, c.Away = true, k.CommandStamp(), k.Clock, k.Away
		if k.Attacker != 0 {
			c.Striker = s.key(k.Attacker)
		}
	}
	if row, ok := s.loaded[e.ID]; ok {
		c.Loaded, c.Ordered, c.Posted = row.Bytes, row.Ordered, row.Posted
		if k := o.Strike; c.Struck {
			if !k.Stamped {
				c.Stamp = binary.LittleEndian.Uint16(row.Bytes[0x16:])
			}
			if k.Held && k.Attacker == 0 && k.Clock == binary.LittleEndian.Uint32(row.Bytes[0x98:]) {
				c.Striker = binary.LittleEndian.Uint32(row.Bytes[0x94:])
			}
		}
		s.resolve(e.ID, row)
	}
	return c
}

// secondCollectOrder is the collect order p in the second game's command, nil
// for another order.
func secondCollectOrder(p sim.PendingOrder) *sav.CommandPickup {
	at := sav.CommandPickup{Cell: uint16(uint8(p.X)) | uint16(uint8(p.Y))<<8}
	switch {
	case p.Kind == sim.PendingPickup && p.Collect:
		at.Prepared = sav.CollectPrepared
	case p.Kind != sim.PendingCollect:
		return nil
	}
	return &at
}

// savedFormHolder is a field a form's records hold that the engine's
// records keep elsewhere, and the source the form writes it from.
type savedFormHolder struct {
	// class and field name the field of each record of the class.
	class, field string
	site         holderSite
	// value is the field's value in the record at index i of the holding's
	// document; false leaves the field as it is.
	value func(h *formHolding, i int) (uint32, bool)
	// text is a holderText field's text, as value is a value's.
	text func(h *formHolding, i int) (string, bool)
	// block is a holderRawBlock field's bytes.
	block func(h *formHolding, i int) ([]byte, bool)
	// records writes a holderRecords field's records.
	records func(h *formHolding) error
}

type holderSite uint8

const (
	// holderFirstWord is a raw block's first DWORD; a record without the
	// block refuses.
	holderFirstWord holderSite = iota
	// holderValue is a value every record of the class holds.
	holderValue
	// holderPresentValue is a value written where the record holds it.
	holderPresentValue
	// holderRecords is a reference slot the source fills with records, or
	// the state leaves it writes.
	holderRecords
	// holderText is a text every record of the class holds.
	holderText
	// holderRawBlock is a raw block the source writes whole.
	holderRawBlock
)

// formHolding is what the holders' sources read: the document being
// formed, the snapshot, the installed table and the hero's record.
type formHolding struct {
	doc   *sav.DocumentData
	s     Snapshot
	table *mapload.Table
	hero  archiveIndex
	// values are the current values of the actor each record index holds.
	values map[int]sim.ActorValues
	party  map[int]*mapload.PartyMember
	// ownNames are the record indices whose name is the actor's own, not
	// his identity's line.
	ownNames map[int]bool
	// items are the current items' rows.
	items []currentOwnedObject
	// loadedDead are the records of the dead actors an original's file gave
	// and of the items and effects on them. The engine's document already holds
	// their loaded words (keepLoadedFields), so no holder writes them.
	loadedDead map[int]bool
}

// addLoadedDead notes the dead actors of w that an original's file gave, by
// their records in the document. An actor that died in play is not one: his
// record takes the form's words at every SAVE.
func (h *formHolding) addLoadedDead(w *sim.World) {
	if w == nil {
		return
	}
	h.loadedDead = map[int]bool{}
	var owned func(object archiveIndex)
	owned = func(object archiveIndex) {
		for _, slot := range h.doc.Objects[object-1].RefSlots {
			for _, ref := range slot.Objects {
				if ref == 0 || int(ref) > len(h.doc.Objects) {
					continue
				}
				switch h.doc.Objects[ref-1].Class {
				case "Weapon", "Armor", "Shield", "Item", savedclass.EffectName:
					if !h.loadedDead[int(ref)-1] {
						h.loadedDead[int(ref)-1] = true
						owned(ref)
					}
				}
			}
		}
	}
	for _, d := range w.OriginalDeadActors() {
		if object := deadRootOf(h.doc, d.Source); object != 0 {
			h.loadedDead[int(object)-1] = true
			owned(object)
		}
	}
}

// secondFormHolders are the fields the second game's records hold that the
// engine's records keep elsewhere.
var secondFormHolders = []savedFormHolder{
	{class: "Unit", field: "U148", site: holderValue, value: secondActorTemplateKey},
	{class: "Human", field: "U148", site: holderValue, value: secondActorTemplateKey},
	// R2-SESSION-352, R2-ENGINE-908: an original stores a companion with no
	// name and shows his identity's npcnames line, which LOAD gives back.
	{class: "Human", field: "Name", site: holderText, text: secondCompanionName},
	// R2-ENGINE-652, R2-ENGINE-900: a creature whose Units row holds a
	// knownSpells mask is a mage; the engine keeps that in the row.
	{class: "Unit", field: "U4C", site: holderValue, value: secondUnitMageFlags},
	// R2-ENGINE-319, R2-ENGINE-320: the experience block opens with the main
	// skill.
	{class: "Human", field: "H1CC", site: holderFirstWord, value: secondMainSkillHeld},
	// R2-ENGINE-739: the template row is independent of the type.
	{class: "Human", field: "T0C", site: holderValue, value: secondHumanRow},
	// R2-ENGINE-320: template load writes a Human's +0x1c, and every party
	// Human of the originals' town files holds his row's value.
	{class: "Human", field: "T1C", site: holderValue, value: secondRowExperienceHeld},
	// R2-ENGINE-5227: a creature's template stores his +0x1c.
	{class: "Unit", field: "T1C", site: holderValue, value: secondUnitExperience},
	{class: "Unit", field: "UA0", site: holderValue, value: secondUnitManaReserve},
	{class: "Human", field: "UA0", site: holderValue, value: secondNewHeroManaReserve},
	{class: "Human", field: "U50", site: holderFirstWord, value: secondPartyState},
	// The campaign's bag in the hero's Inventory.
	{class: "Human", field: "Inventory", site: holderRecords, records: secondCampaignBag},
	// R2-ENGINE-410, R2-ENGINE-5224: the bag's insert index.
	{class: "Human", field: "Inventory1C", site: holderPresentValue, value: secondBagIndex},
	{class: "Unit", field: "Inventory1C", site: holderPresentValue, value: secondBagIndex},
	// R2-ENGINE-772: a kill adds 1 to the owner's +0xa48 with no cap, also
	// where the victim's grade byte has reached its end.
	{class: "Player", field: "F48", site: holderValue, value: secondPlayerKills},
	// The first Player's raw 8 at +0x10 is the loaded file's, else zero
	// (DIV-4305).
	{class: "Player", field: "Raw10", site: holderRawBlock, block: secondPlayerRaw},
	// R2-ENGINE-697: a unit's timed Effect holds its mark at +0xe; an item's
	// Effect holds the constructor's 0 (R2-ENGINE-403), as an Item does in
	// most originals.
	{class: savedclass.EffectName, field: "T0E", site: holderValue, value: secondEffectMark},
	// R2-ENGINE-2810: a creature's name is empty from its construction.
	{class: "Unit", field: "Name", site: holderText, text: secondCreatureName},
	// A loaded piece takes its own word back below.
	{class: "Armor", field: "T0E", site: holderValue, value: holderConstant(0)},
	{class: "Weapon", field: "T0E", site: holderValue, value: holderConstant(0)},
	{class: "Shield", field: "T0E", site: holderValue, value: holderConstant(0)},
	{class: "Item", field: "T0E", site: holderValue, value: holderConstant(0)},
	// R2-ENGINE-403: an Item holds its row at +0xc, from which LOAD
	// rebuilds its descriptor; a magic item's ID names that row.
	{class: "Item", field: "T0C", site: holderValue, value: secondMagicItemRow},
	// R2-ENGINE-402: a bag's weight is the sum of its Items' unit weight
	// times quantity.
	{class: "Human", field: "Inventory20", site: holderPresentValue, value: secondBagWeight},
	// ITEM-LOAD-005, R2-ENGINE-6324: the load is the own weight and half the
	// bag, so it follows the bag's weight above.
	{class: "Human", field: "U90", site: holderPresentValue, value: secondTownLoad},
	// HERO-SPEED-008, R2-ENGINE-1830: the speed follows that load.
	{class: "Human", field: "Speed", site: holderPresentValue, value: secondTownSpeed},
	// R2-ENGINE-060, R2-ENGINE-774: the mission win sets the local Player's
	// outcome byte, and the way to the town keeps it.
	{class: "Player", field: "Outcome", site: holderPresentValue, value: secondTownOutcome},
	{field: "T0E", site: holderRecords, records: secondItemWords},
	// R2-SESSION-322: a town file's selection holds a unit's +4, the hero's
	// own in ten of the eleven files read.
	{field: "Selection", site: holderRecords, records: secondTownSelection},
}

// secondUnitMageFlags is a creature's +0x4c with the mage bit, 4, set when
// its Units row's knownSpells mask makes it a mage (R2-ENGINE-652); without
// the bit the original's LOAD keeps it from casting its book and casts its
// weapon Spell only from a strike (R2-ENGINE-901, R2-ENGINE-902). Every other
// bit, and the byte of any other creature, stays as the record holds it.
func secondUnitMageFlags(h *formHolding, i int) (uint32, bool) {
	r := &h.doc.Objects[i]
	flags, err := savedStructureValue(r, "U4C")
	if err != nil || h.table == nil {
		return flags, false
	}
	row, err := savedStructureValue(r, "T0C")
	if err != nil || !h.table.UnitMaskMage(int(row)) {
		return flags, false
	}
	return flags | 4, true
}

// handOverBand is the packed word's middle byte, the hand-over mark, and
// handOverBit the mark SAVE writes there (R2-ENGINE-5223). A nonzero byte a
// record holds stays: no routine clears the mark.
const (
	handOverBand = 0x00ff0000
	handOverBit  = 1 << 16
)

func secondActorTemplateKey(h *formHolding, i int) (uint32, bool) {
	r := &h.doc.Objects[i]
	packed, err := savedStructureValue(r, "U148")
	if err != nil {
		return packed, false
	}
	v, present := h.values[i]
	if present {
		packed &= 0x00ffffff
		if v.SuppressRewards {
			packed |= 1 << 24
		}
		if v.HandedOver && packed&handOverBand == 0 {
			packed |= handOverBit
		}
		if v.KindWord != 0 {
			return packed&^0xffff | uint32(v.KindWord), true
		}
	}
	if uint16(packed) != 0 || h.table == nil {
		return packed, true
	}
	// A town record has no actor: the hero's identity, else the word his
	// row's constructor stores.
	if r.Class == "Human" && archiveIndex(i+1) == h.hero {
		if id, ok := mapload.PartyIdentity(nativeCityHeroOf(h.s.Party), h.table); ok {
			return packed | uint32(uint16(id)), true
		}
	}
	row, err := savedStructureValue(r, "T0C")
	if err != nil || row == 0 || row > 0xffff {
		return packed, true
	}
	kind, _ := mapload.RowActorKind(r.Class == "Human", int(row), h.table)
	return packed | uint32(kind), true
}

func secondHumanRow(h *formHolding, i int) (uint32, bool) {
	if h.table == nil {
		return 0, false
	}
	if m, ok := h.party[i]; ok && m.CampaignHireID() != 0 && !m.UnitMember() {
		row := data.FindHumanByName(h.table.Humans, m.Name)
		return uint32(row), row > 0 && row <= 0xffff && h.table.Humans.EntryName(row) == m.Name
	}
	if archiveIndex(i+1) != h.hero {
		return 0, false
	}
	if held, err := savedStructureValue(&h.doc.Objects[i], "T0C"); err == nil && mapload.KeptHeroRow(int(held), h.table) {
		return 0, false
	}
	hero := nativeCityHeroOf(h.s.Party)
	row := mapload.PartyHumanRow(hero, hero, h.table)
	return uint32(row), row > 0
}

// secondCompanionName empties a companion's name that is his identity's line
// and not his own.
func secondCompanionName(h *formHolding, i int) (string, bool) {
	r := &h.doc.Objects[i]
	if h.table == nil || archiveIndex(i+1) == h.hero || h.ownNames[i] {
		return "", false
	}
	packed, err := savedStructureValue(r, "U148")
	row, rowErr := savedStructureValue(r, "T0C")
	if err != nil || rowErr != nil {
		return "", false
	}
	id, ok := mapload.DecodePartyIdentity(packed, uint16(row), false, true, h.table)
	if !ok || id-1 >= len(h.table.NPCNames) {
		return "", false
	}
	at := slices.IndexFunc(r.Texts, func(v sav.DocumentTextData) bool { return v.Name == "Name" })
	return "", at >= 0 && r.Texts[at].Value != "" && r.Texts[at].Value == h.table.NPCNames[id-1]
}

// secondEffectMark is 2 x row + 8 for a unit's timed Effect of a row whose
// apply arm stores that mark (R2-ENGINE-697), else 0.
func secondEffectMark(h *formHolding, i int) (uint32, bool) {
	row, err := savedStructureValue(&h.doc.Objects[i], "E0C")
	if err != nil {
		return 0, true
	}
	switch row {
	case 4, 6, 8, 12, 13, 14, 15, 18, 19, 20, 21, 27, 28, 29:
	default:
		return 0, true
	}
	for k := range h.doc.Objects {
		if r := &h.doc.Objects[k]; r.Class == "Unit" || r.Class == "Human" {
			if refs, _ := savedObjectRefs(r, "Effects"); slices.Contains(refs, archiveIndex(i+1)) {
				return 2*row + 8, true
			}
		}
	}
	return 0, true
}

// secondCreatureName empties the name of a creature that has none of its
// own.
func secondCreatureName(h *formHolding, i int) (string, bool) {
	if h.ownNames[i] {
		return "", false
	}
	return "", true
}

// ownName reports that the actor's record holds his own name: a companion's
// loaded one, and that of a loaded actor outside the party, whose name no
// line fills.
func (a *currentActionData) ownName(id sim.EntityID) bool {
	for _, rows := range [][]currentPartyMember{a.Party, a.Roster} {
		for _, p := range rows {
			if p.Entity == id && (p.Policy != nil || p.Member != nil) {
				return p.restore().OwnName
			}
		}
	}
	return a.Values[id].SourceBound
}

// writeSecondTownHolders writes each holder's field in doc's records from
// its source, in the holders' order. w is a mission's World, nil in a town.
func writeSecondTownHolders(doc *sav.DocumentData, holders []savedFormHolder, s Snapshot, w *sim.World, table *mapload.Table) error {
	hero, err := secondTownHeroRecord(*doc)
	if err != nil {
		return err
	}
	h := &formHolding{doc: doc, s: s, table: table, hero: hero}
	h.addLoadedDead(w)
	actions, err := readCurrentActions(doc)
	if err != nil {
		return err
	}
	if actions != nil {
		h.items = actions.Ownership
		h.values = make(map[int]sim.ActorValues)
		h.party = make(map[int]*mapload.PartyMember)
		for _, b := range actions.Bindings {
			if b.Structure || b.Missing || b.Object == 0 {
				continue
			}
			if at := slices.Index(s.CurrentPartyIDs, b.ID); at >= 0 && at < len(s.Party) {
				h.party[int(b.Object)-1] = &s.Party[at]
			}
			if v, present := actions.Values[b.ID]; present {
				h.values[int(b.Object)-1] = v
			}
			if actions.ownName(b.ID) {
				if h.ownNames == nil {
					h.ownNames = map[int]bool{}
				}
				h.ownNames[int(b.Object)-1] = true
			}
		}
	}
	for _, holder := range holders {
		if holder.site == holderRecords {
			if err := holder.records(h); err != nil {
				return err
			}
			continue
		}
		for i := range doc.Objects {
			r := &doc.Objects[i]
			if r.Class != holder.class || h.loadedDead[i] {
				continue
			}
			if holder.site == holderText {
				if v, ok := holder.text(h, i); ok {
					if err := savedStructureSetText(r, holder.field, v); err != nil {
						return err
					}
				}
				continue
			}
			if holder.site == holderRawBlock {
				if b, ok := holder.block(h, i); ok {
					if err := savedStructureSetRaw(r, holder.field, b); err != nil {
						return err
					}
				}
				continue
			}
			if _, err := savedStructureValue(r, holder.field); holder.site == holderPresentValue && err != nil {
				continue
			}
			v, ok := holder.value(h, i)
			if !ok {
				continue
			}
			switch holder.site {
			case holderFirstWord:
				at := slices.IndexFunc(r.Raw, func(b sav.DocumentRawData) bool { return b.Name == holder.field })
				if at < 0 || len(r.Raw[at].Bytes) < 4 {
					return fmt.Errorf("%s record %d has no %s block", r.Class, i+1, holder.field)
				}
				block := slices.Clone(r.Raw[at].Bytes)
				binary.LittleEndian.PutUint32(block, v)
				mustSetRaw(r, holder.field, block)
			case holderValue, holderPresentValue:
				if err := savedStructureSetValue(r, holder.field, v); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func holderConstant(v uint32) func(*formHolding, int) (uint32, bool) {
	return func(*formHolding, int) (uint32, bool) { return v, true }
}

// secondMainSkillHeld is a Human's main skill: his actor's; in a town
// record, which has no actor, the party member's whose identity the record
// holds. A record of neither built from a `_Hero` or `Start_` template holds
// his largest school (R2-ENGINE-319); one built from another the Humanoid
// initializer's 0.
func secondMainSkillHeld(h *formHolding, i int) (uint32, bool) {
	if v, present := h.values[i]; present {
		return uint32(v.MainSkill), true
	}
	r := &h.doc.Objects[i]
	if archiveIndex(i+1) == h.hero {
		return uint32(mapload.PartyMainSkill(nativeCityHeroOf(h.s.Party))), true
	}
	if key, err := savedStructureValue(r, "U148"); err == nil && h.table != nil {
		for _, p := range h.s.Party {
			if id, ok := mapload.PartyIdentity(p, h.table); ok && !p.StartingHero && uint16(id) == mapload.RecordKindWord(key) {
				return uint32(mapload.PartyMainSkill(p)), true
			}
		}
	}
	if hero, ok := secondTemplateHero(r, h.table); ok {
		return secondMainSkill(hero), true
	}
	return 0, true
}

// secondRowExperienceHeld gives a town member his template's kill value.
// Mission actors keep the current value projected into T1C (R2-ENGINE-4957).
func secondRowExperienceHeld(h *formHolding, i int) (uint32, bool) {
	if h.s.Mission != 0 {
		return 0, false
	}
	row, err := savedStructureValue(&h.doc.Objects[i], "T0C")
	if err != nil {
		return 0, false
	}
	return secondRowExperience(h.table, row)
}

// secondUnitExperience is a creature's experience value.
func secondUnitExperience(h *formHolding, i int) (uint32, bool) {
	v, present := h.values[i]
	return uint32(v.XPValue), present
}

// secondRowExperience is a Human's +0x1c: trunc(0.01 x the experience of his
// Humans row's school skills), which template load writes before the chosen
// skill; an item use computes it anew, a skill gain or equip leaves it
// (R2-ENGINE-320, R2-ENGINE-4957, R2-ENGINE-2258). A row's -1
// keeps the constructor's 0.
func secondRowExperience(t *mapload.Table, row uint32) (uint32, bool) {
	if t == nil || t.Humans == nil || row == 0 || int(row) >= t.Humans.Len() {
		return 0, false
	}
	d, err := data.NewHumanDef(t.Humans.EntryName(int(row)), t.Humans.EntryParams(int(row)))
	if err != nil {
		return 0, false
	}
	var sum int64
	for s := data.SkillBlade; s < data.SkillSlots; s++ {
		sum += int64(data.SkillXPFor(max(0, d.Skill[s])))
	}
	return uint32(0.01 * float64(sum)), true
}

// localPlayerRecord reports that r is the local Player's, the one whose
// Participant word is 0.
func localPlayerRecord(r *sav.DocumentRecordData) bool {
	v, err := savedStructureValue(r, "Participant")
	return err == nil && v == 0
}

// secondPlayerKills is the local Player's +0xa48: the tally's count, which his
// record holds (R2-ENGINE-772). An older save has no such count in this game:
// its Diary and the loaded file's total show the least it can be.
// Other Players keep their own saved tallies.
func secondPlayerKills(h *formHolding, i int) (uint32, bool) {
	if !localPlayerRecord(&h.doc.Objects[i]) {
		return 0, false
	}
	held, err := savedStructureValue(&h.doc.Objects[i], "F48")
	if err != nil {
		return 0, false
	}
	_, kills, err := secondKillRecord(&h.doc.Objects[i], h.table)
	if kept := h.keptRecords(); kept != nil && kept.Kills != nil && h.table != nil && h.table.Units != nil {
		// A total that was the key word reads 0, under its grades' sum.
		if counted := kept.Kills.counted(h.table); kept.Kills.Total > counted {
			kills += kept.Kills.Total - counted
		}
	}
	return max(killCount(held), kills), err == nil
}

// secondPlayerRaw is the local Player's raw 8 at +0x10: what the campaign
// keeps from its New Game or its loaded file, else the zero of a Player that
// has not joined (R2-ENGINE-5850).
func secondPlayerRaw(h *formHolding, i int) ([]byte, bool) {
	if !localPlayerRecord(&h.doc.Objects[i]) || h.s.second.Kept == nil {
		return nil, false
	}
	raw := h.s.second.Kept.PlayerRaw
	return raw, len(raw) == 8
}

// secondTownSelection writes a town file's selection as the loaded town's,
// else as the hero's +4: the original's town files hold that one key in ten
// of eleven (R2-SESSION-322). A mission's selection is the client's.
func secondTownSelection(h *formHolding) error {
	if h.s.Mission != 0 || h.hero == 0 {
		return nil
	}
	key, err := savedStructureValue(&h.doc.Objects[h.hero-1], "RuntimeID")
	if err != nil || key == 0 {
		return nil
	}
	entries := binary.LittleEndian.AppendUint32(nil, key)
	if kept := h.keptRecords(); kept != nil && kept.Selected != nil {
		entries = nil
		for _, member := range kept.Selected.Members {
			if i := h.memberRecord(member); i >= 0 {
				if key, err := savedStructureValue(&h.doc.Objects[i], "RuntimeID"); err == nil && key != 0 {
					entries = binary.LittleEndian.AppendUint32(entries, key)
				}
			}
		}
	}
	st := &h.doc.State
	_, err = patchStateLeaf(st.RootKind, st.DirectoryRecords, st.ValueRecords, "/Objects/Selection", func(leaf *sav.CityStateValueData) error {
		if len(leaf.Bytes) == 0 {
			leaf.Bytes = entries
		}
		return nil
	})
	return err
}

// secondCampaignBag writes the items the campaign's party carries as the
// hero's bag, and in a town the bag's insert index; a mission's hero holds
// his own.
func secondCampaignBag(h *formHolding) error {
	bag := savedBagView(h.s.second.Party)
	if hero := &h.doc.Objects[h.hero-1]; h.s.Mission == 0 {
		if _, err := savedStructureValue(hero, "Inventory1C"); err == nil {
			mustSetValue(hero, "Inventory1C", bag.PackAt().Field(sim.SecondNewPackIndex))
		}
	}
	if len(bag.CarriedItems) == 0 {
		return nil
	}
	return writeSecondTownBag(h, bag)
}

// secondMagicItemRow is the row a magic Item's ID names; false for an Item
// that is not magic.
func secondMagicItemRow(h *formHolding, i int) (uint32, bool) {
	code, err := savedStructureValue(&h.doc.Objects[i], "F40")
	if err != nil {
		return 0, false
	}
	row, ok := secondshop.MagicRow(uint16(code))
	return uint32(row), ok
}

// secondTownLoad is a town Human's load from his record's own weight and bag
// weight. A mission's Human holds his actor's word.
func secondTownLoad(h *formHolding, i int) (uint32, bool) {
	r := &h.doc.Objects[i]
	own, errOwn := savedStructureValue(r, "U8E")
	bag, errBag := savedStructureValue(r, "Inventory20")
	if h.s.Mission != 0 || errOwn != nil || errBag != nil {
		return 0, false
	}
	return uint32(intmath.Word(sim.CarriedLoad(int32(int16(own)), int32(bag)))), true
}

// secondTownSpeed is a town Human's speed word under the load of
// secondTownLoad. It replaces only the word derived from his own weight
// without the bag; another stored word stays.
func secondTownSpeed(h *formHolding, i int) (uint32, bool) {
	r := &h.doc.Objects[i]
	v := map[string]int32{"Reaction": 0, "T0E": 0, "Speed": 0, "U8E": 0, "U90": 0, "Capacity": 0}
	for name := range v {
		word, err := savedStructureValue(r, name)
		if err != nil {
			return 0, false
		}
		v[name] = int32(int16(word))
	}
	modifier, err := savedActorRaw(r, "UD4", 64)
	if h.s.Mission != 0 || err != nil {
		return 0, false
	}
	base := int16(data.HumanBaseSpeed(v["Reaction"], data.RiderTypeID(v["T0E"])))
	m := int16(binary.LittleEndian.Uint16(modifier[4:]))
	unladen, _, ok := rules.HumanSpeed(base, m, v["U8E"], v["Capacity"])
	if !ok || int32(unladen) != v["Speed"] {
		return 0, false
	}
	word, _, _ := rules.HumanSpeed(base, m, v["U90"], v["Capacity"])
	return uint32(uint16(word)), true
}

// secondTownOutcome is 1 for the local Player of a town the campaign reached
// by a won mission.
func secondTownOutcome(h *formHolding, i int) (uint32, bool) {
	participant, err := savedStructureValue(&h.doc.Objects[i], "Participant")
	if h.s.Mission != 0 || len(h.s.Won) == 0 || err != nil || participant != 0 {
		return 0, false
	}
	return 1, true
}

// recordUnitWeight is the weight of one unit of an item record: its word, and
// past the word's end the item's own.
func recordUnitWeight(r *sav.DocumentRecordData, t *mapload.Table) (int32, error) {
	word, err := savedStructureValue(r, "F4A")
	code, errCode := savedStructureValue(r, "F40")
	if err != nil || errCode != nil {
		return 0, errors.Join(err, errCode)
	}
	c := data.ItemCode(code)
	return mapload.LiftItemNumbers(sim.ItemInstance{Code: c.Word(), Own: c.Own(), Weight: int32(int16(word)), WeightPresent: true}, t).Weight, nil
}

// secondBagWeight is the weight of a Human's bag: its Inventory's Items.
func secondBagWeight(h *formHolding, i int) (uint32, bool) {
	var weight int64
	for _, slot := range h.doc.Objects[i].RefSlots {
		if slot.Name != "Inventory" {
			continue
		}
		for _, ref := range slot.Objects {
			if ref == 0 || int(ref) > len(h.doc.Objects) {
				continue
			}
			unit, errW := recordUnitWeight(&h.doc.Objects[ref-1], h.table)
			count, errC := savedStructureValue(&h.doc.Objects[ref-1], "F42")
			if errW == nil && errC == nil {
				weight += int64(unit) * int64(count)
			}
		}
	}
	if kept := h.keptBag(i); kept != nil {
		weight += int64(int32(kept.Excess))
	}
	return uint32(intmath.Clamp32(weight)), true
}

// writeSecondTownBag writes the campaign's bag as Item records after the
// hero record's Inventory, each owned by the hero's Player (R2-ENGINE-403).
func writeSecondTownBag(h *formHolding, bag mapload.PartyMember) error {
	doc, hero, table := h.doc, h.hero, h.table
	projection, err := newCityObjectProjection(nil, []mapload.PartyMember{bag}, table)
	if err != nil {
		return err
	}
	keys, err := reserveCurrentCityDocumentKeys(*doc, projection.graph, 65536)
	if err != nil {
		return err
	}
	b := generatedDocumentBuilder{doc: *doc, table: table, reservedKeys: keys}
	// The actions the emit records describe the bag's records; the engine's
	// own document carries the bag, so they are not written.
	var actions currentActionData
	if err := projection.emit(&b, &actions); err != nil {
		return err
	}
	pack, err := projection.appendPack(&b, hero, bag.ID)
	if err != nil {
		return err
	}
	owner, err := savedStructureValue(&b.doc.Objects[hero-1], "Reference")
	if err != nil {
		return err
	}
	for _, ref := range pack {
		if ref != 0 {
			mustSetValue(&b.doc.Objects[ref-1], "Reference", owner)
		}
	}
	secondUnsaleableLast(&b.doc, hero)
	itemWordsAlone(&b.doc)
	var moved []archiveIndex
	if *doc, moved, err = sav.ReindexDocumentData(b.doc); err != nil {
		return err
	}
	h.items = append(slices.Clone(h.items), actions.Ownership...)
	for i := range h.items {
		if int(h.items[i].Object) < len(moved) {
			h.items[i].Object = moved[h.items[i].Object]
		}
	}
	return nil
}

// secondTownHeroRecord is the record of the Human the local Player names as
// its hero. That Player's Participant word is 0; it need not be the first of
// a mission's Players.
func secondTownHeroRecord(doc sav.DocumentData) (archiveIndex, error) {
	player := slices.IndexFunc(doc.Players, func(ref archiveIndex) bool {
		return ref != 0 && int(ref) <= len(doc.Objects) && localPlayerRecord(&doc.Objects[ref-1])
	})
	if player < 0 {
		return 0, fmt.Errorf("second-game town records name no local Player")
	}
	hero, err := savedStructureValue(&doc.Objects[doc.Players[player]-1], "Hero")
	if err != nil {
		return 0, err
	}
	for i := range doc.Objects {
		if doc.Objects[i].Class != "Human" {
			continue
		}
		if id, err := savedStructureValue(&doc.Objects[i], "Identity"); err == nil && id == hero {
			return archiveIndex(i + 1), nil
		}
	}
	return 0, fmt.Errorf("second-game town records hold no hero")
}

// secondMainSkill is the main skill of a hero built from a `_Hero` or
// `Start_` template: the school whose skill is largest, the first of equal
// ones (R2-ENGINE-319, R2-ENGINE-320; DIV-4305).
func secondMainSkill(h data.Hero) uint32 {
	return uint32(rules.MainSkill(h.Skill))
}

// secondTemplateHero is the skill levels of a Human record whose Humans row
// is a `_Hero` or `Start_` template (R2-ENGINE-319), read from its own skill
// block.
func secondTemplateHero(r *sav.DocumentRecordData, table *mapload.Table) (data.Hero, bool) {
	row, err := savedStructureValue(r, "T0C")
	if err != nil || table == nil || table.Humans == nil || row == 0 || int(row) >= table.Humans.Len() {
		return data.Hero{}, false
	}
	if !mapload.HeroTemplateRow(table.Humans.EntryName(int(row))) {
		return data.Hero{}, false
	}
	at := slices.IndexFunc(r.Raw, func(v sav.DocumentRawData) bool { return v.Name == "UA6" })
	if at < 0 || len(r.Raw[at].Bytes) != 24 {
		return data.Hero{}, false
	}
	var h data.Hero
	for i := range data.SkillSlots {
		h.Skill[i] = int32(binary.LittleEndian.Uint16(r.Raw[at].Bytes[2+2*i:]))
	}
	return h, true
}

// secondCampaignTail is the campaign tail of a town or mission SAVE: the
// scenario bank, the shop records, the availability list and the current
// location's ordinal (R2-SESSION-021, R2-SESSION-155); a mission's bank is
// its World's live one (R2-SESSION-031). The pair
// list is the loaded tail's, else the [[1,1]] every original town holds. A
// location's 16 bytes are its catalogue point's, and no match writes ordinal 0
// (R2-SESSION-032). The two words after the pair list are the snapshot's Hall
// words (R2-SESSION-384). The nine client buffers are the campaign's kept
// cells (R2-ENGINE-2566).
func secondCampaignTail(s Snapshot) (*sav.SecondTail, error) {
	c := s.second
	t := &sav.SecondTail{Bank: c.Bank, Pairs: slices.Clone(secondNewPairs)}
	if s.liveBank != nil {
		t.Bank = *s.liveBank
	}
	if c.Kept != nil {
		t.Pairs, t.PairTail = slices.Clone(c.Kept.Pairs), c.Kept.PairTail
	}
	records := secondshop.NewGameRecords
	if c.Shop != nil {
		records = c.Shop.Records
	}
	for l, record := range records {
		for k, cell := range record {
			t.Shops[l][k] = sav.SecondShopCell(cell)
		}
	}
	if c.Kept != nil {
		copy(t.Buffers[:], cloneSecondCells(c.Kept.Cells))
	}
	current := max(0, slices.Index(c.Available, c.Current))
	for _, l := range c.Available {
		t.Locations = append(t.Locations, sav.SecondLocation{ID: uint32(l.ID), Kind: uint32(l.Kind), Raw: secondCatalogRaw(l)})
	}
	t.Current = uint32(current)
	return t, nil
}

// secondUnsaleableLast moves the hero's units at a negative price, the quest
// scroll, behind the goods of his bag: a town file of the original holds it
// last (DIV-4191).
func secondUnsaleableLast(doc *sav.DocumentData, hero archiveIndex) {
	unsaleable := func(ref archiveIndex) int {
		if ref != 0 && int(ref) <= len(doc.Objects) {
			if price, err := savedStructureValue(&doc.Objects[ref-1], "T1C"); err == nil && int32(price) < 0 {
				return 1
			}
		}
		return 0
	}
	for i := range doc.Objects[hero-1].RefSlots {
		if slot := &doc.Objects[hero-1].RefSlots[i]; slot.Name == "Inventory" {
			refs := slices.Clone(slot.Objects)
			slices.SortStableFunc(refs, func(a, b archiveIndex) int { return unsaleable(a) - unsaleable(b) })
			slot.Objects = refs
		}
	}
}
