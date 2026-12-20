package mod

import (
	"errors"
	"fmt"
	"image/color"
	"slices"
	"strconv"
	"strings"
)

// The tile groups a mod may add. A tile word names its group in 13 bits, but
// the tile loader holds groups 0 to 31 (TERR-TILE-291), and the installs use
// groups 0 to 12 (ALM-TILE-336); the groups between are free.
const (
	FirstModTerrainGroup = 13
	LastModTerrainGroup  = 31
)

// TerrainKinds are the land kinds a group row names, in the terrain
// classifier's class order: kind i is class i+1 (Land 1 to Road 10). A cell
// of the group moves, blocks and prices as a cell of that class.
var TerrainKinds = []string{"land", "grass", "flowers", "sand", "cracked", "stones", "savanna", "mountain", "water", "road"}

// TerrainWater is the water kind's class, which no group blends over. As a
// row's Water it names the install's water.
const TerrainWater = 9

// TerrainGroup is one row of a mod's terrain file: tile group Group, whose
// cells are of land kind Class (1 to 10, TerrainKinds), shown in the map
// editor's terrain list as Name and on the minimap in Minimap when HasMinimap.
// Secondary, when not 0, is the land kind the group blends over: its strips
// follow the install's blend layout, a water group's the install's water
// layout (its shore), and a cell takes Class or Secondary by the install's
// rule for a transition cell. Water, when not 0, is the water a water group
// meets, TerrainWater or another water row's group, and WaterStrips the row
// whose strips hold that joint in the install's water layout.
type TerrainGroup struct {
	Mod  string
	File string
	Line int

	Group       int
	Class       uint8
	Secondary   uint8
	Water       int
	WaterStrips int
	Name        string
	Minimap     color.RGBA
	HasMinimap  bool
	// Frames are the frames of the strip of each column 0 to 3, set when
	// the game serves the strips; 0 before.
	Frames [4]int
}

// TerrainData is the terrain groups the mods of a set add, in load order.
type TerrainData struct {
	Groups []TerrainGroup
}

// Empty reports whether no mod adds a terrain group.
func (d TerrainData) Empty() bool { return len(d.Groups) == 0 }

// Group is the row of tile group g; false when no mod adds g.
func (d TerrainData) Group(g int) (TerrainGroup, bool) {
	i := slices.IndexFunc(d.Groups, func(r TerrainGroup) bool { return r.Group == g })
	if i < 0 {
		return TerrainGroup{}, false
	}
	return d.Groups[i], true
}

// readTerrain reads one mod's terrain file and adds its groups to d. A group
// is one mod's: a group another mod already adds is refused naming both.
func readTerrain(r DataReader, d *Data, rel string, src []byte) error {
	groups, err := ParseTerrain(r.Mod, rel, src)
	if err != nil {
		return err
	}
	for _, g := range groups.Groups {
		if prior, ok := d.Terrain.Group(g.Group); ok {
			return Source{Mod: g.Mod, File: g.File, Line: g.Line}.Errorf("terrain group %d is added by mod %q (%s:%d) too; a group is one mod's", g.Group, prior.Mod, prior.File, prior.Line)
		}
		d.Terrain.Groups = append(d.Terrain.Groups, g)
	}
	return nil
}

