package sim

import (
	"encoding/binary"
	"encoding/json"
	"fmt"

	"againrom/pkg/intmath"
)

// SourceNumber names one number of a source actor whose record field, a
// signed word or a byte, a live value can exceed (DIV-7018).
type SourceNumber uint8

const (
	NumberBody SourceNumber = iota
	NumberReaction
	NumberMind
	NumberSpirit
	NumberCapacity
	NumberHealth
	NumberHealthMax
	NumberMana
	NumberManaMax
	NumberManaFloor
	NumberToHit
	NumberDamageBase
	NumberDamageSpread
	NumberDefence
	NumberAbsorption
	NumberModBody
	NumberModReaction
	NumberModMind
	NumberModSpirit
	NumberModCapacity
	NumberModHealthMax
	NumberModHealthRegeneration
	NumberModManaMax
	NumberModManaRegeneration
	NumberModToHit
	NumberModDamageBase
	NumberModDamageSpread
	NumberModDefence
	NumberModAbsorption
	NumberOwnWeight
	NumberLoad
	SourceNumbers
)

// SourceWide is the whole values of the numbers past their fields, zero where
// the field holds the number.
type SourceWide [SourceNumbers]int32

// MarshalJSON writes the two weights only where one is wide, so the document
// of an actor whose weights their words hold keeps its bytes.
func (w SourceWide) MarshalJSON() ([]byte, error) {
	if w[NumberOwnWeight] == 0 && w[NumberLoad] == 0 {
		return json.Marshal(w[:NumberOwnWeight])
	}
	return json.Marshal(w[:])
}

// ItemNumber is SourceNumber for the source equipment block of an item.
type ItemNumber uint8

const (
	ItemToHit ItemNumber = iota
	ItemDamageBase
	ItemDamageSpread
	ItemDefence
	ItemAbsorption
	ItemNumbers
)

// heldByWord reports whether a record word is v's: the nearest word SAVE
// writes, or the low bits an older SAVE wrote.
func heldByWord(v int32, word uint16) bool { return word == intmath.Word(v) || word == uint16(v) }

// numberField is the one place a number meets its field: a signed word, an
// unsigned byte, or a signed byte, in bytes or in a uint16.
type numberField struct {
	word  *uint16
	bytes []byte
	small byte
}

const (
	byteUnsigned byte = 1 + iota
	byteSigned
)

func (f numberField) held() int32 {
	switch {
	case f.word != nil:
		return int32(int16(*f.word))
	case f.small == byteUnsigned:
		return int32(f.bytes[0])
	case f.small == byteSigned:
		return int32(int8(f.bytes[0]))
	}
	return int32(int16(binary.LittleEndian.Uint16(f.bytes)))
}

// put writes the value of the field nearest v.
func (f numberField) put(v int32) {
	switch {
	case f.word != nil:
		*f.word = intmath.Word(v)
	case f.small == byteUnsigned:
		f.bytes[0] = intmath.Byte(v)
	case f.small == byteSigned:
		f.bytes[0] = byte(int8(max(-128, min(v, 127))))
	default:
		binary.LittleEndian.PutUint16(f.bytes, intmath.Word(v))
	}
}

// nearest is what the field holds once put wrote v.
func (f numberField) nearest(v int32) int32 {
	var word uint16
	var raw [2]byte
	g := numberField{bytes: raw[:], small: f.small}
	if f.word != nil {
		g = numberField{word: &word}
	}
	g.put(v)
	return g.held()
}

// number is the whole value: the wide one while the field still holds what
// put wrote for it, else the field's own.
func (f numberField) number(wide int32) int32 {
	held := f.held()
	if wide != 0 && wide != held && f.nearest(wide) == held {
		return wide
	}
	return held
}

// set writes v and returns the wide value to keep beside the field, zero for
// a v the field holds.
func (f numberField) set(v int32) int32 {
	f.put(v)
	if f.held() == v {
		return 0
	}
	return v
}

