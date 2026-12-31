package game

import (
	"image"
	"io/fs"
	"maps"
	"slices"
	"strconv"

	"againrom/pkg/data"
	"againrom/pkg/mod"
	"againrom/pkg/render/terrain"
	"againrom/pkg/ui"
)

// figureFaces are the faces a person of figure folder dir can have, with the
// picture of each: the game's, then the open mod's dolls, read on every call
// so a doll added, changed or removed shows at once. It is the one builder of
// the list the card of a placed person, the Characters page and the commands
// over both offer.
func (s *mapInspectionEdits) figureFaces(dir data.FigureDir) ([]ui.InspectionChoice, map[int64]*image.RGBA) {
	x := s.inspector
	choices := slices.Clone(x.figureFaceChoices(dir))
	pictures := map[int64]*image.RGBA{}
	maps.Copy(pictures, x.recordPictures["face:"+string(dir)])
	for _, d := range x.modDollList(s.workspace) {
		face := int64(d.Face)
		if d.Figure != string(dir) || hasFace(choices, face) {
			continue
		}
		choices = append(choices, x.textChoice(face, strconv.Itoa(int(d.Face))))
		if pic, err := modPictureRGBA(d.PictureBytes, dollPictureRule()); err == nil {
			pictures[face] = pic
		}
	}
	return choices, pictures
}

func hasFace(choices []ui.InspectionChoice, face int64) bool {
	return slices.ContainsFunc(choices, func(c ui.InspectionChoice) bool { return c.Value == face })
}

// faceLost is whether neither the game nor the open mod has face of dir.
func (s *mapInspectionEdits) faceLost(dir data.FigureDir, face int) bool {
	faces, _ := s.figureFaces(dir)
	return !hasFace(faces, int64(face))
}

// gameFigure is the bare figure the archives draw for face of dir, nil for
// none. A sheet the open mod's own dolls serve is no face of the game's: the
// mod's dolls are read from the open project.
func (x *MapInspector) gameFigure(dir data.FigureDir, face int) *image.RGBA {
	if x.ownDollSheet(graphicsPrefix + data.ItemFigureBasePath(dir, face)) {
		return nil
	}
	doll, _ := composeFigure(x.picturesFrom().artSource(), figureOptions{Equipment: data.Equipment{}, Fig: figureID{Dir: dir, Face: face}})
	return doll.Figure
}

// ownDollSheet is whether the archives serve address from the open mod's dolls.
func (x *MapInspector) ownDollSheet(address string) bool {
	if x.mod == nil {
		return false
	}
	id, file, ok := modSource(x.picturesFrom(), address)
	return ok && id == x.mod.id && file == mod.DollsFile
}

// openDollArt is the art source the editor composes a placed person from: the
// archives', with the open mod's dolls as they are now.
type openDollArt struct {
	terrain.EntrySource
	x     *MapInspector
	dolls map[string][]byte // picture, by folded sheet address
}

func (s *mapInspectionEdits) figureArt() terrain.EntrySource {
	x := s.inspector
	base := x.picturesFrom().artSource()
	if x.mod == nil || base == nil {
		return base
	}
	art := openDollArt{EntrySource: base, x: x, dolls: map[string][]byte{}}
	for _, d := range x.modDollList(s.workspace) {
		address := graphicsPrefix + data.ItemFigureBasePath(data.FigureDir(d.Figure), int(d.Face))
		art.dolls[mod.FoldAddress(address)] = d.PictureBytes
	}
	return art
}

func (a openDollArt) ReadFile(name string) ([]byte, error) {
	if picture, ok := a.dolls[mod.FoldAddress(name)]; ok {
		return encodeDollSheet(picture)
	}
	if a.x.ownDollSheet(name) {
		return nil, fs.ErrNotExist
	}
	return a.EntrySource.ReadFile(name)
}
