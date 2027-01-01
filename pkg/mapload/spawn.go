package mapload

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"slices"
	"strings"

	"againrom/pkg/base"
	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/formats/itempkt"
	"againrom/pkg/intmath"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
)

// SuppressesCorpseLoot reports the template-name property used by the death
// routine. The comparison is case-sensitive and runs on the canonical
// definition row name, never on a localized or player-visible actor name.
func SuppressesCorpseLoot(templateName string) bool {
	return strings.Contains(templateName, "NPC")
}

// Difficulty is the three-valued scenario setting a spawner applies to what it
// builds. It is consumed ONCE, at the moment a unit is built, and lives
// thereafter only in that unit's own numbers, so nothing downstream can recover
// it and a world records it nowhere.
//
// The values are the setting's own. The three NAMES are ours, on the owner's
// testimony: the control is a three-button choice on the character pre-create
// screen and its three bitmaps carry no text at all, so what the setting is
// CALLED is not established by anything decoded. Which value weakens and which
// strengthens is not testimony but arithmetic, and is below.
type Difficulty int32

const (
	// DifficultyEasy weakens a placed non-hero by the game's
	// CreatureDifficulty.
	DifficultyEasy Difficulty = 1
	// DifficultyNormal is what a caller who says nothing gets, and is the
	// identity.
	DifficultyNormal Difficulty = 2
	// DifficultyHard strengthens it: half again the health, and fifty on each
	// of to-hit and defence.
	DifficultyHard Difficulty = 3
)

func (d Difficulty) defined() bool {
	return d == DifficultyEasy || d == DifficultyNormal || d == DifficultyHard
}

// RuleDigest holds the installed rules by source, before in-memory mod edits.
type RuleDigest struct {
	DataBin, Map       uint64
	Guard              uint64 `json:"AI"`
	Items              uint64
	NPC, Bodies        uint64
	Projectiles, Units uint64
}

// Even eight maximum uint64 values fit in 512 bytes with their field names.
// Bound the object before the JSON decoder processes any supplied keys.
func (d *RuleDigest) UnmarshalJSON(b []byte) error {
	if len(b) > 512 {
		return errors.New("installed rules too long")
	}
	type fields RuleDigest
	return json.Unmarshal(b, (*fields)(d))
}

// Table is the definition table as a world builder consumes it: the three
// collections a placement can resolve against, and nothing else of the eleven.
//
// It is a THIRD INPUT to a world and never a fact of a map. A map says which
// class key a placement carries; what that key is worth is a property of the
// installed table, so one map with two tables is two worlds and neither is the
// map's fault. A nil Table, and a nil collection inside one, are both "no
// table": every search over them reports no match.
type Table struct {
	Installed RuleDigest

	Units  data.Collection
	Humans data.Collection

	// heroMode builds every person as a hero: his class is the hero band's by
	// his sex and mana, not his row's type (UNIT-741).
	heroMode bool
	// rowless: that hero has no Humans row; he is bound to row 0.
	rowless bool
	// heroFemale is the sex a summoned template name gives that hero in place
	// of his row's; nil keeps the row's.
	heroFemale *bool

	// Edition is the edition the table was read under, carried for the
	// caller; nil is the first game's. This package reads none of it: the
	// caller sets the three values below from the same edition.
	Edition *base.Edition

	// UnitKeys is how a placement's keys select its definition; nil is
	// ClassUnitKeys.
	UnitKeys UnitKeys

	builtSpellRules []sim.SpellRule

	// SpellArms gives the converted spell table's rows their arms; nil
	// leaves them as converted.
	SpellArms func([]sim.SpellRule)

	// FreshPlayers builds a fresh world's Players record; nil is
	// SlotPlayers.
	FreshPlayers PlayerPolicy

	// CreatureBooks is the creature book source; nil is
	// FirstGameCreatureBooks.
	CreatureBooks *CreatureBooks

	// CreatureDifficulty is the game's arithmetic for a creature a map
	// places; nil is FirstGameCreatureDifficulty.
	CreatureDifficulty *CreatureDifficulty

	// CarriedWornSpellBuild builds a missing worn Weapon Spell at mission
	// start for a member who arrives with carried state too, and for a Hero
	// placement; false is the first game's, which keeps both as they are
	// (ITEM-212). The second game's older SAVE holds a member's Weapon
	// without its Spell.
	CarriedWornSpellBuild bool

	// SchoolPoolExperience grows the pools by the five school skills'
	// experience alone (R2-ENGINE-579); false is the first game's, which
	// counts all six slots.
	SchoolPoolExperience bool

	// KeepsOnZeroWord says which structure kinds keep the row's health when
	// the placement's word 0x0c is 0; nil is the first game's two Shop kinds.
	KeepsOnZeroWord func(kind uint32) bool

	// ClassStatCaps caps each statistic at its class-and-sex base
	// (R2-ENGINE-290); false is the first game's 50.
	ClassStatCaps bool

	// LastWeaponReach takes a creature row's reach from its last resolving
	// weapon alone (R2-ENGINE-5400); false is the first game's sum, whose
	// equip adds each weapon's term (ITEM-WEAPCOL-021).
	LastWeaponReach bool

	// ActorKindWords gives every actor the kind word and main skill its row
	// and producer state (R2-ENGINE-319, R2-ENGINE-320, R2-ENGINE-525);
	// false is the first game's, whose actors hold neither.
	ActorKindWords bool

	// Rules are the game parameters the session runs under: the original
	// game's unless a mod changed them. The zero value is the original's.
	Rules sim.Rules

	// TerrainCosts is the installed map.reg Terrain cost table (Cost[0..10]),
	// mods applied; nil prices cells with the compiled shipped values.
	TerrainCosts *[11]byte

	// FlightInputs are installed release rules and geometry, independent of art.
	FlightInputs *sim.FlightInputs
	Projectiles  *data.Projectiles

	// DeathItems is the game's draw of random items, bound to the World: a
	// death's, an Inn's prizes and a random sack's.
	DeathItems sim.DeathItemDraw
	// UnitDeathItems gives each Units actor its row's death item columns. No
	// first-game rule reads them.
	UnitDeathItems bool

	// Build is the build's rules beside its game's.
	Build sim.BuildRules

	// DocumentCellPlanes marks a World whose cell planes a loaded document
	// supplies: Planes names no installed base, so the World is built without
	// planes and the LOAD import builds them (SAV-LOAD-057).
	DocumentCellPlanes bool

	// StartSlots marks a mission start: a World built without planes holds
	// its actors' cell slots from construction.
	StartSlots bool

	// GuestHero is the chosen hero kind of a mission whose party leaves the
	// main hero out; nil otherwise. The hero band resolves its roles against
	// it and binds the main hero role to nobody.
	GuestHero *data.HeroTraits

	// Waiting are the records of the met companions who are not in the party
	// that plays, for a mission start: won in a mod mission and waiting to
	// join, or members of the party that waits while a guest party plays. A
	// placement of one of them is minted from his record.
	Waiting []PartyMember

	// Adjust, for a mission start, changes the record of companion npc as
	// the mission's row adjusts him and reports that it did; nil changes no
	// one. A companion placement it changes is minted from that record. It
	// also answers the items the person had no room for: they go on the
	// ground at his cell.
	Adjust func(npc int, p *PartyMember) ([]sim.ItemInstance, bool)

	// Spill, for a mission start, holds by party index the items an
	// adjustment found no room for; each goes on the ground at the member's
	// cell.
	Spill map[int][]sim.ItemInstance

	// Mods describes the mods the session runs under; the zero value is none.
	// The save writer and reader read it to mark and check a save.
	Mods ModContext

	// Buildings is what a PLACED STRUCTURE resolves against, and it is read by
	// the footprint and health seed passes (structures.go, fromalm.go) — no unit
	// placement ever reaches it. It is one-based like the two above, but it is
	// subscripted rather than searched: a structure's key IS its entry's index.
	Buildings data.Collection

	// NPC is the scenario NPC lookup the first humans-band rung reads. It is a
	// CONCRETE type and not an interface like the three above, because it is a
	// lookup this tree builds rather than a view onto a collection somebody
	// else parsed — and because a nil one has to behave as "no registry" at
	// the call site, which a nil interface holding a nil pointer does not.
	//
	// It rides on the table rather than beside it for the reason the table
	// itself is an argument: what a placement resolves to is a property of the
	// installed files, and one map with two installs is two worlds.
	NPC *data.NPCDefs

	// NPCCatalog is the registry NPC was read from, read once: NPC is its
	// placement half, and the portraits and the editor's speaker list are its
	// other readers. Nil when the table was built without the registry.
	NPCCatalog *data.NPCCatalog

	// Shapes, Materials and Weapons are what an EQUIPMENT NAME is worth. A
	// humans-band row names its own items and this is the only place a builder
	// can find out what they carry.
	//
	// THE THREE GO TOGETHER and are read as a set: a name's two leading words
	// select a row of the first two collections and the remainder a row of the
	// third, and each of the three supplies a factor the other two cannot. A
	// table holding some of them is answered as a table holding none — every
	// placement bare — rather than as one arming people off whichever factors
	// happen to be present, because a missing scale table's identity factor is
	// not "no scaling" but "scaled by one", and the shipped rows are between
	// three and five times what an item of that name actually carries.
	//
	// They ride here for the same reason the four above do: what a placement is
	// worth is a property of the installed files.
	Shapes, Materials data.ScaleTable
	Weapons           data.Collection

	// Armors and Shields are what an ARMOUR CELL and a SHIELD CELL of a
	// person's row resolve against: the same two classes data.ResolveArmor and
	// data.ResolveShield turn a name into, read off this table the same way
	// Weapons already is.
	//
	// EACH IS INDEPENDENT OF THE OTHER AND OF WEAPONS: a table missing Armors
	// answers armorItems() false and refuses only an armour cell; one missing
	// Shields answers shieldItems() false and refuses only a shield cell —
	// see those two accessors, below items(). The existing all-or-nothing rule
	// for Shapes, Materials and Weapons is UNCHANGED: every one of the three
	// classes reads both scale tables, so a table missing either still answers
	// every accessor false and every cell of every class refused, exactly as
	// items() already states for the weapon alone.
	Armors, Shields data.Collection

	// Spells is the installed Spells collection: what spellsFor (spell.go)
	// converts into the world's own []sim.SpellRule and hands to the world
	// FromALMWith and StartMission build. It rides here for the reason the four
	// above do — what a cast may target is a property of the installed files
	// — but it is READ ONCE rather than searched by a placement: a spell's id
	// is its own row's subscript (data.LoadSpells' own rule), not a class key a
	// unit or a human record names.
	Spells data.Collection

	// Magic names the ordered effect-key table. MagicItems is the class-14
	// item table whose row name supplies the item kind and whose first signed
	// parameter supplies stored value.
	Magic, MagicItems data.Collection
	// StockUse is how a unit uses an owned item whose word marks it.
	StockUse StockUse

	// Names is the shipped item-name table (0151, ITEM-DISPNAME-036): a
	// code's raw sixteen bits looked up directly, not resolved through
	// Weapons, Armors or Shields. IT DOES NOT GATE ANYTHING (unlike the
	// all-or-nothing rule the three collections above share for a weapon
	// cell): a nil or empty Names answers every lookup false, and a caller
	// falls back to a different name for the code, never to refusing the
	// item itself — this is a display fact, not a placement one.
	Names       data.ItemNames
	ItemRecords map[uint16]itempkt.Record
	// EncodeName puts a name a mod's file writes into the bytes Names holds;
	// nil keeps it.
	EncodeName func(string) string

	// HeroNames are the four hero pictures' installed names, raw install
	// bytes, in the character generator's picture order: male fighter, male
	// mage, female fighter, female mage. A hero started without the name field
	// takes the one of his picture. A table that read no names, or fewer than
	// four, holds four empty strings.
	HeroNames [4]string

	// NPCNames are the lines of text/npcnames.txt in the font's code page.
	// The npc arm names a map placement from them (TRIG-MAPNAME-106).
	NPCNames []string

	// composedNPC is the resolved Humans-row index for a composed scenario
	// NPC in this mission start. It is deliberately private: the registry
	// tokens need the entering player's archetype, so the answer belongs to a
	// start's shallow table copy and must not mutate the install-wide table.
	composedNPC map[int32]int
}