func (s *SourceActor) field(n SourceNumber) numberField {
	switch {
	case n >= NumberOwnWeight:
		return numberField{word: &s.Stats[5+n-NumberOwnWeight]}
	case n <= NumberSpirit:
		return numberField{word: &s.Stats[n]}
	case n == NumberManaFloor:
		return numberField{word: &s.ManaFloor}
	case n < NumberManaFloor:
		return numberField{word: &s.Stats[[...]int{7, 8, 9, 11, 12}[n-NumberCapacity]]}
	case n == NumberToHit:
		return numberField{bytes: s.Attack[0:]}
	case n <= NumberDamageSpread:
		return numberField{bytes: s.Attack[14+n-NumberDamageBase:], small: byteUnsigned}
	case n <= NumberAbsorption:
		return numberField{bytes: s.Defence[2*(n-NumberDefence):]}
	case n <= NumberModSpirit:
		return numberField{bytes: s.Modifier[n-NumberModBody:], small: byteSigned}
	case n <= NumberModManaRegeneration:
		return numberField{bytes: s.Modifier[6+2*(n-NumberModCapacity):]}
	case n == NumberModToHit:
		return numberField{bytes: s.Modifier[18:]}
	case n <= NumberModDamageSpread:
		return numberField{bytes: s.Modifier[32+n-NumberModDamageBase:], small: byteUnsigned}
	}
	return numberField{bytes: s.Modifier[42+2*(n-NumberModDefence):]}
}

// Number is the whole value of n.
func (s *SourceActor) Number(n SourceNumber) int32 { return s.field(n).number(s.Wide[n]) }

// SetNumber writes v into n's field and keeps v beside a field it exceeds.
func (s *SourceActor) SetNumber(n SourceNumber, v int32) { s.Wide[n] = s.field(n).set(v) }

// AddNumber adds v to n with no wrap.
func (s *SourceActor) AddNumber(n SourceNumber, v int32) {
	s.SetNumber(n, intmath.Add32(s.Number(n), v))
}

func (s *SourceEquipment) field(n ItemNumber) numberField {
	switch n {
	case ItemToHit:
		return numberField{bytes: s.Attack[0:]}
	case ItemDamageBase, ItemDamageSpread:
		return numberField{bytes: s.Attack[14+n-ItemDamageBase:], small: byteUnsigned}
	}
	return numberField{bytes: s.Defence[2*(n-ItemDefence):]}
}

// Number is the whole value of n.
func (s *SourceEquipment) Number(n ItemNumber) int32 { return s.field(n).number(s.Wide[n]) }

// Held is what n's field alone holds.
func (s *SourceEquipment) Held(n ItemNumber) int32 { return s.field(n).held() }

// SetNumber writes v into n's field and keeps v beside a field it exceeds.
func (s *SourceEquipment) SetNumber(n ItemNumber, v int32) { s.Wide[n] = s.field(n).set(v) }

// The wide section: one row for each wide value, in order. A World without one
// writes nothing, so its bytes and digest stay. A row is a kind, an entity id,
// item ordinal or registry index, the number and its value. The last three
// kinds are weights, whose number is 0.
const (
	wideNumberRowLen      = 10
	wideNumberOfActor     = 0
	wideNumberOfItem      = 1
	wideNumberOfSavedItem = 2
	wideWeightOfActor     = 3
	wideWeightOfItem      = 4
	wideWeightOfSavedItem = 5
	wideNumberFlag        = 1 << 30
	actorLoadSpanMask     = 1<<30 - 1
	sourceEquipmentPrefix = 1 << 31
)

func (w *World) eachWideNumber(visit func(kind byte, key uint32, n uint8, v int32)) {
	for i := range w.entities {
		id := uint32(w.entities[i].ID)
		w.entities[i].ActorLoad.Source.eachWide(func(n SourceNumber, _, v int32) { visit(wideNumberOfActor, id, uint8(n), v) })
	}
	w.eachSourceEquipment(func(o uint32, _ uint16, s *SourceEquipment) {
		s.eachWide(func(n ItemNumber, _, v int32) { visit(wideNumberOfItem, o, uint8(n), v) })
	})
	if w.savedObjects != nil {
		for i := range w.savedObjects.Items {
			s := &w.savedObjects.Items[i].Value.SourceEquipment
			s.eachWide(func(n ItemNumber, _, v int32) { visit(wideNumberOfSavedItem, uint32(i), uint8(n), v) })
		}
	}
	for kind := byte(wideWeightOfActor); kind <= wideWeightOfSavedItem; kind++ {
		w.eachWeight(kind, func(key uint32, v *int32) {
			if int32(int16(*v)) != *v {
				visit(kind, key, 0, *v)
			}
		})
	}
}

