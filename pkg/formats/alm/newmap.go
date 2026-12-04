package alm

import (
	"encoding/binary"
	"fmt"
)

// Bounds of a new map's sides: the original editor's dialog offers 32 to 256
// in steps of 8 (ALM-NEWMAP-237). A side of 16 or less is border ring
// throughout (TERR-PLACE-208), so no unit could stand on it.
const (
	NewMapMinSide  = 32
	NewMapMaxSide  = 256
	NewMapSideStep = 8

	// NewMapDefaultSide is the side of the default map (ALM-NEWMAP-237).
	NewMapDefaultSide = 80

	// NewMapMaxAltitude is the top of the original new-map dialog's height
	// slider, 0..126 (TERR-246). It is the dialog's limit, not the format's:
	// MaxHeight is the range the height tool and the maps hold.
	NewMapMaxAltitude = 126
)

// NewMapSpec chooses the size and the fills of a new map. The zero value is
// not valid; DefaultNewMap returns the defaults.
type NewMapSpec struct {
	Width, Height int
	Tile          uint16 // the word every tile cell holds
	Altitude      uint8  // the byte every height cell holds
	// Format is the grammar the map is built in, its row of newMapForms;
	// the zero value is the first game's.
	Format Format
}

// DefaultNewMap is an 80 x 80 map of Grass at height 64 (ALM-NEWMAP-237,
// TERR-246).
func DefaultNewMap() NewMapSpec {
	return NewMapSpec{Width: NewMapDefaultSide, Height: NewMapDefaultSide, Tile: 0x11, Altitude: 64}
}

// newMapWord is one defaulted type-0 word.
type newMapWord struct {
	off    int
	value  uint32
	source string
}

// newMapMeta lists the type-0 words a new map carries other than the sides,
// the group mask and the zero words. +0x18 is recomputed from the tile plane
// (ALM-SAVE-238); +0x20, +0x24, +0x28 and +0x2c are 0 (ALM-NEWMAP-236); the
// bytes past the name and the 512 bytes at +0x78 are zero (DIV-3250).
var newMapMeta = []newMapWord{
	{MetaAngle, 0x3f490fda, "ALM-NEWMAP-236"},
	{MetaWord0C, 360, "ALM-NEWMAP-236, ALM-METADEFAULT-186"},
	{MetaWord10, 21, "ALM-NEWMAP-236"},
	{MetaWord14, 63, "ALM-NEWMAP-236"},
	{MetaGroupCount, 2, "ALM-NEWMAP-236"},
	{MetaWord70, 4, "ALM-NEWMAP-236"},
	{MetaWord74, 1, "ALM-NEWMAP-236"},
}

// newMapName is the type-0 name of a new map (ALM-NEWMAP-236).
const newMapName = "Multiplayer Map"

// newMapPlayer is one roster record in the writer's order: the id word at
// +0x00, the side word at +0x04, the scalar at +0x08 and the name at +0x0c
// (ALM-NEWMAP-258).
type newMapPlayer struct {
	id, side, scalar uint32
	name             string
}

// newMapRoster is the two-player roster: the original editor's player
// constructor takes (1, 1) and (2, 2), the names are Self and Enemy, the side
// words 0 and 1 and the scalars 0 (ALM-NEWMAP-258).
var newMapRoster = []newMapPlayer{
	{1, 0, 0, "Self"},
	{2, 1, 0, "Enemy"},
}

// Relation words of a roster row: 2 on the record's own slot and 1 on each of
// the other fifteen (ALM-NEWMAP-258).
const (
	newMapRelationSelf  = 2
	newMapRelationOther = 1
)

// newMapRecords is the record order of a new map: the original writer's
// 0, 1, 2, 3, 5, 9, 8, 7 (ALM-NEWMAP-237) with the empty type-4 and type-6
// records the installed order places after type 5 and type 8 (DIV-3207).
var newMapRecords = [...]uint32{0, 1, 2, 3, 5, 4, 9, 8, 6, 7}

// Sizes of the fixed payloads (ALM-NEWMAP-237).
const (
	newMapType9Size = 4  // a zero count
	newMapType7Size = 12 // three zero counts
	newMapVersion   = 990
)

