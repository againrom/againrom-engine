package mapedit

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"againrom/pkg/formats/alm"
)

// ErrFacingConflict protects an unrecognised value in a second-game unit record.
var ErrFacingConflict = errors.New("cannot set the direction because the unit's field +0x20 holds other data")

// FieldCheck names the reference check a host runs on a set value beyond the
// field's own range. This package knows no installed table or roster, so it
// states which check a field needs and the host performs it.
type FieldCheck int

const (
	CheckRangeOnly       FieldCheck = iota // the range below is the whole rule
	CheckRosterSlot                        // a 1-based slot in the type-5 roster (ALM-OWN-039)
	CheckStructureKind                     // an ID the installed structures.reg holds (ALM-CLS-036)
	CheckItemCode                          // an item code the installed item tables hold; 0 passes
	CheckScriptUnit                        // a unit id a type-6 record holds, or a hero-band value (ALM-TRIG-046)
	CheckScriptStructure                   // a structure id a type-4 record's +0x12 word holds (ALM-TRIG-046)
	CheckScriptGroup                       // a group id a type-6 record holds (ALM-TRIG-046)
	CheckScriptPlayer
	CheckStructureIdentity
	CheckItemRecipe
	CheckUnitGear // flag bit 7, offered where the Human constructor reads it (ALM-FLAGPATH-109)
	CheckUnitLook
	CheckUnitNPC
	CheckUnitFacing // a choice: 0 the constructor's draw, 1..8 a direction clockwise from north
	CheckCellSpell  // a trap's spell: the profile's cell move, a teleport's event, is refused
	CheckUnitGroup  // a group id outside the values a script reads as a set of units (no authored group)
)

// Field is one settable field of a record, at a record-relative
// offset. A field with Element set is one element of a repeated list whose
// u32 count sits at Counter: 0 removes the element, and the row whose Offset
// is the record's end appends one. A field with Bit set is that one bit of
// its word, 0 or 1; a write keeps the word's other bits.
type Field struct {
	Key        string // stable name a caller addresses the field by
	Label      string // window text
	Offset     int
	Width      int // byte width; numeric fields are little-endian
	Signed     bool
	Text       *alm.TextField // a text field and its codec; nil: a number
	Min, Max   int64
	Check      FieldCheck
	Element    int
	Counter    int
	Bit        uint32
	Mask       uint32
	Insert     bool
	CopyOffset int
	// Toward is a player's relation field's other player, counted from 1;
	// zero for every other field.
	Toward int
	// ReadOnly is set by Fields on a field its section's locked row holds
	// for that record; SetFields refuses it.
	ReadOnly bool
	// CellPair, on the X field of a map cell, is the key of its Y field;
	// CellOwn marks the record's own cell; CellWord is the word both fields'
	// labels take, with the axis after it. All are empty for other fields.
	CellPair string
	CellOwn  bool
	CellWord string
	// Cell is the role of a type-9 coordinate field; CellNone for the rest.
	Cell CellRole
	// WholePower marks the first game's cell spell power word, which carries
	// alm.WholePowerMark beside a value the cast takes whole (DIV-7071). The
	// field's value is the power the cast takes, so a held record reads as
	// alm.WholePowerFrom and any number typed above that marks it.
	WholePower bool
	// TaggedFacing stores the second game's direction and tag above the low byte of +0x20 (DIV-4482).
	TaggedFacing bool
}

// UnitField and UnitFieldCheck are the type-6 names of Field and FieldCheck.
type (
	UnitField      = Field
	UnitFieldCheck = FieldCheck
)

// said is how an error names the field: its label, or its key where the label
// is a word id of the editor.
func (f Field) said() string {
	if strings.HasPrefix(f.Label, "editor.") {
		return f.Key
	}
	return f.Label
}

