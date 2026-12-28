package mapedit

import (
	"encoding/binary"
	"fmt"
	"math"
	"slices"

	"againrom/pkg/formats/alm"
)

func structureLength(_ *Editor, b []byte) int {
	if len(b) < alm.ObjectSize {
		return -1
	}
	if binary.LittleEndian.Uint32(b[alm.ObjectKind:]) != alm.ObjectExtKind {
		return alm.ObjectSize
	}
	return fixedLength(b, alm.ObjectSize+alm.ObjectExtSize)
}

// reshapeStructure gives a record whose kind became 0x21 a zero extension and
// drops the extension of one whose kind left 0x21. Zero override bytes select
// the table footprint (TERR-STRUCT-090), so the added extension changes no
// footprint.
func reshapeStructure(rec []byte) []byte {
	ext := binary.LittleEndian.Uint32(rec[alm.ObjectKind:]) == alm.ObjectExtKind
	switch {
	case ext && len(rec) == alm.ObjectSize:
		return append(rec, make([]byte, alm.ObjectExtSize)...)
	case !ext && len(rec) > alm.ObjectSize:
		return rec[:alm.ObjectSize]
	}
	return rec
}

var structureFieldsBase = []Field{
	{Key: "kind", Label: "editor.plain.type", Offset: alm.ObjectKind, Width: 4, Min: 1, Max: 255, Check: CheckStructureKind},
	{Key: "owner", Label: "editor.plain.owner", Offset: alm.ObjectOwner, Width: 2, Min: 1, Max: 16, Check: CheckRosterSlot},
	{Key: "identity", Label: "editor.plain.target", Offset: alm.ObjectIdentity, Width: 2, Min: 1, Max: math.MaxInt16, Check: CheckStructureIdentity},
	{Key: "placement", Label: "editor.plain.word", Offset: alm.ObjectPlacement, Width: 2, Signed: true, Min: math.MinInt16, Max: math.MaxInt16},
}

var structureExtFields = []Field{
	{Key: "width", Label: "editor.plain.width", Offset: alm.ObjectWidth, Width: 1, Min: 0, Max: 255},
	{Key: "height", Label: "editor.plain.height", Offset: alm.ObjectHeight, Width: 1, Min: 0, Max: 255},
}

// structureFields are the settable fields of a type-4 record: those base
// gives it, the kind first, and on a record with the extension ext after the
// kind.
func structureFields(base func(rec []byte) []Field, ext []Field) func(*Editor, []byte) []Field {
	return func(_ *Editor, rec []byte) []Field {
		out := slices.Clone(base(rec))
		if len(rec) > alm.ObjectSize {
			out = slices.Insert(out, 1, ext...)
		}
		return out
	}
}

var structureCardFieldsBase = []Field{
	{Key: "x", Label: "editor.card.x", Offset: alm.ObjectX, Width: 4, Min: 0, Max: math.MaxUint32},
	{Key: "y", Label: "editor.card.y", Offset: alm.ObjectY, Width: 4, Min: 0, Max: math.MaxUint32},
	{Key: "kind", Label: "editor.plain.type", Offset: alm.ObjectKind, Width: 4, Min: 1, Max: 255},
	{Key: "owner", Label: "editor.plain.owner", Offset: alm.ObjectOwner, Width: 4, Min: 0, Max: math.MaxUint32},
	{Key: "identity", Label: "editor.plain.target", Offset: alm.ObjectIdentity, Width: 2, Min: 0, Max: math.MaxUint16},
	{Key: "placement", Label: "editor.plain.placement", Offset: alm.ObjectPlacement, Width: 2, Signed: true, Min: math.MinInt16, Max: math.MaxInt16},
}

var structureCardExtFields = []Field{
	{Key: "width", Label: "editor.plain.width", Offset: alm.ObjectWidth, Width: 4, Min: 0, Max: math.MaxUint32},
	{Key: "height", Label: "editor.plain.height", Offset: alm.ObjectHeight, Width: 4, Min: 0, Max: math.MaxUint32},
}

func structureCardFields(_ *Editor, rec []byte) []Field {
	if len(rec) <= alm.ObjectSize {
		return append([]Field(nil), structureCardFieldsBase...)
	}
	return append(append([]Field(nil), structureCardFieldsBase...), structureCardExtFields...)
}

func (e *Editor) structureIdentityParts(index int, old, value int64) ([]part, error) {
	w, err := e.walkSection(KindStructure, "set a structure identity")
	if err != nil {
		return nil, err
	}
	for i := 0; i < w.n(); i++ {
		at, _ := w.at(i)
		id := int64(binary.LittleEndian.Uint16(e.data[at+alm.ObjectIdentity:]))
		if i != index && (id == value || id == old) {
			return nil, fmt.Errorf("mapedit: structure identity %d is ambiguous or %d is already used", old, value)
		}
	}
	oldKey, newKey := alm.ShopStockID(uint16(old)), alm.ShopStockID(uint16(value))
	var out []part
	if e.locate().carries(alm.TypeScript) {
		for _, k := range []Kind{KindAction, KindCondition} {
			nodes, err := e.walkSection(k, "retarget a structure identity")
			if err != nil {
				return nil, err
			}
			for n := 0; n < nodes.n(); n++ {
				at, _ := nodes.at(n)
				for j := 0; j < alm.ScriptParams; j++ {
					p := at + alm.ScriptNodeValues + 4*j
					if e.u32(at+alm.ScriptNodeTypes+4*j) != paramStructure {
						continue
					}
					key := e.u32(p)
					if key == newKey && newKey != oldKey {
						return nil, fmt.Errorf("mapedit: structure identity %d is reserved by a script", value)
					}
					if key == oldKey {
						var b [4]byte
						binary.LittleEndian.PutUint32(b[:], newKey)
						out = append(out, replace(p, e.data[p:p+4], b[:]))
					}
				}
			}
		}
	}
	if newKey != oldKey && e.locate().carries(alm.TypeTileMarkers) {
		spells, err := e.walkSection(KindEnchantment, "retarget a structure identity")
		if err != nil {
			return nil, err
		}
		view, err := e.View()
		if err != nil {
			return nil, err
		}
		linked := view.SackBound()
		for n := 0; n < spells.n(); n++ {
			rec := spells.record(e, n)
			if binary.LittleEndian.Uint16(rec[12:]) != 4 || linked[uint32(n)] || binary.LittleEndian.Uint32(rec[14:]) != oldKey {
				continue
			}
			at, _ := spells.at(n)
			p := at + 14 - spells.omitted
			var b [4]byte
			binary.LittleEndian.PutUint32(b[:], newKey)
			out = append(out, replace(p, e.data[p:p+4], b[:]))
		}
	}
	return out, nil
}