// Validate reports why the spec cannot build a map.
func (s NewMapSpec) Validate() error {
	for _, side := range []struct {
		name string
		v    int
	}{{"width", s.Width}, {"height", s.Height}} {
		if side.v < NewMapMinSide || side.v > NewMapMaxSide || side.v%NewMapSideStep != 0 {
			return fmt.Errorf("alm: new map %s %d is not %d to %d in steps of %d",
				side.name, side.v, NewMapMinSide, NewMapMaxSide, NewMapSideStep)
		}
	}
	if s.Tile&^tileSaveMask != 0 {
		return fmt.Errorf("alm: new map tile word %#x holds bits the save clears", s.Tile)
	}
	if s.Altitude > NewMapMaxAltitude {
		return fmt.Errorf("alm: new map altitude %d is above %d", s.Altitude, NewMapMaxAltitude)
	}
	if int(s.Format) >= len(newMapForms) {
		return fmt.Errorf("alm: new map format %d has no form", s.Format)
	}
	return nil
}

// tileSaveMask is the tile word bits the original save keeps (ALM-SAVE-238).
const tileSaveMask = TileImpassable | TileIndexMask

// NewMap is the one constructor of a map from nothing. It returns a Document
// opened through the same route as any other stream: the bytes are built from
// the defaults tables above and then accepted by OpenDocument, so the model
// edits the result like an installed map and no second map model exists.
//
// Every default is a row of data naming what states it: a claim, or a
// divergence row where the claims leave the value open. The spec's format
// picks its row of newMapForms; the planes are built alike.
func NewMap(spec NewMapSpec) (*Document, error) {
	if err := spec.Validate(); err != nil {
		return nil, err
	}
	form := newMapForms[spec.Format]
	cells := spec.Width * spec.Height
	le := binary.LittleEndian
	meta, err := form.meta(spec)
	if err != nil {
		return nil, err
	}
	tiles := make([]byte, 2*cells)
	for i := 0; i < cells; i++ {
		le.PutUint16(tiles[2*i:], spec.Tile)
	}
	heights := make([]byte, cells)
	for i := range heights {
		heights[i] = spec.Altitude
	}
	payload := form.payloads()
	payload[TypeMeta], payload[TypeTiles], payload[TypeAltitude], payload[TypeOverlay] = meta, tiles, heights, make([]byte, cells)

	out := make([]byte, FileHeaderSize)
	le.PutUint32(out[FileMagicAt:], fileMagic)
	le.PutUint32(out[FileHeaderLength:], fileHdrLen)
	le.PutUint32(out[FileDataSize:], uint32(4*cells+72))
	le.PutUint32(out[FileRecordCount:], uint32(len(form.records)))
	le.PutUint32(out[FileFormatVersion:], form.version)
	for _, id := range form.records {
		size := uint32(len(payload[id]))
		if id == TypeMeta && form.metaDeclared != 0 {
			size = form.metaDeclared
		}
		hdr := make([]byte, RecordHeaderSize)
		le.PutUint32(hdr[RecordTag:], recordTag)
		le.PutUint32(hdr[RecordHeaderLength:], recordHdrLen)
		le.PutUint32(hdr[RecordPayloadSize:], size)
		le.PutUint32(hdr[RecordTypeID:], id)
		out = append(append(out, hdr...), payload[id]...)
	}
	return OpenDocument(out, spec.Format)
}

// newMapForm is one format's new map besides its three planes: the file
// version, the record order, the type-0 payload with the size its header
// declares (0: the payload's length), and the payload of every record other
// than types 0 to 3.
type newMapForm struct {
	version      uint32
	records      []uint32
	meta         func(NewMapSpec) ([]byte, error)
	metaDeclared uint32
	payloads     func() map[uint32][]byte
}

// newMapForms is the new map of each format. The second game's is the
// record set its editor's full save writes for a map with no placed element,
// version 0x640 and a type-0 record of 660 bytes declaring 644
// (R2-ASSET-231); its contents are DIV-5750.
var newMapForms = [...]newMapForm{
	FirstFormat:  {version: newMapVersion, records: newMapRecords[:], meta: firstNewMeta, payloads: firstNewPayloads},
	SecondFormat: {version: rom2MaxVersion, records: secondNewRecords, meta: secondNewMeta, metaDeclared: rom2MetaDeclared, payloads: secondNewPayloads},
}

