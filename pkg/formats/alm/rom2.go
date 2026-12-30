package alm

import (
	"encoding/binary"
	"fmt"
	"slices"

	"againrom/pkg/rowtable"
)

const (
	rom2MinVersion = 1300
	rom2MaxVersion = 1600

	rom2MetaSize   = 660
	rom2UnitSize   = 48
	rom2ObjectExt  = 0x1000000
	rom2Type10Size = 16
	rom2Type11A    = 12
	rom2Type11B    = 84
	rom2Type11C    = 12
	rom2Type12Head = 28
	rom2Type12Elem = 28

	rom2CountsAt = 0x30
	rom2NameAt   = 0x44
	rom2WordsAt  = 0x84
	rom2ExtraAt  = 0x8c
	rom2DescAt   = 0x94
)

// MetaText is a type-0 text field: its payload offset and its field.
type MetaText struct {
	At    int
	Field TextField
}

// metaTexts is, per format, the type-0 name and description fields and the
// offset of the mode word. The second game reads 64 and 512 raw bytes with no
// length test, so the width is the limit (R2-ENGINE-2111, R2-ENGINE-2288).
var metaTexts = [...]struct {
	name, desc MetaText
	mode       int
}{
	FirstFormat:  {MetaText{MetaName, MapNameText}, MetaText{MetaDesc, DescriptionText}, MetaWord70},
	SecondFormat: {MetaText{rom2NameAt, MapNameText}, MetaText{rom2DescAt, TextField{Name: "description", Width: MetaDescBlockLen, Terminated: true}}, rom2WordsAt},
}

// MetaModeAt is the type-0 offset of format f's mode word, Word70; Word74
// follows it (R2-ENGINE-2651).
func MetaModeAt(f Format) int { return metaTexts[f].mode }

// MetaTexts is the name and description fields of format f.
func MetaTexts(f Format) (name, desc MetaText) {
	r := metaTexts[f]
	return r.name, r.desc
}

// Format selects the map grammar of an install.
type Format uint8

const (
	FirstFormat Format = iota
	SecondFormat
)

// formatNames are the grammars by the name an edition's MapFormat field
// gives.
var formatNames = rowtable.New("map format", "MapFormat",
	rowtable.Row[Format]{Name: "rom1", Value: FirstFormat}, rowtable.Row[Format]{Name: "rom2", Value: SecondFormat})

// FormatNamed is the grammar an edition names for a new map; a name without
// a row panics. A map on disk is read by its version.
func FormatNamed(name string) Format { return formatNames.Of(name) }

type dialect = Format

const (
	dialectROM1 = FirstFormat
	dialectROM2 = SecondFormat
)

// againromRecords is, per format, which Againrom records its reader takes:
// both games carry the extended script record (DIV-4599), the texts record
// and the speakers record, which the second game's loaders pass over as
// every type above 12 (R2-ENGINE-2290, DIV-5751).
var againromRecords = [...]struct{ script, texts, speakers bool }{
	FirstFormat:  {script: true, texts: true, speakers: true},
	SecondFormat: {script: true, texts: true, speakers: true},
}

func selectedFormat(formats []Format) Format {
	if len(formats) > 0 {
		return formats[0]
	}
	return FirstFormat
}

// IsMap reports whether data starts with the header of a map file.
func IsMap(data []byte) bool {
	return len(data) >= FileMagicAt+4 && binary.LittleEndian.Uint32(data[FileMagicAt:]) == fileMagic
}

// FormatOf is the grammar the map's own header declares.
func FormatOf(data []byte) Format {
	if len(data) < FileFormatVersion+4 {
		return FirstFormat
	}
	if v := binary.LittleEndian.Uint32(data[FileFormatVersion:]); v >= rom2MinVersion && v <= rom2MaxVersion {
		return SecondFormat
	}
	return FirstFormat
}

// PayloadExtent is the byte length a loader of the format reads for a record
// whose header declares size. The second game's editor declares 644 for the
// type-0 record it writes with 660 bytes, and its loader reads 660.
func PayloadExtent(f Format, typeID, size uint32) uint32 {
	if f == SecondFormat && typeID == TypeMeta {
		return rom2MetaSize
	}
	return size
}