// ParseTerrain reads a terrain file: [[group]] tables of group, kind, name,
// an optional secondary, water and water_strips, and an optional minimap
// colour "#rrggbb". Each refusal names the file and the line.
func ParseTerrain(id, file string, data []byte) (TerrainData, error) {
	tables, err := parseTOMLWith(data, tomlOptions{arrays: true})
	if err != nil {
		return TerrainData{}, fileError(file, err)
	}
	bad := func(line int, id, format string, args ...any) error {
		return badAt(file, line, id, format, args...)
	}
	if len(tables[0].pairs) != 0 {
		p := tables[0].pairs[0]
		return TerrainData{}, bad(p.line, "ter.outside", "%s is outside a [[group]] table", p.key)
	}
	var out TerrainData
	for _, t := range tables[1:] {
		if t.name != "group" || !t.array {
			return TerrainData{}, bad(t.line, "ter.table", "unknown table %q (this file holds [[group]])", t.name)
		}
		g := TerrainGroup{Mod: id, File: file, Line: t.line}
		have := map[string]bool{}
		for _, p := range t.pairs {
			have[p.key] = true
			text := func() (string, error) {
				if p.val.kind != tomlString {
					return "", bad(p.line, "ter.string", "%s must be a string, not %s", p.key, p.val.kind)
				}
				return p.val.str, nil
			}
			var err error
			switch p.key {
			case "group":
				switch {
				case p.val.kind != tomlInt:
					err = bad(p.line, "ter.groupint", "group must be an integer, not %s", p.val.kind)
				case p.val.num < FirstModTerrainGroup || p.val.num > LastModTerrainGroup:
					err = bad(p.line, "ter.grouprange", "group is %d; a mod adds groups %d to %d (the installs hold 0 to 12)", p.val.num, FirstModTerrainGroup, LastModTerrainGroup)
				default:
					g.Group = int(p.val.num)
				}
			case "kind":
				var s string
				if s, err = text(); err == nil {
					if i := slices.Index(TerrainKinds, s); i >= 0 {
						g.Class = uint8(i + 1)
					} else {
						err = bad(p.line, "ter.kind", "kind is %q; use one of %s", s, strings.Join(TerrainKinds, ", "))
					}
				}
			case "secondary":
				var s string
				if s, err = text(); err == nil {
					if i := slices.Index(TerrainKinds, s); i >= 0 && uint8(i+1) != TerrainWater {
						g.Secondary = uint8(i + 1)
					} else {
						err = bad(p.line, "ter.secondary", "secondary is %q; a group blends over one of %s", s, strings.Join(slices.DeleteFunc(slices.Clone(TerrainKinds), func(k string) bool { return k == "water" }), ", "))
					}
				}
			case "water":
				switch {
				case p.val.kind == tomlString && p.val.str == "water":
					g.Water = TerrainWater
				case p.val.kind == tomlInt && p.val.num >= FirstModTerrainGroup && p.val.num <= LastModTerrainGroup:
					g.Water = int(p.val.num)
				default:
					err = bad(p.line, "ter.water", "water is %s; a water group meets \"water\" or another water group %d to %d", shown(p.val), FirstModTerrainGroup, LastModTerrainGroup)
				}
			case "water_strips":
				if p.val.kind != tomlInt || p.val.num < FirstModTerrainGroup || p.val.num > LastModTerrainGroup {
					err = bad(p.line, "ter.strips", "water_strips is %s; name a group %d to %d of this file", shown(p.val), FirstModTerrainGroup, LastModTerrainGroup)
				} else {
					g.WaterStrips = int(p.val.num)
				}
			case "name":
				if g.Name, err = text(); err == nil && (strings.TrimSpace(g.Name) == "" || len(g.Name) > 32) {
					err = atRow(file, p.line, Refuse("editor.mod.why.namelength", errors.New("name must be 1 to 32 bytes"), "32"))
				}
			case "minimap":
				var s string
				if s, err = text(); err == nil {
					if g.Minimap, err = ParseTerrainColour(s); err != nil {
						err = bad(p.line, "ter.minimap", "minimap is %q; write a colour as \"#rrggbb\"", s)
					}
					g.HasMinimap = true
				}
			default:
				err = bad(p.line, "ter.unknown", "unknown key %q in [[group]]", p.key)
			}
			if err != nil {
				return TerrainData{}, err
			}
		}
		for _, need := range []string{"group", "kind", "name"} {
			if !have[need] {
				return TerrainData{}, bad(t.line, "ter.missing", "[[group]] has no %s", need)
			}
		}
		switch {
		case (g.Water != 0 || g.WaterStrips != 0) && g.Class != TerrainWater:
			return TerrainData{}, bad(t.line, "ter.notwater", "group %d is of kind %s; only a water group meets water", g.Group, TerrainKinds[g.Class-1])
		case (g.Water != 0) != (g.WaterStrips != 0):
			return TerrainData{}, bad(t.line, "ter.joint", "group %d names one of water and water_strips; a joint with water names both", g.Group)
		case g.Water != 0 && g.Secondary == 0:
			return TerrainData{}, bad(t.line, "ter.nosecondary", "group %d meets water but names no secondary; a water group that meets water names the land it meets", g.Group)
		}
		if prior, ok := out.Group(g.Group); ok {
			return TerrainData{}, bad(t.line, "ter.twice", "group %d is already a row at line %d", g.Group, prior.Line)
		}
		out.Groups = append(out.Groups, g)
	}
	if err := out.checkWaterJoints(file); err != nil {
		return TerrainData{}, err
	}
	return out, nil
}