// eachWeight visits the weights of one kind of the wide section.
func (w *World) eachWeight(kind byte, visit func(key uint32, v *int32)) {
	switch {
	case kind == wideWeightOfActor:
		for i := range w.entities {
			visit(uint32(w.entities[i].ID), &w.entities[i].ActorLoad.OwnWeight)
		}
	case kind == wideWeightOfItem:
		w.eachOwnedItem(func(o uint32, _ itemPlace, i *ItemInstance) { visit(o, &i.Weight) })
	case kind == wideWeightOfSavedItem && w.savedObjects != nil:
		for i := range w.savedObjects.Items {
			visit(uint32(i), &w.savedObjects.Items[i].Value.Weight)
		}
	}
}

// eachWide visits each number that exceeds its field, with what the field holds.
func (s *SourceActor) eachWide(visit func(n SourceNumber, held, v int32)) {
	for n, wide := range s.Wide {
		if f := s.field(SourceNumber(n)); wide != 0 && f.number(wide) != f.held() {
			visit(SourceNumber(n), f.held(), wide)
		}
	}
}

func (s *SourceEquipment) eachWide(visit func(n ItemNumber, held, v int32)) {
	for n, wide := range s.Wide {
		if f := s.field(ItemNumber(n)); wide != 0 && f.number(wide) != f.held() {
			visit(ItemNumber(n), f.held(), wide)
		}
	}
}

// Exceeds reports an item one of whose numbers its record cannot hold.
func (s SourceEquipment) Exceeds() (yes bool) {
	s.eachWide(func(ItemNumber, int32, int32) { yes = true })
	return yes
}

// wideNumberSectionLen is the section's length with its own u32 count, or 0.
func (w *World) wideNumberSectionLen() int {
	n := 0
	w.eachWideNumber(func(byte, uint32, uint8, int32) { n += wideNumberRowLen })
	if n != 0 {
		n += 4
	}
	return n
}

func (w *World) encodeWideNumbers(b []byte, off int) int {
	start := off
	w.eachWideNumber(func(kind byte, key uint32, n uint8, v int32) {
		b[off], b[off+5] = kind, n
		binary.LittleEndian.PutUint32(b[off+1:], key)
		binary.LittleEndian.PutUint32(b[off+6:], uint32(v))
		off += wideNumberRowLen
	})
	binary.LittleEndian.PutUint32(b[off:], uint32(off-start))
	return off + 4
}

// decodeWideNumbers reads the rows of one kind; the World holds the actors
// before the items, and the items before the registry.
func (w *World) decodeWideNumbers(rows []byte, kind byte) error {
	if len(rows)%wideNumberRowLen != 0 {
		return fmt.Errorf("sim: invalid wide number span")
	}
	items, weights := map[uint32]*SourceEquipment{}, map[uint32]*int32{}
	if len(rows) != 0 {
		w.eachWeight(kind, func(key uint32, v *int32) { weights[key] = v })
	}
	switch {
	case kind == wideNumberOfItem:
		w.eachSourceEquipment(func(o uint32, _ uint16, s *SourceEquipment) { items[o] = s })
	case kind == wideNumberOfSavedItem && w.savedObjects != nil:
		for i := range w.savedObjects.Items {
			items[uint32(i)] = &w.savedObjects.Items[i].Value.SourceEquipment
		}
	}
	for ; len(rows) != 0; rows = rows[wideNumberRowLen:] {
		key, n, v := binary.LittleEndian.Uint32(rows[1:]), rows[5], int32(binary.LittleEndian.Uint32(rows[6:]))
		if rows[0] > wideWeightOfSavedItem {
			return fmt.Errorf("sim: invalid wide number kind")
		}
		if rows[0] != kind {
			continue
		}
		ok := false
		if kind >= wideWeightOfActor {
			if held := weights[key]; held != nil && n == 0 && *held != v && int32(int16(intmath.Word(v))) == *held {
				*held, ok = v, true
			}
		} else if kind != wideNumberOfActor {
			if s := items[key]; s != nil && n < uint8(ItemNumbers) {
				ok = widenField(s.field(ItemNumber(n)), &s.Wide[n], v)
			}
		} else if i := indexOfEntity(w.entities, EntityID(key)); i >= 0 && n < uint8(SourceNumbers) {
			s := &w.entities[i].ActorLoad.Source
			ok = s.Class != 0 && widenField(s.field(SourceNumber(n)), &s.Wide[n], v)
		}
		if !ok {
			return fmt.Errorf("sim: wide number has no field")
		}
	}
	return nil
}

// widenField restores one wide value over a field that holds its nearest.
func widenField(f numberField, wide *int32, v int32) bool {
	if *wide != 0 || v == f.held() || f.nearest(v) != f.held() {
		return false
	}
	*wide = v
	return true
}
