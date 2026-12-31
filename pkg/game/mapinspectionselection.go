package game

import (
	"errors"
	"fmt"
	"image"
	"slices"
	"strings"

	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// selectionClip is a copied set of records: a model of the map they came
// from as it stood at the copy, that map's source name, each record's address
// and cell in it, and the top-left of those cells, which a paste puts on the
// target cell. An area copy also holds the terrain patch of its rectangle,
// and the origin is the rectangle's top-left cell. host is the edits of the
// map copied from, whose pages and dialogues a trigger copy reads.
type selectionClip struct {
	source      *mapedit.Editor
	from        string
	host        *mapInspectionEdits
	records     []clipRecord
	origin      image.Point
	patch       *mapedit.Patch
	region      *regionPlan
	triggerPlan *regionPlan
	// table is the document of the source map, built when a trigger copy first
	// asks for it.
	table *ui.InspectionDocument
	// skip is the layers Only left out; zero keeps every layer.
	skip ui.CopyLayers
}

// Layers is the layers the clip keeps.
func (c *selectionClip) Layers() ui.CopyLayers { return ui.CopyAll &^ c.skip }

// Only is the clip with the layers l alone: the records of the record layers
// l leaves out dropped, and the cell planes it leaves out taken out of the
// patch, which PastePatch then leaves as they stand on the target. A patch
// left with no plane is no patch; the origin stays the box's top-left cell.
func (c *selectionClip) Only(l ui.CopyLayers) ui.InspectionClip {
	out := *c
	out.skip = c.skip | ui.CopyAll&^l
	out.records = slices.DeleteFunc(slices.Clone(c.records), func(r clipRecord) bool {
		layer := ui.RecordLayer(r.ref.Kind)
		return layer != 0 && l&layer == 0
	})
	if c.patch != nil {
		p := *c.patch
		if l&ui.CopyTiles == 0 {
			p.Tiles = nil
		}
		if l&ui.CopyHeights == 0 {
			p.Heights = nil
		}
		if l&ui.CopyObjects == 0 {
			p.Objects = nil
		}
		out.patch = &p
		if p.Tiles == nil && p.Heights == nil && p.Objects == nil {
			out.patch = nil
		}
	}
	return &out
}

type clipRecord struct {
	ref   ui.RecordRef
	kind  mapedit.Kind
	cell  image.Point
	group [2]int64
}

func (s *mapInspectionEdits) newClip() *selectionClip {
	for i := range s.model.Count(mapedit.KindPlayer) {
		s.model.RecordKey(mapedit.KindPlayer, i)
	}
	source := s.model.Clone()
	source.ForgetHistory()
	return &selectionClip{source: source, from: s.source, host: s}
}

// Len is how many things a paste places: the records, and a terrain patch
// as one.
func (c *selectionClip) Len() int {
	if c.patch != nil {
		return len(c.records) + 1
	}
	return len(c.records)
}

// Patch is the terrain patch's size in cells, zero for a clip without one.
func (c *selectionClip) Patch() image.Point {
	if c.patch == nil {
		return image.Point{}
	}
	return image.Pt(c.patch.W, c.patch.H)
}

// selectionKind is the model section of a kind the group selection takes:
// the row's selectable kinds.
func (s *mapInspectionEdits) selectionKind(kind ui.RecordKind) (mapedit.Kind, error) {
	if k, ok := editKinds[kind]; ok && s.row().selects(kind) {
		return k, nil
	}
	return 0, wordErr("editor.err.groupkind")
}

// SelectionTakes reports whether a record of kind stands on the map and a
// selection, a group edit or a copy takes it: the map format's row.
func (s *mapInspectionEdits) SelectionTakes(kind ui.RecordKind) bool {
	return s.row().selects(kind)
}

// recordName is the status note's name of a record.
func (s *mapInspectionEdits) recordName(ref ui.RecordRef) string {
	switch ref.Kind {
	case ui.KindUnit:
		return fmt.Sprintf(s.inspector.word("editor.selection.unit"), ref.Index)
	case ui.KindStructure:
		return fmt.Sprintf(s.inspector.word("editor.selection.structure"), ref.Index)
	case ui.KindEnchantment:
		return fmt.Sprintf(s.inspector.word("editor.selection.enchantment"), ref.Index)
	case ui.KindScenery:
		return fmt.Sprintf(s.inspector.word("editor.selection.scenery"), ref.Index)
	case ui.KindAction:
		return fmt.Sprintf("%s %d", s.inspector.word("editor.check.kind.action"), ref.Index)
	case ui.KindCondition:
		return fmt.Sprintf("%s %d", s.inspector.word("editor.check.kind.condition"), ref.Index)
	case resizeKinds[mapedit.KindMusicArea]:
		return fmt.Sprintf(s.inspector.word("editor.selection.musicarea"), ref.Index)
	}
	return fmt.Sprintf(s.inspector.word("editor.selection.sack"), ref.Index)
}

// selectionRefusal is a refusal already worded for the status note.
type selectionRefusal string

func (r selectionRefusal) Error() string { return string(r) }

// refusalNote is the note of a record an edit refused for err.
func (s *mapInspectionEdits) refusalNote(ref ui.RecordRef, err error) string {
	var r selectionRefusal
	if errors.As(err, &r) {
		return string(r)
	}
	return fmt.Sprintf(s.inspector.word("editor.selection.refused"), s.recordName(ref), s.inspector.inLanguage(err))
}

// selectionNote is the lead of a group edit's status note: what it did to how
// many of total records, then the extra parts. The window adds the refusals.
func selectionNote(format string, done, total int, extra []string) string {
	return strings.Join(append([]string{fmt.Sprintf(format, done, total)}, extra...), "; ")
}

// CopyRecords copies the records: a model of the current map and each
// record's cell.
func (s *mapInspectionEdits) CopyRecords(refs []ui.RecordRef) (_ ui.InspectionClip, _ string, said error) {
	defer s.worded(&said)
	clip := s.newClip()
	view, err := clip.source.View()
	if err != nil {
		return nil, "", err
	}
	for _, ref := range refs {
		k, err := s.selectionKind(ref.Kind)
		if err != nil {
			return nil, "", err
		}
		x, y, err := clip.source.Position(k, ref.Index)
		if err != nil {
			return nil, "", err
		}
		cell := image.Pt(int(x>>8), int(y>>8))
		if len(clip.records) == 0 {
			clip.origin = cell
		}
		clip.origin = image.Pt(min(clip.origin.X, cell.X), min(clip.origin.Y, cell.Y))
		r := clipRecord{ref: ref, kind: k, cell: cell}
		if k == mapedit.KindUnit {
			if ref.Index >= len(view.AuthoredUnits) {
				return nil, "", wordErr("editor.err.groupunit", ref.Index)
			}
			u := view.AuthoredUnits[ref.Index]
			r.group = s.row().groupKey(int64(u.Owner), int64(u.GroupID))
		}
		clip.records = append(clip.records, r)
	}
	if len(clip.records) == 0 {
		return nil, "", wordErr("editor.err.copynone")
	}
	return clip, fmt.Sprintf(s.inspector.word("editor.selection.copied"), len(clip.records)), nil
}

// groupPlacement is one record of a move or a paste: the cell it is to stand
// on, its footprint there and the call that puts it there, which answers
// its index afterwards.
type groupPlacement struct {
	ref   ui.RecordRef
	kind  mapedit.Kind
	cell  image.Point
	foot  image.Rectangle
	apply func(m *mapedit.Editor) (int, error)
}

// groupFoot is the footprint, among feet, of k's record index, which stands
// on the cell from, moved to the cell to; a sack takes its one cell.
func groupFoot(feet recordFeet, k mapedit.Kind, index int, from, to image.Point) image.Rectangle {
	if all := feet.of(k); index >= 0 && index < len(all) {
		return all[index].Add(to.Sub(from))
	}
	return image.Rectangle{Min: to, Max: to.Add(image.Pt(1, 1))}
}

// placeGroup applies every placement to m as one edit and answers the records
// it placed, a note per record it refused and each refused record with its
// footprint. A record is refused when its cell is outside the map, when its
// call fails, when checkPlacement's judgement of the settled edit refuses its
// footprint, or when the passability plane of the edited map closes a
// unit's cell to the unit's movement domain or a sack's cell to a ground
// mover. Units and sacks do not shape that plane, so one more pass without
// the closed ones settles the edit.
func (s *mapInspectionEdits) placeGroup(m *mapedit.Editor, items []groupPlacement) ([]ui.RecordRef, []string, []ui.SelectionRefusal, error) {
	view, err := m.Map()
	if err != nil {
		return nil, nil, nil, err
	}
	bounds := image.Rect(0, 0, int(view.Width), int(view.Height))
	mark := m.Mark()
	closed := map[int]string{}
	for {
		var refusals []string
		placed := map[int]int{}
		for n, err := range applySteps(m, len(items), func(n int) error {
			it := items[n]
			if why, ok := closed[n]; ok {
				return selectionRefusal(why)
			}
			a := admissionFor(m, it.ref.Kind, admitGroup)
			switch a.verdict(view, it.cell) {
			case cellOutside:
				return selectionRefusal(fmt.Sprintf(s.inspector.word("editor.selection.outside"), s.recordName(it.ref), it.cell.X, it.cell.Y))
			case cellInRing, cellAtEdge:
				return selectionRefusal(s.refusalNote(it.ref, a.refusal(view, it.cell, wordRef("editor.cell.plain"))))
			}
			i, err := it.apply(m)
			if err == nil {
				placed[n] = i
			}
			return err
		}) {
			if err != nil {
				refusals = append(refusals, s.refusalNote(items[n].ref, err))
			}
		}
		after, err := m.Map()
		if err != nil {
			return nil, nil, nil, err
		}
		// The footprints are judged on the settled edit first: members
		// that trade cells with each other are not judged against each
		// other, and a refused one stays where it stood.
		feet := s.inspector.feet(after)
		group := map[placedRecord]bool{}
		for n, it := range items {
			if i, ok := placed[n]; ok && admissionFor(m, it.ref.Kind, admitGroup).footprint {
				group[placedRecord{it.kind, i}] = true
			}
		}
		refused := false
		for n, it := range items {
			if i, ok := placed[n]; ok && admissionFor(m, it.ref.Kind, admitGroup).footprint {
				if err := s.placementError(after, feet, it.kind, i, image.Rectangle{}, group); err != nil {
					closed[n] = s.refusalNote(it.ref, err)
					refused = true
				}
			}
		}
		arms := rowFor(m).marks.GroundArms(after, s.inspector.table)
		plane := mapload.PassabilityWith(after, s.inspector.table)
		again := refused
		for n, it := range items {
			i, ok := placed[n]
			adm := admissionFor(m, it.ref.Kind, admitGroup)
			if !ok || refused || adm.arms == 0 || len(arms) != bounds.Dx()*bounds.Dy() || len(plane) != len(arms) {
				continue
			}
			c := it.cell.Y*bounds.Dx() + it.cell.X
			d := sim.DomainGround
			if adm.domain && it.kind == mapedit.KindUnit && i < len(after.Units) {
				if u, err := mapload.UnitDomain(after.Units[i], s.inspector.table); err == nil {
					d = u
				}
			}
			if a := adm.closedArms(arms[c], plane[c], d); a != 0 {
				closed[n] = s.closedNote(it.ref, it.cell, a)
				again = true
			}
		}
		if !again {
			var refs []ui.RecordRef
			var out []ui.SelectionRefusal
			for n, it := range items {
				if i, ok := placed[n]; ok {
					refs = append(refs, ui.RecordRef{Kind: it.ref.Kind, Index: i})
				} else {
					out = append(out, ui.SelectionRefusal{Ref: it.ref, Footprint: it.foot})
				}
			}
			m.Squash(mark)
			return refs, refusals, out, nil
		}
		for m.Mark() > mark {
			m.Undo()
		}
	}
}

// armWords are the passability words of the arms that close a cell.
func (s *mapInspectionEdits) armWords(a mapload.GroundArm) []string {
	var out []string
	for _, r := range s.row().marks.Rows {
		if a&r.Arm != 0 {
			out = append(out, s.inspector.word(r.Word))
		}
	}
	return out
}

// MoveRecords moves every record by offset cells, or none.
func (s *mapInspectionEdits) MoveRecords(refs []ui.RecordRef, offset image.Point) (_ ui.SelectionEdit, said error) {
	defer s.worded(&said)
	if offset == (image.Point{}) || len(refs) == 0 {
		return ui.SelectionEdit{}, nil
	}
	items, err := s.moveItems(refs, offset)
	if err != nil {
		return ui.SelectionEdit{}, err
	}
	return s.moveSet(nil, items, nil, refs)
}

// moveGate refuses a record move the row's moves list leaves off.
func (s *mapInspectionEdits) moveGate(refs []ui.RecordRef) error {
	for _, ref := range refs {
		if !s.row().moves.has(ref.Kind) {
			return s.refuse()
		}
	}
	return nil
}

// moveSet is the one check of a record move: all or nothing.
func (s *mapInspectionEdits) moveSet(first func(*mapedit.Editor) (bool, error), items []groupPlacement, extra func(*mapedit.Editor) []string, keep []ui.RecordRef) (ui.SelectionEdit, error) {
	refs := make([]ui.RecordRef, len(items))
	for i, it := range items {
		refs[i] = it.ref
	}
	if err := s.moveGate(refs); err != nil {
		return ui.SelectionEdit{}, err
	}
	return s.groupEditOn(first, items, s.inspector.word("editor.selection.moved"), extra, keep, true)
}

// recordCell is the cell record ref stands on.
func (s *mapInspectionEdits) recordCell(ref ui.RecordRef) (image.Point, error) {
	switch ref.Kind {
	case ui.KindScenery:
		box, err := s.sceneryCell(ref.Index)
		return box.Min, err
	case ui.KindEnchantment:
		x, err := s.model.FieldValue(mapedit.KindEnchantment, ref.Index, mapedit.CellTriggerX.Key())
		if err != nil {
			return image.Point{}, err
		}
		y, err := s.model.FieldValue(mapedit.KindEnchantment, ref.Index, mapedit.CellTriggerY.Key())
		return image.Pt(int(x), int(y)), err
	}
	k, err := s.selectionKind(ref.Kind)
	if err != nil {
		return image.Point{}, err
	}
	x, y, err := s.model.Position(k, ref.Index)
	return image.Pt(int(x>>8), int(y>>8)), err
}

// movePlacement is the placement of ref onto cell.
func (s *mapInspectionEdits) movePlacement(ref ui.RecordRef, cell image.Point, feet recordFeet) (groupPlacement, error) {
	from, err := s.recordCell(ref)
	if err != nil {
		return groupPlacement{}, err
	}
	index := ref.Index
	one := image.Rectangle{Min: cell, Max: cell.Add(image.Pt(1, 1))}
	switch ref.Kind {
	case ui.KindScenery:
		return groupPlacement{ref: ref, cell: cell, foot: one, apply: func(*mapedit.Editor) (int, error) {
			_, err := s.moveScenery(index, cell)
			return index, err
		}}, nil
	case ui.KindEnchantment:
		return groupPlacement{ref: ref, kind: mapedit.KindEnchantment, cell: cell, foot: one, apply: func(*mapedit.Editor) (int, error) {
			_, err := s.SetFields(ui.KindEnchantment, index, []ui.InspectionFieldValue{
				{Key: mapedit.CellTriggerX.Key(), Value: int64(cell.X)}, {Key: mapedit.CellTriggerY.Key(), Value: int64(cell.Y)},
			})
			return index, err
		}}, nil
	}
	k, err := s.selectionKind(ref.Kind)
	if err != nil {
		return groupPlacement{}, err
	}
	x, y, err := s.model.Position(k, index)
	if err != nil {
		return groupPlacement{}, err
	}
	spells, err := spellsOnObject(s.model, k, index, groupFoot(feet, k, index, from, from), cell.Sub(from))
	if err != nil {
		return groupPlacement{}, err
	}
	return groupPlacement{ref: ref, kind: k, cell: cell, foot: groupFoot(feet, k, index, from, cell), apply: func(m *mapedit.Editor) (int, error) {
		nx, ny := placeWords(m, cell, x, y)
		if err := m.Move(k, index, nx, ny); err != nil {
			return index, err
		}
		return index, spells.place(m)
	}}, nil
}

// moveItems are the placements that move every record by offset cells, each
// keeping its fraction within the cell.
func (s *mapInspectionEdits) moveItems(refs []ui.RecordRef, offset image.Point) ([]groupPlacement, error) {
	if err := s.moveGate(refs); err != nil {
		return nil, err
	}
	var items []groupPlacement
	view, err := s.model.Map()
	if err != nil {
		return nil, err
	}
	feet := s.inspector.feet(view)
	for _, ref := range refs {
		from, err := s.recordCell(ref)
		if err != nil {
			return nil, err
		}
		it, err := s.movePlacement(ref, from.Add(offset), feet)
		if err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, nil
}

// PasteRecords copies every record of the clip so that the clip's top-left
// cell lands on cell, each through the clone of its kind, as one edit. Into
// another map, a record whose owner number that map has no player for takes
// the neutral player. Into the map the clip was copied from, each record is
// what one Clone of it writes.
// Into another map, each group a pasted unit holds, group 0 aside, takes a
// group id no unit and no script of that map uses, the same one for every
// unit of the group, so no script of that map names a pasted unit. A clip
// with a terrain patch writes it first, its top-left cell on cell and cut at
// the map's edge, and the records then stand on the pasted terrain; patch
// and records are one edit.
func (s *mapInspectionEdits) PasteRecords(c ui.InspectionClip, cell image.Point) (_ ui.SelectionEdit, said error) {
	defer s.worded(&said)
	clip, ok := c.(*selectionClip)
	if !ok || clip == nil || clip.Len() == 0 {
		return ui.SelectionEdit{}, wordErr("editor.err.pastenone")
	}
	live := s.model
	if s.batch != nil {
		live = s.batch
	}
	same := live.SharesRecordKeys(clip.source) ||
		clip.from == s.source && s.source != "" && ui.ParseMapSource(s.source).Kind != ui.SourceNew
	groups, err := s.pasteGroups(clip, same)
	if err != nil {
		return ui.SelectionEdit{}, err
	}
	offset := cell.Sub(clip.origin)
	from, err := clip.source.Map()
	if err != nil {
		return ui.SelectionEdit{}, err
	}
	feet := s.inspector.feet(from)
	var items []groupPlacement
	for _, r := range clip.records {
		r := r
		if same {
			if old := live.MissingCopyOwner(clip.source, r.kind, r.ref.Index); old != 0 {
				return ui.SelectionEdit{}, wordErr("editor.err.pasteplayer", old)
			}
		}
		target := r.cell.Add(offset)
		items = append(items, groupPlacement{ref: r.ref, kind: r.kind, cell: target, foot: groupFoot(feet, r.kind, r.ref.Index, r.cell, target), apply: func(m *mapedit.Editor) (int, error) {
			owner, remap, err := s.pasteOwner(m, clip, r, same)
			if err != nil {
				return -1, err
			}
			x, y, err := clip.source.Position(r.kind, r.ref.Index)
			if err != nil {
				return -1, err
			}
			nx, ny := placeWords(m, target, x, y)
			if same {
				return m.CloneFromCopy(clip.source, r.kind, r.ref.Index, nx, ny)
			}
			i, err := m.CloneFrom(clip.source, r.kind, r.ref.Index, nx, ny)
			if err != nil {
				return i, err
			}
			if remap {
				if err := m.SetField(r.kind, i, "owner", owner); err != nil {
					return i, err
				}
			}
			if r.kind != mapedit.KindUnit {
				return i, nil
			}
			if fresh, ok := groups[r.group]; ok {
				err = m.SetField(mapedit.KindUnit, i, "group", fresh)
			}
			return i, err
		}})
	}
	recipes := s.model.Count(mapedit.KindEnchantment)
	var terrain func(*mapedit.Editor) (bool, error)
	if clip.patch != nil {
		terrain = func(m *mapedit.Editor) (bool, error) {
			return m.PastePatch(*clip.patch, mapedit.Cell{X: cell.X, Y: cell.Y})
		}
	}
	edit, err := s.groupEditOn(terrain, items, s.inspector.word("editor.selection.pasted"), func(m *mapedit.Editor) []string {
		var out []string
		if clip.patch != nil {
			out = append(out, fmt.Sprintf(s.inspector.word("editor.selection.terrain"), clip.patch.W, clip.patch.H))
		}
		if n := m.Count(mapedit.KindEnchantment) - recipes; n > 0 {
			out = append(out, fmt.Sprintf(s.inspector.word("editor.selection.recipes"), n))
		}
		if n := pastedGroups(m, groups, rowFor(m)); n > 0 {
			out = append(out, fmt.Sprintf(s.inspector.word("editor.selection.regrouped"), n))
		}
		return out
	}, nil, false)
	if err == nil && clip.region != nil && len(edit.Refused) == 0 {
		err = s.stageRegion(clip, edit.Selected)
	}
	return edit, err
}

// pasteGroups maps each non-zero group id the clip's units hold to a fresh
// group id of the target map, in the clip's order, for a paste into another
// map; nil for a paste into the map the clip came from.
func (s *mapInspectionEdits) pasteGroups(clip *selectionClip, same bool) (map[[2]int64]int64, error) {
	if same {
		return nil, nil
	}
	next, err := s.model.HighestGroup()
	if err != nil {
		return nil, err
	}
	groups := map[[2]int64]int64{}
	for _, r := range clip.records {
		g := r.group
		if _, ok := groups[g]; ok || g[1] == 0 {
			continue
		}
		if next >= uint64(scriptprofile.PlayerGroupBase) {
			return nil, wordErr("editor.err.groupfull")
		}
		next++
		groups[g] = int64(next)
	}
	return groups, nil
}

// pastedGroups is how many groups of the fresh group ids m holds, each
// counted by the row's group key.
func pastedGroups(m *mapedit.Editor, groups map[[2]int64]int64, row *editRow) int {
	if len(groups) == 0 {
		return 0
	}
	view, err := m.Map()
	if err != nil {
		return 0
	}
	fresh := map[int64]bool{}
	for _, g := range groups {
		fresh[g] = true
	}
	held := map[[2]int64]bool{}
	for _, u := range view.Units {
		if g := int64(u.GroupID); fresh[g] {
			held[row.groupKey(int64(u.Owner), g)] = true
		}
	}
	return len(held)
}

// neutralPlayerSlot is the neutral player: the owner word a structure newly
// placed with no player chosen carries.
const neutralPlayerSlot = 1

// pasteOwner answers the owner word the paste of r into m takes: the owner it
// was copied with when m has a player with that number, else the neutral
// player. CloneFromCopy follows the owner on the same map.
func (s *mapInspectionEdits) pasteOwner(m *mapedit.Editor, clip *selectionClip, r clipRecord, same bool) (int64, bool, error) {
	if same {
		return 0, false, nil
	}
	if r.kind != mapedit.KindUnit && r.kind != mapedit.KindStructure {
		return 0, false, nil
	}
	owner, err := clip.source.FieldValue(r.kind, r.ref.Index, "owner")
	if err != nil {
		return 0, false, err
	}
	if clip.region != nil {
		to, ok := clip.region.refs[copyReference{mapload.ScriptPlayer, uint32(owner)}]
		if !ok {
			return 0, false, wordErr("editor.err.pastenone")
		}
		return int64(to), int64(to) != owner, nil
	}
	view, err := m.Map()
	if err != nil {
		return 0, false, err
	}
	if rosterSlotError(view, uint32(owner)) == nil {
		return owner, false, nil
	}
	return neutralPlayerSlot, true, nil
}

// groupEditOn runs placeGroup as one edit after first, when it is not nil,
// has written the map, and words its outcome in format. keep, when nothing
// changed, is the group the window keeps. A whole group is all or nothing.
func (s *mapInspectionEdits) groupEditOn(first func(*mapedit.Editor) (bool, error), items []groupPlacement, format string, extra func(*mapedit.Editor) []string, keep []ui.RecordRef, whole bool) (ui.SelectionEdit, error) {
	var placed []ui.RecordRef
	var refusals, more []string
	var refused []ui.SelectionRefusal
	d, err := s.setEdit(func(m *mapedit.Editor) (bool, error) {
		mark := m.Mark()
		wrote := false
		if first != nil {
			var err error
			if wrote, err = first(m); err != nil {
				return false, err
			}
		}
		var err error
		placed, refusals, refused, err = s.placeGroup(m, items)
		if err == nil && whole && len(refused) > 0 {
			for m.Mark() > mark {
				m.Undo()
			}
			placed, more = nil, nil
			return false, nil
		}
		if err == nil && extra != nil {
			more = extra(m)
		}
		return wrote || len(placed) > 0, err
	})
	if err != nil {
		return ui.SelectionEdit{}, err
	}
	out := ui.SelectionEdit{Doc: d, Selected: placed, Note: selectionNote(format, len(placed), len(items), more), Refusals: refusals, Refused: refused}
	// Inside a group of edits the records placed are the group's to read.
	if d == nil && s.batch == nil {
		out.Selected = keep
	}
	return out, nil
}

// applySteps runs steps 0..n-1 on m in order, each taking back what it wrote
// when it refuses, and answers each step's refusal, nil for one taken.
func applySteps(m *mapedit.Editor, n int, step func(i int) error) []error {
	refusals := make([]error, n)
	for i := range refusals {
		mark := m.Mark()
		if refusals[i] = step(i); refusals[i] != nil {
			for m.Mark() > mark {
				m.Undo()
			}
		}
	}
	return refusals
}

// setEdit is the one route of a set edit: run writes the set on a copy of
// the map with every edit call of these edits writing that copy, and what it
// wrote is folded into one history entry taken through change, so the set is
// one undo step and meets the checks of one edit. run answers whether it
// changed anything; an error drops the copy.
func (s *mapInspectionEdits) setEdit(run func(m *mapedit.Editor) (bool, error)) (*ui.InspectionDocument, error) {
	return s.change(func(m *mapedit.Editor) (bool, error) {
		changed := false
		err := s.batchOn(m, func() (err error) {
			changed, err = run(m)
			return err
		})
		return changed && err == nil, err
	})
}

// GroupEdits runs edits on one copy of the map through setEdit, each edit
// a call of these edits' own operations: a refused edit is taken back from
// the copy and the next one runs. With no refusal and not dry the copy is
// taken as one edit, so the whole group is one undo step and meets the
// checks of one edit; else the copy is dropped. A dry group stages a unit's
// name on a stage of its own, which it drops.
func (s *mapInspectionEdits) GroupEdits(edits []func() error, dry bool) (_ *ui.InspectionDocument, refusals []error, said error) {
	defer s.worded(&said)
	refused := false
	run := func(m *mapedit.Editor) (bool, error) {
		mark := m.Mark()
		refusals = applySteps(m, len(edits), func(i int) error { return edits[i]() })
		at := slices.IndexFunc(refusals, func(e error) bool { return e != nil })
		if refused = at >= 0; refused {
			// The first refusal drops the copy; the caller answers them all.
			return false, refusals[at]
		}
		return m.Mark() > mark, nil
	}
	if dry {
		s.clearReferenceNote()
		pending := s.pendingRefs
		s.pendingRefs = &referenceNotes{}
		defer func() { s.pendingRefs = pending }()
		was := s.stage
		s.stage = &workspaceStage{root: s}
		defer func() { s.stage = was }()
		m := s.model.Clone()
		if err := s.stage.begin(m); err != nil {
			return nil, nil, err
		}
		mark := m.Mark()
		err := s.batchOn(m, func() error { _, err := run(m); return err })
		switch {
		case refused:
			err = nil
		case err == nil && m.Mark() > mark:
			// The copy's variables need cells as the edit's own would.
			if err = s.settleVariables(s.stage, m); err != nil {
				err = s.editFailure(err)
			}
		}
		return nil, refusals, err
	}
	d, err := s.setEdit(run)
	if refused {
		return nil, refusals, nil
	}
	return d, refusals, err
}

// DeleteRecords removes every record as one edit, the highest index of each
// kind first so the lower indices still name their records.
func (s *mapInspectionEdits) DeleteRecords(refs []ui.RecordRef) (_ ui.SelectionEdit, said error) {
	defer s.worded(&said)
	var order []ui.RecordRef
	var refusals []string
	deleted := 0
	d, err := s.setEdit(func(m *mapedit.Editor) (bool, error) {
		refusals, deleted = nil, 0
		order = s.wholeStrokes(m, refs)
		slices.SortStableFunc(order, func(a, b ui.RecordRef) int {
			if a.Kind != b.Kind {
				return strings.Compare(a.Kind.String(), b.Kind.String())
			}
			return b.Index - a.Index
		})
		for i, err := range applySteps(m, len(order), func(i int) error {
			k, err := s.selectionKind(order[i].Kind)
			if err == nil {
				err = s.deleteGate(order[i].Kind)
			}
			switch {
			case err != nil:
			case k == mapedit.KindEnchantment:
				// The strokes are widened already: deleteRecord would take one
				// again and move the indices still to go.
				err = deleteObject(m, k, order[i].Index)
			default:
				err = deleteRecord(m, s.numbers(), k, order[i].Index)
			}
			return err
		}) {
			if err != nil {
				refusals = append(refusals, s.refusalNote(order[i], err))
				continue
			}
			deleted++
		}
		return deleted > 0, nil
	})
	if err != nil {
		return ui.SelectionEdit{}, err
	}
	out := ui.SelectionEdit{Doc: d, Note: selectionNote(s.inspector.word("editor.selection.deleted"), deleted, len(order), nil), Refusals: refusals}
	if d == nil {
		out.Selected = refs
	}
	return out, nil
}

// wholeStrokes is refs with every trap of each selected trap's stroke, each
// record once.
func (s *mapInspectionEdits) wholeStrokes(m *mapedit.Editor, refs []ui.RecordRef) []ui.RecordRef {
	out := slices.Clone(refs)
	for _, ref := range refs {
		if k, err := s.selectionKind(ref.Kind); err != nil || k != mapedit.KindEnchantment {
			continue
		}
		for _, i := range m.SpellSet(ref.Index) {
			if r := (ui.RecordRef{Kind: ref.Kind, Index: i}); !slices.Contains(out, r) {
				out = append(out, r)
			}
		}
	}
	return out
}