// checkWaterJoints refuses a joint with water whose strips or water is not a
// fitting row of the file: the strips are a water row of their own with no
// secondary and no joint, held by one joint; the water is the install's or a
// water row with a shore; and one joint joins two waters.
func (d TerrainData) checkWaterJoints(file string) error {
	held := map[int]int{}
	for _, g := range d.Groups {
		if g.Water == 0 {
			continue
		}
		bad := func(id, format string, args ...any) error {
			return badAt(file, g.Line, id, "group %d: "+format, append([]any{g.Group}, args...)...)
		}
		s, ok := d.Group(g.WaterStrips)
		switch {
		case !ok || s.Group == g.Group || s.Class != TerrainWater || s.Secondary != 0 || s.Water != 0:
			return bad("ter.stripsrow", "water_strips names group %d; the joint's strips are a water row of this file with no secondary and no water of its own", g.WaterStrips)
		case held[s.Group] != 0:
			return bad("ter.stripsheld", "water_strips names group %d, which holds group %d's joint; a group holds one joint", s.Group, held[s.Group])
		}
		held[s.Group] = g.Group
		if g.Water == TerrainWater {
			continue
		}
		w, ok := d.Group(g.Water)
		switch {
		case !ok || w.Group == g.Group || w.Class != TerrainWater || w.Secondary == 0:
			return bad("ter.watername", "water names group %d; a water group meets the install's water or a water row of this file that names its shore", g.Water)
		case w.Water == g.Group:
			return bad("ter.jointpair", "groups %d and %d each name a joint with the other; one joint joins two waters", g.Group, w.Group)
		}
	}
	return nil
}

// shown is a row value as a refusal quotes it.
func shown(v tomlValue) string {
	switch v.kind {
	case tomlString:
		return quoteText(v.str)
	case tomlInt:
		return strconv.FormatInt(v.num, 10)
	}
	return v.kind.String()
}

// writeTerrain is the terrain file source with its rows made d's groups,
// through the one row writer; the file it writes reads back as d's groups.
func writeTerrain(_ string, source []byte, d Data) ([]byte, error) {
	rows := func(data TerrainData) ([]sourceRow, error) {
		out := make([]sourceRow, len(data.Groups))
		for i, g := range data.Groups {
			kind := ""
			if g.Class >= 1 && int(g.Class) <= len(TerrainKinds) {
				kind = TerrainKinds[g.Class-1]
			}
			qKind, err := writeString(kind)
			if err != nil {
				return nil, refuseIn("editor.mod.wrap.group", fmt.Errorf("group %d: kind: %w", g.Group, err), err, g.Group, "kind")
			}
			qName, err := writeString(g.Name)
			if err != nil {
				return nil, refuseIn("editor.mod.wrap.group", fmt.Errorf("group %d: name: %w", g.Group, err), err, g.Group, "name")
			}
			pairs := []missionPair{{"group", strconv.Itoa(g.Group)}, {"kind", qKind}}
			if g.Secondary >= 1 && int(g.Secondary) <= len(TerrainKinds) {
				qSecondary, err := writeString(TerrainKinds[g.Secondary-1])
				if err != nil {
					return nil, refuseIn("editor.mod.wrap.group", fmt.Errorf("group %d: secondary: %w", g.Group, err), err, g.Group, "secondary")
				}
				pairs = append(pairs, missionPair{"secondary", qSecondary})
			}
			if g.Water != 0 {
				water := strconv.Itoa(g.Water)
				if g.Water == TerrainWater {
					water = `"water"`
				}
				pairs = append(pairs, missionPair{"water", water}, missionPair{"water_strips", strconv.Itoa(g.WaterStrips)})
			}
			pairs = append(pairs, missionPair{"name", qName})
			if g.HasMinimap {
				qMinimap, err := writeString(TerrainColour(g.Minimap))
				if err != nil {
					return nil, refuseIn("editor.mod.wrap.group", fmt.Errorf("group %d: minimap: %w", g.Group, err), err, g.Group, "minimap")
				}
				pairs = append(pairs, missionPair{"minimap", qMinimap})
			}
			out[i] = sourceRow{table: "group", identity: strconv.Itoa(g.Group), pairs: pairs}
		}
		return out, nil
	}
	return writeRowFile(source, d.Terrain, rowFile[TerrainData]{
		parse:    func(data []byte) (TerrainData, error) { return ParseTerrain("", TerrainFile, data) },
		rows:     rows,
		mismatch: TerrainFile + ": the written rows do not read back as the rows given",
	})
}

// TerrainColour is a minimap colour as a terrain row writes it, "#rrggbb".
func TerrainColour(c color.RGBA) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

// ParseTerrainColour reads a minimap colour written "#rrggbb".
func ParseTerrainColour(s string) (color.RGBA, error) {
	if len(s) != 7 || s[0] != '#' {
		return color.RGBA{}, Refuse("editor.mod.why.terr.colour", fmt.Errorf("not #rrggbb"))
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return color.RGBA{}, err
	}
	return color.RGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 0xff}, nil
}
