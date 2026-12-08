package game

import (
	"fmt"
	"image"

	"againrom/pkg/mapedit"
	"againrom/pkg/random"
	"againrom/pkg/ui"
)

// seedSource is the random source a whole-map command draws from for seed:
// the brush's own seeded source, so one seed on one map gives one map.
func seedSource(seed uint32) func(int) int { return random.NewGo(int64(seed)).Intn }

// RandomTerrain draws every tile word anew among its look-alikes from seed,
// as one edit (TERR-248).
func (s *mapInspectionEdits) RandomTerrain(seed uint32) (_ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	return s.change(func(m *mapedit.Editor) (bool, error) { return m.RandomizeTerrain(seedSource(seed)) })
}

// RandomHeights lays a random relief over the height plane from seed, as one
// edit (DIV-4013).
func (s *mapInspectionEdits) RandomHeights(seed uint32) (_ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	return s.change(func(m *mapedit.Editor) (bool, error) { return m.RandomizeHeights(seedSource(seed)) })
}

// CopyArea copies the records refs, which may be none, with the tiles,
// heights and objects of the cell rectangle box, as one clip whose origin is
// box's top-left cell, so a paste puts the records where they stood on the
// terrain.
func (s *mapInspectionEdits) CopyArea(refs []ui.RecordRef, box image.Rectangle) (_ ui.InspectionClip, _ string, said error) {
	defer s.worded(&said)
	clip := &selectionClip{from: s.source, host: s}
	if len(refs) > 0 {
		c, _, err := s.CopyRecords(refs)
		if err != nil {
			return nil, "", err
		}
		clip = c.(*selectionClip)
	} else {
		source, err := mapedit.New(s.model.Bytes())
		if err != nil {
			return nil, "", err
		}
		clip.source = source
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
	return s.groupEditOn(objects, items, s.inspector.word("editor.selection.moved"), func(*mapedit.Editor) []string {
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

func (s *mapInspectionEdits) sceneryRing(cells ...image.Point) error {
	w, h := s.model.GridSize()
	band := s.model.Band(mapedit.PlaneObject)
	for _, c := range cells {
		if c.X < band || c.Y < band || c.X >= w-band || c.Y >= h-band {
			return wordErr("editor.err.brushband", band)
		}
	}
	return nil
}

// moveScenery moves the map object of Scenery record index onto cell as one
// edit: MoveArea of its one cell with no records.
func (s *mapInspectionEdits) moveScenery(index int, cell image.Point) (*ui.InspectionDocument, error) {
	box, err := s.sceneryCell(index)
	if err != nil {
		return nil, err
	}
	if err := s.sceneryRing(box.Min, cell); err != nil {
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
	if err := s.sceneryRing(box.Min); err != nil {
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
	for i, b := range from.Objects {
		if carry {
			p.Objects[at(image.Pt(box.Min.X+i%box.Dx(), box.Min.Y+i/box.Dx()).Add(offset))] = b
		}
		if b != 0 {
			n++
		}
	}
	return p, span, n, nil
}
