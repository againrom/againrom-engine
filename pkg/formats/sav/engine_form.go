package sav

import (
	"bytes"
	"fmt"
	"slices"
	"strings"

	"againrom/pkg/intmath"
	"againrom/pkg/scriptprofile"
)

// documentForm is how a SAVE writes an engine document in a profile's
// records: the trailer's two words and the field changes, record by record.
type documentForm struct {
	marker, global uint32
	fields         []formField
	// emptyArrays are the state store's array leaves the profile writes
	// with no element.
	emptyArrays []string
	// dropClasses are the classes the profile has no record of.
	dropClasses []string
	// pointer is the class a Building the World holds as a Pointer takes in
	// the profile's records, and the word that class adds.
	pointer formRetype
	// inn is the same for one it holds as an Inn.
	inn formRetype
	// shop writes a Building the World holds as a Shop.
	shop formRetype
	// terrain is the profile's key list and entry map rule; nil keeps the
	// engine's own.
	terrain *terrainForm
	// results and diplomacyHead are session values a rule or the session
	// constructor gives: a result slot past the hundred by index, and the
	// diplomacy block's first bytes.
	results        map[int]int32
	diplomacyHead  []byte
	diplomacyOwner uint32
	// sightBit is the bit of the matrix cell M[owner][viewer] that lets
	// viewer see by owner's bodies; zero where the profile stores none.
	sightBit uint8
	// order is the profile's rule for a Unit record's attack order; nil
	// writes the engine's order code unchanged.
	order *formOrder
	// killBlock is the Player raw member that holds the kill grades, one
	// byte per serverID, and preference the one that holds the preference
	// bytes; empty where the profile holds none.
	killBlock, preference string
}

// formOrder writes a Unit record's attack order with its target: an
// engine order attack whose command key at target names another record of
// the document writes that key into the profile's command block at
// target; any other attack order writes order idle with state and phase
// 0. A Unit record is the one that holds the code, state, phase and from
// raw fields; into is the command block the profile writes.
type formOrder struct {
	code, state, phase, from, into string
	attack, idle, patrol           uint32
	target                         int
	walk                           *formWalk
	// operands are the spans an order's engine command keeps in the
	// profile's, a key only where the document holds its record.
	operands map[uint32][]formOperand
	// casting is the prepared byte of an order under which the unit casts by
	// itself; its operands are written only while the engine's command holds
	// that byte.
	casting map[uint32]byte
}

type formOperand struct {
	at, width int
}

// formWalk is the order of a member walking in a Group of programme
// (R2-ENGINE-541, R2-ENGINE-1074). held is the order code of a walking
// member loaded from an older engine save; a record under neither code keeps
// its own.
type formWalk struct {
	programmeAt         int
	programme, prepared byte
	state, order, held  uint32
}

// walks writes the walk order of each such member whose engine order is
// the walk's.
func (o *formOrder) walks(out *DocumentData) {
	if o == nil || o.walk == nil {
		return
	}
	w := o.walk
	for i := range out.Objects {
		if out.Objects[i].Class != "Player" {
			continue
		}
		for _, g := range out.Objects[i].Groups {
			if ai := o.raw(g, "G3C", w.programmeAt+1); ai == nil || ai[w.programmeAt] != w.programme {
				continue
			}
			for _, refs := range g.RefSlots {
				if refs.Name != "Actors" {
					continue
				}
				for _, m := range refs.Objects {
					if m == 0 || int(m) > len(out.Objects) {
						continue
					}
					r := out.Objects[m-1]
					code, state, command := o.raw(r, o.code, 4), o.raw(r, o.state, 4), o.raw(r, o.into, 9)
					if code == nil || state == nil || command == nil || u32(state, 0) != w.state || u32(code, 0) != w.held && u32(code, 0) != w.order {
						continue
					}
					put32(code, 0, w.order)
					command[8] = w.prepared
				}
			}
		}
	}
}

// terrainForm is how the profile's terrain serializer writes the key list
// and the entry map (R2-SESSION-019, R2-SESSION-310, R2-SESSION-311).
type terrainForm struct {
	// A cell is listed when from <= cell < to and its plane-two byte
	// exceeds above.
	from, to uint16
	above    uint8
	// buckets is the entry map's hash size: entries are written bucket by
	// bucket, (key >> 4) mod buckets.
	buckets int
	// keyAt is where in an entry's rest the entry's own cell key lies.
	keyAt int
	// groundAt and airAt are where in an entry's rest the footprint
	// occupants lie: the entry's ground and air occupant again, as each
	// original mission file holds them. The original's refresh of an entry
	// cell takes plane two's occupancy bits from them (R2-ENGINE-758).
	groundAt, airAt int
	eventAt         int
}

// formRetype writes a record of class from, named in a ProfileKeeps, as
// class to, with one more value where word names it.
type formRetype struct{ from, to, word string }

// ProfileKeeps are values a profile's records hold that the engine's
// records keep in the World: the +0x6c word of each Building the second
// game holds as a Pointer, by Token Identity (R2-ENGINE-603), and the
// sight its session matrix holds.
type ProfileKeeps struct {
	Pointers map[uint32]uint32
	// Inns are the Buildings the second game holds as an Inn, by Token
	// Identity (R2-ENGINE-512).
	Inns map[uint32]uint32
	// Shops is the +0xc0 word of each Building the second game holds as a
	// Shop, by Token Identity (R2-ENGINE-2455).
	Shops map[uint32]uint32
	// Commands is each second-game Unit command's kept fields, by the
	// record's Token Identity.
	Commands map[uint32]CommandKeep
	// Movers is each second-game Unit's mover block and route lists, by the
	// record's Token Identity.
	Movers map[uint32]MoverKeep
	// Damage is the damage base and spread of Unit records, by object number.
	Damage map[Index][2]int32
	// Sees answers whether Player slot viewer sees by the bodies of slot
	// owner, the World's fog; nil sees nothing.
	Sees func(viewer, owner uint32) bool
	// Extra is the records of the profile's list after the Sacks, in order.
	Extra []DocumentRecordData
	// BuildingPlanes gives the plane-one and plane-two byte of a cell whose
	// entry names a Building, from the bytes the engine's document holds;
	// held is false where the World has no building there. nil keeps the
	// document's bytes.
	BuildingPlanes func(cell uint16, static, dynamic byte) (s, d byte, held bool)
	// Players is each Player record's own tables, by its object number.
	Players map[Index]PlayerKeep
	// SessionResults holds the result slots past the first hundred from the
	// World's current state; nil falls back to the profile's defaults.
	SessionResults []int32
	// Stances is the World's whole relation, row-major at its width; the
	// profile's matrix entries outside 50x50 come from it when its width is
	// the profile's, and are zero otherwise.
	Stances          []byte
	DiplomacyOwner   uint32
	CellFootprints   map[uint16][2]uint32
	CellEmbeddedKeys map[uint16]uint16
	CellOrder        []uint16
}

