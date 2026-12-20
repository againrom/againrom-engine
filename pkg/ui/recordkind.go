package ui

import (
	"slices"
	"strings"
)

// RecordKind is the word id of an editor record kind, the Kind of an
// InspectionRecord and of a RecordRef. Its row in recordKinds states what the
// kind can do; the editor and its host read those capabilities and compare a
// kind only with the constants below, never with a string.
type RecordKind string

const (
	KindUnit      RecordKind = "Unit"
	KindStructure RecordKind = "Structure"
	KindSack      RecordKind = "Sack"
	KindStock     RecordKind = "Stock"
	// KindShopStock is the stock entry of a Shop, listed beside the stock a
	// unit owns.
	KindShopStock RecordKind = "ShopStock"
	// KindInnOffer is the offer entry of an Inn, listed beside the stock of a
	// Shop.
	KindInnOffer    RecordKind = "InnOffer"
	KindScenery     RecordKind = "Scenery"
	KindSection     RecordKind = "Section"
	KindPlayer      RecordKind = "Player"
	KindTrigger     RecordKind = "Trigger"
	KindCondition   RecordKind = "Condition"
	KindAction      RecordKind = "Action"
	KindMessage     RecordKind = "Message"
	KindEnchantment RecordKind = "Enchantment"
	KindMod         RecordKind = "Mod"
	// KindDrop is the cell the script drops the party on; the host admits a
	// cell for it as for a record, but the map holds no record of it.
	KindDrop RecordKind = "Drop"
	// KindVariable is a register the script reads and writes as a variable;
	// the map holds no record of it, and its label is the editor's own.
	KindVariable RecordKind = "Variable"
)

// recordKindRow is what one record kind can do.
//
//   - owned: the record carries an owner slot (InspectionRecord.Player).
//   - placed: the record stands on the map and a drag, a selection, a clone or
//     a move takes it; rank orders the placed kinds when one press hits several.
//   - scripted: the record is a node of the map's script.
//   - listed: a list filter shows the record by its kind; filter is that
//     filter's number.
//   - editable: the window clones, deletes and sets fields of the record.
//   - fielded: the window sets fields of the record.
//   - addressed: scripts name the record by its ScriptID.
type recordKindRow struct {
	owned, placed, scripted, listed bool
	editable, fielded, addressed    bool
	// owner: the record is what an owned record's owner slot names; recipes:
	// an item recipe adds its items to the record.
	owner, recipes bool
	rank, filter   int
	stocks         []RecordKind // the kinds of stock record the host makes for one, by the owner's own kind; none: none
	// grid is the palette grid that places the kind's records; sprites what
	// the map draws for one of its records.
	grid    kindGrid
	sprites recordSprites
	// A message write the record owns selects the newest record of kind
	// pageAdopts; with pageNewAdopts, a write for a new record selects the
	// newest of its own kind; otherwise the write selects its owner.
	pageAdopts    RecordKind
	pageNewAdopts bool
	shifts        []shiftingKey // the field sets that move or remove other records of the kind
}

// shiftingKey is a field set that moves or removes other records of the kind
// it edits: a set of key, or of every key with key as prefix; with zero, only
// a set to the number 0; with named, only in a call that names a record of
// that kind.
type shiftingKey struct {
	key          string
	prefix, zero bool
	named        RecordKind
}

// shifts reports whether setting v, in a call naming refs, is this set.
func (s shiftingKey) shifts(v InspectionFieldValue, refs []RecordRef) bool {
	switch {
	case s.prefix && !strings.HasPrefix(v.Key, s.key), !s.prefix && v.Key != s.key:
		return false
	case s.zero && (v.Text || v.Value != 0):
		return false
	}
	return s.named == "" || slices.ContainsFunc(refs, func(r RecordRef) bool { return r.Kind == s.named })
}

// kindGrid is a kind's palette grid on its own list tab; the zero value for
// a kind with none. step is the Add step its cells choose, palette the
// palette the tab shows, side its cell side (zero: the default) and preview
// the preview key its step's cells draw under (empty: the step's own).
// editOnly shows the tab only on an editable document; tipPicture gives a
// cell the choice's picture as its tip; blocks switches the grid by block
// tab; ticks makes a press tick the choice into the next record's holdings,
// one long grid with a head row per folder; cast makes a press set the cast
// palette, whose settings the placed record takes, and numbers a cell with
// no icon.
type kindGrid struct {
	step, preview                string
	palette                      Palette
	side                         int
	editOnly, tipPicture, blocks bool
	ticks, cast                  bool
}

// recordSprites is what the map draws for a record of a kind: the plane
// sprite of its inspection kind (InspectionNone: none), a flat structure's
// floor, and the sack on its cell.
type recordSprites struct {
	body  InspectionKind
	floor bool
	sack  bool
}