// StructureKind is the kind the game reads of structure i, by the format's
// row; the bridge brush and its fence take it.
func (e *Editor) StructureKind(i int) (uint32, error) {
	rec, err := e.Record(KindStructure, i)
	if err != nil {
		return 0, err
	}
	kind := binary.LittleEndian.Uint32(rec[alm.ObjectKind:])
	return structureKind(kind, e.rowOf(KindStructure).extBit), nil
}

// structureKind is the kind the load stores for a kind dword: the extension
// kind for a dword with the row's extension bit (0: the row has none), the
// dword itself otherwise.
func structureKind(kind, extBit uint32) uint32 {
	if kind&extBit != 0 {
		return alm.ObjectExtKind
	}
	return kind
}

// FreshStructureWord is the word 0x0c a new structure record takes: 100
// (ALM-384) limits the first game's shop prices at 100000, and a Building kind
// whose word is zero loads with no health (R2-ENGINE-2656).
const FreshStructureWord = 100

// StructureWordKey is the key of the field that holds a structure's word 0x0c:
// the formats name it differently.
func (e *Editor) StructureWordKey() string {
	for _, f := range e.rowOf(KindStructure).fields(e, make([]byte, alm.ObjectSize)) {
		if f.Offset == alm.ObjectPlacement {
			return f.Key
		}
	}
	return ""
}

// NewStructureRecord builds a structure record of kind for owner at x, y: the
// format's row gives its identity and extension; the word 0x0c is
// FreshStructureWord.
func (e *Editor) NewStructureRecord(x, y, kind uint32, owner uint16) ([]byte, error) {
	w, err := e.placementSection(KindStructure, "build a structure")
	if err != nil {
		return nil, err
	}
	if kind < 1 || kind > 255 || owner < 1 || owner > 16 {
		return nil, fmt.Errorf("mapedit: invalid structure kind %d or owner %d", kind, owner)
	}
	rec := make([]byte, alm.ObjectSize)
	binary.LittleEndian.PutUint32(rec, x)
	binary.LittleEndian.PutUint32(rec[4:], y)
	binary.LittleEndian.PutUint32(rec[8:], kind)
	binary.LittleEndian.PutUint16(rec[alm.ObjectPlacement:], FreshStructureWord)
	binary.LittleEndian.PutUint16(rec[alm.ObjectOwner:], owner)
	if err := w.sec.renumber(e, w, rec); err != nil {
		return nil, err
	}
	rec = w.sec.reshape(rec)
	if len(rec) > alm.ObjectSize {
		// A bridge with a zero extension is one closed table cell. A new
		// one spans the smallest rectangle an installed map uses; the
		// width and height fields resize it.
		rec[alm.ObjectWidth], rec[alm.ObjectHeight] = newBridgeSpan, newBridgeSpan
	}
	return rec, nil
}

// newBridgeSpan is the width and height of a newly placed wooden bridge.
const newBridgeSpan = 3

func renumberStructure(e *Editor, w walk, rec []byte) error {
	highest := uint32(0)
	for i := 0; i < w.n(); i++ {
		at, _ := w.at(i)
		highest = max(highest, uint32(binary.LittleEndian.Uint16(e.data[at+alm.ObjectIdentity:])))
	}
	scripted, err := e.highestScriptTarget(paramStructure, math.MaxUint32)
	if err != nil {
		return err
	}
	highest = max(highest, scripted)
	named, err := e.recordNumbers()
	if err != nil {
		return err
	}
	for highest < math.MaxInt16 && named[highest+1] {
		highest++
	}
	if highest >= math.MaxInt16 {
		return fmt.Errorf("mapedit: no positive signed structure identity above %d", highest)
	}
	binary.LittleEndian.PutUint16(rec[alm.ObjectIdentity:], uint16(highest+1))
	return nil
}

// recordNumbers are the numbers a type-9, shop stock or inn offer record of
// the map names: the building and unit keys and the sign-extended type-4
// identities a stock or an offer carries.
func (e *Editor) recordNumbers() (map[uint32]bool, error) {
	view, err := e.View()
	if err != nil {
		return nil, err
	}
	used := view.BuildingSpellKeys()
	for key := range view.UnitSpellKeys() {
		used[key] = true
	}
	stocks, _ := view.ShopStocks()
	for _, s := range stocks {
		used[s.ID] = true
	}
	offers, _ := view.InnOffers()
	for _, o := range offers {
		used[o.ID] = true
	}
	return used, nil
}