func (t *Table) units() data.Collection {
	if t == nil {
		return nil
	}
	return t.Units
}

func (t *Table) humans() data.Collection {
	if t == nil {
		return nil
	}
	return t.Humans
}

func (t *Table) npc() *data.NPCDefs {
	if t == nil {
		return nil
	}
	return t.NPC
}

func (t *Table) composedNPCIndex(id int32) (int, bool) {
	if t == nil {
		return 0, false
	}
	i, ok := t.composedNPC[id]
	return i, ok
}

// spells is Spells' own nil-safe read, on units' and humans' own ground:
// a nil Table names no Spells collection either.
func (t *Table) spells() data.Collection {
	if t == nil {
		return nil
	}
	return t.Spells
}

// items reports the three item collections, and whether the table carries
// ALL of them. A false is "this table cannot say what an item is worth",
// which is the only answer a partial set may give.
func (t *Table) items() (shapes, materials data.ScaleTable, weapons data.Collection, ok bool) {
	if t == nil || t.Shapes == nil || t.Materials == nil || t.Weapons == nil {
		return nil, nil, nil, false
	}
	return t.Shapes, t.Materials, t.Weapons, true
}

// shieldItems is items()'s own shape for a SHIELD cell: Shapes and
// Materials, the two scale tables a shield's resolve reads exactly as a
// weapon's does, and Shields in Weapons' own place. A table missing Shields
// answers false HERE ALONE — independently of Armors and of Weapons, a
// missing collection being a fact about one class and never about the walk
// — while a table missing Shapes or Materials answers false on every
// class's own accessor alike, items()'s own reason restated: without a scale
// table nothing of any class resolves.
func (t *Table) shieldItems() (shapes, materials data.ScaleTable, shields data.Collection, ok bool) {
	if t == nil || t.Shapes == nil || t.Materials == nil || t.Shields == nil {
		return nil, nil, nil, false
	}
	return t.Shapes, t.Materials, t.Shields, true
}

// armorItems is shieldItems' own shape for an ARMOUR cell: the same two
// scale tables, and Armors in Shields' own place, gated the same way and for
// the same reason.
func (t *Table) armorItems() (shapes, materials data.ScaleTable, armors data.Collection, ok bool) {
	if t == nil || t.Shapes == nil || t.Materials == nil || t.Armors == nil {
		return nil, nil, nil, false
	}
	return t.Shapes, t.Materials, t.Armors, true
}

// Arm names which of the four resolution paths a placement took. Every
// placement takes exactly one; three of the four may still reach no entry, and
// that is no match rather than an error.
type Arm uint8

const (
	// ArmNPC is the humans band's first rung: the flag word's bit 0 diverts the
	// placement through the scenario NPC lookup, whose definition id is then
	// searched DOWNWARD through the humans collection.
	ArmNPC Arm = iota
	// ArmServerID is the humans band's second rung: the record's own overriding
	// definition id, searched DOWNWARD through the humans collection. A record
	// that took the rung above never reaches it, however its own field reads.
	ArmServerID
	// ArmHumansByType is the humans band's last rung: the primary key as a type
	// id, over the humans collection.
	ArmHumansByType
	// ArmUnits is the whole band at or above the class-key floor: the units
	// collection on the key pair. It is the ONLY arm that can yield a stat
	// block, and it is reached whatever the flag word and the definition id
	// hold.
	ArmUnits
)

func (a Arm) String() string {
	switch a {
	case ArmNPC:
		return "npc"
	case ArmServerID:
		return "server-id"
	case ArmHumansByType:
		return "humans"
	case ArmUnits:
		return "units"
	}
	return fmt.Sprintf("arm(%d)", uint8(a))
}

// Resolution is what one placement resolved to: which arm ran, and the index the
// search reached. It is returned on its own and not only through a world,
// because counting arms over a map is exactly what says whether a table and a
// map agree, and building a world to find out would answer a different question.
type Resolution struct {
	Arm   Arm
	Index int
	// NPC is the npc record the npc arm looked up; 0 on every other arm.
	NPC int32
	// HeroName: the row searched first is named Hero (heroTemplate).
	HeroName bool
}

// BuiltAsHero reports whether u's person is built in the hero mode: the npc
// arm's Hero record, or a row named Hero (UNIT-313).
func (r Resolution) BuiltAsHero(u alm.Unit, t *Table) bool {
	return r.HeroName || r.Arm == ArmNPC && t.npc().Hero(int32(u.ClassSubID))
}

// heroTemplate is the Human constructor's branch for a row name beginning
// with Hero (UNIT-313): the person is built from the row named by the tail five
// characters on, under Man_ unless it begins with Man, without equipment. A
// table without that row keeps the one found.
func (t *Table) heroTemplate(r Resolution) Resolution {
	if r.Arm == ArmUnits || !r.Found() {
		return r
	}
	name, _, _ := strings.Cut(t.humans().EntryName(r.Index), ".")
	tail, hero := heroTail(name)
	if !hero {
		return r
	}
	r.HeroName = true
	if i := data.FindHumanByName(t.humans(), tail); i != data.NotFound {
		r.Index = i
	}
	return r
}

// heroTail is the row name a template name beginning with Hero stands for;
// false for any other name.
func heroTail(name string) (string, bool) {
	if !strings.HasPrefix(name, "Hero") {
		return "", false
	}
	tail := name[min(len("Hero_"), len(name)):]
	if !strings.HasPrefix(tail, "Man") {
		tail = "Man_" + tail
	}
	return tail, true
}

// Found reports whether the search reached an entry. The searched collections
// are one-based, so index 0 is the reserved entry and can never be a match.
func (r Resolution) Found() bool { return r.Index != data.NotFound }

const (
	// npcFlagBit is bit 0 of a placement's flag word.
	npcFlagBit = 1

	// defIDUnwritten is the fill a placement's definition-id field carries when
	// nothing wrote one. Zero means the same thing, and both must be excluded:
	// treated as an id, either would send every such placement down the
	// overriding arm and past the class key it does carry.
	defIDUnwritten uint32 = 0xcdcdcdcd

	// unitsKeyFloor is the class key at and above which a placement is a unit,
	// and below which it is a human. It is the spawner's own immediate — the
	// single compare that splits the record set before any flag is looked at —
	// and it decides which C++ class the original constructs, which is why it
	// stands outside the three tests below rather than among them.
	//
	// It replaced a wider band, `key < 0x40 && key ∉ {0x1a, 0x1b}`, read from
	// the SEARCH routine rather than from the spawner. The two disagree over
	// keys 0x1c..0x3f, no shipped record is known to sit there, and the
	// disagreement is reported to research rather than settled here (0065
	// provenance, Removed).
	unitsKeyFloor int32 = 0x1a
)