// PlayerKeep is a Player's kill-grade block, one byte per serverID, and its
// preference bytes; a nil one keeps what a new Player holds.
type PlayerKeep struct {
	KillGrades, Preference []byte
}

// players writes each Player's tables into the members the profile names.
func (f *documentForm) players(out *DocumentData, keeps map[Index]PlayerKeep) error {
	if f.killBlock == "" {
		return nil
	}
	for object, k := range keeps {
		if object == 0 || int(object) > len(out.Objects) || out.Objects[object-1].Class != "Player" {
			return fmt.Errorf("sav: the kept tables name no Player")
		}
		r := &out.Objects[object-1]
		for _, m := range []struct {
			name  string
			block []byte
		}{{f.killBlock, k.KillGrades}, {f.preference, k.Preference}} {
			if m.block == nil {
				continue
			}
			at := slices.IndexFunc(r.Raw, func(v DocumentRawData) bool { return v.Name == m.name })
			if at < 0 || len(r.Raw[at].Bytes) != len(m.block) {
				return fmt.Errorf("sav: the Player has no %d-byte %s block", len(m.block), m.name)
			}
			r.Raw[at].Bytes = bytes.Clone(m.block)
		}
	}
	return nil
}

// retype writes each record keeps names as the form's class with its word.
func (f formRetype) retype(out *DocumentData, keeps map[uint32]uint32) error {
	if len(keeps) == 0 {
		return nil
	}
	if f.from == "" {
		return fmt.Errorf("sav: the profile has no record of the kept class")
	}
	found := 0
	for i := range out.Objects {
		r := &out.Objects[i]
		at := slices.IndexFunc(r.Values, func(v DocumentValueData) bool { return v.Name == "Identity" })
		if r.Class != f.from || at < 0 {
			continue
		}
		word, ok := keeps[r.Values[at].Value]
		if !ok {
			continue
		}
		found++
		r.Class = f.to
		if f.word == "" {
			continue
		}
		r.Values = append(r.Values, DocumentValueData{Name: f.word, Value: word})
		slices.SortFunc(r.Values, func(a, b DocumentValueData) int { return strings.Compare(a.Name, b.Name) })
	}
	if found != len(keeps) {
		return fmt.Errorf("sav: %d %s keeps name %d %s records", len(keeps), f.to, found, f.from)
	}
	return nil
}

type formSite uint8

const (
	// formRaw drops a raw field and its count and writes each of into in its
	// place.
	formRaw formSite = iota + 1
	// formInline drops an inline record and its count.
	formInline
	// formSlot drops a reference slot.
	formSlot
	// formValue drops a value.
	formValue
	// formWord keeps the low 16 bits of a value.
	formWord
)

type formField struct {
	site formSite
	name string
	into []formAdd
}

// formAdd is a raw field the profile writes, filled from the engine
// field it replaces.
type formAdd struct {
	name string
	fill func(engine []byte) []byte
}

func zeroFill(n int) func([]byte) []byte {
	return func([]byte) []byte { return make([]byte, n) }
}

// commandWord is word +0x16 of the second game's Unit command, 65500 in
// every original-made record (R2-SESSION-339) and the constructor's value
// (R2-ENGINE-846); writeCommands writes an order's stamp over it.
const commandWord = 65500

// commandFill is the second game's 184-byte Unit command: word +0, the
// command post the Group's mode-1 arm moves to (R2-ENGINE-824), is the
// engine order's post; word +0x0a, the goal the walk stores and the Move
// programme walks a member to (R2-ENGINE-844, AI-MOVE-023), the range
// +0x14, the Withdraw and Wimpy +0x40 and +0x44 (R2-ENGINE-1001) and the
// alarm +0x54 and notice +0x58..+0x5a (R2-ENGINE-845) are the engine
// order's at the same offsets; +0x16 is commandWord and +0x71 the
// constructor's 1 (R2-ENGINE-1001); the three creature spell slots are the
// engine order's, in the second game's window. writeCommands writes the
// kept fields over it.
func commandFill(engine []byte) []byte {
	out := make([]byte, secondCreatureSpells.width)
	copy(out[:2], engine)
	if len(engine) >= commandGoal+2 {
		copy(out[commandGoal:commandGoal+2], engine[commandGoal:])
	}
	if withdraw, wimpy, ok := OrderWithdrawalThresholds(engine); ok {
		PutOrderWithdrawalThresholds(out, withdraw, wimpy)
	}
	if len(engine) > commandRange {
		out[commandRange] = engine[commandRange]
	}
	put16(out, 0x16, commandWord)
	out[commandDetector] = 1
	if len(engine) > commandNoticeEnd {
		copy(out[commandOffset:commandOffset+4], engine[commandOffset:])
		copy(out[commandAlarm:commandNoticeEnd], engine[commandAlarm:commandNoticeEnd])
	}
	if slots, ok := firstCreatureSpells.slots(engine); ok {
		secondCreatureSpells.put(out, slots)
	}
	return out
}

// CommandOfOrder is the second game's command block with the action an engine
// Order holds: the pending kind +8, the progress +9, the formation offsets,
// the reference slots and the cast's cell, at the same places in both blocks.
func CommandOfOrder(order []byte) []byte {
	out := commandFill(order)
	copyOrderAction(out, order)
	return out
}

