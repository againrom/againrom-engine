package sav

import (
	"encoding/binary"
	"fmt"

	"againrom/pkg/formats/bytecursor"
)

// An archive may name one item, and one effect of it, many times over in two
// bytes each, so an actor's things are bounded before they are copied: his
// units and the effects on them by a list's own bound, one thing's effects by
// the byte that counts them in the file's item record (ITEM-281).
const (
	maxActorThings  = maxListElements
	maxThingEffects = 1<<8 - 1
)

// EncodeActorArchive is data's actor as the first game's network character
// file holds a hero: one archive root in the save compressor's form
// (PARTY-CARRY-005). A definition row above a byte is written as its low
// byte, since the form has no place for the rest.
func EncodeActorArchive(data DocumentFragment) ([]byte, error) {
	objects, err := fragmentObjects(data)
	if err != nil {
		return nil, err
	}
	w := newArchiveWriter()
	w.carryRows = true
	if err := w.reference(objects[data.Actor-1], 0); err != nil {
		return nil, err
	}
	return Compress(w.b), nil
}

// maxActorArchive bounds the unpacked bytes of one actor of a character file.
const maxActorArchive = 32 << 20

// DecodeActorArchive reads the one actor of such an archive. The file counts
// its bytes in words, so one byte may follow the codec's last opcode and one
// may pad the archive.
func DecodeActorArchive(blob []byte) (DocumentCharacter, error) {
	if len(blob) < 4 || binary.LittleEndian.Uint32(blob) > maxActorArchive/2 {
		return DocumentCharacter{}, fmt.Errorf("sav: actor archive of %d bytes declares no valid size", len(blob))
	}
	body, err := Decompress(blob)
	if err != nil {
		var short error
		if body, short = Decompress(blob[:len(blob)-1]); short != nil {
			return DocumentCharacter{}, err
		}
	}
	w := &walker{Cursor: bytecursor.Cursor{B: body}, next: 1, classes: map[uint16]string{}, objects: map[uint16]*Record{}}
	r, err := w.object(0)
	if err != nil {
		return DocumentCharacter{}, err
	}
	if r == nil || w.Remaining() > 1 {
		return DocumentCharacter{}, fmt.Errorf("sav: actor archive is not one actor")
	}
	if err := boundActorThings(r); err != nil {
		return DocumentCharacter{}, err
	}
	c, err := character(r)
	if err != nil {
		return DocumentCharacter{}, err
	}
	if c.Basis, err = actorBasisFields(r); err != nil {
		return DocumentCharacter{}, err
	}
	return DocumentCharacter{Character: c, Face: uint8(r.value("U4B"))}, nil
}

// boundActorThings refuses an actor whose worn and carried things, every
// repeated reference and every unit of a stack counted, pass the bounds.
func boundActorThings(r *Record) error {
	units, effects := 0, 0
	worn := EquipmentFields()
	for _, site := range append(worn[:], "Inventory") {
		for _, item := range r.Refs[site] {
			n, each := max(1, int(uint16(item.value("F42")))), len(item.Refs["Effects"])
			if each > maxThingEffects {
				return fmt.Errorf("sav: an item of the actor holds %d effects, past %d", each, maxThingEffects)
			}
			units, effects = units+n, effects+n*each
			if units > maxActorThings || effects > maxActorThings {
				return fmt.Errorf("sav: the actor holds %d items with %d effects, past %d", units, effects, maxActorThings)
			}
		}
	}
	return nil
}
