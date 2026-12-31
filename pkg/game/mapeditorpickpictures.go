package game

import (
	"fmt"
	"hash/fnv"
	"image"
	"image/draw"

	"againrom/pkg/data"
	"againrom/pkg/formats/spr256"
	"againrom/pkg/mod"
	"againrom/pkg/render/terrain"
)

// pickPicture is the picture of key kept for the editor's picture strips:
// make runs once and its answer, nil included, stays.
func (x *MapInspector) pickPicture(key string, make func() *image.RGBA) *image.RGBA {
	if pic, ok := x.pickPictures[key]; ok {
		return pic
	}
	if x.pickPictures == nil {
		x.pickPictures = map[string]*image.RGBA{}
	}
	pic := make()
	x.pickPictures[key] = pic
	return pic
}

// bodyPicture is the standing figure of body name: the install's sheet under
// the heroes directory, or the first frame of a mod's own body picture.
func (s *mapInspectionEdits) bodyPicture(project *editorModDocument, bodies []mod.BodySheet, name string) *image.RGBA {
	x := s.inspector
	for _, b := range bodies {
		if b.Name != name || b.Off {
			continue
		}
		raw := s.heldBytes(project, b.Heroes)
		if raw == nil {
			return nil
		}
		sum := fnv.New64a()
		sum.Write(raw)
		if b.Is256() {
			return x.pickPicture(fmt.Sprintf("body256:%s:%d:%x", name, len(raw), sum.Sum64()), func() *image.RGBA {
				sheet, _ := data.UnitSheetPaths("body")
				sheets := sheetCache{src: memorySource{graphicsPrefix + sheet: raw}, decoded: map[string]*spr256.Sprite{}, converted: map[string][]*terrain.StaticFrame{}}
				if frames := sheets.frames(sheet); len(frames) > 0 {
					return frames[0].RGBA()
				}
				return nil
			})
		}
		if b.Width <= 0 || b.Height <= 0 {
			return nil
		}
		return x.pickPicture(fmt.Sprintf("body:%s:%d:%d:%d:%x", name, len(raw), b.Width, b.Height, sum.Sum64()), func() *image.RGBA {
			img, err := decodeModPicture(raw, plainPictureRule)
			if err != nil {
				return nil
			}
			out := image.NewRGBA(image.Rect(0, 0, b.Width, b.Height))
			draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
			return out
		})
	}
	if x.archives == nil {
		return nil
	}
	return x.pickPicture("body:"+name, func() *image.RGBA {
		sheets := sheetCache{src: x.picturesFrom().artSource(), decoded: map[string]*spr256.Sprite{}, converted: map[string][]*terrain.StaticFrame{}}
		if frames := sheets.frames(data.HeroSheetPath(data.HeroDirHeroes, data.HeroBody(name))); len(frames) > 0 {
			return frames[0].RGBA()
		}
		return nil
	})
}

// tavernPicture is the first frame of the tavern sheet figure names, read
// once through the tavern page's own loader.
func (x *MapInspector) tavernPicture(figure mod.TavernFigure) *image.RGBA {
	const loaded = "tavern:loaded"
	if _, ok := x.pickPictures[loaded]; !ok {
		x.pickPicture(loaded, func() *image.RGBA {
			if x.archives == nil {
				return nil
			}
			art := x.picturesFrom().townArtOf(ROM1TownDescription()).tavern.resolve().value
			if art == nil {
				return nil
			}
			for i, frames := range art.HeroFrames {
				if len(frames) > 0 {
					x.pickPictures["tavern:"+mod.TavernFigure{Hero: true, Mage: i == 1}.String()] = rgbaOf(frames[0])
				}
			}
			for n, pic := range art.Units {
				if pic != nil {
					x.pickPictures["tavern:"+mod.TavernFigure{Sheet: n}.String()] = rgbaOf(pic)
				}
			}
			return nil
		})
	}
	return x.pickPictures["tavern:"+figure.String()]
}