// CommandWithOrder is command with the words order holds of the action: the
// post, the goal, the pending kind and progress and the reference slots.
func CommandWithOrder(command, order []byte) []byte {
	out := slices.Clone(command)
	copy(out[:2], order)
	copy(out[commandGoal:commandGoal+2], order[commandGoal:])
	copyOrderAction(out, order)
	return out
}

// CommandLeft is the command block a mission leaves an actor: k over the
// engine's order.
func CommandLeft(order []byte, k CommandKeep) []byte { return k.write(CommandOfOrder(order)) }

// CommandCurrent is the automatic spell and the blow record of command, which
// a SAVE writes from the current state.
func CommandCurrent(command []byte) (uint8, CommandStrike) {
	k, ok := readCommandStrike(command)
	if !ok {
		return 0, k
	}
	return command[commandAutoSpell], k
}

// OrderOfCommand puts a second game's command block into the engine Order; it
// reports whether command is one.
func OrderOfCommand(order, command []byte) bool {
	if len(command) != secondCreatureSpells.width || len(order) != firstCreatureSpells.width {
		return false
	}
	copy(order[:2], command)
	copy(order[commandGoal:commandGoal+2], command[commandGoal:])
	copy(order[OrderWithdrawOffset:OrderWimpyOffset+4], command[OrderWithdrawOffset:])
	order[commandRange] = command[commandRange]
	copy(order[commandAlarm:commandNoticeEnd], command[commandAlarm:commandNoticeEnd])
	if slots, ok := secondCreatureSpells.slots(command); ok {
		firstCreatureSpells.put(order, slots)
	}
	copyOrderAction(order, command)
	return true
}

func copyOrderAction(to, from []byte) {
	copy(to[8:commandGoal], from[8:commandGoal])
	copy(to[commandOffset:commandOffset+4], from[commandOffset:])
	copy(to[commandCell:commandCell+2], from[commandCell:])
	for _, at := range commandSlots {
		copy(to[at:at+4], from[at:])
	}
}

const (
	// commandCursor is the patrol's point word, the latch dword after it.
	commandCursor = 2
	// commandGoal is the walk's goal cell word, at the same place in both
	// games' blocks.
	commandGoal = 0x0a
	// commandOffset is the unit's two offset words from the centre of its
	// group (R2-ENGINE-2312).
	commandOffset = 0x24
	// commandAlarm..commandNoticeEnd are the alarm +0x54 and the notice
	// cell and count +0x58..+0x5a, at the same place in both games' blocks.
	commandAlarm     = 0x54
	commandNoticeEnd = 0x5b
	// commandRange is the range byte, commandDetector the detection radius.
	commandRange     = 0x14
	commandDetector  = 0x71
	commandAutoSpell = 0x78
	// commandCell is the cell a cast at a cell aims at.
	commandCell     = 0x3c
	commandCellMove = 0xb0
	// commandPreparedSpell and commandPreparedAt are the last cast prepared
	// at the unit.
	commandPreparedSpell = 0xa4
	commandPreparedAt    = 0xa8
)

// commandSlots are the seven reference slots the original's LOAD resolves
// (R2-ENGINE-937).
var commandSlots = [7]int{0x0c, 0x10, 0x18, 0x20, 0x28, 0x30, 0x68}

// CommandStrike is the blow record and pursuit stamp of a second-game Unit
// command (R2-ENGINE-845, R2-ENGINE-846): the stamp +0x16, the striker's
// record key +0x94, the fine clock at the blow +0x98 and the cell +0x9c.
type CommandStrike struct {
	Stamp   uint16
	Striker uint32
	Clock   uint32
	Away    uint16
	// AreaHits is the area-hit counter +0xac.
	AreaHits int32
	CellMove uint16
}

// readCommandStrike is b's blow record and stamp; false for a block that is
// not the second game's command.
func readCommandStrike(b []byte) (CommandStrike, bool) {
	if len(b) != secondCreatureSpells.width {
		return CommandStrike{}, false
	}
	return CommandStrike{
		Stamp: u16(b, 0x16), Striker: u32(b, 0x94), Clock: u32(b, 0x98), Away: u16(b, 0x9c),
		AreaHits: int32(u32(b, 0xac)), CellMove: u16(b, commandCellMove),
	}, true
}

// CommandKeep is what a SAVE writes over the command block a record's
// engine order fills. Struck marks an order's own blow record and stamp,
// Order an actor whose order the World holds; Range and Reach are the range
// an order reset stores and the actor's reach, Post its post. Detector is the
// actor's detection radius.
type CommandKeep struct {
	CommandStrike
	Struck, Order         bool
	FallenSlot            uint8
	MoveOrder             bool
	MoveLatch, MoveVictim uint32
	MovePrepared          uint8
	FallenTarget          uint32
	EscortRange           uint8
	Range, Reach          uint8
	AutoSpell             uint8
	Post                  uint16
	Detector              *uint8
	// Pickup is the order of an actor that collects sacks, nil for another.
	Pickup *CommandPickup
	// PreparedSpell and PreparedAt are the last cast prepared at the actor,
	// +0xa4 and +0xa8 (R2-ENGINE-1143); a zero spell leaves both.
	PreparedSpell uint8
	PreparedAt    uint32
	// Loaded is the block a LOAD held, with each reference slot resolved;
	// Ordered and Posted mark an order reset and a post stored since. Body
	// marks a dead-list body, which no current state but a reset changes.
	Loaded                []byte
	Ordered, Posted, Body bool
}

// CommandPickup is the collect order's prepared byte +8, 0 between two takes,
// and the cell +0x0a of its sack (R2-ENGINE-3745, R2-ENGINE-4952).
type CommandPickup struct {
	Prepared uint8
	Cell     uint16
}

const (
	// CollectOrder is the unit order code of the collect order, and
	// CollectPrepared its prepared byte on the way to a sack.
	CollectOrder    = 0x1a
	CollectPrepared = 0x0c
	attackPrepared  = 5
	walkPrepared    = 1
	// stepProgress is the progress byte +9 of a unit between two cells, and
	// cellCentre the fine point of one that is not.
	stepProgress = 3
	cellCentre   = 128
	// blowProgress and castProgress are +9 of a blow and a cast that run,
	// commandPasses the passes since their start and endPasses the first
	// count at which the executor ends one that is over (R2-ENGINE-553).
	blowProgress  = 1
	castProgress  = 2
	commandPasses = 0x15
	endPasses     = 3
)