// Resolve says which arm a placement takes and what that arm reaches. It is the
// ONLY code that reads a placement record — the flag word, the definition id and
// the two class keys — and the searches it selects between never see any of them.
//
// THE ARMS ARE A LADDER AND THE CLASS KEY IS THE OUTERMOST RUNG. At or above
// unitsKeyFloor the placement is a unit and nothing else is consulted: its
// flag word and its definition id are never read, however they are set.
// Below it, the three humans rungs run in the order written, and a record
// that takes an earlier one can never reach its own identifier on a later
// one — which is the whole content of the ordering, and the thing a flat
// `if` chain over independent tests gets wrong. Two of `10.alm`'s three
// script-named units are decided by it, and the wrong order puts a generic
// peasant where the mission's dialogue names a witch.
//
// THE BAND TEST AND THE SEARCHES READ THE KEY DIFFERENTLY, and that is the
// contract rather than an inconsistency. The band compares the SIGNED word
// the record stores, because the original's compare is on the sign-extended
// value; each search takes its keys as their LOW BYTES, because the
// original's search does. So a key of 0x140 lands above the floor and then
// selects whatever 0x40 selects. No shipped map exercises either edge —
// the domain is 1..80 — so nothing measures the difference and the code
// has to say which it means.
//
// No match is no match. A placement whose key names nothing is answered with the
// arm it took and no entry, never with an error: a table and a map are two files
// that need not have been shipped together.
func Resolve(u alm.Unit, t *Table) Resolution {
	return t.heroTemplate(t.unitKeys().resolve(u, t))
}

// UnitKeys is how a placement's keys select its definition, and how a cheat
// keys a placement to a named row.
type UnitKeys interface {
	resolve(u alm.Unit, t *Table) Resolution
	classPlacementFields() bool
	// sessionFirstRow is the first map row a session map places a unit on
	// (R2-ENGINE-2094); zero is no bound.
	sessionFirstRow() int
	// placedRewardMark reports whether a placement is built with the reward
	// mark: the second game's row bit 8; the first game has none.
	placedRewardMark(u alm.Unit) bool
	// innRoles are a placement's Inn quest roles, bit 0 target, bit 1
	// intercept, bit 2 escort: the second game's row dword 0x10; the first
	// game's record holds a definition id there and no role.
	innRoles(u alm.Unit) uint32
	cheatPlacement(name string, t, local *Table, placement alm.Unit) (int, alm.Unit, error)
	// heroNames are the names a summoned template name beginning with Hero
	// gives; nil where a game has no such names.
	heroNames() *heroNameLists
	// humanPlacement is the placement that resolves the Humans row with
	// server id id.
	humanPlacement(id int32) alm.Unit
	// placedFaceByte is the face byte the spawner writes for a person
	// placement from its keys, and false where it writes none.
	placedFaceByte(u alm.Unit, arm Arm) (uint8, bool)
	// placedCreatureFace is the face byte of a creature placed from its
	// Units row d.
	placedCreatureFace(u alm.Unit, d data.UnitDef) uint8
	// clientHero reports whether the client draws a person placement with
	// the hero class while the server keeps the row's type id.
	clientHero(u alm.Unit, r Resolution) bool
	// identities is every identity a placement's keys can name, in the
	// order of its kinds, in a start of mission; place keys u to id
	// (identity.go).
	identities(t *Table, mission int) []Identity
	place(u alm.Unit, id Identity, t *Table) alm.Unit
}

// placementRow is the data of one game's placement keys that is not logic:
// whether a record keeps class fields, whether it carries the reward mark,
// the mask of the dword holding its Inn quest roles (zero where the record
// holds a definition id there and no role), whether a human is placed by
// server id under the person flag, and the first row of a session map.
type placementRow struct {
	firstRow        int
	classFields     bool
	rewardMark      bool
	innRoleMask     uint32
	humanByServerID bool
	names           *heroNameLists
}

func (r placementRow) heroNames() *heroNameLists { return r.names }

type classKeys struct {
	placementRow
	creatureFaceField
}

type serverKeys struct {
	placementRow
	creatureFaceField
}

func (r placementRow) classPlacementFields() bool { return r.classFields }

func (r placementRow) sessionFirstRow() int { return r.firstRow }

func (r placementRow) placedRewardMark(u alm.Unit) bool { return r.rewardMark && u.RewardMarkROM2() }

func (r placementRow) innRoles(u alm.Unit) uint32 { return u.DefID & r.innRoleMask }

func (r placementRow) humanPlacement(id int32) alm.Unit {
	if r.humanByServerID {
		return alm.Unit{ServerID: uint32(id), Flags: rom2PersonFlag}
	}
	return alm.Unit{DefID: uint32(id)}
}

func (t *Table) ClassPlacementFields() bool {
	return t != nil && t.unitKeys().classPlacementFields()
}

var (
	// ClassUnitKeys select a definition by the placement's class and
	// secondary keys, its npc flag and its definition id.
	ClassUnitKeys UnitKeys = classKeys{placementRow{classFields: true, names: &firstGameHeroNames}, creatureKeyField}
	// ServerUnitKeys select a creature or, under the person flag, a human by
	// the placement's server id.
	ServerUnitKeys UnitKeys = serverKeys{placementRow{firstRow: 12, rewardMark: true, innRoleMask: 7, humanByServerID: true, names: &secondGameHeroNames}, creatureRowField}
)

func (t *Table) unitKeys() UnitKeys {
	if t == nil || t.UnitKeys == nil {
		return ClassUnitKeys
	}
	return t.UnitKeys
}

func (classKeys) resolve(u alm.Unit, t *Table) Resolution {
	if int32(u.ClassID) >= unitsKeyFloor {
		return Resolution{Arm: ArmUnits,
			Index: data.FindUnit(t.units(), int32(uint8(u.ClassID)), int32(uint8(u.ClassSubID)))}
	}
	if u.Flags&npcFlagBit != 0 {
		// The npc subscript is the secondary key WHOLE, not truncated: the
		// original indexes the npc array with the record's own word and applies
		// the byte cast only inside the definition search, which this arm does
		// not reach. The lookup answers no entry for an absent section, a
		// section with no definition id, and the composition sentinel alike.
		npc := int32(u.ClassSubID)
		if index, ok := t.composedNPCIndex(npc); ok {
			return Resolution{Arm: ArmNPC, Index: index, NPC: npc}
		}
		sid, ok := t.npc().ServerID(npc)
		if !ok {
			return Resolution{Arm: ArmNPC, Index: data.NotFound, NPC: npc}
		}
		return Resolution{Arm: ArmNPC, Index: data.FindHumanByServerID(t.humans(), sid), NPC: npc}
	}
	if u.DefID != 0 && u.DefID != defIDUnwritten {
		// The id is compared as the dword the record stores, which is what
		// int32 of it is: the same 32 bits the column holds.
		return Resolution{Arm: ArmServerID, Index: data.FindHumanByServerID(t.humans(), int32(u.DefID))}
	}
	return Resolution{Arm: ArmHumansByType, Index: data.FindHumanByType(t.humans(), int32(uint8(u.ClassID)))}
}

const rom2PersonFlag = 0x10

func (serverKeys) resolve(u alm.Unit, t *Table) Resolution {
	if u.Flags&rom2PersonFlag != 0 {
		return Resolution{Arm: ArmServerID, Index: data.FindHumanByServerID(t.humans(), int32(u.ServerID))}
	}
	return Resolution{Arm: ArmUnits, Index: data.FindUnitByServerID(t.units(), int32(u.ServerID))}
}

// CreatureDifficulty is one game's arithmetic for a creature a map places:
// the fraction of its maximum health the weakening setting leaves, whether
// that setting also shifts Wimpy right by one, and whether the row's damage
// pair passes through two bytes. The second game's value is R2-ENGINE-1002's;
// the product is truncated as the first game's is.
type CreatureDifficulty struct {
	EasyHealthNum, EasyHealthDen int32
	EasyHalvesWimpy              bool
	// ByteDamage: the row's damage pair is the one its two attack bytes
	// give back (data.UnitDef.ByteStoredDamage, R2-ENGINE-483).
	ByteDamage bool
	// UnstoredDamage: the constructed pair (UNIT-176, R2-ENGINE-2592).
	UnstoredDamage [2]int32
	// RowStats: no map record byte replaces a placement's defence and
	// absorption, which are the row's (R2-ENGINE-2917).
	RowStats bool
	// OwnedGoldUnread: the gold of a unit-owned type-8 record reaches
	// neither the unit's purse nor its death sack (R2-ENGINE-2912).
	OwnedGoldUnread bool
	// HealthPairWhole: a record's current health may stand above the maximum
	// it authors (R2-ENGINE-2153).
	HealthPairWhole bool
}

var (
	// FirstGameCreatureDifficulty is two thirds of the health.
	FirstGameCreatureDifficulty = &CreatureDifficulty{EasyHealthNum: 66, EasyHealthDen: 100, UnstoredDamage: [2]int32{1, 1}}
	// SecondGameCreatureDifficulty is half the health and half the Wimpy.
	SecondGameCreatureDifficulty = &CreatureDifficulty{EasyHealthNum: 1, EasyHealthDen: 2, EasyHalvesWimpy: true, ByteDamage: true, OwnedGoldUnread: true, RowStats: true, HealthPairWhole: true}
)

// creatureDifficulty is t's rule; nil is the first game's.
func (t *Table) creatureDifficulty() *CreatureDifficulty {
	if t == nil || t.CreatureDifficulty == nil {
		return FirstGameCreatureDifficulty
	}
	return t.CreatureDifficulty
}

// Adjust applies the first game's difficulty rule to one definition.
func Adjust(d data.UnitDef, diff Difficulty) (data.UnitDef, error) {
	return FirstGameCreatureDifficulty.Adjust(d, diff)
}