// unitFields is the one table of type-6 fields a caller may set. Offsets are
// file offsets into the record (ALM-UNIT-040).
var unitFields = []Field{
	{Key: "owner", Label: "Owner slot", Offset: alm.UnitOwner, Width: 4, Min: 1, Max: math.MaxUint32, Check: CheckRosterSlot},
	{Key: "class", Label: "Class", Offset: alm.UnitClass, Width: 2, Signed: true, Min: math.MinInt16, Max: math.MaxInt16},
	{Key: "tier", Label: "Tier", Offset: alm.UnitSubID, Width: 2, Min: 0, Max: math.MaxUint16},
	{Key: "definition", Label: "Human definition (0 = class)", Offset: alm.UnitDefinition, Width: 4, Min: 0, Max: math.MaxUint32},
	{Key: "hp", Label: "Hit points (-1 = default)", Offset: alm.UnitHP, Width: 2, Signed: true, Min: math.MinInt16, Max: math.MaxInt16},
	{Key: "group", Label: "Group id (0 = none)", Offset: alm.UnitGroup, Width: 4, Min: 0, Max: math.MaxUint32, Check: CheckUnitGroup},
	// The override block the spawner stores after the constructor
	// (UNIT-PLACE-034, UNIT-PLACESKILL-086, UNIT-PLACERESIST-087): a byte is
	// absent at 0, the mana word at -1.
	{Key: "mana", Label: "Mana (-1 = default)", Offset: alm.UnitMana, Width: 2, Signed: true, Min: math.MinInt16, Max: math.MaxInt16},
	overrideByte("body", "Body", alm.UnitBody),
	overrideByte("mind", "Mind", alm.UnitMind),
	overrideByte("spirit", "Spirit", alm.UnitSpirit),
	overrideByte("reaction", "Reaction", alm.UnitReaction),
	overrideByte("defence", "Defence", alm.UnitDefence),
	overrideByte("absorption", "Absorption", alm.UnitAbsorption),
	// Againrom's own overrides in bytes the original never reads
	// (ALM-UNITREAD-227); a map carrying them plays there as without them.
	overrideByte("speed", "Speed", alm.UnitSpeed),
	{Key: "sight", Label: "Sight (0 = template)", Offset: alm.UnitSight, Width: 1, Min: 0, Max: alm.SightCells},
	{Key: "facing", Label: "Facing (0 = random)", Offset: alm.UnitFacing, Width: 1, Min: 0, Max: alm.FacingDirections, Check: CheckUnitFacing},
	{Key: "hpmax", Label: "Maximum health (0 = derived)", Offset: alm.UnitHealthMax, Width: 2, Min: 0, Max: math.MaxInt16},
	{Key: "manamax", Label: "Maximum mana (-1 or 0 = derived)", Offset: alm.UnitManaMax, Width: 2, Signed: true, Min: -1, Max: math.MaxInt16},
	{Key: "noloot", Label: "Leave nothing at death", Offset: alm.UnitFlags, Width: 4, Min: 0, Max: 1, Bit: alm.UnitFlagNoLoot},
	overrideByte("skill.blade", "Blade skill", alm.UnitSkills),
	overrideByte("skill.axe", "Axe skill", alm.UnitSkills+1),
	overrideByte("skill.bludgeon", "Bludgeon skill", alm.UnitSkills+2),
	overrideByte("skill.pike", "Pike skill", alm.UnitSkills+3),
	overrideByte("skill.shooting", "Shooting skill", alm.UnitSkills+4),
	overrideByte("protection.fire", "Fire protection", alm.UnitProtections),
	overrideByte("protection.water", "Water protection", alm.UnitProtections+1),
	overrideByte("protection.air", "Air protection", alm.UnitProtections+2),
	overrideByte("protection.earth", "Earth protection", alm.UnitProtections+3),
	overrideByte("protection.astral", "Astral protection", alm.UnitProtections+4),
	{Key: "gear", Label: "Skip the row's equipment", Offset: alm.UnitFlags, Width: 4, Min: 0, Max: 1, Check: CheckUnitGear, Bit: alm.UnitFlagSkipGear},
	{Key: "face", Label: "Face", Offset: alm.UnitSubID, Width: 1, Min: 0, Max: 127, Check: CheckUnitLook, Mask: alm.UnitFaceMask},
	{Key: "sex", Label: "Sex", Offset: alm.UnitFlags, Width: 4, Min: 0, Max: 1, Check: CheckUnitLook, Bit: alm.UnitFlagSex},
	{Key: "npc", Label: "NPC record", Offset: alm.UnitSubID, Width: 2, Min: 0, Max: math.MaxUint16, Check: CheckUnitNPC},
	{Key: "npcflag", Label: "NPC flag", Offset: alm.UnitFlags, Width: 4, Min: 0, Max: 1, Check: CheckUnitNPC, Bit: alm.UnitFlagNPC},
}