func (o *formOrder) carriesProgress(r DocumentRecordData, phase []byte) bool {
	if u32(phase, 0) != 0 {
		return true
	}
	state := o.raw(r, o.state, 4)
	return valueOf(r, "U136") != 0 && state != nil && u32(state, 0) != 0 && u32(state, 0) != stateHolds
}

// runs writes the progress and passes of the blow or cast r is in, from the
// engine's command (R2-ENGINE-5934). One without its victim or Spell key is
// left out: the original's executor would act on none.
func (o *formOrder) runs(r DocumentRecordData, engine []byte) {
	b, phase := o.raw(r, o.into, secondCreatureSpells.width), o.raw(r, o.phase, 4)
	if b == nil || phase == nil || len(engine) <= commandPasses {
		return
	}
	operand := map[byte]string{blowProgress: "U5C", castProgress: "U64"}[engine[9]]
	if operand == "" || valueOf(r, operand) == 0 || !o.carriesProgress(r, phase) {
		return
	}
	if engine[9] == castProgress && engine[8] == 0 && len(engine) > 0x5c && u32(engine, 0x30) != 0 && u32(engine, 0x30) != valueOf(r, "U64") {
		copyOrderAction(b, engine)
		b[0x5c] = engine[0x5c]
	}
	b[9], b[commandPasses] = engine[9], engine[commandPasses]
	if u32(phase, 0) != chargePhase {
		b[commandPasses] = max(b[commandPasses], endPasses)
	}
}

// chargePhase is a blow's or a cast's sub-phase before its release.
const chargePhase = 5

// valueOf is r's value name, 0 where it holds none.
func valueOf(r DocumentRecordData, name string) uint32 {
	if at := slices.IndexFunc(r.Values, func(v DocumentValueData) bool { return v.Name == name }); at >= 0 {
		return r.Values[at].Value
	}
	return 0
}

// MoverKeep is the movement a SAVE writes over a Unit record's: the position,
// whose first positionCell bytes are the cell and the fine point, the mover
// block and the static and local route lists, the nearest cell first. Moves
// marks a unit that walks or steps; Target is the key of the unit it attacks,
// 0 for none.
type MoverKeep struct {
	Position, Mover    []byte
	Static, Local      []uint16
	Moves, Holds, Walk bool
	Target             uint32
}

// movements writes each unit's movement into the record its Token Identity
// names. A unit that moves is in action state 1, unless it attacks.
func (o *formOrder) movements(out *DocumentData, keeps map[uint32]MoverKeep) {
	if o == nil || len(keeps) == 0 {
		return
	}
	for i := range out.Objects {
		r := &out.Objects[i]
		at := slices.IndexFunc(r.Values, func(v DocumentValueData) bool { return v.Name == "Identity" })
		if at < 0 {
			continue
		}
		k, ok := keeps[r.Values[at].Value]
		if !ok {
			continue
		}
		k.write(r)
		code, state := o.raw(*r, o.code, 4), o.raw(*r, o.state, 4)
		if k.Moves && code != nil && state != nil && u32(code, 0) != o.attack && u32(state, 0) == 0 {
			put32(state, 0, stateMoves)
		} else if k.Holds && r.Class == "Unit" && code != nil && state != nil && u32(state, 0) == 0 {
			switch u32(code, 0) {
			case 0, 0xb, o.idle, 0xff:
				put32(state, 0, stateHolds)
			}
		}
	}
}

// moves writes what the movement k says of the command block b of a unit under
// order code: the prepared byte and the target of an attack, whatever the
// code is (R2-ENGINE-1923, R2-ENGINE-1624), and the goal of a walk, the one
// +0x74 names, at +0x0a. A patrol walks under prepared 1. Between two cells
// progress +9 is stepProgress, which the step's end takes back to 0
// (R2-ENGINE-3713).
func (o *formOrder) moves(b []byte, code uint32, k MoverKeep) {
	if len(k.Position) > 5 {
		if k.Position[4] != cellCentre || k.Position[5] != cellCentre {
			b[9] = stepProgress
		} else if b[9] == stepProgress {
			b[9] = 0
		}
	}
	at, casts := o.casting[code]
	walks := k.Moves && (b[8] == walkPrepared || (k.Walk || code == o.patrol) && k.Mover[0x6c] == 1)
	switch {
	case casts && b[8] == at:
	case k.Target != 0:
		b[8] = attackPrepared
		put32(b, o.target, k.Target)
	case walks:
		b[8] = walkPrepared
		put16(b, commandGoal, u16(k.Mover, 0x74))
	}
}

// write puts k into r where r holds the members.
func (k MoverKeep) write(r *DocumentRecordData) {
	for i := range r.Raw {
		var list []uint16
		switch r.Raw[i].Name {
		case positionBlock:
			if len(r.Raw[i].Bytes) == len(k.Position) {
				r.Raw[i].Bytes = append(bytes.Clone(k.Position[:positionCell]), r.Raw[i].Bytes[positionCell:]...)
			}
			continue
		case moverBlock:
			if len(r.Raw[i].Bytes) == len(k.Mover) {
				r.Raw[i].Bytes = bytes.Clone(k.Mover)
			}
			continue
		case staticRoute:
			list = k.Static
		case localRoute:
			list = k.Local
		default:
			continue
		}
		at := slices.IndexFunc(r.Counts, func(c DocumentCountData) bool { return c.Name == r.Raw[i].Name })
		if at < 0 {
			continue
		}
		var words []byte
		for _, cell := range list {
			words = append(words, byte(cell), byte(cell>>8))
		}
		r.Raw[i].Bytes, r.Counts[at].Count = words, uint32(len(list))
	}
}

// The members of a Unit record that hold its movement.
const (
	positionBlock = "Block12"
	moverBlock    = "U154"
	staticRoute   = "U15C"
	localRoute    = "U178"

	positionCell = 6
	stateMoves   = 1
	stateHolds   = 27
)

// PutCommandRef writes key in reference slot of a command block.
func PutCommandRef(command []byte, slot int, key uint32) {
	if slot >= 0 && slot < len(commandSlots) && len(command) == secondCreatureSpells.width {
		put32(command, commandSlots[slot], key)
	}
}