// recordKinds holds every record kind the editor knows: the one place a
// kind's abilities are written.
var recordKinds = map[RecordKind]recordKindRow{
	KindUnit: {owned: true, placed: true, listed: true, editable: true, fielded: true, addressed: true, rank: 1, filter: 1, stocks: []RecordKind{KindStock},
		shifts:  []shiftingKey{{key: bookToggle, prefix: true, zero: true, named: KindEnchantment}},
		grid:    kindGrid{step: "identity", preview: "identity-grid", palette: PaletteOwn, tipPicture: true, blocks: true},
		sprites: recordSprites{body: InspectionUnit}},
	KindSack: {placed: true, listed: true, editable: true, fielded: true, recipes: true, rank: 2, filter: 3,
		grid:    kindGrid{step: "item", palette: PaletteOwn, ticks: true},
		sprites: recordSprites{sack: true}},
	KindStructure: {owned: true, placed: true, listed: true, editable: true, fielded: true, addressed: true, rank: 3, filter: 2, stocks: []RecordKind{KindShopStock, KindInnOffer},
		grid:    kindGrid{step: "kind", preview: "kind-grid", palette: PaletteStructures, side: 2*(gridCellSide-8) + 8},
		sprites: recordSprites{body: InspectionStructure, floor: true}},
	KindStock:     {listed: true, editable: true, fielded: true, recipes: true, filter: 3},
	KindShopStock: {listed: true, editable: true, fielded: true, filter: 3},
	KindInnOffer:  {listed: true, editable: true, fielded: true, filter: 3},
	KindScenery:   {listed: true, filter: 4},
	KindPlayer:    {listed: true, fielded: true, owner: true, filter: editorPlayersFilter},
	KindTrigger:   {scripted: true, fielded: true, pageNewAdopts: true, shifts: []shiftingKey{{key: "order"}}},
	KindCondition: {scripted: true, fielded: true},
	KindAction:    {scripted: true, fielded: true},
	KindEnchantment: {fielded: true, listed: true, editable: true, rank: 4, filter: editorCellSpellsFilter,
		grid:   kindGrid{step: "spell", palette: PaletteOwn, editOnly: true, cast: true},
		shifts: []shiftingKey{{key: "spell", zero: true}}},
	KindSection:  {},
	KindMessage:  {pageAdopts: KindAction},
	KindMod:      {},
	KindDrop:     {},
	KindVariable: {},
}

// Owned reports a kind whose records carry an owner slot.
func (k RecordKind) Owned() bool { return recordKinds[k].owned }

// Placed reports a kind whose records stand on the map and move with a drag.
func (k RecordKind) Placed() bool { return recordKinds[k].placed }

// Scripted reports a kind whose records are nodes of the map's script.
func (k RecordKind) Scripted() bool { return recordKinds[k].scripted }

// Listed reports a kind a list filter shows by its kind.
func (k RecordKind) Listed() bool { return recordKinds[k].listed }

// Editable reports a kind the window clones, deletes and sets fields of.
func (k RecordKind) Editable() bool { return recordKinds[k].editable }

// Fielded reports a kind whose fields the window sets.
func (k RecordKind) Fielded() bool { return recordKinds[k].fielded }

// Addressed reports a kind whose records scripts name by ScriptID.
func (k RecordKind) Addressed() bool { return recordKinds[k].addressed }

// Stock is the kind of the stock record a record of this kind owns, "" for a
// kind that owns none.
func (k RecordKind) Stock() RecordKind {
	if s := recordKinds[k].stocks; len(s) > 0 {
		return s[0]
	}
	return ""
}

// grownStock is the kind of stock record that d holds more of than old, among
// the kinds a record of kind k owns; the first kind when none grew.
func (k RecordKind) grownStock(old, d *InspectionDocument) RecordKind {
	count := func(doc *InspectionDocument, kind RecordKind) (n int) {
		if doc != nil {
			for _, r := range doc.Records {
				if r.Kind == kind {
					n++
				}
			}
		}
		return n
	}
	for _, s := range recordKinds[k].stocks {
		if count(d, s) > count(old, s) {
			return s
		}
	}
	return k.Stock()
}

// DragRank orders the placed kinds when one press hits several; zero for a
// kind a drag does not move.
func (k RecordKind) DragRank() int { return recordKinds[k].rank }

// Filter is the number of the list filter that shows the kind, zero for none.
func (k RecordKind) Filter() int { return recordKinds[k].filter }

// String is the kind's word id.
func (k RecordKind) String() string { return string(k) }

// placedKindOf is the placed kind a list filter shows; none for a filter that
// shows no placed kind. Each placed kind has its own filter.
func placedKindOf(filter int) (RecordKind, bool) {
	for k, row := range recordKinds {
		if row.placed && row.filter == filter {
			return k, true
		}
	}
	return "", false
}

// kindWords are the word ids of kinds, for a command schema's choices.
func kindWords(kinds ...RecordKind) []string {
	out := make([]string, len(kinds))
	for i, k := range kinds {
		out[i] = k.String()
	}
	return out
}

// ScriptNodeKind is the kind of a script's condition node or action node.
func ScriptNodeKind(condition bool) RecordKind {
	if condition {
		return KindCondition
	}
	return KindAction
}