var unitCardFields = []Field{
	{Key: "x", Label: "editor.card.x", Offset: alm.UnitX, Width: 4, Min: 0, Max: math.MaxUint32},
	{Key: "y", Label: "editor.card.y", Offset: alm.UnitY, Width: 4, Min: 0, Max: math.MaxUint32},
	{Key: "class", Label: "editor.card.class", Offset: alm.UnitClass, Width: 2, Signed: true, Min: math.MinInt16, Max: math.MaxInt16},
	{Key: "sub", Label: "editor.card.sub", Offset: alm.UnitSubID, Width: 2, Min: 0, Max: math.MaxUint16},
	{Key: "owner", Label: "editor.plain.owner", Offset: alm.UnitOwner, Width: 4, Min: 0, Max: math.MaxUint32},
	{Key: "unitid", Label: "editor.card.unitid", Offset: alm.UnitID, Width: 2, Min: 0, Max: math.MaxUint16},
	{Key: "group", Label: "editor.unit.field.group", Offset: alm.UnitGroup, Width: 4, Min: 0, Max: math.MaxUint32, Check: CheckUnitGroup},
	{Key: "flags", Label: "editor.second.unit.flags", Offset: alm.UnitFlags, Width: 4, Min: 0, Max: math.MaxUint32},
	{Key: "definition", Label: "editor.second.unit.definition", Offset: alm.UnitDefinition, Width: 4, Min: 0, Max: math.MaxUint32},
	{Key: "hp", Label: "editor.second.unit.hp", Offset: alm.UnitHP, Width: 2, Signed: true, Min: math.MinInt16, Max: math.MaxInt16},
}

// overrideByte is one override byte of the type-6 record: 0 keeps the
// template's value.
func overrideByte(key, label string, offset int) Field {
	return Field{Key: key, Label: label + " (0 = template)", Offset: offset, Width: 1, Min: 0, Max: math.MaxUint8}
}

// Fields returns the settable fields of k's record i in window order.
func (e *Editor) Fields(k Kind, i int) ([]Field, error) {
	w, err := e.walkIndex(k, "list the fields of", i)
	if err != nil {
		return nil, err
	}
	fields := w.sec.fields(e, w.record(e, i))
	if w.sec.locked != nil {
		fields = slices.Clone(fields)
		for j := range fields {
			fields[j].ReadOnly = w.sec.locked(i, fields[j])
		}
	}
	return fields, nil
}

// CardFields returns the record-card fields of k's record i.
func (e *Editor) CardFields(k Kind, i int) ([]Field, error) {
	w, err := e.walkIndex(k, "list the card fields of", i)
	if err != nil {
		return nil, err
	}
	list := w.sec.cardFields
	if list == nil {
		list = w.sec.fields
	}
	if list == nil {
		return nil, nil
	}
	fields := list(e, w.record(e, i))
	if w.sec.locked != nil {
		fields = slices.Clone(fields)
		for j := range fields {
			fields[j].ReadOnly = w.sec.locked(i, fields[j])
		}
	}
	return fields, nil
}

func (f Field) Read(rec []byte) int64 {
	if f.Text != nil || f.Insert || f.CopyOffset > 0 || f.Offset < 0 || f.Offset+f.Width > len(rec) {
		return 0
	}
	return f.decode(rec[f.Offset:])
}

func (f Field) ReadText(rec []byte) string { return (&Editor{}).ReadText(f, rec) }

// ReadText is text field f of rec in the map's byte table.
func (e *Editor) ReadText(f Field, rec []byte) string {
	if f.Text == nil || f.Offset < 0 || f.Offset+f.Width > len(rec) {
		return ""
	}
	return e.TextField(*f.Text).Decode(rec[f.Offset : f.Offset+f.Width])
}

func fieldByKey(fields []Field, key string) (Field, bool) {
	for _, f := range fields {
		if f.Key == key {
			return f, true
		}
	}
	return Field{}, false
}

// FieldValue reads the field named key of k's record i. The appending row
// reads 0.
func (e *Editor) FieldValue(k Kind, i int, key string) (int64, error) {
	rec, err := e.Record(k, i)
	if err != nil {
		return 0, err
	}
	row := e.rowOf(k)
	f, ok := fieldByKey(row.fields(e, rec), key)
	if !ok {
		return 0, fmt.Errorf("mapedit: no %s field %q", row.name, key)
	}
	if f.Text != nil {
		return 0, fmt.Errorf("mapedit: %s is a text field", f.said())
	}
	if f.Insert || f.CopyOffset > 0 || f.Offset >= len(rec) {
		return 0, nil
	}
	return f.decode(rec[f.Offset:]), nil
}