// Adjust applies the difficulty setting to one definition and returns the
// result. It is a function of the definition, the rule and the value ALONE:
// it reads no world, no map and no placement, so two copies of one definition
// adjusted alike stay equal.
//
// The two multiplications are done in INTEGERS. The engine's own constants are
// two doubles followed by a truncation toward zero, and these forms agree with
// them exactly over the whole 0..65535 domain a stored maximum can occupy: 1.5
// is exact in binary, so the second is a truncating halving either way, and the
// first constant is representable only slightly ABOVE 0.66, so the floating
// product can only exceed the real one by around one part in 10^16 — far too
// small to carry a value over an integer boundary unless the real product is
// exactly an integer, which below 65536 happens only at multiples of 50, where
// both forms give the same number. No float enters this path, and the result
// crosses into hashed simulation state, which is why that argument is written
// down rather than assumed.
//
// The engine stores 16 bits; here every number is whole (DIV-7018).
func (r *CreatureDifficulty) Adjust(d data.UnitDef, diff Difficulty) (data.UnitDef, error) {
	switch diff {
	case DifficultyEasy:
		d.HealthMax = intmath.MulDiv(d.HealthMax, r.EasyHealthNum, r.EasyHealthDen)
		d.Health = d.HealthMax
		if r.EasyHalvesWimpy {
			d.Wimpy >>= 1
		}
	case DifficultyNormal:
		// The identity, by having no arm rather than by an arm that computes
		// nothing.
	case DifficultyHard:
		d.ToHit = intmath.Add32(d.ToHit, 50)
		d.Defence = intmath.Add32(d.Defence, 50)
		d.HealthMax = intmath.MulDiv(d.HealthMax, 3, 2)
		d.Health = d.HealthMax
	default:
		return data.UnitDef{}, fmt.Errorf("mapload: difficulty %d is not 1, 2 or 3", int32(diff))
	}
	return d, nil
}

// The definition-table codes of the three movement domains. They are the FILE's
// numbering and not the simulation's: this package maps between them, so a
// table whose codes moved could not silently renumber a shipped byte form, and
// the simulation's own zero value stays the ordinary ground mover.
const (
	movementGround = 1
	movementGhost  = 2
	movementAir    = 3
)

// domainFor is the movement domain a resolved definition names.
//
// It is TOTAL, and every value but the two non-ground codes answers ground —
// which is the original's own arm rather than a convenience: its selector has
// three tests and stores nothing when all three fail, leaving the constructor's
// ground mask standing. So a table cell nobody wrote, a cell holding 1, and a
// cell holding a code this build has never heard of all come out the same, and
// none of them is an error.
//
// That totality is also what carries the UNRESOLVED placement, without a branch
// of its own — and the reason has CHANGED while the answer has not. It used to
// be that such a placement arrived here as the ZERO definition, whose column is
// 0, and 0 is not one of the codes. It now arrives as the constructor's own
// definition, whose column is 1, and 1 is the ground code itself. Both roads
// reach ground, so no behaviour and no digest moved when the loader stopped
// taking the first; the sentence is rewritten rather than left standing because
// a rule whose conclusion is right and whose stated reason is false survives
// every review — everybody checks the conclusion.
//
// What the totality still buys is the thing worth having: one condition decides
// the domain, on the same value the rate and the eight combat numbers come off,
// so it cannot come to disagree with them.
func domainFor(d data.UnitDef) sim.Domain { return domainForCode(d.MovementType) }

// domainForCode is that mapping over the column itself, so the two definitions
// reach one implementation of it rather than each carrying a switch. The
// totality above is this function's; the sentence about what an unresolved
// placement reaches is the caller's.
func domainForCode(code int32) sim.Domain {
	switch code {
	case movementGhost:
		return sim.DomainGhost
	case movementAir:
		return sim.DomainAir
	}
	return sim.DomainGround
}

// ConstructorDetector is the See invisible radius an actor is built with when
// no row states one: a person, and a creature whose row holds -1, which keeps
// it (R2-ENGINE-777). Each game's constructor stores 1 (AI-449,
// R2-ENGINE-1795).
const ConstructorDetector uint8 = 1

// detector is the See invisible radius of an actor built from def: the row's
// value, else the constructor's; 0 on a map built with no table at all.
func (t *Table) detector(def data.UnitDef) uint8 {
	switch {
	case def.SeeInvisibleRow:
		return sightOf(def.SeeInvisible)
	case t == nil:
		return 0
	}
	return ConstructorDetector
}

// definitionFor builds the ADJUSTED definition a placement resolved to, or
// reports that it resolved to none.
//
// Only a units match yields one. A placement that reached a humans entry, took
// the npc path or matched nothing gets no definition at all — the humans slot
// list is not published as a claim and a hero's health maximum is computed from
// body and experience rather than read from a column, so a stat block built off
// that arm would be an invention wearing a decode's clothes.
func definitionFor(u alm.Unit, t *Table, diff Difficulty) (def data.UnitDef, worn [sim.EquipSlots]sim.ItemInstance, ok bool, err error) {
	r := Resolve(u, t)
	if r.Arm != ArmUnits || !r.Found() {
		return data.UnitDef{}, [sim.EquipSlots]sim.ItemInstance{}, false, nil
	}
	def, worn, err = unitRowDefinition(t, r.Index, diff)
	if err != nil {
		return data.UnitDef{}, [sim.EquipSlots]sim.ItemInstance{}, false, err
	}
	return def, worn, true, nil
}

// unitRowDefinition is the adjusted definition of the Units row at index and
// the worn set its strings arm.
func unitRowDefinition(t *Table, index int, diff Difficulty) (data.UnitDef, [sim.EquipSlots]sim.ItemInstance, error) {
	c := t.units()
	d, err := data.NewUnitDef(c.EntryName(index), c.EntryParams(index))
	if err != nil {
		return data.UnitDef{}, [sim.EquipSlots]sim.ItemInstance{}, err
	}
	// UNIT-DIFF-002 copies the authored live ToHit into General during the
	// Units stream. UNIT-GATE-013 applies Hard's +50 later, at placement, to
	// live ToHit alone. Snapshot General before Adjust so the placement bonus
	// is not copied into the equip modifier and added twice.
	general := d.ToHit
	rule := t.creatureDifficulty()
	if d.DamageUnstored {
		d.DamageBase, d.DamageSpread = rule.UnstoredDamage[0], rule.UnstoredDamage[1]
	}
	// The row's weapon is read first: the byte-stored pair takes it in.
	strs, shield := unitRowStrings(c.EntryStrings(index))
	gear := t.Mods.Gear[GearTarget{Creature: true, Row: index}]
	if gear.Weapon != nil {
		strs = []string{*gear.Weapon}
	}
	w, weaponItem, weaponErr := unitWeaponItem(strs, t)
	if weaponErr != nil {
		return data.UnitDef{}, [sim.EquipSlots]sim.ItemInstance{}, weaponErr
	}
	stored := false
	if rule.ByteDamage {
		d, stored = d.ByteStoredDamage(w)
	}
	// Applied ONCE, before anything is built from the definition, so the value
	// cannot be applied twice by a second caller reading the same entry.
	d, err = rule.Adjust(d, diff)
	if err != nil {
		return data.UnitDef{}, [sim.EquipSlots]sim.ItemInstance{}, err
	}
	// The class row's own equipment meets the row only here.
	//
	// THE FOLD ADDS, IT DOES NOT ASSIGN. The melee arm carries the damage pair
	// (unless the stored bytes took it above), ToHit and Defence on top of the
	// row. The ranged arm adds the row-copied General accuracy and, for exact
	// types 11/12, its byte pair to SecondaryDamage. Reach and both cadence
	// halves are assigned from every resolved weapon; SkillSlot too, selecting a
	// melee kind or clearing a ranged row to General (1039). Writing these folded
	// fields back onto d preserves both the additions and the assignments;
	// the spell pair follows from the same block below.
	//
	// A creature's row has no reach column of its own.
	if w != nil {
		cb := data.FoldWeapon(d.Combat(), w, general)
		if !stored {
			d.DamageBase, d.DamageSpread = cb.DamageBase, cb.DamageSpread
		}
		d.SecondaryDamage = cb.SecondaryDamage
		d.ToHit, d.Defence = cb.ToHit, cb.Defence
		d.AttackChargeTime, d.AttackRelaxTime = cb.AttackChargeTime, cb.AttackRelaxTime
		d.SkillSlot = cb.SkillSlot
		d.SpellName, d.SpellPower = cb.SpellName, cb.SpellPower
	}
	d.Reach = unitReach(strs, t)
	if !weaponItem.Empty() {
		weaponItem = sourceWeaponItem(weaponItem, *w, t)
		weaponItem = SourceEquippedItem(weaponItem, t)
	}
	worn := wornFromWeaponItem(weaponItem)
	cells, _ := creatureGearCells(gear)
	// A template that states a shield, even an empty one, replaces the row's.
	if gear.Shield == nil && (weaponItem.Empty() || WeaponAllowsShield(CodeOf(weaponItem), t)) {
		cells[cellShield] = shield
	}
	gearWorn, _, _, _, positions, gerr := wearRowCells(cells, anyWearer, t)
	if gerr != nil {
		return data.UnitDef{}, worn, gerr
	}
	for slot := range sim.Worn(&worn) {
		if worn[slot].Empty() {
			worn[slot] = gearWorn[slot]
		}
	}
	// A worn shield or armour adds its defence and absorption to the unit
	// it is equipped on, whatever the unit's class (ITEM-ARMFOLD-033,
	// R2-ENGINE-4569): the one fold a person's worn items take.
	if t.Shapes != nil && t.Materials != nil {
		fold := wornArmour(gearWorn, t, positions...)
		d.Defence = intmath.Add32(d.Defence, fold.Defence)
		d.Absorption = intmath.Add32(d.Absorption, fold.Absorption)
	}
	return d, worn, nil
}

// unitRowStrings splits a Units row's equipment strings: one with the word
// Shield is a shield, any other a weapon (UNIT-EQUIP-005).
func unitRowStrings(strs []string) (weapons []string, shield string) {
	for _, s := range strs {
		if strings.Contains(s, "Shield") {
			shield = s
		} else {
			weapons = append(weapons, s)
		}
	}
	return weapons, shield
}

// creatureGearCells are the shield and eight armour cells a mod unit template
// gives a creature row, as a person's row spells them; the weapon cell is empty
// because a creature's weapon is its own string. The second answer is the
// bag.
func creatureGearCells(g mod.RowGear) ([]string, []string) {
	cells := make([]string, cellCount)
	if g.Shield != nil {
		cells[cellShield] = *g.Shield
	}
	for i, a := range g.Armour {
		if cellArmorFrom+i < cellCount {
			cells[cellArmorFrom+i] = a
		}
	}
	return cells, g.Pack
}