// rom2MetaDeclared is the size the second game's editor declares for the
// 660-byte type-0 record (R2-ASSET-231).
const rom2MetaDeclared = 644

// firstNewMeta is the first game's new type-0 record.
func firstNewMeta(spec NewMapSpec) ([]byte, error) {
	meta := make([]byte, MetaSize)
	le := binary.LittleEndian
	le.PutUint32(meta[MetaWidth:], uint32(spec.Width))
	le.PutUint32(meta[MetaHeight:], uint32(spec.Height))
	for _, w := range newMapMeta {
		le.PutUint32(meta[w.off:], w.value)
	}
	le.PutUint32(meta[MetaBitmask:], TileGroupMask([]uint16{spec.Tile}))
	name, err := EncodeName(newMapName)
	if err != nil {
		return nil, err
	}
	copy(meta[MetaName:], name)
	return meta, nil
}

// firstNewPayloads are the first game's records past the planes.
func firstNewPayloads() map[uint32][]byte {
	le := binary.LittleEndian
	roster := make([]byte, 0, GroupSize*len(newMapRoster))
	for i, p := range newMapRoster {
		rec := make([]byte, GroupSize)
		le.PutUint32(rec[GroupColour:], p.id)
		le.PutUint32(rec[GroupControl:], p.side)
		le.PutUint32(rec[GroupScalar:], p.scalar)
		copy(rec[GroupName:GroupName+GroupNameLen], p.name)
		for k := 0; k < GroupRelationCount; k++ {
			word := uint16(newMapRelationOther)
			if k == i {
				word = newMapRelationSelf
			}
			le.PutUint16(rec[GroupRelations+2*k:], word)
		}
		roster = append(roster, rec...)
	}
	return map[uint32][]byte{
		5: roster, 4: nil, 6: nil, 8: nil,
		9: make([]byte, newMapType9Size), 7: make([]byte, newMapType7Size),
	}
}

// secondNewRecords is the second game's editor's record order without
// types 4 and 6, which it leaves out when no element is placed
// (R2-ASSET-231).
var secondNewRecords = []uint32{0, 1, 2, 3, 5, 11, 9, 8, 7, 10, 12}

// secondNewMeta is the second game's new type-0 record: the sides, the
// tile group mask both of its writers compute (R2-ASSET-231), and 1 in the
// dwords 0x84 and 0x88, the values the loader leaves with no type-0 record
// (R2-ENGINE-2292, Medium for the fields). The name, the description and
// every count are zero.
func secondNewMeta(spec NewMapSpec) ([]byte, error) {
	meta := make([]byte, rom2MetaSize)
	le := binary.LittleEndian
	le.PutUint32(meta[MetaWidth:], uint32(spec.Width))
	le.PutUint32(meta[MetaHeight:], uint32(spec.Height))
	le.PutUint32(meta[MetaBitmask:], TileGroupMask([]uint16{spec.Tile}))
	le.PutUint32(meta[rom2WordsAt:], 1)
	le.PutUint32(meta[SecondMetaLevel:], 1)
	return meta, nil
}

// secondNewPayloads are the second game's records past the planes: no
// player, element or list; the type-9 and type-7 zero counts; and the
// type-12 head the loader stores before its record loop, three zeros and
// four -1 (R2-ENGINE-2292): a head at cell 0, 0 of radius 0 with no theme
// (R2-ASSET-084).
func secondNewPayloads() map[uint32][]byte {
	le := binary.LittleEndian
	head := make([]byte, 0, rom2Type12Head)
	for _, v := range []int32{0, 0, 0, -1, -1, -1, -1} {
		head = le.AppendUint32(head, uint32(v))
	}
	return map[uint32][]byte{
		5: nil, SecondTypeLists: nil, 8: nil, 10: nil,
		9: make([]byte, newMapType9Size), 7: make([]byte, newMapType7Size), 12: head,
	}
}
