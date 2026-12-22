package game

import (
	"encoding/binary"
	"fmt"
	"image"
	"image/color"

	"againrom/pkg/data"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
)

// dollPictureSize is the size of a mod doll's picture: the figure sheets the
// worn layers are drawn over.
func dollPictureSize() image.Point { return image.Pt(data.PortraitW, data.PortraitH) }

// encodeDollSheet is a mod doll's PNG as the figure sheet the game reads: the
// picture fitted to one 256-colour palette like a body's. Another size is a
// wrongPictureSize.
func encodeDollSheet(b []byte) ([]byte, error) {
	img, err := decodeDollPreview(b)
	if err != nil {
		return nil, err
	}
	want := dollPictureSize()
	cells := make([]color.NRGBA, want.X*want.Y)
	for i := range cells {
		cells[i] = color.NRGBAModel.Convert(img.At(i%want.X, i/want.X)).(color.NRGBA)
	}
	palette, index, _, _ := bodyPalette([][]color.NRGBA{cells})
	pixels := make([]int, len(cells))
	for i, p := range cells {
		pixels[i] = -1
		if p.A != 0 {
			pixels[i] = int(index(p))
		}
	}
	var block []byte
	for at := 0; at < len(pixels); {
		clear := pixels[at] < 0
		end := at
		for end < len(pixels) && end-at < 63 && (pixels[end] < 0) == clear {
			end++
		}
		if clear {
			block = append(block, 0x80|byte(end-at))
		} else {
			block = append(block, byte(end-at))
			for _, p := range pixels[at:end] {
				block = append(block, byte(p))
			}
		}
		at = end
	}
	out := make([]byte, 0, 1024+12+len(block)+4)
	for _, c := range palette {
		out = append(out, c.B, c.G, c.R, 0)
	}
	out = binary.LittleEndian.AppendUint32(out, uint32(want.X))
	out = binary.LittleEndian.AppendUint32(out, uint32(want.Y))
	out = binary.LittleEndian.AppendUint32(out, uint32(len(block)))
	out = append(out, block...)
	return binary.LittleEndian.AppendUint32(out, 1|0x80000000), nil
}

// setModDolls serves each mod doll as the base figure sheet of its figure
// folder and face, so every reader of a doll (play, a loaded game, the
// editor) reads it through the archives like an install's sheet. A face the
// install already carries is refused.
func (f *FrontEnd) setModDolls(d mod.DollData) error {
	if d.Empty() {
		return nil
	}
	if f.Archives == nil || f.Archives.Containers == nil {
		return fmt.Errorf("the install has no figure folders for the mods' dolls")
	}
	files := f.modFileLayer(mod.Precedence{}, nil)
	for _, r := range d.Dolls {
		address := graphicsPrefix + data.ItemFigureBasePath(data.FigureDir(r.Figure), int(r.Face))
		if installHas(files.fs, address) && files.owners[mod.FoldAddress(address)].mod == "" {
			return r.Errorf("the install already has the doll of %s face %d", r.Figure, r.Face)
		}
		sheet, err := encodeDollSheet(r.PictureBytes)
		if err != nil {
			return r.Errorf("picture %q: %v", r.Picture, err)
		}
		if err := files.serveBytes(r.Mod, r.File, address, sheet); err != nil {
			return err
		}
	}
	return nil
}

// decodeDollPreview is the picture a Dolls page shows for a doll's PNG,
// refused unless it is a PNG of the doll's size.
func decodeDollPreview(b []byte) (*image.RGBA, error) {
	return modPictureRGBA(b, dollPictureRule())
}

// withMissionDoll is fig drawn as doll, the value a change-doll action gave
// its unit for the rest of the mission (DIV-6673): the doll's figure folder
// and face. fig itself for 0 or a value naming no folder and face. The
// party record never changes, so the town and the next mission draw the
// unit's own doll.
func withMissionDoll(fig figureID, doll int32) figureID {
	if figure, face, ok := mod.DollOfValue(doll); ok {
		fig.Dir, fig.Face = data.FigureDir(figure), int(face)
	}
	return fig
}

// drawnFigure is the figure unit id of w is drawn in wherever its mission
// shows it: own, or the doll a trigger gave the unit.
func drawnFigure(w *sim.World, id sim.EntityID, own figureID) figureID {
	if w == nil {
		return own
	}
	return withMissionDoll(own, w.MissionDollOf(id))
}

// drawnFigure is drawnFigure in this mission's world.
func (mw *mapWorld) drawnFigure(id sim.EntityID, own figureID) figureID {
	return drawnFigure(mw.world, id, own)
}

// missionDoll is the doll a trigger gave unit id, 0 for its own.
func (mw *mapWorld) missionDoll(id sim.EntityID) int32 {
	if mw == nil || mw.world == nil {
		return 0
	}
	return mw.world.MissionDollOf(id)
}

// invFigureID is the inventory doll's figure: the member's own, drawn as the
// doll a trigger gave it.
func (mw *mapWorld) invFigureID() figureID {
	own := figureID{Dir: mw.invParty.figureDir, Face: mw.invParty.figureFace, Hero: mw.invParty.figureHero}
	return mw.drawnFigure(sim.EntityID(mw.invSubject.ID), own)
}