func checkVersion(v uint32, d dialect) error {
	if d == dialectROM2 {
		if v < rom2MinVersion || v > rom2MaxVersion {
			return fmt.Errorf("alm: formatVersion %d outside the ROM2 range %d to %d", v, rom2MinVersion, rom2MaxVersion)
		}
		return nil
	}
	if v == skipHdrVersion {
		return fmt.Errorf("alm: formatVersion %d is the record-header-skipping dialect, which this reader does not implement", v)
	}
	if v > maxFormatVersion {
		return fmt.Errorf("alm: formatVersion %d, want at most %d", v, maxFormatVersion)
	}
	return nil
}

func decodeMetaROM2(p []byte) (angle float32, info Info, meta Meta, err error) {
	if len(p) != rom2MetaSize {
		return 0, info, meta, fmt.Errorf("alm: type-0 payload is %d bytes, want %d", len(p), rom2MetaSize)
	}
	head := make([]byte, MetaSize)
	copy(head, p[:rom2CountsAt])
	copy(head[MetaName:], p[rom2NameAt:rom2NameAt+MetaNameLen])
	copy(head[MetaWord70:], p[rom2WordsAt:rom2WordsAt+8])
	copy(head[MetaDesc:], p[rom2DescAt:rom2DescAt+MetaDescBlockLen])
	angle, info, meta, err = decodeMetaPayload(head)
	if err != nil {
		return 0, info, meta, err
	}
	le := binary.LittleEndian
	meta.Count10 = le.Uint32(p[rom2CountsAt:])
	for i := range meta.Count11 {
		meta.Count11[i] = le.Uint32(p[rom2CountsAt+4+4*i:])
	}
	meta.Count12 = le.Uint32(p[rom2CountsAt+16:])
	meta.Extra = [2]uint32{le.Uint32(p[rom2ExtraAt:]), le.Uint32(p[rom2ExtraAt+4:])}
	return angle, info, meta, nil
}

// listCount is a type-0 list count as the signed loops of types 10 to 12 take
// it: zero or below reads nothing (R2-ASSET-129).
func listCount(n uint32) uint64 { return uint64(max(int32(n), 0)) }

// decodeExtension takes the lists by their counts. A size that disagrees with
// the count misreads the next record, so the map is refused; the walk's last
// record has no next one, and its count alone decides (R2-ASSET-129).
func (m *Map) decodeExtension(f recordFrame) error {
	n10 := listCount(m.Meta.Count10)
	n11 := m.Meta.Count11
	n12 := listCount(m.Meta.Count12)
	want := [3]uint64{
		rom2Type10Size * n10,
		rom2Type11A*listCount(n11[0]) + rom2Type11B*listCount(n11[1]) + rom2Type11C*listCount(n11[2]),
		rom2Type12Head + rom2Type12Elem*n12,
	}
	for i := range want {
		if !f.extPresent[i] {
			continue
		}
		last := f.records[len(f.records)-1].TypeID == uint32(TypeIDCount+i)
		if last && uint64(len(f.lastExt)) >= want[i] {
			f.ext[i] = f.lastExt[:want[i]]
		}
		if uint64(len(f.ext[i])) != want[i] {
			return fmt.Errorf("alm: type%d payload is %d bytes, want %d", 10+i, len(f.ext[i]), want[i])
		}
		m.Extension[i] = cloneBytes(f.ext[i])
	}
	return nil
}

// rom2RewardMarkBit is bit 8 of a second-game type-6 record's dword 0x10, the
// bit the actor builder stores into actor +0x1a0.
const rom2RewardMarkBit = 8

// RewardMarkROM2 reports whether a second-game record carries bit 8 of dword
// 0x10, which the decode keeps in DefID. The first game reads that dword as a
// definition id, so only the second game's placement asks.
func (u Unit) RewardMarkROM2() bool { return u.DefID&rom2RewardMarkBit != 0 }

// DIV-4482. The low byte keeps the installed value (R2-ASSET-313).
const secondFacingTag uint32 = 0x41520000

// SecondFacing reads an authored direction or returns zero for a random draw.
func SecondFacing(word uint32) uint8 {
	if dir := uint8(word >> 8); word>>16 == secondFacingTag>>16 && dir > 0 && dir <= FacingDirections {
		return dir
	}
	return 0
}

// WithSecondFacing preserves the low byte and refuses unknown upper data.
func WithSecondFacing(word uint32, dir uint8) (uint32, bool) {
	if dir > FacingDirections || word > 255 && SecondFacing(word) == 0 {
		return word, false
	}
	if dir == 0 {
		return word & 255, true
	}
	return secondFacingTag | uint32(dir)<<8 | word&255, true
}

