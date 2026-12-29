package game

import (
	"errors"
	"fmt"
	"image"
	"slices"
	"strings"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/random"
	"againrom/pkg/ui"
)

// clockSource is the random source a whole-map command draws from: the
// random fill's own clock seed, so every run draws another result.
func clockSource() func(int) int { return random.NewGo(int64(strokeSeed())).Intn }

// RandomTerrain draws every tile word anew among its look-alikes, as one
// edit (TERR-248).
func (s *mapInspectionEdits) RandomTerrain() (_ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	blends := groupBlends(s.inspector.table)
	return s.change(func(m *mapedit.Editor) (bool, error) { return m.RandomizeTerrain(clockSource(), blends) })
}

// RandomHeights lays a random relief over the height plane as r says, as one
// edit (DIV-4013).
func (s *mapInspectionEdits) RandomHeights(r ui.Relief) (_ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	if err := s.CheckRelief(r); err != nil {
		return nil, err
	}
	return s.change(func(m *mapedit.Editor) (bool, error) { return m.RandomizeHeights(clockSource(), mapedit.Relief(r)) })
}

// ReliefDefaults is the settings the random heights start from.
func (s *mapInspectionEdits) ReliefDefaults() ui.Relief { return ui.Relief(mapedit.DefaultRelief()) }

// CheckRelief refuses a setting of r outside its bounds, in words.
func (s *mapInspectionEdits) CheckRelief(r ui.Relief) (said error) {
	defer s.worded(&said)
	err := mapedit.Relief(r).Check()
	var bad *mapedit.ReliefError
	if !errors.As(err, &bad) {
		return err
	}
	name := func(key string) string { return s.inspector.word("editor.relief." + key) }
	if bad.Above != "" {
		return wordErr("editor.err.relief.order", name(bad.Field), name(bad.Above))
	}
	return wordErr("editor.err.relief.range", name(bad.Field), bad.Min, bad.Max)
}

// ResizeMap gives the map r's sides through the map size builder as one
// edit; crop removes what falls outside as the window's delete does, but for
// a script node that delete refuses, which stays. A dry r runs on a copy and
// answers what falls outside instead of refusing; with crop, also how many
// nodes the map check would name anew.
func (s *mapInspectionEdits) ResizeMap(r ui.MapResize) (rep ui.MapResizeReport, _ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	run := func(m *mapedit.Editor) (bool, error) {
		w, h := m.GridSize()
		count := r.Dry && r.Crop
		var was map[flaggedNode]bool
		if count {
			was = s.flaggedNodes(m)
		}
		got, err := m.Resize(mapedit.Resize{Width: r.Width, Height: r.Height, Anchor: mapedit.Anchor{X: r.Anchor.X, Y: r.Anchor.Y}, Crop: r.Crop,
			Remove: func(k mapedit.Kind, i int) error { return resizeRemove(m, s.numbers(), k, i) },
			Admits: func(it mapedit.ResizeItem, w, h int) bool { return resizeAdmits(m, it, w, h) }})
		rep = ui.MapResizeReport{Offset: image.Pt(got.Offset.X, got.Offset.Y), Moved: resizeRows(got.Moved), Removed: resizeRows(got.Removed), Stays: resizeRows(got.Stays), Outside: resizeRows(got.Outside)}
		if count && err == nil {
			anew := map[uint64]bool{}
			for n := range s.flaggedNodes(m) {
				if !was[n] {
					anew[n.key] = true
				}
			}
			rep.Flagged = len(anew)
		}
		var side *mapedit.ResizeSideError
		var outside *mapedit.ResizeOutsideError
		var crop *mapedit.ResizeRemoveError
		switch {
		case errors.As(err, &side):
			err = wordErr("editor.err.resize.side", alm.MinSide, alm.MaxSide, side.Width, side.Height)
		case errors.As(err, &outside):
			err = wordErr("editor.err.resize.outside", outside.Width, outside.Height, s.resizeNames(rep.Outside))
			if r.Dry {
				s.worded(&err)
				rep.OutsideMessage = err.Error()
				err = nil
			}
		case errors.As(err, &crop):
			err = wordErr("editor.err.resize.crop", s.resizeNames(resizeRows([]mapedit.ResizeItem{crop.Item})), crop.Err)
		}
		return err == nil && (w != r.Width || h != r.Height), err
	}
	if r.Dry {
		_, err := run(s.model.Clone())
		return rep, nil, err
	}
	d, err := s.change(run)
	return rep, d, err
}

// flaggedNode is a script node the map check names, by its session key, and
// whether for a cell off the map or for a record the map does not hold.
type flaggedNode struct {
	key  uint64
	cell bool
}