// RowCardDamage is another player's card pair for Units row index: no weapon
// (R2-ENGINE-5887). ok is false where rows are not kept in bytes.
func RowCardDamage(t *Table, index int) (base, spread int32, ok bool) {
	if t == nil || !t.creatureDifficulty().ByteDamage {
		return 0, 0, false
	}
	_, d, ok := unitRowDef(t.units(), index)
	if !ok {
		return 0, 0, false
	}
	if d.DamageUnstored {
		d.DamageBase, d.DamageSpread = t.creatureDifficulty().UnstoredDamage[0], t.creatureDifficulty().UnstoredDamage[1]
	}
	d, _ = d.ByteStoredDamage(nil)
	return d.DamageBase, d.DamageSpread, true
}

// unitRowPositions is what a unit of the Units row at index wears in added
// places: the cells of the open mods' unit template, which alone name them.
func unitRowPositions(t *Table, index int) []sim.Position {
	g, ok := t.Mods.Gear[GearTarget{Creature: true, Row: index}]
	if !ok {
		return nil
	}
	cells, _ := creatureGearCells(g)
	_, _, _, _, positions, _ := wearRowCells(cells, anyWearer, t)
	return positions
}

// UnitRowCarried is what the open mods' unit template puts in the bag of a unit
// of the Units row at index: the bag items, then what its shield and armour
// cells have no slot for.
func UnitRowCarried(t *Table, index int) []sim.ItemInstance {
	g, ok := t.Mods.Gear[GearTarget{Creature: true, Row: index}]
	if !ok {
		return nil
	}
	cells, pack := creatureGearCells(g)
	_, carried, _, _ := wearRowItems(cells, anyWearer, t)
	return appendBag(carried, pack, t)
}

// appendBag adds the items names spell, those the item tables know, to carried.
func appendBag(carried []sim.ItemInstance, names []string, t *Table) []sim.ItemInstance {
	for _, name := range names {
		if item, ok := ItemByModName(name, t); ok {
			carried = append(carried, item)
		}
	}
	return carried
}

func wornFromWeaponItem(item sim.ItemInstance) [sim.EquipSlots]sim.ItemInstance {
	var worn [sim.EquipSlots]sim.ItemInstance
	if slot, ok := data.EquipSlotFor(CodeOf(item)); ok {
		worn[slot-1] = item.Clone()
	}
	return worn
}

// startingLoadout retains the prior Human-row policy. Units use their held
// weapon directly; a zero Suitable value suppresses its death drop instead.
func startingLoadout(_ string, w *data.Weapon, t *Table, worn [sim.EquipSlots]sim.ItemInstance) [sim.EquipSlots]sim.ItemInstance {
	if !carriable(w, t) {
		worn[cellWeapon] = sim.ItemInstance{}
	}
	return worn
}

// weaponCarrySlot is the Weapons row's own column ITEM-DEATH-012 gates the
// SLOT 1 unequip on: `L04625` pushes `0xf` and compares the answer against
// zero, and a weapon whose column is zero is never taken off the body. It is
// a runtime column number, i.e. the parameter array's own index, so it is the
// column the file's title array names one to its right — `sutableFor`, a
// mask over the classes that may use the weapon (ITEM-SUIT-035): a weapon
// suitable for nobody is not dropped at death.
const weaponCarrySlot = 0xf

const weaponHandsColumn = 0xe

// weaponHands reads w's authored Hands cell. A nil weapon, an absent weapons
// collection and a short row report no value; each caller decides whether its
// own rule is positive or negative.
func weaponHands(w *data.Weapon, t *Table) (int32, bool) {
	if w == nil {
		return 0, false
	}
	_, _, weapons, ok := t.items()
	if !ok {
		return 0, false
	}
	row := int(w.Row)
	if row < 0 || row >= weapons.Len() {
		return 0, false
	}
	p := weapons.EntryParams(row)
	if len(p) <= weaponHandsColumn {
		return 0, false
	}
	return p[weaponHandsColumn], true
}

// WeaponBlocksShield is the inverse view of WeaponAllowsShield: a weapon of
// the decoded Hands=2 population cannot share the held slots with a shield.
func WeaponBlocksShield(code data.ItemCode, t *Table) bool {
	return !WeaponAllowsShield(code, t)
}

// carriable applies only to Human-row starting loadouts. A missing Suitability
// column keeps the existing carried-item behaviour.
func carriable(w *data.Weapon, t *Table) bool {
	if w == nil {
		return false
	}
	_, _, weapons, ok := t.items()
	if !ok {
		return false
	}
	row := int(w.Row)
	if row < 0 || row >= weapons.Len() {
		return true
	}
	p := weapons.EntryParams(row)
	if len(p) <= weaponCarrySlot {
		return true
	}
	return p[weaponCarrySlot] != 0
}

// definitionForHuman builds the definition a humans-band placement resolved to,
// or reports that it resolved to none.
//
// Only a humans-band arm that REACHED AN ENTRY yields one. Which of the three
// rungs found it says nothing about what the entry is worth, so there is no test
// of the arm here beyond its not being the units one — the ladder's whole job
// was to pick an entry and it has finished.
//
// THE DIFFICULTY DOES NOT APPEAR, and that is the requirement rather than an
// omission. The thing being reconstructed steps over the entire three-way
// adjustment for this class, so the setting reaches this arm by there being
// no call rather than by an arm that computes nothing.
//
// A row this contract cannot read is refused by name and takes the world with
// it, exactly as a units row carrying an unmodelled damage arm does: a person
// shipped with half a definition is the failure this whole story exists to
// remove.
// IT ALSO HANDS BACK THE STARTING WORN SET AND ITS CONTAINER OVERFLOW
// (0128, widening the starting-equipment hotfix), definitionFor's own two
// results one band over — plus wep, the weapon pointer, for the same
// reason it always has: this band's caller still folds it into a combat
// block itself, the units band folds inside definitionFor and this one
// does not, so the results are the same resolution read twice, not two
// resolutions.
//
// WearRow READS ALL TEN CELLS, unlike unitWeapon's one — a person's row
// names a shield and eight armour cells beside his weapon, and this band is
// the only one that ever resolves them, on this contract's own ground: a
// units row carries none of the three.
func definitionForHuman(u alm.Unit, t *Table, resolved ...Resolution) (def data.HumanDef, w *data.Weapon, worn [sim.EquipSlots]sim.ItemInstance, carried []sim.ItemInstance, ok bool, err error) {
	r := Resolve(u, t)
	if len(resolved) > 0 {
		r = resolved[0]
	}
	if r.Arm == ArmUnits || !r.Found() {
		return data.HumanDef{}, nil, [sim.EquipSlots]sim.ItemInstance{}, nil, false, nil
	}
	c := t.humans()
	d, err := data.NewHumanDef(c.EntryName(r.Index), c.EntryParams(r.Index))
	if err != nil {
		return data.HumanDef{}, nil, [sim.EquipSlots]sim.ItemInstance{}, nil, false, err
	}
	if skipsGear(u, r) {
		return d, nil, [sim.EquipSlots]sim.ItemInstance{}, nil, true, nil
	}
	worn, rawCarried, wep, err := HumanRowEquipment(c.EntryStrings(r.Index), rowMage(d), t)
	if err != nil {
		return data.HumanDef{}, nil, [sim.EquipSlots]sim.ItemInstance{}, nil, false, err
	}
	if g, geared := t.Mods.Gear[GearTarget{Row: r.Index}]; geared {
		rawCarried = appendBag(rawCarried, g.Pack, t)
	}
	worn = placedPersonWorn(worn, r.BuiltAsHero(u, t), t)
	return d, wep, worn, rawCarried, true, nil
}

// placedPersonWorn is a placed person's row worn set as his template equip
// gives it: the equip builds the worn Weapon's Spell. A Hero placement is
// built without the equip in the first game.
func placedPersonWorn(worn [sim.EquipSlots]sim.ItemInstance, hero bool, t *Table) [sim.EquipSlots]sim.ItemInstance {
	if _, _, spell := worn[cellWeapon].CastSpell(); spell && (!hero || t.CarriedWornSpellBuild) {
		worn[cellWeapon] = SourceEquippedItem(worn[cellWeapon], t)
	}
	return worn
}

// HumanRowEquipment resolves one Humans row's own complete starting
// equipment. It preserves item effects and the row's own weapon, including a
// castSpell attachment. GeneratedWornSet is the separate character-generation
// path that replaces the row's weapon with a chosen weapon. mage is the class
// of the person who wears it.
func HumanRowEquipment(cells []string, mage bool, t *Table) (worn [sim.EquipSlots]sim.ItemInstance, carried []sim.ItemInstance, weapon *data.Weapon, err error) {
	rawWorn, carried, weapon, err := wearRowItems(cells, personWearer(mage), t)
	if err != nil {
		return worn, nil, nil, err
	}
	return startingLoadout("", weapon, t, rawWorn), carried, weapon, nil
}

func rowMage(d data.HumanDef) bool {
	dir, _ := data.FigureFor(d.TypeID, d.Face, d.Gender)
	return dir.Mage()
}

// HumanRowMage reports whether Humans row index is a mage's.
func HumanRowMage(index int, t *Table) bool {
	c := t.humans()
	if c == nil || index < 0 || index >= c.Len() {
		return false
	}
	d, err := data.NewHumanDef(c.EntryName(index), c.EntryParams(index))
	return err == nil && rowMage(d)
}