// write is the block from fresh, the engine order's fill. A loaded block
// keeps each byte no current state holds; an order reset stores +8, +0x50
// and +0x60 zero and the range (R2-ENGINE-541, R2-ENGINE-2191).
func (k CommandKeep) write(fresh []byte) []byte {
	out := slices.Clone(fresh)
	if k.Body && len(k.Loaded) == len(fresh) {
		out = slices.Clone(k.Loaded)
		if k.Ordered {
			out[8], out[0x60] = 0, 0
			put32(out, 0x50, 0)
		}
		return out
	}
	if len(k.Loaded) == len(fresh) {
		out = slices.Clone(k.Loaded)
		if k.Posted || u16(out, 0) != 0 && u16(out, 0) != k.Post {
			put16(out, 0, k.Post)
		}
		if u16(fresh, commandCursor) != 0 {
			copy(out[commandCursor:8], fresh[commandCursor:])
		}
		for _, at := range []int{commandGoal, commandCell} {
			if v := u16(fresh, at); v != 0 {
				put16(out, at, v)
			}
		}
		if v := u32(fresh, commandOffset); v != 0 {
			put32(out, commandOffset, v)
		}
		for _, at := range commandSlots {
			if v := u32(fresh, at); v != 0 {
				put32(out, at, v)
			}
		}
		if k.Ordered {
			out[8], out[0x60] = 0, 0
			put32(out, 0x50, 0)
		}
		if fresh[9] == castProgress && fresh[8] == 0 && u32(fresh, 0x30) != 0 {
			copyOrderAction(out, fresh)
			out[0x5c] = fresh[0x5c]
		}
		if fresh[8] != 0 {
			out[8] = fresh[8]
		}
		if fresh[9] != 0 {
			out[9], out[commandPasses] = fresh[9], fresh[commandPasses]
		}
		copy(out[OrderWithdrawOffset:OrderWimpyOffset+4], fresh[OrderWithdrawOffset:])
		if k.Order {
			copy(out[commandAlarm:commandNoticeEnd], fresh[commandAlarm:])
		}
		if slots, ok := secondCreatureSpells.slots(fresh); ok && slots != [CreatureSpellSlots]SavedCreatureSpell{} {
			secondCreatureSpells.put(out, slots)
		}
	}
	if len(k.Loaded) != len(fresh) || k.Ordered {
		out[commandRange] = fresh[commandRange]
		if out[commandRange] == 0 || out[commandRange] == k.Reach {
			out[commandRange] = k.Range
		}
	}
	if k.MoveOrder {
		put32(out, 0x50, k.MoveLatch)
		if k.MovePrepared == 1 || k.MovePrepared == 0xb || k.MovePrepared == 6 && k.MoveVictim != 0 {
			out[8] = k.MovePrepared
			if k.MovePrepared == 6 {
				put32(out, 0xc, k.MoveVictim)
			}
		}
	}
	if k.FallenSlot != 0 {
		switch k.FallenSlot {
		case 0xc, 0x10:
			put32(out, int(k.FallenSlot), k.FallenTarget)
		default:
			put16(out, 0, k.Post)
		}
		out[8], out[commandRange], out[0x70] = 0, k.Range, k.EscortRange
		for _, at := range []int{0x38, 0x50, 0x60} {
			put32(out, at, 0)
		}
	}
	if k.Detector != nil {
		out[commandDetector] = *k.Detector
	}
	out[commandAutoSpell] = k.AutoSpell
	if k.Struck {
		put16(out, 0x16, k.Stamp)
		put32(out, 0x94, k.Striker)
		put32(out, 0x98, k.Clock)
		put16(out, 0x9c, k.Away)
	}
	put32(out, 0xac, uint32(k.AreaHits))
	put16(out, commandCellMove, k.CellMove)
	if k.PreparedSpell != 0 {
		out[commandPreparedSpell] = k.PreparedSpell
		put32(out, commandPreparedAt, k.PreparedAt)
	}
	if k.Pickup != nil {
		out[8] = k.Pickup.Prepared
		put16(out, commandGoal, k.Pickup.Cell)
	}
	return out
}

// writeCommands writes each keeps entry into the command block of the
// record its Token Identity names. A record without the block keeps what it
// holds.
func (o *formOrder) writeCommands(out *DocumentData, keeps ProfileKeeps) {
	if o == nil || len(keeps.Commands) == 0 {
		return
	}
	for i := range out.Objects {
		r := &out.Objects[i]
		at := slices.IndexFunc(r.Values, func(v DocumentValueData) bool { return v.Name == "Identity" })
		if at < 0 {
			continue
		}
		k, ok := keeps.Commands[r.Values[at].Value]
		if !ok {
			continue
		}
		code := o.raw(*r, o.code, 4)
		for j := range r.Raw {
			if b := r.Raw[j].Bytes; r.Raw[j].Name == secondCreatureSpells.block && len(b) == secondCreatureSpells.width {
				b = k.write(b)
				// A loaded blow or cast that is over leaves no progress.
				if p := o.raw(*r, o.phase, 4); !k.Body && (b[9] == blowProgress || b[9] == castProgress) &&
					p != nil && !o.carriesProgress(*r, p) {
					b[9] = 0
				}
				if code != nil {
					if !k.MoveOrder || k.MoveLatch == 0 {
						o.moves(b, u32(code, 0), keeps.Movers[r.Values[at].Value])
					}
				}
				r.Raw[j].Bytes = b
			}
		}
		if k.Pickup != nil && code != nil {
			put32(code, 0, CollectOrder)
		}
	}
}

// writeDamage writes a Unit record's damage pair as the two bytes that state
// it, and a pair no two bytes state as the nearest below it in fifteens, by the
// rule of a creature's row (R2-ENGINE-483, DIV-7020). No byte is negative, so a
// negative number is written as 0. A pair the rule keeps in plain bytes keeps
// the bytes the record holds.
func writeDamage(r *DocumentRecordData, pair [2]int32) {
	pair = [2]int32{max(pair[0], 0), max(pair[1], 0)}
	base, spread, stated := intmath.InFifteens(pair[0], pair[1])
	if !stated {
		if pair[0] < 0x80 && pair[1] <= pair[0]+0xff {
			return
		}
		base, spread = byte(min(pair[0]/15, 0x7f))|0x80, byte(min(pair[1]/15, 0xff))
	}
	for i := range r.Raw {
		if b := r.Raw[i].Bytes; r.Raw[i].Name == "UA6" && len(b) == 24 {
			b[damageAt], b[damageAt+1] = base, spread
		}
	}
}

