package mapedit

import (
	"encoding/binary"
	"fmt"
	"strings"

	"againrom/pkg/formats/alm"
)

// Anchor is where a resized map keeps its old content on each axis: 0 at the
// left or top edge, 1 in the centre, 2 at the right or bottom edge. In the
// centre the odd cell of a change goes to the right or the bottom.
type Anchor struct{ X, Y int }

// Resize is a map size: Width x Height cells and the anchor of the old
// content. Crop removes every record and script node with a cell outside,
// each through Remove (nil: Delete), where a resize would refuse. Admits,
// when set, judges an item at its new cell on the new sides; an item it
// refuses falls outside as one off the grid does.
type Resize struct {
	Width, Height int
	Anchor        Anchor
	Crop          bool
	Remove        func(k Kind, i int) error
	Admits        func(it ResizeItem, w, h int) bool
}

// ResizeItem is a record or script node: its kind, row name and index
// before the resize, its first cell before and after, and whether a cell of
// it falls outside. Cellless is a record with no cell, which a crop names
// when a removal takes it with another.
type ResizeItem struct {
	Kind     Kind
	Name     string
	Index    int
	From, To Cell
	Outside  bool
	Cellless bool
}

func (it ResizeItem) String() string {
	if it.Cellless {
		return fmt.Sprintf("%s %d", it.Name, it.Index)
	}
	return fmt.Sprintf("%s %d at %d,%d", it.Name, it.Index, it.From.X, it.From.Y)
}

// ResizeReport is what a resize moves and removes, and on a refusal what
// falls outside. Offset is where the old top-left cell lands.
type ResizeReport struct {
	Offset                  Cell
	Moved, Removed, Outside []ResizeItem
}

// ResizeSideError is a side the game's terrain build does not take.
type ResizeSideError struct{ Width, Height int }

func (e *ResizeSideError) Error() string {
	return fmt.Sprintf("mapedit: a map side is %d to %d cells, not %d x %d", alm.MinSide, alm.MaxSide, e.Width, e.Height)
}

// ResizeOutsideError names every item a resize without crop leaves outside.
type ResizeOutsideError struct {
	Width, Height int
	Items         []ResizeItem
}

func (e *ResizeOutsideError) Error() string {
	names := make([]string, len(e.Items))
	for i, it := range e.Items {
		names[i] = it.String()
	}
	return fmt.Sprintf("mapedit: a %d x %d map leaves outside %s", e.Width, e.Height, strings.Join(names, "; "))
}

// ResizeRemoveError is an item crop could not remove, and why.
type ResizeRemoveError struct {
	Item ResizeItem
	Err  error
}

func (e *ResizeRemoveError) Error() string {
	return fmt.Sprintf("mapedit: crop cannot remove %s: %v", e.Item, e.Err)
}

func (e *ResizeRemoveError) Unwrap() error { return e.Err }

// Resize gives the map r's sides as one history entry: records move through
// Move and SetFields, the old cells come back through pastePatch. A record
// with a cell outside refuses, naming each, unless Crop removes them; then
// Removed is every record the removals took. A refusal leaves the bytes and
// the history as they were.
func (e *Editor) Resize(r Resize) (ResizeReport, error) {
	if r.Width < alm.MinSide || r.Width > alm.MaxSide || r.Height < alm.MinSide || r.Height > alm.MaxSide {
		return ResizeReport{}, &ResizeSideError{Width: r.Width, Height: r.Height}
	}
	if r.Anchor.X < 0 || r.Anchor.X > 2 || r.Anchor.Y < 0 || r.Anchor.Y > 2 {
		return ResizeReport{}, fmt.Errorf("mapedit: an anchor is 0 to 2 on each axis, not %d,%d", r.Anchor.X, r.Anchor.Y)
	}
	w, h := e.GridSize()
	rep := ResizeReport{Offset: Cell{(r.Width - w) * r.Anchor.X / 2, (r.Height - h) * r.Anchor.Y / 2}}
	recs, err := e.resizeRecords(rep.Offset, r.Width, r.Height, r.Admits)
	if err != nil {
		return rep, err
	}
	for _, rc := range recs {
		switch {
		case rc.item.Outside:
			rep.Outside = append(rep.Outside, rc.item)
		case rc.item.From != rc.item.To:
			rep.Moved = append(rep.Moved, rc.item)
		}
	}
	if len(rep.Outside) > 0 && !r.Crop {
		return rep, &ResizeOutsideError{Width: r.Width, Height: r.Height, Items: rep.Outside}
	}
	if w == r.Width && h == r.Height {
		return rep, nil
	}
	mark := e.Mark()
	removed, err := e.resizeApply(r, rep, w, h)
	if err != nil {
		e.rollback(mark)
		return ResizeReport{Offset: rep.Offset, Outside: rep.Outside}, err
	}
	e.Squash(mark)
	rep.Removed, rep.Outside = removed, nil
	return rep, nil
}