// flaggedNodes are the script nodes of m the map check's rules name so.
func (s *mapInspectionEdits) flaggedNodes(m *mapedit.Editor) map[flaggedNode]bool {
	view, err := m.ViewCopy()
	if err != nil {
		return nil
	}
	c := &mapCheck{x: s.inspector, model: m, m: view, source: s.source}
	c.script, c.scriptErr = view.Script()
	out := map[flaggedNode]bool{}
	for _, h := range slices.Concat(c.scriptReference(), c.scriptCell(), c.dropHits()) {
		if (h.Kind == ui.KindAction || h.Kind == ui.KindCondition) && !(h.HasCell && c.inside(h.Cell)) {
			out[flaggedNode{key: m.RecordKey(editKinds[h.Kind], h.Index), cell: h.HasCell}] = true
		}
	}
	return out
}

// resizeRemove is a crop's removal: a drop zone's action goes as the drop
// zone delete takes it, with its trigger; a trap goes alone, so its trap
// set keeps the traps that stay on the map; any other record goes as the
// window's delete takes it.
func resizeRemove(m *mapedit.Editor, vars *variableNumbers, k mapedit.Kind, i int) error {
	switch k {
	case mapedit.KindAction:
		if z := dropZoneOf(m, i); z >= 0 {
			return deleteDropZone(m, z)
		}
	case mapedit.KindEnchantment:
		return deleteObject(m, k, i)
	}
	return deleteRecord(m, vars, k, i)
}

// dropZoneOf is the drop zone whose action is action i of m, or -1.
func dropZoneOf(m *mapedit.Editor, i int) int {
	zones, err := m.DropZones()
	if err != nil {
		return -1
	}
	return slices.Index(zones, i)
}

// resizeKinds names the resize items' record kinds as the editor's tools
// do; a music area has no tool of its own. A cellless loot record is a
// unit's stock.
var resizeKinds = map[mapedit.Kind]ui.RecordKind{mapedit.KindUnit: ui.KindUnit, mapedit.KindStructure: ui.KindStructure, mapedit.KindLoot: ui.KindSack,
	mapedit.KindAction: ui.KindAction, mapedit.KindCondition: ui.KindCondition, mapedit.KindTrigger: ui.KindTrigger, mapedit.KindPlayer: ui.KindPlayer,
	mapedit.KindEnchantment: ui.KindEnchantment, mapedit.KindShopStock: ui.KindShopStock, mapedit.KindInnOffer: ui.KindInnOffer, mapedit.KindMusicArea: "MusicArea",
	mapedit.KindScenery: ui.KindScenery}

func resizeRows(items []mapedit.ResizeItem) []ui.MapResizeRecord {
	out := make([]ui.MapResizeRecord, len(items))
	for i, it := range items {
		kind := resizeKinds[it.Kind]
		if it.Cellless && it.Kind == mapedit.KindLoot {
			kind = ui.KindStock
		}
		out[i] = ui.MapResizeRecord{Kind: kind, Index: it.Index, From: image.Pt(it.From.X, it.From.Y), To: image.Pt(it.To.X, it.To.Y), Cellless: it.Cellless}
	}
	return out
}

func (s *mapInspectionEdits) resizeNames(rows []ui.MapResizeRecord) string {
	records, scenery := ui.SplitResizeScenery(rows)
	names := make([]string, len(records), len(records)+1)
	for i, r := range records {
		names[i] = s.recordName(ui.RecordRef{Kind: r.Kind, Index: r.Index})
		if !r.Cellless {
			names[i] += fmt.Sprintf(" (%d,%d)", r.From.X, r.From.Y)
		}
	}
	if scenery > 0 {
		names = append(names, fmt.Sprintf(s.inspector.word("editor.err.resize.scenery"), scenery))
	}
	return strings.Join(names, ", ")
}

// CopyArea copies the records refs, which may be none, with the tiles,
// heights and objects of the cell rectangle box, as one clip whose origin is
// box's top-left cell, so a paste puts the records where they stood on the
// terrain.
func (s *mapInspectionEdits) CopyArea(refs []ui.RecordRef, box image.Rectangle) (_ ui.InspectionClip, _ string, said error) {
	defer s.worded(&said)
	var clip *selectionClip
	if len(refs) > 0 {
		c, _, err := s.CopyRecords(refs)
		if err != nil {
			return nil, "", err
		}
		clip = c.(*selectionClip)
	} else {
		clip = s.newClip()
	}
	p, err := clip.source.CopyPatch(box.Min.X, box.Min.Y, box.Dx(), box.Dy())
	if err != nil {
		return nil, "", err
	}
	clip.patch, clip.origin = &p, box.Min
	return clip, fmt.Sprintf(s.inspector.word("editor.selection.area"), box.Dx(), box.Dy(), len(clip.records)), nil
}