// preferenceFill is the second game's 36 preference bytes: the engine's 32,
// whose byte 0x1f is the formation, then 0xff and three zero bytes, the
// values of every EN original (DIV-4305).
func preferenceFill(engine []byte) []byte {
	out := make([]byte, PlayerPreferenceLen)
	copy(out, engine)
	out[PlayerAutoCastByte] = 0xff
	return out
}

// DocumentInProfile writes an engine document in p's records, the document
// the original of p's game reads. It answers false, and data unchanged, when
// p's records are the engine's own. The Againrom supplement leaves are left
// out: the engine's own document travels whole beside it
// (StoreEngineDocument). A world half is written in p's widths
// (worldForm); keeps gives the records p holds what the World keeps.
func DocumentInProfile(data DocumentData, p *Profile, keeps ProfileKeeps) (DocumentData, bool, error) {
	if p == nil || p.form == nil {
		return data, false, nil
	}
	if data.Game != "" || data.SecondTail != nil {
		return DocumentData{}, false, fmt.Errorf("sav: the document is already in a profile's records")
	}
	out, err := CloneDocumentData(data)
	if err != nil {
		return DocumentData{}, false, err
	}
	if out.World != nil {
		p.worldForm(out.World, keeps)
		p.form.sight(&out, p.session.diplomacySide, keeps.Sees)
		for _, r := range keeps.Extra {
			out.Objects = append(out.Objects, r)
			out.World.Extra = append(out.World.Extra, Index(len(out.Objects)))
		}
	}
	held := map[uint32]bool{}
	for _, r := range out.Objects {
		if at := slices.IndexFunc(r.Values, func(v DocumentValueData) bool { return v.Name == "Identity" }); at >= 0 && !slices.Contains(p.form.dropClasses, r.Class) {
			held[r.Values[at].Value] = true
		}
		if at := slices.IndexFunc(r.Values, func(v DocumentValueData) bool { return v.Name == "This" }); at >= 0 && r.Class == "Spell" {
			held[r.Values[at].Value] = true
		}
	}
	for i := range out.Objects {
		if _, ok := p.programmes[out.Objects[i].Class]; !ok && !slices.Contains(p.form.dropClasses, out.Objects[i].Class) {
			return DocumentData{}, false, fmt.Errorf("sav: a %s record has no %s form", out.Objects[i].Class, p.Game)
		}
		out.Objects[i] = p.form.record(out.Objects[i], held)
		if pair, ok := keeps.Damage[Index(i+1)]; ok && p.damageFifteens {
			writeDamage(&out.Objects[i], pair)
		}
	}
	if err := p.form.pointer.retype(&out, keeps.Pointers); err != nil {
		return DocumentData{}, false, err
	}
	if err := p.form.inn.retype(&out, keeps.Inns); err != nil {
		return DocumentData{}, false, err
	}
	if err := p.form.shop.retype(&out, keeps.Shops); err != nil {
		return DocumentData{}, false, err
	}
	if err := p.form.players(&out, keeps.Players); err != nil {
		return DocumentData{}, false, err
	}
	p.form.order.movements(&out, keeps.Movers)
	p.form.order.walks(&out)
	p.form.order.writeCommands(&out, keeps)
	dropClassRecords(&out, p.form.dropClasses)
	out.Game = p.Game
	out.Campaign = CityCampaignData{}
	out.Marker, out.GlobalDWord = p.form.marker, p.form.global
	out.State.dropAgainromState()
	for i, r := range out.State.ValueRecords {
		for _, path := range p.form.emptyArrays {
			if r.Value.Kind == 6 && StateRecordIs(out.State.RootKind, out.State.DirectoryRecords, r.Path, path) {
				out.State.ValueRecords[i].Value.Bytes = nil
			}
		}
	}
	return out, true, nil
}

// dropClassRecords removes every record of the named classes, whose sites
// the form has dropped, and renumbers the references to the rest.
func dropClassRecords(data *DocumentData, classes []string) {
	if len(classes) == 0 {
		return
	}
	next := make([]Index, len(data.Objects)+1)
	kept := data.Objects[:0]
	for i, r := range data.Objects {
		if !slices.Contains(classes, r.Class) {
			kept = append(kept, r)
			next[i+1] = Index(len(kept))
		}
	}
	data.Objects = kept
	ids := func(list []Index) {
		for i, id := range list {
			list[i] = next[id]
		}
	}
	var record func(r *DocumentRecordData)
	record = func(r *DocumentRecordData) {
		for i := range r.RefSlots {
			ids(r.RefSlots[i].Objects)
		}
		for i := range r.Inline {
			record(&r.Inline[i].Record)
		}
		for i := range r.Groups {
			record(&r.Groups[i])
		}
	}
	for i := range data.Objects {
		record(&data.Objects[i])
	}
	ids(data.Players)
	ids(data.DeadActors)
	if w := data.World; w != nil {
		for _, list := range [][]Index{w.Buildings, w.Effects, w.Sacks, w.Extra} {
			ids(list)
		}
	}
}