// resizeApply makes the edits of a resize of a w x h map that Resize
// admitted, and answers what a crop removed.
func (e *Editor) resizeApply(r Resize, rep ResizeReport, w, h int) ([]ResizeItem, error) {
	var removed []ResizeItem
	if r.Crop {
		var err error
		if removed, err = e.cropOutside(r, rep); err != nil {
			return nil, err
		}
	}
	recs, err := e.resizeRecords(rep.Offset, r.Width, r.Height, nil)
	if err != nil {
		return nil, err
	}
	sackBits := e.cellBits(KindLoot)
	for _, rc := range recs {
		if rep.Offset == (Cell{}) {
			break
		}
		if rc.own {
			if err := e.Move(rc.item.Kind, rc.item.Index, rc.x, rc.y); err != nil {
				return nil, err
			}
		}
		if len(rc.sets) > 0 {
			if err := e.SetFields(rc.item.Kind, rc.item.Index, rc.sets...); err != nil {
				return nil, err
			}
		}
	}
	ox, oy := max(0, -rep.Offset.X), max(0, -rep.Offset.Y)
	patch, err := e.CopyPatch(ox, oy, min(w, r.Width-rep.Offset.X)-ox, min(h, r.Height-rep.Offset.Y)-oy)
	if err != nil {
		return nil, err
	}
	f := e.locate()
	loaded := e.u32(f.required(alm.TypeMeta).abs(alm.MetaBitmask))
	e.apply(e.sizeEdit(f, w, h, r.Width, r.Height))
	// A map grown past 256 cells reads a sack's whole words.
	if e.cellBits(KindLoot) != sackBits {
		for _, rc := range recs {
			if rc.own && rc.item.Kind == KindLoot {
				if err := e.Move(rc.item.Kind, rc.item.Index, rc.x, rc.y); err != nil {
					return nil, err
				}
			}
		}
	}
	// Every old cell keeps its planes wherever it lands, the second game's
	// band included: no plane's band bounds a size change.
	if _, err := e.pastePatch(patch, Cell{ox + rep.Offset.X, oy + rep.Offset.Y}, [3]int{}); err != nil {
		return nil, err
	}
	// A paste that changed no tile word left the mask of the old plane.
	f = e.locate()
	mask := alm.SavedTileGroupMask(e.format, loaded, e.tileWords(f.required(alm.TypeTiles), r.Width*r.Height))
	if mask != e.u32(f.required(alm.TypeMeta).abs(alm.MetaBitmask)) {
		return removed, e.SetBitmask(mask)
	}
	return removed, nil
}

// cropOutside removes each item with a cell outside, the last first, and
// answers every record that is gone after the removals, by its session key:
// a removal can take other records with it, so the items are walked again
// before each.
func (e *Editor) cropOutside(r Resize, rep ResizeReport) ([]ResizeItem, error) {
	remove := r.Remove
	if remove == nil {
		remove = e.Delete
	}
	outside := func() ([]ResizeItem, error) {
		recs, err := e.resizeRecords(rep.Offset, r.Width, r.Height, r.Admits)
		var out []ResizeItem
		for _, rc := range recs {
			if rc.item.Outside {
				out = append(out, rc.item)
			}
		}
		return out, err
	}
	before, err := e.keyedItems(rep.Offset, r.Width, r.Height)
	if err != nil {
		return nil, err
	}
	for range rep.Outside {
		out, err := outside()
		if err != nil {
			return nil, err
		}
		if len(out) == 0 {
			break
		}
		it := out[len(out)-1]
		if err := remove(it.Kind, it.Index); err != nil {
			return nil, &ResizeRemoveError{Item: it, Err: err}
		}
	}
	out, err := outside()
	if err == nil && len(out) > 0 {
		err = &ResizeRemoveError{Item: out[0], Err: fmt.Errorf("it stays after the removals")}
	}
	if err != nil {
		return nil, err
	}
	after, err := e.keyedItems(rep.Offset, r.Width, r.Height)
	if err != nil {
		return nil, err
	}
	stays := make(map[uint64]bool, len(after))
	for _, k := range after {
		stays[k.key] = true
	}
	var removed []ResizeItem
	for _, k := range before {
		if !stays[k.key] {
			removed = append(removed, k.item)
		}
	}
	return removed, nil
}