// GeneratedWornSet is a GENERATED character's own worn-set resolution (AC-1,
// AC-2, AC-15, plan D-4): his base archetype row's ten equipment cells, with
// the weapon character generation handed him substituted for the row's own
// weapon cell, resolved through the SAME two functions a PLACED person's row
// already resolves through, one band up.
//
// IT DOES NOT RE-IMPLEMENT WearRow OR startingLoadout, AND IT WRITES NO CODE
// INTO A SLOT ITSELF: cells is copied into a row of cellCount cells —
// never fewer, so a shorter slice still reaches every position WearRow reads
// by — the copy's weapon cell (cellWeapon, the SAME named cell WearRow
// already keys the weapon class on, not a slot number chosen here) is
// overwritten with weapon, and the whole ten then go through WearRow exactly
// as definitionForHuman's row does, and through startingLoadout exactly as
// definitionForHuman already applies it.
//
// STARTINGLOADOUT'S OWN TEMPLATE-NAME GATE IS PASSED THE EMPTY STRING,
// NEVER A ROW'S NAME: a generated character has no template name at all —
// that gate is ITEM-DEATH-012's own corpse rule, and this function builds
// no corpse — so handing it a name here would apply a placement's rule to
// a character who was never placed.
func GeneratedWornSet(cells []string, weapon string, mage bool, t *Table) (worn [sim.EquipSlots]uint16, carried []uint16) {
	items, carriedItems := GeneratedWornItems(cells, weapon, mage, t)
	for i := range sim.Worn(&items) {
		worn[i] = items[i].Code
	}
	for _, item := range carriedItems {
		carried = append(carried, item.Code)
	}
	return worn, carried
}

// GeneratedWornItems is GeneratedWornSet's resolution as item instances: the
// weapon cell may carry effects (a castSpell staff), and the instance keeps
// them where the code alone cannot.
func GeneratedWornItems(cells []string, weapon string, mage bool, t *Table) (worn [sim.EquipSlots]sim.ItemInstance, carried []sim.ItemInstance) {
	row := make([]string, cellCount)
	copy(row, cells)
	row[cellWeapon] = weapon

	rawWorn, carried, wep, _ := wearRowItems(row, personWearer(mage), t)
	return startingLoadout("", wep, t, rawWorn), carried
}

// SpeakerOutfit is the worn set the row behind one dialogue speaker record
// states: the ten equipment cells of a `Humans` row, resolved through the
// SAME WearRow and startingLoadout a PLACED person of that row already goes
// through, so a speaker dressed by this function wears exactly what a
// placement of the same row wears — including the shield gate.
//
// THE ROW IS THE SECTION'S OWN WHERE IT NAMES ONE. sub is the `npc<n>`
// subscript; t.npc() is the same lookup a type-6 npc-arm placement resolves
// through (`MISSION-ARM-006`), and the row it names is found by server id
// exactly as that arm finds it. Mission 40's `npc25` therefore reaches
// `Humans` row 42, `PC_Paladin`, and its seven cells (`DLG-DRESS-024`).
//
// OTHERWISE THE ARCHETYPE ROW THE RECORD'S OWN TWO FLAGS CHOOSE, through
// data.ChargenBase — the one place this tree turns a (mage, female) pair
// into a shipped row, and the row a GENERATED character of that archetype
// starts from. 82 of the 105 shipped sections name no definition id at all,
// so this arm is the ordinary case rather than the exotic one.
//
// A ROW THAT DRESSES HIM IN NOTHING FALLS THROUGH TO THE ARCHETYPE ROW TOO,
// and that arm exists because the shipped collection uses it. Measured over
// the EN install, 53 records compose a figure and seven of them name a row
// of their own whose ten equipment cells are all empty — `PC_Treyrack`,
// `PC_Lakhlana`, `M10_Witch`, `M30_Healer`, `M40_Hima`, `M151_Lord` and
// `M71_PoorGuy`. The archetype rows are dressed: `PC_Danath` fills slots 1,
// 7 and 12, which is a dressed figure with no helmet.
//
// IT IS A TOOL'S REPORT, asked by `cmd/wearcheck` and tests. The game draws a
// synthesised speaker bare (`DLG-SPEAKER-022`) and a live speaker in what the
// world says he wears.
//
// carried is dropped rather than returned: a synthesised speaker has no
// container, and the overflow a row's cells cost belongs to a person who
// exists.
//
// ok MEANS "THIS BUILD DRESSED HIM", not "a row was found": a table naming no
// row and a table whose every candidate row is empty answer alike, because the
// caller has the same thing to do about both — compose the bare figure, which
// is the original's own picture. row names the entry the worn set came off,
// for a report that has to say where an outfit came from; it is the empty
// string exactly when ok is false.
func SpeakerOutfit(sub int32, mage, female bool, t *Table) (worn [sim.EquipSlots]uint16, row string, ok bool) {
	c := t.humans()
	if c == nil {
		return worn, "", false
	}
	if sid, named := t.npc().ServerID(sub); named {
		if i := data.FindHumanByServerID(c, sid); i != data.NotFound {
			if w, name := rowOutfit(c, i, t); !itemEquipmentEmpty(w) {
				return itemEquipmentCodes(w), name, true
			}
		}
	}
	if _, i, found := data.ChargenBase(c, mage, female); found {
		if w, name := rowOutfit(c, i, t); !itemEquipmentEmpty(w) {
			return itemEquipmentCodes(w), name, true
		}
	}
	return worn, "", false
}

// RowOutfit is Humans row index's own worn set, as a placement of that row
// wears it; zero for an index the table does not hold.
func RowOutfit(index int, t *Table) data.Equipment {
	c := t.humans()
	if c == nil || index <= 0 || index >= c.Len() {
		return data.Equipment{}
	}
	worn, _ := rowOutfit(c, index, t)
	return EquipmentOf(worn)
}

// rowOutfit is one Humans row's own worn set and its name, through the two
// functions definitionForHuman already puts a placed person's row through.
func rowOutfit(c data.Collection, index int, t *Table) ([sim.EquipSlots]sim.ItemInstance, string) {
	name := c.EntryName(index)
	rawWorn, _, wep, _ := wearRowItems(c.EntryStrings(index), personWearer(HumanRowMage(index, t)), t)
	return startingLoadout(name, wep, t, rawWorn), name
}

const (
	cellWeapon    = 0
	cellShield    = 1
	cellArmorFrom = 2
	cellCount     = 10
)

// WearRow turns one row's ten equipment cells into the worn set they arm,
// the container overflow they cost, and the weapon pointer the combat fold
// still needs. It REPLACES firstWeapon rather than standing beside it:
// firstWeapon's own "first cell that resolves wins" predicate had nothing
// left to do once every cell is read by POSITION instead — the fact that
// an empty cell costs nothing and is never mistaken for a name that failed
// is the one firstWeapon's own doc recorded that is still true, and it still
// holds here, for all ten cells rather than one.
//
// IT IS THE ONLY PLACE THE CELL -> CLASS -> SLOT MAP IS WRITTEN. Cell 0
// resolves as a weapon into slot 1; cell 1 resolves as a shield into slot 2
// alone or beside a weapon that leaves a hand free, and into the container
// beside one that does not; cells 2 through 9 each resolve as armour, into
// the slot its OWN ROW names (data.EquipSlotFor on the resolved code, never
// the cell index) or into the container when that slot is not one of the
// twelve. AN EMPTY CELL IS SKIPPED and A NAME THAT RESOLVES TO NO ROW IS
// DROPPED — neither worn nor carried: t.items(), t.shieldItems() and
// t.armorItems() all answer a missing collection the same way a resolver
// answers a name with no row, so a table naming a class nowhere refuses every
// cell of that class exactly as a name this build cannot parse does.
//
// CELLS RUN IN ASCENDING ORDER AND THE LOOP CANNOT BE REORDERED: the shield
// step reads slot 1 exactly as cell 0 left it in worn, which is what lets
// the compatibility gate inspect the resolved weapon already worn rather
// than the row's raw name a second time.
//
// THE WEAPON POINTER RIDES BESIDE THE WORN SET rather than being searched
// for again: definitionForHuman's own caller folds it into a combat block,
// and it is the SAME resolution — cell 0's — that armed slot 1, not a
// second search over the row (plan D-2).
//
// NO DAMAGE, NO DEFENCE, NO ABSORPTION MOVES HERE: this function writes item
// codes into a slot array and a container slice, nothing else — what a
// worn piece contributes to any derived number is not decoded and this
// function does not touch one.
func WearRow(names []string, mage bool, t *Table) (worn [sim.EquipSlots]uint16, carried []uint16, weapon *data.Weapon, cells [cellCount]WornCell) {
	wornItems, carriedItems, weapon, cells, _, _ := wearRowCells(names, personWearer(mage), t)
	for i := range sim.Worn(&wornItems) {
		worn[i] = wornItems[i].Code
	}
	for _, item := range carriedItems {
		carried = append(carried, item.Code)
	}
	return worn, carried, weapon, cells
}

// WornCell says what became of one cell of a Humans row: its piece is worn at
// Slot, or Carried in the container, Displaced when a later piece took its
// slot and Unsuited when his class may not wear it, or dropped with Err. An
// empty cell is the zero value.
type WornCell struct {
	Slot                         int
	Carried, Displaced, Unsuited bool
	Err                          error
}

var (
	errNoWeaponTable = errors.New("no Shapes, Materials or Weapons collection installed")
	errNoShieldTable = errors.New("no Shapes, Materials or Shields collection installed")
	errNoArmorTable  = errors.New("no Shapes, Materials or Armors collection installed")
	errNoEquipSlot   = errors.New("its own code names no equip slot")
)

func wearRowItems(names []string, who rowWearer, t *Table) (worn [sim.EquipSlots]sim.ItemInstance, carried []sim.ItemInstance, weapon *data.Weapon, err error) {
	worn, carried, weapon, _, _, err = wearRowCells(names, who, t)
	return worn, carried, weapon, err
}

// RowPositions is what a person of the cells' row wears in the places the mods
// add beside the twelve slots.
func RowPositions(cells []string, mage bool, t *Table) []sim.Position {
	_, _, _, _, positions, _ := wearRowCells(cells, personWearer(mage), t)
	return positions
}

