package mapedit

import (
	"encoding/binary"
	"fmt"
	"image"
	"strings"

	"againrom/pkg/formats/alm"
)

// Anchor is where a resized map keeps its old content on each axis: 0 at the
// left or top edge, 1 in the centre, 2 at the right or bottom edge. In the
// centre the odd cell of a change goes to the right or the bottom.
type Anchor struct{ X, Y int }

// Resize is a map size: Width x Height cells and the anchor of the old
// content. Crop removes every record and script node with a cell outside,
// each through Remove (nil: Delete), where a resize would refuse; a script
// node Remove refuses stays, its cell off the map. Admits, when set, judges an
// item at a cell on a map's sides; an item it takes at the old cell and
// refuses at the new one falls outside as one off the grid does.
type Resize struct {
	Width, Height int
	Anchor        Anchor
	Crop          bool
	Remove        func(k Kind, i int) error
	Admits        func(it ResizeItem, w, h int) bool
}

// ResizeItem names a record or scenery cell by its old index and first
// cell before and after the resize. Cellless marks a record that goes
// with another, such as an inn offer.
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
// falls outside; Stays are the script nodes a crop left with a cell outside.
// Offset is where the old top-left cell lands.
type ResizeReport struct {
	Offset                         Cell
	Moved, Removed, Stays, Outside []ResizeItem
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

// ResizeRemoveError is a record crop could not remove, and why.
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
	keep := image.Rect(0, 0, r.Width, r.Height).Sub(image.Point(rep.Offset)).Intersect(image.Rect(0, 0, w, h))
	firstScenery := len(rep.Outside)
	if overlay, ok := e.locate().at(alm.TypeOverlay); ok && (r.Width < w || r.Height < h) {
		for i, b := range e.data[overlay.abs(0):overlay.abs(w*h)] {
			if b == 0 {
				continue
			}
			from := image.Pt(i%w, i/w)
			if !from.In(keep) {
				rep.Outside = append(rep.Outside, ResizeItem{Kind: KindScenery, Name: "scenery", Index: i,
					From: Cell(from), To: Cell(from.Add(image.Point(rep.Offset))), Outside: true})
			}
		}
	}
	if len(rep.Outside) > 0 && !r.Crop {
		return rep, &ResizeOutsideError{Width: r.Width, Height: r.Height, Items: rep.Outside}
	}
	if w == r.Width && h == r.Height {
		return rep, nil
	}
	mark := e.Mark()
	if err := e.resizeApply(r, &rep, w, h, keep); err != nil {
		e.rollback(mark)
		return ResizeReport{Offset: rep.Offset, Outside: rep.Outside}, err
	}
	e.Squash(mark)
	rep.Removed = append(rep.Removed, rep.Outside[firstScenery:]...)
	rep.Outside = nil
	return rep, nil
}