// keyedItem is a record of a walked row with its session key.
type keyedItem struct {
	key  uint64
	item ResizeItem
}

// keyedItems is every record of the rows resizeRecords walks, in file order
// by row: the resize item of one with a cell, a cellless item of any other.
func (e *Editor) keyedItems(off Cell, w, h int) ([]keyedItem, error) {
	recs, err := e.resizeRecords(off, w, h, nil)
	if err != nil {
		return nil, err
	}
	withCell := make(map[[2]int]ResizeItem, len(recs))
	for _, rc := range recs {
		withCell[[2]int{int(rc.item.Kind), rc.item.Index}] = rc.item
	}
	f := e.locate()
	var out []keyedItem
	for k := KindUnit; k <= KindMusicArea; k++ {
		sec, err := sectionFor(k, f)
		if err != nil || !f.carries(sec.typeID) {
			continue
		}
		wk, err := e.walkRow(f, sec, "resize the map")
		if err != nil {
			return nil, err
		}
		for i := range wk.n() {
			at, _ := wk.at(i)
			it, ok := withCell[[2]int{int(k), i}]
			if !ok {
				it = ResizeItem{Kind: k, Name: sec.name, Index: i, Cellless: true}
			}
			out = append(out, keyedItem{e.recordKey(at, false), it})
		}
	}
	return out, nil
}

// rollback takes back every edit since mark and drops it from the history.
func (e *Editor) rollback(mark int) {
	for e.cursor > mark {
		e.Undo()
	}
	e.log, e.setsAt, e.keysAt = e.log[:mark], e.setsAt[:mark+1], e.keysAt[:mark+1]
}

// resizeRecord is one item and the writes that move it: its own position
// words, when it has a cell, and its other cell fields at their new values.
type resizeRecord struct {
	item ResizeItem
	own  bool
	x, y uint32
	sets []FieldSet
}

// resizeRecords walks every section row the map carries; each cell moves by
// off, and one off the w x h grid, one its row refuses, or an item admits
// refuses at its new first cell, falls outside.
func (e *Editor) resizeRecords(off Cell, w, h int, admits func(ResizeItem, int, int) bool) ([]resizeRecord, error) {
	f := e.locate()
	inside := func(c Cell) bool { return c.X >= 0 && c.Y >= 0 && c.X < w && c.Y < h }
	var out []resizeRecord
	for k := KindUnit; k <= KindMusicArea; k++ {
		sec, err := sectionFor(k, f)
		if err != nil || !f.carries(sec.typeID) {
			continue
		}
		wk, err := e.walkRow(f, sec, "resize the map")
		if err != nil {
			return nil, err
		}
		for i := range wk.n() {
			rec := wk.record(e, i)
			r := resizeRecord{item: ResizeItem{Kind: k, Name: sec.name, Index: i}}
			first := [2]bool{}
			if sec.cellless == nil || !sec.cellless(rec) {
				bits := int64(e.cellBits(k))
				x := int64(binary.LittleEndian.Uint32(rec[sec.x:])) << sec.cellShift & bits
				y := int64(binary.LittleEndian.Uint32(rec[sec.y:])) << sec.cellShift & bits
				nx, ny := x+int64(off.X)<<8, y+int64(off.Y)<<8
				r.own, r.item.From, first = true, Cell{int(x >> 8), int(y >> 8)}, [2]bool{true, true}
				r.item.To = Cell{int(nx >> 8), int(ny >> 8)}
				r.item.Outside = !inside(r.item.To) || sec.checkCell != nil && sec.checkCell(uint32(nx)>>sec.cellShift, uint32(ny)>>sec.cellShift) != nil
				r.x, r.y = uint32(nx), uint32(ny)
			}
			fields := cellFields(e, k, sec, rec)
			for _, c := range fields {
				d, side := off.X, w
				if c.axis == 1 {
					d, side = off.Y, h
				}
				v := c.v + int64(d)
				r.item.Outside = r.item.Outside || v < 0 || v >= int64(side)
				r.sets = append(r.sets, FieldSet{Key: c.key, Value: v})
				if !first[c.axis] {
					first[c.axis] = true
					if c.axis == 0 {
						r.item.From.X, r.item.To.X = int(c.v), int(v)
					} else {
						r.item.From.Y, r.item.To.Y = int(c.v), int(v)
					}
				}
			}
			if r.own || len(fields) > 0 {
				r.item.Outside = r.item.Outside || admits != nil && !admits(r.item, w, h)
				out = append(out, r)
			}
		}
	}
	return out, nil
}

