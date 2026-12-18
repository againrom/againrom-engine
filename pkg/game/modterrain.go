package game

import (
	"fmt"
	"image/color"
	"slices"

	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/render/terrain"
	"againrom/pkg/ui"
)

// modTerrain pairs the terrain groups the mods add with the strips the mods
// serve, and gives each row the frames of its four strips, read from src
// through the tile loader's own strip reader. A strip a mod serves for a
// group no row of that mod adds, and a row whose group lacks one of its four
// strips, are refused naming the mod and the file. served is the mods'
// entries by folded address; nil when no mod serves a file.
func modTerrain(d mod.TerrainData, served map[string]modFileEntry, src terrain.EntrySource) (mod.TerrainData, error) {
	keys := make([]string, 0, len(served))
	for k := range served {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		e := served[k]
		g, _, ok := terrain.ModGroupStrip(k)
		if !ok || e.mod == "" {
			continue
		}
		if row, ok := d.Group(g); !ok || row.Mod != e.mod {
			return mod.TerrainData{}, mod.Source{Mod: e.mod, File: e.file}.Errorf("is a strip of terrain group %d, which no row of this mod's %s adds", g, mod.TerrainFile)
		}
	}
	out := mod.TerrainData{Groups: slices.Clone(d.Groups)}
	jointOf := map[int]int{}
	for _, row := range out.Groups {
		if row.Water != 0 {
			jointOf[row.WaterStrips] = row.Group
		}
	}
	for i, row := range out.Groups {
		// A blending row's strips hold the install's land layout, a water
		// row's shore and a joint's strips its water layout.
		layout, blends, water := "blend", "", row.Class == mod.TerrainWater
		switch {
		case row.Secondary != 0:
			blends = "blends over " + mod.TerrainKinds[row.Secondary-1]
		case jointOf[row.Group] != 0:
			blends = fmt.Sprintf("holds group %d's joint with water", jointOf[row.Group])
		}
		if water {
			layout = "water"
		}
		for b := range row.Frames {
			path := terrain.GroupStripPath(row.Group, b)
			at := mod.Source{Mod: row.Mod, File: row.File, Line: row.Line}
			if _, ok := served[mod.FoldAddress(path)]; !ok {
				return mod.TerrainData{}, mod.Refuse("editor.mod.why.strip", at.Errorf("terrain group %d has no strip for column %d; a group carries four strips, files/%s/%s and the next three", row.Group, b, mod.CommonFiles, terrain.GroupStripPath(row.Group, 0)), fmt.Sprint(row.Group), fmt.Sprint(b))
			}
			data, err := src.ReadFile(path)
			if err != nil {
				return mod.TerrainData{}, at.Errorf("terrain group %d: %s: %v", row.Group, path, err)
			}
			strip, err := terrain.ReadStrip(data)
			if err != nil {
				return mod.TerrainData{}, at.Errorf("terrain group %d: %s: %v", row.Group, path, err)
			}
			out.Groups[i].Frames[b] = len(strip.SubCells)
			if need := mapedit.BlendFrames(water)[b]; blends != "" && len(strip.SubCells) < need {
				return mod.TerrainData{}, at.Errorf("terrain group %d %s: %s holds %d frames; column %d of the install's %s layout needs %d", row.Group, blends, path, len(strip.SubCells), b, layout, need)
			}
		}
	}
	return out, nil
}

// groupBlends are the mod groups of t that blend over a secondary kind, a
// water group's in the water layout, and the groups that hold a water
// group's joint with other water, as the map editor's corner rule takes
// them; nil for none.
func groupBlends(t *mapload.Table) []mapedit.GroupBlend {
	groups := t.ModTerrain()
	if groups == nil {
		return nil
	}
	var out []mapedit.GroupBlend
	for _, r := range groups.Groups {
		water := r.Class == mod.TerrainWater
		if r.Secondary != 0 {
			out = append(out, mapedit.GroupBlend{Group: r.Group, Underlay: r.Secondary, Water: water})
		}
		if r.Water != 0 {
			other := uint8(mapedit.ClassWater)
			if r.Water != mod.TerrainWater {
				other = mapedit.GroupClass(r.Water)
			}
			out = append(out, mapedit.GroupBlend{Group: r.WaterStrips, Underlay: other, Water: true, Of: r.Group})
		}
	}
	return out
}

// groupSwatchWord is the word a mod group's swatch shows: a blending group's
// first full cell, else column 0, frame 0.
func groupSwatchWord(r mod.TerrainGroup) uint16 {
	if r.Secondary != 0 {
		return mapedit.Variants(mapedit.GroupClass(r.Group))[0]
	}
	return uint16(r.Group << 6)
}

// setModTerrain gives the table the mods' terrain groups with their frames,
// refusing a strip with no row and a row with no strip.
func (f *FrontEnd) setModTerrain(d mod.TerrainData) error {
	var served map[string]modFileEntry
	var src terrain.EntrySource
	if f.Archives != nil {
		src = f.Archives.Containers
		if f.Archives.mods != nil {
			served = f.Archives.mods.owners
		}
	}
	rows, err := modTerrain(d, served, src)
	if err != nil {
		return err
	}
	if f.Table != nil {
		f.Table.Mods.Terrain = rows
	}
	return nil
}

// groupWords are the words a mod group's brush paints: every frame of each
// of its four columns.
func groupWords(r mod.TerrainGroup) []uint16 {
	var out []uint16
	for b, n := range r.Frames {
		for s := 0; s < n; s++ {
			out = append(out, uint16(r.Group<<6|b<<4|s))
		}
	}
	return out
}

// modBrushTerrains are the terrain list's rows of the mod groups t's mods
// add, each with the swatch of its column 0, frame 0. A row another row names
// as its water_strips is a joint the corner rule paints, and is not listed.
func modBrushTerrains(t *mapload.Table, tiles *terrain.Tileset, encode func(string) string) []ui.BrushTerrain {
	groups := t.ModTerrain()
	if groups == nil {
		return nil
	}
	joints := map[int]bool{}
	for _, r := range groups.Groups {
		if r.Water != 0 {
			joints[r.WaterStrips] = true
		}
	}
	var out []ui.BrushTerrain
	for _, r := range groups.Groups {
		if joints[r.Group] {
			continue
		}
		out = append(out, ui.BrushTerrain{Class: mapedit.GroupBrush(r.Group), Name: encode(r.Name), Swatch: swatchOf(tiles, groupSwatchWord(r))})
	}
	return out
}

// minimapGroupColours are the minimap colours of the mod groups: the row's
// own colour, else the lookup's colour of its land kind's base word. With no
// lookup such a row is left out and keeps the sampled tile colour. Every cell
// of a group takes the one colour, a blending group's transition cells too:
// the install colours a transition cell from its word's own entry in the
// lookup (MISSION-083), which holds no entry past the install's groups.
func minimapGroupColours(p *ui.MinimapPaint, t *mapload.Table) {
	groups := t.ModTerrain()
	if p == nil || groups == nil {
		return
	}
	for _, r := range groups.Groups {
		c := r.Minimap
		if !r.HasMinimap {
			if p.Colours == nil {
				continue
			}
			for _, e := range mapedit.Palette {
				if e.Class == r.Class {
					lb := p.Colours.Bounds()
					c = p.Colours.RGBAAt(lb.Min.X+int(e.Word>>4), lb.Min.Y+int(e.Word&15))
					break
				}
			}
		}
		c.A = 0xff
		p.GroupColours[r.Group] = color.RGBA{R: c.R, G: c.G, B: c.B, A: c.A}
	}
}