// worldForm writes a world half in p's widths. An engine document holds
// no terrain entry bytes past the first game's cell fields, no result slot
// past the hundred and no stance outside 50x50: the profile's entries get
// zero there but what its terrain rule writes and the stances keeps holds,
// and its cells no first-game trigger tail.
func (p *Profile) worldForm(w *DocumentWorldData, keeps ProfileKeeps) {
	if n := p.cellRest() * len(w.Cells); len(w.CellRest) != n {
		w.CellRest = make([]byte, n)
	}
	if len(w.SessionResults) != p.wideResults() {
		w.SessionResults = make([]int32, p.wideResults())
	}
	if len(w.SessionDiplomacy) != p.wideDiplomacy() {
		w.SessionDiplomacy = make([]byte, p.wideDiplomacy())
	}
	if len(keeps.SessionResults) == p.wideResults() {
		copy(w.SessionResults, keeps.SessionResults)
	} else {
		for slot, v := range p.form.results {
			w.SessionResults[slot-triggerResultCount] = v
		}
	}
	if side := p.session.diplomacySide; len(keeps.Stances) == side*side {
		for from := range side {
			for to := range side {
				if at, wide := scriptprofile.OuterCellAt(side, from, to); wide {
					w.SessionDiplomacy[at] = keeps.Stances[from*side+to]
				}
			}
		}
	}
	copy(w.Session.DiplomacyHeader[:], p.form.diplomacyHead)
	if keeps.DiplomacyOwner != 0 {
		put32(w.Session.DiplomacyHeader[:], 4, keeps.DiplomacyOwner)
	} else if u32(w.Session.DiplomacyHeader[:], 4) == 0 && p.form.diplomacyOwner != 0 {
		put32(w.Session.DiplomacyHeader[:], 4, p.form.diplomacyOwner)
	}
	if t := p.form.terrain; t != nil {
		t.write(w, p.cellRest(), keeps)
	}
	for i := range w.Cells {
		c := &w.Cells[i]
		c.Operation, c.Power, c.SourceX, c.SourceY, c.TargetX, c.TargetY, c.Residue32 = 0, 0, 0, 0, 0, 0, 0
	}
}

// sight ORs the form's sight bit into M[owner][viewer] of the session
// matrix, side by side, for each pair of the document's Player slots in
// which sees lets viewer see by owner's bodies. A slot at or past side has no
// cell there.
func (f *documentForm) sight(data *DocumentData, side int, sees func(viewer, owner uint32) bool) {
	if f.sightBit == 0 || sees == nil || data.World == nil {
		return
	}
	var slots []uint32
	for _, p := range data.Players {
		if p == 0 || int(p) > len(data.Objects) {
			continue
		}
		for _, v := range data.Objects[p-1].Values {
			if v.Name == "Slot" && v.Value < uint32(side) {
				slots = append(slots, v.Value)
			}
		}
	}
	wide := data.World.SessionDiplomacy
	for _, owner := range slots {
		for _, viewer := range slots {
			if !sees(viewer, owner) {
				continue
			}
			if at, ok := scriptprofile.OuterCellAt(side, int(owner), int(viewer)); !ok {
				data.World.Session.Diplomacy[owner][viewer] |= f.sightBit
			} else if at < len(wide) {
				wide[at] |= f.sightBit
			}
		}
	}
}

// write lists the cells the rule keeps, stores each entry's own key and
// footprint occupants and orders the entries by bucket. The order inside a
// bucket is not claimed: the key falls inside it. A cell whose
// entry names a Building takes its two plane bytes from planes: the
// original's refresh of an entry cell folds the Building's blocking bit
// into both (R2-ENGINE-758).
func (t *terrainForm) write(w *DocumentWorldData, rest int, keeps ProfileKeeps) {
	if planes := keeps.BuildingPlanes; planes != nil {
		building := map[uint16]bool{}
		for _, c := range w.Cells {
			building[c.Cell] = c.Building != 0
		}
		for i := range w.Blocks {
			if b := &w.Blocks[i]; building[b.Cell] {
				b.Static, b.Dyn, _ = planes(b.Cell, b.Static, b.Dyn)
			}
		}
	}
	w.Blocks = slices.DeleteFunc(w.Blocks, func(b BlockRecord) bool {
		return b.Cell < t.from || b.Cell >= t.to || b.Dyn <= t.above
	})
	rank := make(map[uint16]int, len(keeps.CellOrder))
	for i, key := range keeps.CellOrder {
		rank[key] = i + 1
	}
	type entry struct {
		cell DocumentCellData
		rest []byte
	}
	entries := make([]entry, len(w.Cells))
	for i, c := range w.Cells {
		r := slices.Clone(w.CellRest[i*rest : (i+1)*rest])
		emb := c.Cell
		if v, ok := keeps.CellEmbeddedKeys[c.Cell]; ok {
			emb = v
		}
		r[t.keyAt], r[t.keyAt+1] = byte(emb), byte(emb>>8)
		ground, air := c.GroundActor, c.AirActor
		if fp, ok := keeps.CellFootprints[c.Cell]; ok {
			ground, air = fp[0], fp[1]
		}
		put32(r, t.groundAt, ground)
		put32(r, t.airAt, air)
		r[t.eventAt] = c.Operation
		r[t.eventAt+1] = c.Power
		r[t.eventAt+2] = c.SourceX
		r[t.eventAt+3] = c.SourceY
		r[t.eventAt+4] = c.TargetX
		r[t.eventAt+5] = c.TargetY
		entries[i] = entry{c, r}
	}
	bucket := func(key uint16) int { return int(key>>4) % t.buckets }
	slices.SortStableFunc(entries, func(a, b entry) int {
		if d := bucket(a.cell.Cell) - bucket(b.cell.Cell); d != 0 {
			return d
		}
		if d := rank[b.cell.Cell] - rank[a.cell.Cell]; d != 0 {
			return d
		}
		return int(b.cell.Cell) - int(a.cell.Cell)
	})
	w.CellRest = w.CellRest[:0]
	for i, e := range entries {
		w.Cells[i] = e.cell
		w.CellRest = append(w.CellRest, e.rest...)
	}
}