// cellField is a field holding one axis of a cell other than the record's
// own: its key, its axis (0 x, 1 y) and its value.
type cellField struct {
	key  string
	axis int
	v    int64
}

// cellFields are the fields of rec that hold a cell beside its own: on a
// script node each value slot whose kind is X or Y, on any other record the
// source and target cells its field table names.
func cellFields(e *Editor, k Kind, sec *section, rec []byte) []cellField {
	if sec.fields == nil {
		return nil
	}
	var out []cellField
	node := k == KindAction || k == KindCondition
	var types [10]uint32
	if node {
		types = nodeSlotTypes(e.Profile(), k == KindCondition, rec)
	}
	for _, f := range sec.fields(e, rec) {
		axis := -1
		switch {
		case node && f.Text == nil && f.Offset >= alm.ScriptNodeValues && f.Offset < alm.ScriptNodeTypes:
			switch types[(f.Offset-alm.ScriptNodeValues)/4] {
			case paramX:
				axis = 0
			case paramY:
				axis = 1
			}
		case f.Cell == CellSourceX || f.Cell == CellTargetX:
			axis = 0
		case f.Cell == CellSourceY || f.Cell == CellTargetY:
			axis = 1
		}
		if axis >= 0 {
			out = append(out, cellField{key: f.Key, axis: axis, v: f.decode(rec[f.Offset:])})
		}
	}
	return out
}

// resizeFills are the cell planes a size edit writes and the cell each new
// cell holds: the new map's tile word and height (ALM-NEWMAP-237, TERR-246),
// and 0, the object byte the loader reads on a map without the plane.
var resizeFills = func() []struct {
	typeID uint32
	cell   []byte
} {
	d := alm.DefaultNewMap()
	return []struct {
		typeID uint32
		cell   []byte
	}{{alm.TypeTiles, binary.LittleEndian.AppendUint16(nil, d.Tile)}, {alm.TypeAltitude, []byte{d.Altitude}}, {alm.TypeOverlay, []byte{0}}}
}()

// sizeEdit is the size edit of an ow x oh map: the type-0 sides, the header's
// data size word, and each cell plane rewritten at w x h of its fill cell.
func (e *Editor) sizeEdit(f frame, ow, oh, w, h int) edit {
	sides := f.required(alm.TypeMeta).abs(alm.MetaWidth)
	var img [12]byte
	binary.LittleEndian.PutUint32(img[0:], uint32(w))
	binary.LittleEndian.PutUint32(img[4:], uint32(h))
	binary.LittleEndian.PutUint32(img[8:], alm.DataSize(w, h))
	ed := edit{replace(sides, e.data[sides:sides+8], img[:8]), replace(alm.FileDataSize, e.data[alm.FileDataSize:alm.FileDataSize+4], img[8:])}
	for _, p := range resizeFills {
		sp, ok := f.at(p.typeID)
		if !ok {
			continue
		}
		old := e.data[sp.payloadOff : sp.payloadOff+len(p.cell)*ow*oh]
		next := make([]byte, 0, len(p.cell)*w*h)
		for range w * h {
			next = append(next, p.cell...)
		}
		ed = append(ed, replace(sp.payloadOff, old, next), e.sizeWordPart(sp, len(next)-len(old)))
	}
	return ed
}