func (m *Map) decodeUnitsROM2(p []byte) error {
	n := int(m.Meta.Count6)
	if uint64(len(p)) != uint64(rom2UnitSize)*uint64(m.Meta.Count6) {
		return fmt.Errorf("alm: type6 payload is %d bytes, want %d (%d*#type6)", len(p), int64(rom2UnitSize)*int64(m.Meta.Count6), rom2UnitSize)
	}
	units := make([]Unit, n)
	le := binary.LittleEndian
	for i := range units {
		rec := p[i*rom2UnitSize : (i+1)*rom2UnitSize]
		hp, most := int16(le.Uint16(rec[SecondUnitHP:])), int16(le.Uint16(rec[SecondUnitHPMax:]))
		// A person's record with two equal words authors neither
		// (R2-ENGINE-1511); a maximum below 1 keeps the row's.
		if le.Uint32(rec[SecondUnitFlags:])&SecondUnitFlagHuman != 0 && hp == most {
			hp, most = -1, -1
		}
		units[i] = Unit{
			Tail:         UnitTail{HealthMax: uint16(max(most, 0)), Facing: SecondFacing(le.Uint32(rec[SecondUnitField20:]))},
			X:            le.Uint32(rec[0x00:]),
			Y:            le.Uint32(rec[0x04:]),
			ClassID:      int16(le.Uint16(rec[0x08:])),
			ClassSubID:   le.Uint16(rec[0x0a:]),
			Flags:        le.Uint32(rec[0x0c:]),
			DefID:        le.Uint32(rec[0x10:]),
			ServerID:     le.Uint32(rec[0x14:]),
			Owner:        le.Uint32(rec[0x18:]),
			LootLink:     le.Uint32(rec[0x1c:]),
			CurrentHP:    hp,
			HasCurrentHP: hp != -1,
			UnitID:       le.Uint16(rec[0x28:]),
			GroupID:      le.Uint32(rec[0x2c:]),
		}
	}
	m.Units = units
	m.AuthoredUnits = slices.Clone(units)
	return nil
}

// StructureAction is one type-11c record: the type-4 id of the structure it
// names, its gate and the index of an action node (R2-ENGINE-512).
type StructureAction struct {
	ID, Gate, Position uint32
}

// StructureActions decodes the type-11c records of the type-11 extension, in
// file order, after its 11a and 11b records. ok is false when the map carries
// no type-11 record or its length disagrees with the type-0 counts.
func (m *Map) StructureActions() (out []StructureAction, ok bool) {
	p := m.listRecords(2)
	if p == nil {
		return nil, false
	}
	le := binary.LittleEndian
	for len(p) > 0 {
		rec := p
		p = p[rom2Type11C:]
		out = append(out, StructureAction{ID: le.Uint32(rec), Gate: le.Uint32(rec[4:]), Position: le.Uint32(rec[8:])})
	}
	return out, true
}

// IsShopKind reports a type-4 kind the second game's pass reads a type-11b
// entry for: the Shop kinds (R2-ENGINE-512).
func IsShopKind(kind uint32) bool {
	return kind == 0x22 || kind == 0x23 || kind >= 0x5d && kind <= 0x5f || kind >= 0x69 && kind <= 0x6b
}

// IsInnKind reports a type-4 kind the second game's inn selector opens an inn
// page for: the Inn kinds (R2-ENGINE-3787).
func IsInnKind(kind uint32) bool {
	return kind >= 0x43 && kind <= 0x45 || kind >= 0x63 && kind <= 0x65 || kind >= 0x6f && kind <= 0x71
}

// ShopStockID is the id a type-11b entry names a Shop by: the type-4 identity
// word sign-extended (R2-ENGINE-2110).
func ShopStockID(identity uint16) uint32 { return uint32(int32(int16(identity))) }

// ShopStock is one type-11b record: the type-4 id of the Shop it stocks and
// the four category rows of its twenty words (R2-ASSET-131).
type ShopStock struct {
	ID         uint32
	Categories [ShopStockCategories]ShopCategory
}

// ShopStockCategories is the number of category rows of a type-11b record.
const ShopStockCategories = 4