// FieldSet is one field of a record and the value to write into it.
type FieldSet struct {
	Key   string
	Value int64
}

// SetField writes v into the field named key of k's record i as one edit. A
// value outside the field's range is refused and writes nothing; the field's
// Check is the caller's to run. A write that keeps the record's length edits
// the field's bytes alone; one that adds or removes an element, or the 0x21
// extension, replaces the record and moves the payloadSize word.
func (e *Editor) SetField(k Kind, i int, key string, v int64) error {
	return e.SetFields(k, i, FieldSet{key, v})
}

// SetFields writes several fields of one record as one edit, so one Undo
// reverts them together. Each write follows SetField's rules and sees the
// record the writes before it left; a key named twice is refused.
func (e *Editor) SetFields(k Kind, i int, sets ...FieldSet) error {
	return e.setFields(k, i, false, sets)
}

// setFields is SetFields; carried takes a value past the field's range, for a
// script cell that goes with its ground off the map.
func (e *Editor) setFields(k Kind, i int, carried bool, sets []FieldSet) error {
	if len(sets) == 0 {
		return fmt.Errorf("mapedit: no field to set")
	}
	w, err := e.walkIndex(k, "set a field of", i)
	if err != nil {
		return err
	}
	at, _ := w.at(i)
	rec := w.record(e, i)
	next := cloneBytes(rec)
	l := len(rec)
	lo, hi := l, 0
	var extra []part
	seen := map[string]bool{}
	for _, set := range sets {
		f, ok := fieldByKey(w.sec.fields(e, next), set.Key)
		if !ok {
			return fmt.Errorf("mapedit: no %s field %q", w.sec.name, set.Key)
		}
		if f.Text != nil {
			return fmt.Errorf("mapedit: %s is a text field", f.said())
		}
		if w.sec.locked != nil && w.sec.locked(i, f) {
			return fmt.Errorf("mapedit: %s is read-only", f.said())
		}
		if seen[set.Key] {
			return fmt.Errorf("mapedit: %s field %q is named twice", w.sec.name, set.Key)
		}
		seen[set.Key] = true
		if !carried && (set.Value < f.Min || set.Value > f.Max) {
			return fmt.Errorf("mapedit: %s %d is outside %d..%d", f.said(), set.Value, f.Min, f.Max)
		}
		if f.TaggedFacing {
			if _, ok := alm.WithSecondFacing(binary.LittleEndian.Uint32(next[f.Offset:]), uint8(set.Value)); !ok {
				return ErrFacingConflict
			}
		}
		if f.Check == CheckUnitGroup && e.Profile().ReservedGroup(uint32(set.Value)) {
			return fmt.Errorf("mapedit: %s %d is a value a script reads as a set of units", f.said(), set.Value)
		}
		if f.Offset >= len(next) && set.Value == 0 {
			return fmt.Errorf("mapedit: %s 0 adds nothing", f.said())
		}
		if f.Check == CheckStructureIdentity {
			parts, err := e.structureIdentityParts(i, f.decode(next[f.Offset:]), set.Value)
			if err != nil {
				return err
			}
			extra = append(extra, parts...)
		}
		next = f.write(next, set.Value)
		if w.sec.reshape != nil {
			next = w.sec.reshape(next)
		}
		if w.sec.length(e, next) != len(next) {
			return fmt.Errorf("mapedit: %s %d would not be one type-%d record", f.said(), set.Value, w.sec.typeID)
		}
		lo, hi = min(lo, f.Offset), max(hi, f.Offset+f.Width)
	}
	if len(next) == l {
		e.apply(append(edit{replace(at+lo-w.omitted, rec[lo:hi], next[lo:hi])}, extra...))
		return nil
	}
	e.apply(append(edit{replace(at, w.stored(rec), w.stored(next)), e.sizeWordPart(w.span, len(next)-l)}, extra...))
	return nil
}

// TextFieldValue reads a text field through its codec, stopping at its first NUL.
func (e *Editor) TextFieldValue(k Kind, i int, key string) (string, error) {
	rec, err := e.Record(k, i)
	if err != nil {
		return "", err
	}
	row := e.rowOf(k)
	f, ok := fieldByKey(row.fields(e, rec), key)
	if !ok || f.Text == nil {
		return "", fmt.Errorf("mapedit: no %s text field %q", row.name, key)
	}
	return e.TextField(*f.Text).Decode(rec[f.Offset : f.Offset+f.Width]), nil
}