// record applies every field change to r and the attack order rule, whose
// targets are the Token Identities held; group records hold no field a
// form changes.
func (f *documentForm) record(r DocumentRecordData, held map[uint32]bool) DocumentRecordData {
	attack, key := f.order.read(r)
	var engine []byte
	if f.order != nil {
		engine = f.order.raw(r, f.order.from, 0)
	}
	for _, field := range f.fields {
		switch field.site {
		case formRaw:
			at := slices.IndexFunc(r.Raw, func(v DocumentRawData) bool { return v.Name == field.name })
			if at < 0 {
				continue
			}
			was := r.Raw[at].Bytes
			r.Raw = slices.Delete(r.Raw, at, at+1)
			r.Counts = slices.DeleteFunc(r.Counts, func(v DocumentCountData) bool { return v.Name == field.name })
			for _, add := range field.into {
				r.Raw = append(r.Raw, DocumentRawData{Name: add.name, Bytes: add.fill(was)})
			}
			slices.SortFunc(r.Raw, func(a, b DocumentRawData) int { return strings.Compare(a.Name, b.Name) })
		case formInline:
			if slices.ContainsFunc(r.Inline, func(v DocumentInlineData) bool { return v.Name == field.name }) {
				r.Inline = slices.DeleteFunc(r.Inline, func(v DocumentInlineData) bool { return v.Name == field.name })
				r.Counts = slices.DeleteFunc(r.Counts, func(v DocumentCountData) bool { return v.Name == field.name })
			}
		case formSlot:
			r.RefSlots = slices.DeleteFunc(r.RefSlots, func(v DocumentRefsData) bool { return v.Name == field.name })
		case formValue:
			r.Values = slices.DeleteFunc(r.Values, func(v DocumentValueData) bool { return v.Name == field.name })
		case formWord:
			for i := range r.Values {
				if r.Values[i].Name == field.name {
					r.Values[i].Value &= 0xffff
				}
			}
		}
	}
	f.order.write(&r, engine, attack, key, held)
	if f.order != nil {
		f.order.runs(r, engine)
	}
	return r
}

// raw is r's raw field name when it is width bytes or more.
func (o *formOrder) raw(r DocumentRecordData, name string, width int) []byte {
	at := slices.IndexFunc(r.Raw, func(v DocumentRawData) bool { return v.Name == name })
	if at < 0 || len(r.Raw[at].Bytes) < width {
		return nil
	}
	return r.Raw[at].Bytes
}

// read reports whether r is a Unit record under the engine's attack order,
// and the key its engine command holds at target.
func (o *formOrder) read(r DocumentRecordData) (bool, uint32) {
	if o == nil {
		return false, 0
	}
	code, from := o.raw(r, o.code, 4), o.raw(r, o.from, o.target+4)
	if code == nil || from == nil || o.raw(r, o.state, 4) == nil || o.raw(r, o.phase, 4) == nil || u32(code, 0) != o.attack {
		return false, 0
	}
	return true, u32(from, o.target)
}

// write gives the profile's record of an attack order its target key, or
// the idle order when the key names no other record held, and the record of
// another order its operands from engine, the command the engine wrote.
func (o *formOrder) write(r *DocumentRecordData, engine []byte, attack bool, key uint32, held map[uint32]bool) {
	if o == nil {
		return
	}
	if !attack {
		code, into := o.raw(*r, o.code, 4), o.raw(*r, o.into, o.target+4)
		if code == nil || into == nil {
			return
		}
		if at, ok := o.casting[u32(code, 0)]; ok && (len(engine) < 9 || engine[8] != at) {
			return
		}
		for _, p := range o.operands[u32(code, 0)] {
			if p.at+p.width <= min(len(engine), len(into)) && (p.width != 4 || held[u32(engine, p.at)]) {
				copy(into[p.at:p.at+p.width], engine[p.at:])
			}
		}
		return
	}
	self := slices.IndexFunc(r.Values, func(v DocumentValueData) bool { return v.Name == "Identity" })
	if into := o.raw(*r, o.into, o.target+4); key != 0 && held[key] && (self < 0 || r.Values[self].Value != key) && into != nil {
		put32(into, o.target, key)
		return
	}
	put32(o.raw(*r, o.code, 4), 0, o.idle)
	put32(o.raw(*r, o.state, 4), 0, 0)
	put32(o.raw(*r, o.phase, 4), 0, 0)
}

// StoreEngineDocument is a profile document holding the engine's own encoded
// document in its AgainromForm leaf, which EngineDocument answers on LOAD.
// EncodeDocumentData encodes it.
func StoreEngineDocument(data DocumentData, engine []byte) (DocumentData, error) {
	if p, ok := ProfileOf(engine); !ok || p != FirstGame {
		return DocumentData{}, fmt.Errorf("sav: the engine document is not an Asg& document")
	}
	if data.Game == "" {
		return DocumentData{}, fmt.Errorf("sav: a profile document needs a profile")
	}
	state := data.State
	if err := nativeFormLeaf.storePayload(&state, engine); err != nil {
		return DocumentData{}, err
	}
	data.State = state
	return data, nil
}

// EngineDocument is the engine document a profile file carries in its
// AgainromForm leaf, and saved itself for any other file. A file with no
// value record at the leaf's path is the original's. A leaf that does not
// validate, or does not hold an Asg& document, refuses.
func EngineDocument(saved []byte) ([]byte, error) {
	engine, _, err := EngineDocumentWithProfileWidth(saved)
	return engine, err
}

func EngineDocumentWithProfileWidth(saved []byte) ([]byte, bool, error) {
	if p, ok := ProfileOf(saved); !ok || p.form == nil {
		return saved, false, nil
	}
	doc, err := DecodeDocumentData(saved)
	if err != nil {
		return engineBehind(saved, err)
	}
	engine, err := engineOf(saved, doc.State)
	if err != nil {
		return nil, false, err
	}
	return engine, doc.State.holds(nativeFormLeaf) && doc.WideArchive(), nil
}

// engineBehind is the answer for a profile's file that does not decode with
// refused: the file itself, for a reader that takes what is left of it, but no
// answer where an engine document lies in it.
func engineBehind(saved []byte, refused error) ([]byte, bool, error) {
	if f, err := Open(saved); err == nil && f.carriesLeaf(nativeFormLeaf) {
		return nil, false, fmt.Errorf("sav: the engine document leaf does not decode: %w", refused)
	}
	return saved, false, nil
}

// engineOf is the engine document state carries, else saved itself.
func engineOf(saved []byte, state DocumentStateData) ([]byte, error) {
	engine, found, err := nativeFormLeaf.lookupPayload(state)
	if err != nil {
		return nil, err
	}
	if !found {
		return saved, nil
	}
	if p, ok := ProfileOf(engine); !ok || p != FirstGame {
		return nil, fmt.Errorf("sav: the engine document leaf holds no Asg& document")
	}
	return bytes.Clone(engine), nil
}