// ShopStockWords are the record offsets of the five word rows of a type-11b
// record, one word per category in each row: the mask, the minimum price, the
// maximum price, the draws and the quantity bound. The id sits at offset 0.
var ShopStockWords = [5]int{0x04, 0x14, 0x24, 0x34, 0x44}

// ShopCategory is one category of a ShopStock: its mask word, the minimum and
// maximum price, the number of draws and the quantity bound.
type ShopCategory struct {
	Mask, MinPrice, MaxPrice, Draws, Quantity uint32
}

// ShopStocks decodes the type-11b records in file order, after the 11a
// records. ok is false when the map carries no type-11 record or its length
// disagrees with the type-0 counts.
func (m *Map) ShopStocks() (out []ShopStock, ok bool) {
	p := m.listRecords(1)
	if p == nil {
		return nil, false
	}
	le := binary.LittleEndian
	for len(p) > 0 {
		rec := p
		p = p[rom2Type11B:]
		s := ShopStock{ID: le.Uint32(rec)}
		for i := range s.Categories {
			w := ShopStockWords
			s.Categories[i] = ShopCategory{Mask: le.Uint32(rec[w[0]+4*i:]), MinPrice: le.Uint32(rec[w[1]+4*i:]),
				MaxPrice: le.Uint32(rec[w[2]+4*i:]), Draws: le.Uint32(rec[w[3]+4*i:]), Quantity: le.Uint32(rec[w[4]+4*i:])}
		}
		out = append(out, s)
	}
	return out, true
}

func (m *Map) listRecords(index int) []byte {
	var offsets [4]uint64
	for i, width := range [...]uint64{rom2Type11A, rom2Type11B, rom2Type11C} {
		offsets[i+1] = offsets[i] + width*listCount(m.Meta.Count11[i])
	}
	p := m.Extension[1]
	if len(p) == 0 || uint64(len(p)) != offsets[3] {
		return nil
	}
	return p[offsets[index]:offsets[index+1]]
}

// InnOffer is one type-11a record: the type-4 id of the Inn it names, its
// flag word and its item word (R2-ASSET-132).
type InnOffer struct {
	ID, Flags uint32
	Item      uint16
}

// InnOffers decodes the type-11a records in file order. ok is false when the
// map carries no type-11 record or its length disagrees with the type-0 counts.
func (m *Map) InnOffers() (out []InnOffer, ok bool) {
	if listCount(m.Meta.Count11[0]) > 0 && m.listRecords(0) == nil {
		return nil, false
	}
	le := binary.LittleEndian
	for p := m.listRecords(0); len(p) > 0; p = p[rom2Type11A:] {
		out = append(out, InnOffer{ID: le.Uint32(p), Flags: le.Uint32(p[4:]), Item: le.Uint16(p[8:])})
	}
	return out, true
}

func (m *Map) InnItems() map[uint32]uint16 {
	var words map[uint32]uint16
	for p := m.listRecords(0); len(p) > 0; p = p[rom2Type11A:] {
		if words == nil {
			words = make(map[uint32]uint16)
		}
		id := binary.LittleEndian.Uint32(p)
		word := binary.LittleEndian.Uint16(p[8:])
		if binary.LittleEndian.Uint32(p[4:])&2 == 0 {
			word = 0
		}
		words[id] = word
	}
	return words
}

// OutpostEntry is one type-10 record: the group number it names, the reload
// percent, its flag bits and an action index (R2-ENGINE-510).
type OutpostEntry struct {
	Group   uint32
	Percent int32
	Flags   uint32
	Action  int32
}

// OutpostEntries decodes the type-10 records in file order. ok is false when
// the map carries no type-10 record.
func (m *Map) OutpostEntries() (out []OutpostEntry, ok bool) {
	p := m.Extension[0]
	if len(p) == 0 || len(p)%rom2Type10Size != 0 {
		return nil, false
	}
	le := binary.LittleEndian
	for at := 0; at < len(p); at += rom2Type10Size {
		rec := p[at:]
		out = append(out, OutpostEntry{Group: le.Uint32(rec), Percent: int32(le.Uint32(rec[4:])),
			Flags: le.Uint32(rec[8:]), Action: int32(le.Uint32(rec[12:]))})
	}
	return out, true
}

// MusicArea is one type-12 record: centre and radius in tiles and four
// themes, each an index into the mission list or -1 for none (R2-ASSET-084).
type MusicArea struct {
	X, Y, Radius int32
	Themes       [4]int32
}