// resizeApply makes the edits of a resize of a w x h map that Resize
// admitted, and reports what a crop removed and left.
func (e *Editor) resizeApply(r Resize, rep *ResizeReport, w, h int, keep image.Rectangle) error {
	if r.Crop {
		if err := e.cropOutside(r, rep); err != nil {
			return err
		}
	}
	recs, err := e.resizeRecords(rep.Offset, r.Width, r.Height, nil)
	if err != nil {
		return err
	}
	sackBits := e.cellBits(KindLoot)
	for _, rc := range recs {
		if rep.Offset == (Cell{}) {
			break
		}
		if rc.own {
			if err := e.Move(rc.item.Kind, rc.item.Index, rc.x, rc.y); err != nil {
				return err
			}
		}
		if len(rc.sets) > 0 {
			if err := e.setFields(rc.item.Kind, rc.item.Index, nodeKind(rc.item.Kind), rc.sets); err != nil {
				return err
			}
		}
	}
	ox, oy := keep.Min.X, keep.Min.Y
	patch, err := e.CopyPatch(ox, oy, keep.Dx(), keep.Dy())
	if err != nil {
		return err
	}
	f := e.locate()
	loaded := e.u32(f.required(alm.TypeMeta).abs(alm.MetaBitmask))
	e.apply(e.sizeEdit(f, w, h, r.Width, r.Height))
	// A map grown past 256 cells reads a sack's whole words.
	if e.cellBits(KindLoot) != sackBits {
		for _, rc := range recs {
			if rc.own && rc.item.Kind == KindLoot {
				if err := e.Move(rc.item.Kind, rc.item.Index, rc.x, rc.y); err != nil {
					return err
				}
			}
		}
	}
	// Every old cell keeps its planes wherever it lands, the second game's
	// band included: no plane's band bounds a size change.
	if _, err := e.pastePatch(patch, Cell{ox + rep.Offset.X, oy + rep.Offset.Y}, [3]int{}); err != nil {
		return err
	}
	// A paste that changed no tile word left the mask of the old plane.
	f = e.locate()
	mask := alm.SavedTileGroupMask(e.format, loaded, e.tileWords(f.required(alm.TypeTiles), r.Width*r.Height))
	if mask != e.u32(f.required(alm.TypeMeta).abs(alm.MetaBitmask)) {
		return e.SetBitmask(mask)
	}
	return nil
}

// nodeKind reports a kind whose records are nodes of the script.
func nodeKind(k Kind) bool { return k == KindAction || k == KindCondition }

// cropOutside removes each item with a cell outside and reports, by session
// key, every record that is gone after the removals and every script node a
// refused removal left. A removal can free a node refused before it, so the
// passes go on until one removes nothing more.
func (e *Editor) cropOutside(r Resize, rep *ResizeReport) error {
	before, err := e.keyedItems(rep.Offset, r.Width, r.Height)
	if err != nil {
		return err
	}
	out, err := e.outsideItems(r, rep.Offset)
	for n := len(out) + 1; err == nil && len(out) < n; {
		n = len(out)
		out, err = e.cropPass(r, rep.Offset, out)
	}
	if err != nil {
		return err
	}
	left := make(map[uint64]bool, len(out))
	for _, k := range out {
		if !nodeKind(k.item.Kind) {
			return &ResizeRemoveError{Item: k.item, Err: fmt.Errorf("it stays after the removals")}
		}
		left[k.key] = true
	}
	after, err := e.keyedItems(rep.Offset, r.Width, r.Height)
	if err != nil {
		return err
	}
	held := make(map[uint64]bool, len(after))
	for _, k := range after {
		held[k.key] = true
	}
	for _, k := range before {
		switch {
		case left[k.key]:
			rep.Stays = append(rep.Stays, k.item)
		case !held[k.key]:
			rep.Removed = append(rep.Removed, k.item)
		}
	}
	return nil
}

// cropPass tries the removal of each item of out once, the last first, and
// answers what is still outside. A removal can take other records with it, so
// the items are walked again after each.
func (e *Editor) cropPass(r Resize, off Cell, out []keyedItem) ([]keyedItem, error) {
	remove := r.Remove
	if remove == nil {
		remove = e.Delete
	}
	tried := map[uint64]bool{}
	for {
		i := len(out) - 1
		for i >= 0 && tried[out[i].key] {
			i--
		}
		if i < 0 {
			return out, nil
		}
		it, mark := out[i].item, e.Mark()
		tried[out[i].key] = true
		if err := remove(it.Kind, it.Index); err != nil {
			if !nodeKind(it.Kind) {
				return nil, &ResizeRemoveError{Item: it, Err: err}
			}
			if e.Mark() > mark {
				e.rollback(mark)
			}
			continue
		}
		var err error
		if out, err = e.outsideItems(r, off); err != nil {
			return nil, err
		}
	}
}