// SetTextField writes one text field through its codec as one undo step.
func (e *Editor) SetTextField(k Kind, i int, key, value string) error {
	w, err := e.walkIndex(k, "set a text field of", i)
	if err != nil {
		return err
	}
	rec := w.record(e, i)
	f, ok := fieldByKey(w.sec.fields(e, rec), key)
	if !ok || f.Text == nil {
		return fmt.Errorf("mapedit: no %s text field %q", w.sec.name, key)
	}
	if !utf8.ValidString(value) || strings.IndexByte(value, 0) >= 0 {
		return fmt.Errorf("mapedit: %s needs valid text without NUL", f.said())
	}
	out, err := e.TextField(*f.Text).Image(value)
	if err != nil {
		return fmt.Errorf("mapedit: %s: %w", f.said(), err)
	}
	at, _ := w.at(i)
	p := at + f.Offset - w.omitted
	e.apply(edit{replace(p, e.data[p:p+f.Width], out)})
	return nil
}

// write returns a fresh copy of rec with v written into f: in place, as a
// new element at the record's end, or, for an element set to 0, without it.
func (f Field) write(rec []byte, v int64) []byte {
	out := cloneBytes(rec)
	if f.Element == 0 {
		f.put(out[f.Offset:], v)
		return out
	}
	count := binary.LittleEndian.Uint32(out[f.Counter:])
	switch {
	case f.Offset >= len(rec) || f.Insert:
		if v == 0 {
			return out
		}
		el := make([]byte, f.Element)
		if f.CopyOffset > 0 {
			copy(el, rec[f.CopyOffset:f.CopyOffset+f.Element])
		} else {
			f.put(el, v)
		}
		out = append(out[:f.Offset], append(el, out[f.Offset:]...)...)
		count++
	case v == 0:
		out = append(out[:f.Offset], out[f.Offset+f.Element:]...)
		count--
	default:
		f.put(out[f.Offset:], v)
	}
	binary.LittleEndian.PutUint32(out[f.Counter:], count)
	return out
}

func (f Field) put(b []byte, v int64) {
	if f.TaggedFacing {
		word, _ := alm.WithSecondFacing(binary.LittleEndian.Uint32(b), uint8(v))
		binary.LittleEndian.PutUint32(b, word)
		return
	}
	if f.WholePower {
		if f.decode(b) == v {
			return // the record already casts at v and keeps its word
		}
		if v > int64(alm.WholePowerFrom) {
			v |= int64(alm.WholePowerMark)
		}
	}
	if f.Mask != 0 {
		raw := f
		raw.Mask = 0
		raw.put(b, raw.decode(b)&^int64(f.Mask)|v&int64(f.Mask))
		return
	}
	if f.Bit != 0 {
		word := binary.LittleEndian.Uint32(b) &^ f.Bit
		if v != 0 {
			word |= f.Bit
		}
		binary.LittleEndian.PutUint32(b, word)
		return
	}
	switch f.Width {
	case 1:
		b[0] = byte(v)
	case 2:
		binary.LittleEndian.PutUint16(b, uint16(v))
	default:
		binary.LittleEndian.PutUint32(b, uint32(v))
	}
}

func (f Field) decode(b []byte) int64 {
	if f.TaggedFacing {
		return int64(alm.SecondFacing(binary.LittleEndian.Uint32(b)))
	}
	if f.WholePower {
		power, _ := alm.HeldPowerOf(binary.LittleEndian.Uint16(b))
		return int64(power)
	}
	if f.Mask != 0 {
		raw := f
		raw.Mask = 0
		return raw.decode(b) & int64(f.Mask)
	}
	switch {
	case f.Bit != 0:
		if binary.LittleEndian.Uint32(b)&f.Bit != 0 {
			return 1
		}
		return 0
	case f.Width == 1:
		return int64(b[0])
	case f.Width == 2 && f.Signed:
		return int64(int16(binary.LittleEndian.Uint16(b)))
	case f.Width == 2:
		return int64(binary.LittleEndian.Uint16(b))
	case f.Signed:
		return int64(int32(binary.LittleEndian.Uint32(b)))
	default:
		return int64(binary.LittleEndian.Uint32(b))
	}
}