// MusicAreas decodes the type-12 extension: the head record, then the area
// records in file order. ok is false when the map carries no type-12 record
// or its length is not a whole number of records.
func (m *Map) MusicAreas() (head MusicArea, areas []MusicArea, ok bool) {
	p := m.Extension[2]
	if len(p) < rom2Type12Head || (len(p)-rom2Type12Head)%rom2Type12Elem != 0 {
		return MusicArea{}, nil, false
	}
	read := func(rec []byte) MusicArea {
		le := binary.LittleEndian
		a := MusicArea{X: int32(le.Uint32(rec)), Y: int32(le.Uint32(rec[4:])), Radius: int32(le.Uint32(rec[8:]))}
		for i := range a.Themes {
			a.Themes[i] = int32(le.Uint32(rec[12+4*i:]))
		}
		return a
	}
	head = read(p[:rom2Type12Head])
	for at := rom2Type12Head; at < len(p); at += rom2Type12Elem {
		areas = append(areas, read(p[at:at+rom2Type12Elem]))
	}
	return head, areas, true
}

// The second game's record layout the map editor addresses, relative to the
// record (R2-ASSET-253 to R2-ASSET-255, R2-ASSET-313 to R2-ASSET-316).
const (
	SecondUnitSize      = rom2UnitSize
	SecondUnitClass     = 0x08 // i16 lookup index
	SecondUnitField0A   = 0x0a // u16 unread
	SecondUnitFlags     = 0x0c // u32 flags; bit 0x10 selects Humans arm
	SecondUnitFlags10   = 0x10 // u32 actor flags
	SecondUnitDef       = 0x14 // u32 serverID in Units or Humans
	SecondUnitOwner     = 0x18 // owner slot, low word only
	SecondUnitSack      = 0x1c // 1-based type-8 index, 0 for none
	SecondUnitField20   = 0x20 // u32 unread
	SecondUnitHP        = 0x24 // i16 current health (-1 default)
	SecondUnitHPMax     = 0x26 // i16 maximum health (-1 default)
	SecondUnitTag       = 0x28 // low word the unit id, high word the low word of x
	SecondUnitGroup     = 0x2c
	SecondUnitFlagHuman = 0x10

	// SecondObjectExtBit is the kind bit that gives a type-4 element its
	// 8-byte extension besides kind 0x21.
	SecondObjectExtBit = rom2ObjectExt

	// SecondMarkerHead is the fixed part of a type-9 element before its
	// entries of SecondMarkerEntry bytes; the entry count ends the head.
	SecondMarkerHead  = 26
	SecondMarkerEntry = 6
	SecondMarkerMode  = 12 // u16
	SecondMarkerKey   = 14 // u32
	SecondMarkerCount = 22 // u32

	// SecondTypeLists is the id of the record that holds the 11a, 11b and
	// 11c lists, whose entry widths follow; SecondMeta11Count is the first
	// of the three type-0 words that count them.
	SecondTypeLists = 11
	// SecondTypeOutposts is the id of the type-10 record, SecondType10 the
	// width of its entries and SecondMeta10Count the type-0 word that counts
	// them.
	SecondTypeOutposts = TypeIDCount
	SecondType10       = rom2Type10Size
	SecondMeta10Count  = rom2CountsAt
	SecondType11A      = rom2Type11A
	SecondType11B      = rom2Type11B
	SecondType11C      = rom2Type11C
	SecondMeta11Count  = 0x34
	// SecondMetaScriptCount is the type-0 word that equals the sum of the
	// three type-7 counts (R2-ASSET-255).
	SecondMetaScriptCount = 0x28
	// SecondMetaLevel is the type-0 dword read into Word74, the map level
	// (R2-ENGINE-1842, Medium).
	SecondMetaLevel = 0x88

	// SecondTypeMusic is the id of the music area record: a head of
	// SecondMusicHead bytes, then the areas the type-0 word
	// SecondMetaMusicCount counts, SecondMusicSize bytes each, whose first
	// two words are x and y in tiles (R2-ASSET-084).
	SecondTypeMusic      = TypeIDCount + 2
	SecondMusicHead      = rom2Type12Head
	SecondMusicSize      = rom2Type12Elem
	SecondMetaMusicCount = rom2CountsAt + 16
)