type equipmentRow [cellCount]equipmentCell

// wearRowCells is the one reader of a row's ten cells. An item of an added
// place goes to its place by the rules of a slot: a class that may not wear it
// carries it, and a later item of a place puts the earlier one in the bag.
func wearRowCells(names []string, who rowWearer, t *Table) (worn [sim.EquipSlots]sim.ItemInstance, carried []sim.ItemInstance, weapon *data.Weapon, cells [cellCount]WornCell, positions []sim.Position, err error) {
	var row equipmentRow
	for i, name := range names[:min(len(names), len(row))] {
		if name != "" {
			row[i] = itemHead(name, t, shownLast)
		}
	}
	return row.wear(who, t)
}

func (row *equipmentRow) wear(who rowWearer, t *Table) (worn [sim.EquipSlots]sim.ItemInstance, carried []sim.ItemInstance, weapon *data.Weapon, cells [cellCount]WornCell, positions []sim.Position, err error) {
	// displace empties the cell of a piece whose place a later one takes.
	displace := func(i, slot int) {
		for j := range cells[:i] {
			if cells[j].Slot == slot {
				cells[j] = WornCell{Carried: true, Displaced: true}
			}
		}
	}
	wearAdded := func(i int, item sim.ItemInstance, place mod.WearPosition) {
		if !who.wears(item, t) {
			carried, cells[i].Carried, cells[i].Unsuited = append(carried, item), true, true
			return
		}
		if old := sim.Positioned(positions, place.Slot); !old.Empty() {
			carried = append(carried, old)
			displace(i, place.Slot)
		}
		positions = sim.WithPosition(positions, sim.Position{Key: place.Key, Slot: place.Slot, Item: item})
		cells[i].Slot = place.Slot
	}
	if row[cellWeapon].raw != "" {
		at := &cells[cellWeapon]
		at.Err = errNoWeaponTable
		if _, _, _, ok := t.items(); ok {
			w, item, resolveErr := row[cellWeapon].weapon(t)
			at.Err = resolveErr
			if resolveErr == nil && !who.wears(item, t) {
				carried, at.Carried, at.Unsuited = append(carried, item), true, true
			} else if resolveErr == nil {
				weapon = &w
				if slot, ok := data.EquipSlotFor(w.Code); ok {
					worn[slot-1], at.Slot = item, slot
				} else {
					at.Err = errNoEquipSlot
				}
			} else if strings.Contains(row[cellWeapon].raw, "{") {
				return worn, nil, nil, cells, nil, resolveErr
			}
		}
	}

	if row[cellShield].raw != "" {
		at := &cells[cellShield]
		at.Err = errNoShieldTable
		if _, _, _, ok := t.shieldItems(); ok {
			s, item, resolveErr := row[cellShield].shield(t)
			at.Err = resolveErr
			if resolveErr == nil {
				if m, added := PositionFor(t, item.Code); added {
					wearAdded(cellShield, item, m.Position)
				} else if slot, ok := data.EquipSlotFor(s.Code); !ok {
					at.Err = errNoEquipSlot
				} else if who.wears(item, t) && (worn[cellWeapon].Empty() || WeaponAllowsShield(CodeOf(worn[cellWeapon]), t)) {
					worn[slot-1], at.Slot = item, slot
				} else {
					carried, at.Carried, at.Unsuited = append(carried, item), true, !who.wears(item, t)
				}
			} else if strings.Contains(row[cellShield].raw, "{") {
				return worn, nil, weapon, cells, nil, resolveErr
			}
		}
	}

	_, _, _, ok := t.armorItems()
	for i := cellArmorFrom; i < cellCount; i++ {
		if row[i].raw == "" {
			continue
		}
		at := &cells[i]
		if !ok {
			at.Err = errNoArmorTable
			continue
		}
		a, item, resolveErr := row[i].armor(t)
		if resolveErr != nil {
			at.Err = resolveErr
			if strings.Contains(row[i].raw, "{") {
				return worn, nil, weapon, cells, nil, resolveErr
			}
			continue //
		}
		if m, added := PositionFor(t, item.Code); added {
			wearAdded(i, item, m.Position)
		} else if slot, ok := data.EquipSlotFor(a.Code); ok && who.wears(item, t) {
			// The piece a later one displaces goes into the container
			// (ITEM-HUMEQ-030).
			if !worn[slot-1].Empty() {
				carried = append(carried, worn[slot-1])
				displace(i, slot)
			}
			worn[slot-1], at.Slot = item, slot
		} else {
			carried, at.Carried, at.Unsuited = append(carried, item), true, ok
		}
	}

	return worn, carried, weapon, cells, positions, nil
}

// unitReach is unitWeapon's own shape over a different question: not "what
// does this row carry" but "how far does it reach", so it takes WeaponRange
// in the place ResolveWeapon stands above — the same three-collection
// guard and the same skip of an empty cell. Reach starts at the
// constructor's 1 and every resolving weapon adds its range minus 1, as the
// original's equip does (ITEM-WEAPCOL-021, UNIT-COMBAT-006). A table that
// takes the last weapon alone takes the earlier term back first.
func unitReach(names []string, t *Table) int32 {
	shapes, materials, weapons, ok := t.items()
	if !ok {
		return 1
	}
	reach := int32(1)
	for _, n := range names {
		if n == "" {
			continue
		}
		r, ok := data.WeaponRange(n, shapes, materials, weapons)
		head, _, _ := itemCellParts(n)
		if x, named := thingByName(head, t); named {
			w, err := data.WeaponFromCode(x.Code, shapes, materials, weapons)
			r, ok = w.Range, err == nil
		}
		if ok {
			if t.LastWeaponReach {
				reach = 1
			}
			reach += r - 1
		}
	}
	return reach
}

func unitWeaponItem(names []string, t *Table) (*data.Weapon, sim.ItemInstance, error) {
	if _, _, _, ok := t.items(); !ok {
		return nil, sim.ItemInstance{}, nil
	}
	for _, name := range names {
		if name == "" {
			continue
		}
		weapon, item, err := itemHead(name, t, shownLast).weapon(t)
		if err != nil {
			if strings.Contains(name, "{") {
				return nil, sim.ItemInstance{}, err
			}
			continue
		}
		return &weapon, item, nil
	}
	return nil, sim.ItemInstance{}, nil
}

// rosterTemplate is the PartyMember a placement would become if it crossed a
// mission boundary: the person row's four statistics, its profile, its
// spellbook, its weapon and its own name, with the placement's class key and
// a stable identity built from the entity id it was minted with.
//
// IT IS ONLY THE MINT'S INPUTS. Nothing here describes what has happened to the
// actor — no health, no experience, no pack and no worn set — because all of
// that is read off the live entity at the boundary and folded into a Carry.
// This half is what the entity cannot say and the boundary cannot recover.
//
// THE IDENTITY IS THE RUNTIME ID HE JOINED UNDER (0159 D-11), written out
// rather than left to OwnParty's inference, so it does not depend on where in
// the party he ends up. The original keeps a handed-over actor's runtime id
// across the boundary; this is that id in the one form this tree carries
// identity in.
//
// A PLACEMENT THAT TOOK THE SCENARIO NPC ARM ALSO CARRIES THAT RECORD'S OWN
// SUBSCRIPT, which is the field the town screen's figure lookup and the
// localized-name lookup already key on. A placement that took either of the
// other two person arms carries zero there, which is what every character not
// created from an npc record already carries.
//
// He is a PERSISTENT ROSTER MEMBER AND NOT A PRIMARY CHARACTER: PlayerCharacter
// is set, StartingHero is not, Temporary is not, and no mercenary type is
// written. The hand-over routine performs neither of the two writes that would
// make him primary — it writes no primary-character pointer and allocates no
// fresh runtime id — so nothing here may claim he is one.
//
// ok IS FALSE FOR EVERY PLACEMENT THAT RESOLVED THROUGH A CREATURE ROW OR
// THROUGH NOTHING. There is no person row to template from, and neither can
// cross the boundary anyway.
func rosterTemplate(u alm.Unit, t *Table, id sim.EntityID, rows ...int) (PartyMember, bool) {
	r := Resolve(u, t)
	if len(rows) > 0 {
		if t == nil || t.Humans == nil || rows[0] < 1 || rows[0] >= t.Humans.Len() {
			return PartyMember{}, false
		}
		r = Resolution{Arm: ArmServerID, Index: rows[0]}
	}
	d, w, worn, carried, ok, err := definitionForHuman(u, t, r)
	if err != nil || !ok {
		return PartyMember{}, false
	}
	dir, face := placedFigure(u, r, d, t)
	// The statistics carry the record's stat stores. The skill levels stay
	// the row's: the skill stores reach the live levels, not the trained base.
	hero := humanWithTailStats(d, u.Tail).Hero()
	hero.AuthoredSpeed, hero.AuthoredSight = int32(u.Tail.Speed), int32(u.Tail.Sight)
	hero.AuthoredHealthMax, hero.AuthoredManaMax = int32(u.Tail.HealthMax), int32(u.Tail.ManaMax)
	name := t.humans().EntryName(r.Index)
	p := PartyMember{
		ID:                 fmt.Sprintf("join:%d", uint32(id)),
		Name:               name,
		PlayerCharacter:    true,
		Class:              d.TypeID,
		Mage:               dir.Mage(),
		Profile:            d.Profile(),
		FigureDir:          string(dir),
		FigureFace:         face,
		Hero:               hero,
		KnownSpells:        d.KnownSpells,
		Worn:               itemEquipmentCodes(worn),
		Carried:            itemInstanceCodes(carried),
		WornItems:          cloneItemEquipment(worn),
		CarriedItems:       cloneItemInstances(carried),
		Weapon:             w,
		SuppressCorpseLoot: SuppressesCorpseLoot(name),
	}
	if !skipsGear(u, r) {
		p.Positions = RowPositions(t.humans().EntryStrings(r.Index), p.Mage, t)
	}
	_, p.MainSkill = RowActorKind(true, r.Index, t)
	p.Profile.Female = femaleCaps(p, t)
	if r.Arm == ArmNPC {
		p.CompanionNPC = int(u.ClassSubID)
	}
	return p, true
}