// outsideItems is every item that falls outside r's sides, with its key.
func (e *Editor) outsideItems(r Resize, off Cell) ([]keyedItem, error) {
	recs, err := e.resizeRecords(off, r.Width, r.Height, r.Admits)
	if err != nil {
		return nil, err
	}
	var out []keyedItem
	for _, rc := range recs {
		if rc.item.Outside {
			out = append(out, keyedItem{e.RecordKey(rc.item.Kind, rc.item.Index), rc.item})
		}
	}
	return out, nil
}

// OffGridNode is a script node with a cell off the map, and that cell.
type OffGridNode struct {
	Kind  Kind
	Index int
	Cell  Cell
}

// OffGridNodes are the script nodes with a cell off the map, by the slots a
// resize moves.
func (e *Editor) OffGridNodes() ([]OffGridNode, error) {
	w, h := e.GridSize()
	f := e.locate()
	if !f.carries(alm.TypeScript) {
		return nil, nil
	}
	var out []OffGridNode
	for _, k := range []Kind{KindAction, KindCondition} {
		wk, err := e.walkSection(k, "find the cells off the map")
		if err != nil {
			return nil, err
		}
		for i := range wk.n() {
			fields := cellFields(e, k, wk.sec, wk.record(e, i))
			var cell Cell
			off := false
			for n, c := range fields {
				side := w
				if c.axis == 0 {
					cell.X = int(c.v)
				} else {
					cell.Y, side = int(c.v), h
				}
				off = off || c.v < 0 || c.v >= int64(side)
				if off && (c.axis == 1 || n+1 == len(fields) || fields[n+1].axis == 0) {
					out = append(out, OffGridNode{Kind: k, Index: i, Cell: cell})
					break
				}
			}
		}
	}
	return out, nil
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
	for k := KindUnit; k <= KindInnOffer; k++ {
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
// refuses at its new first cell, falls outside. What stood no better before
// does not fall outside: an item admits refuses at its old cell too, and,
// off the old grid already, a script node or, on a map that only grows, a
// record no field bounds.
func (e *Editor) resizeRecords(off Cell, w, h int, admits func(ResizeItem, int, int) bool) ([]resizeRecord, error) {
	f := e.locate()
	ow, oh := e.GridSize()
	inside := func(c Cell, w, h int) bool { return c.X >= 0 && c.Y >= 0 && c.X < w && c.Y < h }
	var out []resizeRecord
	for k := KindUnit; k <= KindInnOffer; k++ {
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
			was := false // a cell off the old grid
			if sec.cellless == nil || !sec.cellless(rec) {
				bits := int64(e.cellBits(k))
				x := int64(binary.LittleEndian.Uint32(rec[sec.x:])) << sec.cellShift & bits
				y := int64(binary.LittleEndian.Uint32(rec[sec.y:])) << sec.cellShift & bits
				nx, ny := x+int64(off.X)<<8, y+int64(off.Y)<<8
				r.own, r.item.From, first = true, Cell{int(x >> 8), int(y >> 8)}, [2]bool{true, true}
				r.item.To = Cell{int(nx >> 8), int(ny >> 8)}
				was = !inside(r.item.From, ow, oh)
				r.item.Outside = !inside(r.item.To, w, h) || sec.checkCell != nil && sec.checkCell(uint32(nx)>>sec.cellShift, uint32(ny)>>sec.cellShift) != nil
				r.x, r.y = uint32(nx), uint32(ny)
			}
			fields := cellFields(e, k, sec, rec)
			for _, c := range fields {
				d, side, old := off.X, w, ow
				if c.axis == 1 {
					d, side, old = off.Y, h, oh
				}
				v := c.v + int64(d)
				was = was || c.v < 0 || c.v >= int64(old)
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
				switch here := r.item; {
				case r.item.Outside:
					r.item.Outside = !was || !nodeKind(k) && (w < ow || h < oh || k == KindEnchantment)
				case admits != nil && !was && !admits(r.item, w, h):
					here.To = here.From
					r.item.Outside = admits(here, ow, oh)
				}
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
// cell holds: the new map's tile word and height (TERR-246),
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
