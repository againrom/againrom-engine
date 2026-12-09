package game

import (
	"fmt"
	"image"
	"strings"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// cellRoute is the edit, or the map check, that puts a record on a cell.
type cellRoute uint8

const (
	admitAdd   cellRoute = iota // a new record: the Add window, add_record and each add call
	admitMove                   // Move and Clone of one record
	admitField                  // a field edit of one record
	admitGroup                  // the selection's move, delete-and-place and paste
	admitCheck                  // the map check's reading of a placed record
)

// cellAdmission is how one record kind on one route admits a cell. bounds
// refuses a cell outside the map; ring a cell of the border ring, which the
// game does not show and where it removes a placed unit (TERR-PLACE-208);
// arms a cell that one of these ground arms closes, naming every arm that
// closes it; domain judges a unit off the ground by its movement domain
// instead; footprint has checkPlacement judge the record's footprint.
type cellAdmission struct {
	bounds, ring bool
	arms         mapload.GroundArm
	domain       bool
	footprint    bool
	// edge refuses a cell this many cells or fewer from the map's edge: the
	// second game's structure rule (R2-ASSET-259).
	edge int
}

type admissionKey struct {
	kind  ui.RecordKind
	route cellRoute
}

// everyGround is every ground arm.
const everyGround = ^mapload.GroundArm(0)

// ringDrop is the kind a drop cell is admitted as.
const ringDrop = ui.KindDrop

// cellAdmissions is the editor's one admission table (owner): a unit, a
// structure or a drop cell may not stand on the border ring; a sack may not
// be added or grouped onto a cell the ground arms close as far as the row
// says. A terrain, height, scenery or spell cell may.
var cellAdmissions = map[admissionKey]cellAdmission{
	{ui.KindUnit, admitAdd}:          {bounds: true, ring: true, footprint: true},
	{ui.KindUnit, admitMove}:         {bounds: true, ring: true, footprint: true},
	{ui.KindUnit, admitField}:        {footprint: true},
	{ui.KindUnit, admitGroup}:        {bounds: true, ring: true, arms: everyGround, domain: true, footprint: true},
	{ui.KindUnit, admitCheck}:        {ring: true},
	{ui.KindStructure, admitAdd}:     {bounds: true, ring: true, footprint: true},
	{ui.KindStructure, admitMove}:    {bounds: true, ring: true, footprint: true},
	{ui.KindStructure, admitField}:   {footprint: true},
	{ui.KindStructure, admitGroup}:   {bounds: true, ring: true, footprint: true},
	{ui.KindSack, admitAdd}:          {bounds: true, arms: mapload.GroundBorder},
	{ui.KindSack, admitGroup}:        {bounds: true, arms: everyGround},
	{ui.KindEnchantment, admitField}: {bounds: true},
	{ringDrop, admitAdd}:             {bounds: true, ring: true},
}

// defaultAdmissions is the row of a kind the table does not list on a route.
var defaultAdmissions = map[cellRoute]cellAdmission{
	admitAdd: {bounds: true}, admitMove: {bounds: true}, admitGroup: {bounds: true},
}

// secondAdmissions are the second game's rows: a cell in the map, and for a
// structure, more than 8 cells from every edge. A new unit is refused in the
// band the game moves a unit out of (R2-ENGINE-2094), on every route the first
// game refuses a ring cell. The check reads a structure's footprint against
// the same 8 cells, at the far edge as x + width >= W - 8. The ground arms and the
// footprint tables are the first game's and are not read for it.
var secondAdmissions = map[admissionKey]cellAdmission{
	{ui.KindUnit, admitAdd}:        {bounds: true, ring: true},
	{ui.KindUnit, admitMove}:       {bounds: true, ring: true},
	{ui.KindUnit, admitGroup}:      {bounds: true, ring: true},
	{ui.KindUnit, admitCheck}:      {ring: true},
	{ui.KindStructure, admitCheck}: {edge: 8},
	{ui.KindStructure, admitAdd}:   {bounds: true, edge: 8},
	{ui.KindStructure, admitMove}:  {bounds: true, edge: 8},
	{ui.KindStructure, admitGroup}: {bounds: true, edge: 8},
}

// admissionFor is the row of m's format.
func admissionFor(m *mapedit.Editor, kind ui.RecordKind, route cellRoute) cellAdmission {
	if a, ok := rowFor(m).admissions[admissionKey{kind, route}]; ok {
		return a
	}
	return defaultAdmissions[route]
}

// cellVerdict is an admission's judgement of a cell's bounds and ring.
type cellVerdict uint8

const (
	cellOpen cellVerdict = iota
	cellOutside
	cellInRing
	cellAtEdge
)

func (a cellAdmission) verdict(view *alm.Map, cell image.Point) cellVerdict {
	if a.bounds && !cell.In(image.Rect(0, 0, int(view.Width), int(view.Height))) {
		return cellOutside
	}
	if a.edge > 0 {
		w, h := int(view.Width), int(view.Height)
		if cell.X < a.edge || cell.Y < a.edge || cell.X+1 >= w-a.edge || cell.Y+1 >= h-a.edge {
			return cellAtEdge
		}
	}
	if a.ring && mapload.InBorderRing(view, cell.X, cell.Y) {
		return cellInRing
	}
	return cellOpen
}

// refusal words the verdict on cell; what is the word id that names the cell.
func (a cellAdmission) refusal(view *alm.Map, cell image.Point, what wordRef) error {
	switch a.verdict(view, cell) {
	case cellOutside:
		return wordErr("editor.err.cell.outside", what, cell.X, cell.Y)
	case cellAtEdge:
		return wordErr("editor.err.cell.edge", what, cell.X, cell.Y, a.edge)
	case cellInRing:
		return wordErr("editor.err.cell.ring", what, cell.X, cell.Y, ui.PlayableText(mapload.Playable(view)))
	}
	return nil
}

// closedArms is what of the ground arms closing a cell refuses a record of
// the row, zero to admit it: plane is the cell's passability, d the record's
// movement domain.
func (a cellAdmission) closedArms(arms mapload.GroundArm, plane byte, d sim.Domain) mapload.GroundArm {
	if arms&a.arms == 0 {
		return 0
	}
	if a.domain && d != sim.DomainGround {
		if !d.BlockedBy(plane) {
			return 0
		}
		if b := arms & mapload.GroundBorder; b != 0 {
			return b
		}
	}
	return arms
}

// admitCell is the admission of a record of kind that route puts on cell of
// m, judged on m before the edit; what names the cell in a bounds or ring
// refusal. Its arms are judged on m too: a sack does not shape them. A
// refused arm is named as a group edit names it, the record by the index the
// new record would take.
func (s *mapInspectionEdits) admitCell(m *mapedit.Editor, cell image.Point, what wordRef, kind ui.RecordKind, route cellRoute) error {
	view, err := m.Map()
	if err != nil {
		return err
	}
	a := admissionFor(m, kind, route)
	if err := a.refusal(view, cell, what); err != nil {
		return err
	}
	if a.arms == 0 {
		return nil
	}
	arms := rowFor(m).marks.GroundArms(view, s.inspector.table)
	c := cell.Y*int(view.Width) + cell.X
	if c < 0 || c >= len(arms) {
		return nil
	}
	if closed := a.closedArms(arms[c], 0, sim.DomainGround); closed != 0 {
		return selectionRefusal(s.closedNote(ui.RecordRef{Kind: kind, Index: m.Count(editKinds[kind])}, cell, closed))
	}
	return nil
}

// resizeAdmits judges item it's new cell on a w x h map by the add row of
// its kind, a drop zone's action as a drop cell: bounds, ring, edge and the
// border arm, which closes the new ring. The footprint is not judged.
func resizeAdmits(m *mapedit.Editor, it mapedit.ResizeItem, w, h int) bool {
	kind := resizeKinds[it.Kind]
	if it.Kind == mapedit.KindAction && dropZoneOf(m, it.Index) >= 0 {
		kind = ringDrop
	}
	a := admissionFor(m, kind, admitAdd)
	view, cell := &alm.Map{Width: w, Height: h}, image.Pt(it.To.X, it.To.Y)
	if a.verdict(view, cell) != cellOpen {
		return false
	}
	var arms mapload.GroundArm
	if mapload.InBorderRing(view, cell.X, cell.Y) {
		arms = mapload.GroundBorder
	}
	return a.closedArms(arms, 0, sim.DomainGround) == 0
}

// closedNote is the refusal of ref on cell, which arms close.
func (s *mapInspectionEdits) closedNote(ref ui.RecordRef, cell image.Point, arms mapload.GroundArm) string {
	return fmt.Sprintf(s.inspector.word("editor.selection.closed"), s.recordName(ref), cell.X, cell.Y, strings.Join(s.armWords(arms), ", "))
}

// playableAreaError refuses, at its first step, a record whose admission
// refuses the ring, on a map whose ring covers every cell.
func playableAreaError(view *alm.Map, admission cellAdmission) error {
	if admission.ring && mapload.Playable(view).Empty() {
		return wordErr("editor.err.cell.noarea")
	}
	return nil
}