// femaleCaps reports whether p's statistics are capped as a woman's: by the
// type a SAVE writes for p, as a LOAD reads it (R2-ENGINE-290).
func femaleCaps(p PartyMember, t *Table) bool {
	return t.ClassStatCaps && data.FemaleTypeID(p.ServerTypeID())
}

// personRowName is the name of the row a person placement resolved to — the
// template name the collection itself stores, which is the only name this tier
// has for a placement. A localized display name, where an install ships one, is
// resolved a tier up off CompanionNPC.
func personRowName(u alm.Unit, t *Table) string {
	r := Resolve(u, t)
	if r.Arm == ArmUnits || !r.Found() {
		return ""
	}
	return t.humans().EntryName(r.Index)
}

func TableRules(t *Table) sim.Rules { return t.rules() }

// deathItem is a Units row's death item columns as an actor holds them:
// none unless the game's units roll one.
func (t *Table) deathItem(d data.UnitDef) sim.DeathItemRoll {
	if t == nil || !t.UnitDeathItems {
		return sim.DeathItemRoll{}
	}
	return sim.DeathItemRoll{Chance: d.ItemChance, Min: d.ItemMin, Max: d.ItemMax, Mask: uint32(d.ItemMask)}
}

// deathItemDraw is the table's draw of the things a mission makes: what a death
// drops and what lies in a random sack. Each is built by the item constructor,
// as a thing the console gives, so it weighs from the moment it lies there.
func (t *Table) deathItemDraw() sim.DeathItemDraw {
	if t.DeathItems == nil {
		return nil
	}
	return func(roll sim.DeathItemRoll, rnd func() int) []sim.ItemInstance {
		items := t.DeathItems(roll, rnd)
		for i := range items {
			items[i] = completePotion(SourceConstructedItem(items[i], t), t)
		}
		return items
	}
}

// bindTableInputs binds only the table when m is nil.
func (t *Table) bindTableInputs(w *sim.World, m *alm.Map) {
	w.SetRules(t.rules())
	var build sim.BuildRules
	if t != nil {
		w.SetDeathItemDraw(t.deathItemDraw())
		build = t.Build
	}
	if m != nil {
		bindSessionInputs(&build, m)
	}
	w.SetBuildRules(build)
	if t != nil {
		w.SetScriptWords(NewScriptWords(t))
	}
}

// bindSessionInputs adds the session map, team owners and start cells.
func bindSessionInputs(build *sim.BuildRules, m *alm.Map) {
	build.SessionMap = sessionMap(m)
	if build.GameType == sim.GameTeamplay {
		marks := RosterMarks(m)
		build.TeamOwners = [2]uint32{marks.Red, marks.Blue}
		// Team n starts on the script's start cell n (R2-ENGINE-5863); a cell
		// with a zero coordinate names no place.
		cells := slices.DeleteFunc(DropCells(m), func(c Cell) bool { return c.X == 0 || c.Y == 0 })
		if len(cells) >= len(build.StartCells) {
			for t := range build.StartCells {
				build.StartCells[t] = sim.CellPoint{X: cells[t].X, Y: cells[t].Y}
			}
		}
	}
}

// rules is the table's rules; a nil table runs under the original game's.
func (t *Table) rules() sim.Rules {
	if t == nil {
		return sim.Rules{}
	}
	r := t.Rules
	if t.SchoolPoolExperience {
		r = r.WithSchoolPoolExperience()
	}
	if t.ClassStatCaps {
		r = r.WithClassStatCaps()
	}
	if t.Build.InnSkillUnfloored {
		r = r.WithUnflooredSkill()
	}
	return r
}

// ModClassName identifies a saved class.
type ModClassName struct {
	Mod string `json:"mod,omitempty"`
	Key string `json:"key,omitempty"`
	Row int    `json:"row,omitempty"`
	// Name is what the player sees; it is no part of the identity.
	Name string `json:"name,omitempty"`
}

// ClassTables answer for the class numbers of the installed tables. StandIn is
// a creature of the base game.
type ClassTables interface {
	Missing(building bool, id, row int) bool
	StandIn() (id, row int)
}

// ModContext is the mod set a session runs under.
type ModContext struct {
	UnitNames, BuildingNames map[int]ModClassName
	// Classes are set for a LOAD alone; nil takes every number for a known one.
	Classes ClassTables
	// Set is the resolved mod set; empty when no mod is active.
	Set mod.Set
	// AcceptUnmarked is the player's old word for saves without a mod mark.
	// They all load, so nothing reads it.
	AcceptUnmarked bool
	// Items are the items the mods added to the item tables.
	Items         []ModItem
	WearPositions map[string]mod.WearPosition
	// ItemCodes records each added item row in allocation order for map moves.
	ItemCodes []ModItemCode
	// HeldWeaponRows marks by row number the added weapon rows whose tiers or
	// materials keep them to some pairs only.
	HeldWeaponRows map[int]bool
	// Things are the finished things the mods name; nil for none.
	Things *Things
	// Creatures are the scripts' words of the creatures the mods bring, by
	// their Units row.
	Creatures map[int]ModCreature
	// BuildingWords are the mods' words for the structure classes they add, by
	// class id.
	BuildingWords map[int]string
	// Characters are the characters the mods edited, for the names the panels
	// show.
	Characters []ModCharacter
	// Hires are the names of the mods' own hires, by hire number, in the
	// install's bytes.
	Hires map[int]string
	// Gear is the weapon, shield, armour and bag the mods' unit templates give a
	// creature row, and the bag they give a person's row.
	Gear map[GearTarget]mod.RowGear
	// Catalog is the character catalog the mods merged over the install's
	// npc.reg records; nil when no mod's characters file made one.
	Catalog []mod.Character
	// Companions are the join conditions the mods declare.
	Companions mod.CompanionData
	Spells     mod.SpellData
	// SpellIcons are the book icons the mods' spell rows give, by the game's
	// spell number; the book draws one over the spell's cell.
	SpellIcons map[uint16]*image.RGBA
	// Bodies is the body list carrying the mods' weapon bodies, the list a
	// save projects a drawn body name through (data.BodyList.SavedBody).
	Bodies data.BodyList
	// Missions are the missions the mods add, played by a guest party.
	Missions mod.MissionData
	// MovedStructures holds the structure class ids this load moved map records to.
	MovedStructures map[uint16]bool
	// Terrain are the tile groups the mods add, each with its land kind and
	// the frames of its strips.
	Terrain mod.TerrainData
	// Globals are the global variables each mod declares; a mission seats
	// the initials of the mod that plays it.
	Globals mod.GlobalData
	// Documents are the document registers each mod declares; a mission
	// seats those of the mod that plays it.
	Documents mod.DocumentData
}

// HeldPairMissing reports that code names a pair of an added weapon row that
// its tiers or materials keep out of the row's masks. A row not held answers
// false.
func (t *Table) HeldPairMissing(code data.ItemCode) bool {
	if t == nil || t.Weapons == nil || code.Family() != data.ItemWeapon {
		return false
	}
	row, shape := code.D(), code.C()
	if !t.Mods.HeldWeaponRows[row] || shape >= data.ShopShapes || row >= t.Weapons.Len() {
		return false
	}
	if code.Own() != 0 {
		return !slices.Contains(data.OwnMaterialsOf(t.Weapons, row, shape), code.A())
	}
	masks, ok := t.Weapons.(data.MaskTable)
	if !ok {
		return false
	}
	return data.MaskOf(masks.EntryRaw(row), shape)&(1<<uint(code.A())) == 0
}

// ModItemCounter names the allocator counter that gave an added item its code.
type ModItemCounter uint8

const (
	ModItemCounterArmor ModItemCounter = iota + 1
	ModItemCounterShield
	ModItemCounterWeapon
	ModItemCounterCarried
)

// ModItemCode records one added item row in allocation order: its counter,
// its runtime code, its row key and the mod that owns the row.
type ModItemCode struct {
	Counter ModItemCounter
	Code    uint16
	Key     string
	Mod     string
}

// ModItem is an item a mod added, in the form the save writer and the shop
// read. A save holds the stand-in code in the item's place; Code is the item's
// own.
type ModItem struct {
	Mod, Key string
	// Code and Row are the item's own code and its row in the item table.
	Code uint16
	Row  uint8
	// Own is the number of a material the mod adds: the entry is the material
	// itself, with no code, and ModItemOf the item of it a code names.
	Own           uint16
	MaterialPlace int
	// Word is the shown word of that material, in its first form.
	Word string
	// Material and MaterialMod are the key of the own material of an item
	// ModItemOf answers and the mod that adds it.
	Material, MaterialMod string
	// StandInCode and StandInRow are the original item a save holds instead.
	StandInCode uint16
	StandInRow  uint8
	// Price is the shop price of one unit; Stock puts one unit on every shop's
	// armour shelf.
	Price    int32
	Stock    bool
	Position mod.WearPosition
	// Treasure marks a sell-only carried item: no shop shelves it, and a
	// save holds its own code, as no original item stands in for it.
	Treasure bool
	// Register is the document register a folder item is, 0 for any other
	// item. A folder is a treasure of price 0 whose use opens its register.
	Register int32
}

// ItemCode is the item's whole code.
func (m ModItem) ItemCode() data.ItemCode { return data.WideCode(m.Code, m.Own) }

// FolderKey is the item key of the folder of register id: no treasure key
// holds a dot, so it names no other item of its mod.
func FolderKey(id int32) string { return fmt.Sprintf("register.%d", id) }

// GearTarget names a definition row of a unit template: a Units row when
// Creature, else a Humans row.
type GearTarget struct {
	Creature bool
	Row      int
}