// MoveArea moves the records refs and the objects of the cell rectangle box
// by offset cells as one edit, through the area copy's patch and its paste:
// objectPatch's patch with box's objects carried, so its paste writes the
// object plane alone. The records then move as MoveRecords moves them, on the
// moved objects. The moved box must lie on the map.
func (s *mapInspectionEdits) MoveArea(refs []ui.RecordRef, box image.Rectangle, offset image.Point) (_ ui.SelectionEdit, said error) {
	defer s.worded(&said)
	if offset == (image.Point{}) {
		return ui.SelectionEdit{}, nil
	}
	p, span, moved, err := s.objectPatch(box, offset, true)
	if err != nil {
		return ui.SelectionEdit{}, err
	}
	items, err := s.moveItems(refs, offset)
	if err != nil {
		return ui.SelectionEdit{}, err
	}
	objects := func(m *mapedit.Editor) (bool, error) {
		return m.PastePatch(p, mapedit.Cell{X: span.Min.X, Y: span.Min.Y})
	}
	return s.moveSet(objects, items, func(*mapedit.Editor) []string {
		if moved == 0 {
			return nil
		}
		return []string{fmt.Sprintf(s.inspector.word("editor.selection.objects"), moved)}
	}, refs)
}

// sceneryCell is the one-cell box of Scenery record index: the object plane's
// cell, numbered row by row as the document numbers its Scenery records.
func (s *mapInspectionEdits) sceneryCell(index int) (image.Rectangle, error) {
	w, h := s.model.GridSize()
	if index < 0 || index >= w*h {
		return image.Rectangle{}, wordErr("editor.err.scenerycell", index, w, h)
	}
	c := image.Pt(index%w, index/w)
	return image.Rectangle{Min: c, Max: c.Add(image.Pt(1, 1))}, nil
}

// moveScenery moves the map object of Scenery record index onto cell as one
// edit: MoveArea of its one cell with no records.
func (s *mapInspectionEdits) moveScenery(index int, cell image.Point) (*ui.InspectionDocument, error) {
	box, err := s.sceneryCell(index)
	if err != nil {
		return nil, err
	}
	r, err := s.MoveArea(nil, box, cell.Sub(box.Min))
	return r.Doc, err
}

// deleteScenery clears the map object of Scenery record index as one edit,
// through the paste of objectPatch's patch of its cell with nothing carried.
func (s *mapInspectionEdits) deleteScenery(index int) (*ui.InspectionDocument, error) {
	box, err := s.sceneryCell(index)
	if err != nil {
		return nil, err
	}
	p, span, _, err := s.objectPatch(box, image.Point{}, false)
	if err != nil {
		return nil, err
	}
	return s.change(func(m *mapedit.Editor) (bool, error) {
		return m.PastePatch(p, mapedit.Cell{X: span.Min.X, Y: span.Min.Y})
	})
}

// objectPatch is the patch of span, the cells of box and of box moved by
// offset: their tiles and heights as they stand, no object on box and, when
// carry is set, box's objects on the moved cells. n counts box's objects.
// span must lie on the map.
func (s *mapInspectionEdits) objectPatch(box image.Rectangle, offset image.Point, carry bool) (p mapedit.Patch, span image.Rectangle, n int, err error) {
	w, h := s.model.GridSize()
	span = box.Union(box.Add(offset))
	if box.Empty() || !span.In(image.Rect(0, 0, w, h)) {
		return p, span, 0, wordErr("editor.err.cellsmove", box, offset, w, h)
	}
	from, err := s.model.CopyPatch(box.Min.X, box.Min.Y, box.Dx(), box.Dy())
	if err != nil {
		return p, span, 0, err
	}
	if p, err = s.model.CopyPatch(span.Min.X, span.Min.Y, span.Dx(), span.Dy()); err != nil || p.Objects == nil {
		return p, span, 0, err
	}
	at := func(c image.Point) int { return (c.Y-span.Min.Y)*span.Dx() + c.X - span.Min.X }
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			p.Objects[at(image.Pt(x, y))] = 0
		}
	}
	band := s.model.Band(mapedit.PlaneObject)
	editable := image.Rect(0, 0, w, h).Inset(band)
	for i, b := range from.Objects {
		src := box.Min.Add(image.Pt(i%box.Dx(), i/box.Dx()))
		dst := src.Add(offset)
		if b != 0 {
			if !src.In(editable) || !dst.In(editable) {
				return p, span, 0, wordErr("editor.err.brushband", band)
			}
			n++
		}
		if carry {
			p.Objects[at(dst)] = b
		}
	}
	return p, span, n, nil
}
