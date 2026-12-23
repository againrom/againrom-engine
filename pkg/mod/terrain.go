package mod

import (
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
	RowHead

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

// terrainKind is the terrain kind: [[group]] rows named by group.
var terrainKind = rowKind[int, TerrainGroup]{
	table: "group",
	noun:  "terrain group",
	id:    func(g TerrainGroup) int { return g.Group },
	head:  func(g *TerrainGroup) *RowHead { return &g.RowHead },
	rows:  func(d *Data) *[]TerrainGroup { return &d.Terrain.Groups },
	whole: true,
	fields: []kindField[TerrainGroup]{
		named(boundField("group", FirstModTerrainGroup, LastModTerrainGroup, func(g *TerrainGroup) *int { return &g.Group }, "ter.grouprange",
			"group is %d; a mod adds groups %d to %d (the installs hold 0 to 12)")),
		needed(landField("kind", TerrainKinds, func(g *TerrainGroup) *uint8 { return &g.Class }, "ter.kind", "kind is %q; use one of %s")),
		landField("secondary", slices.DeleteFunc(slices.Clone(TerrainKinds), func(k string) bool { return k == "water" }),
			func(g *TerrainGroup) *uint8 { return &g.Secondary }, "ter.secondary", "secondary is %q; a group blends over one of %s"),
		{name: "water",
			read: func(v rowValue, g *TerrainGroup) error {
				switch {
				case v.val.kind == tomlString && v.val.str == "water":
					g.Water = TerrainWater
				case v.val.kind == tomlInt && v.val.num >= FirstModTerrainGroup && v.val.num <= LastModTerrainGroup:
					g.Water = int(v.val.num)
				default:
					return v.bad("ter.water", "water is %s; a water group meets \"water\" or another water group %d to %d", shown(v.val), FirstModTerrainGroup, LastModTerrainGroup)
				}
				return nil
			},
			write: func(g TerrainGroup) (string, error) {
				if g.Water == TerrainWater {
					return writeString("water")
				}
				return strconv.Itoa(g.Water), nil
			}},
		boundField("water_strips", FirstModTerrainGroup, LastModTerrainGroup, func(g *TerrainGroup) *int { return &g.WaterStrips }, "ter.strips",
			"water_strips is %d; name a group %d to %d of this file"),
		needed(judged(textField("name", func(g *TerrainGroup) *string { return &g.Name }), func(v rowValue, g *TerrainGroup) error {
			if strings.TrimSpace(g.Name) == "" || len(g.Name) > 32 {
				return v.bad("namelength", "name must be 1 to %s bytes", "32")
			}
			return nil
		})),
		{name: "minimap",
			read: func(v rowValue, g *TerrainGroup) error {
				s, err := v.text()
				if err != nil {
					return err
				}
				if g.Minimap, err = ParseTerrainColour(s); err != nil {
					return v.bad("ter.minimap", "minimap is %q; write a colour as \"#rrggbb\"", s)
				}
				g.HasMinimap = true
				return nil
			},
			write: func(g TerrainGroup) (string, error) {
				if !g.HasMinimap {
					return "", nil
				}
				return writeString(TerrainColour(g.Minimap))
			}},
	},
	row: func(g *TerrainGroup, _ []TerrainGroup) error {
		switch {
		case (g.Water != 0 || g.WaterStrips != 0) && g.Class != TerrainWater:
			return g.bad("", "ter.notwater", "group %d is of kind %s; only a water group meets water", g.Group, TerrainKinds[g.Class-1])
		case (g.Water != 0) != (g.WaterStrips != 0):
			return g.bad("", "ter.joint", "group %d names one of water and water_strips; a joint with water names both", g.Group)
		case g.Water != 0 && g.Secondary == 0:
			return g.bad("", "ter.nosecondary", "group %d meets water but names no secondary; a water group that meets water names the land it meets", g.Group)
		}
		return nil
	},
	file: func(rows []TerrainGroup) error { return TerrainData{Groups: rows}.checkWaterJoints() },
}

// landField is a key that names one of kinds, held as its class.
func landField(name string, kinds []string, at func(*TerrainGroup) *uint8, id, outside string) kindField[TerrainGroup] {
	return kindField[TerrainGroup]{name: name,
		read: func(v rowValue, g *TerrainGroup) error {
			s, err := v.text()
			if err == nil && !slices.Contains(kinds, s) {
				err = v.bad(id, outside, s, strings.Join(kinds, ", "))
			}
			*at(g) = uint8(slices.Index(TerrainKinds, s) + 1)
			return err
		},
		write: func(g TerrainGroup) (string, error) {
			if c := int(*at(&g)); c >= 1 && c <= len(TerrainKinds) {
				return writeString(TerrainKinds[c-1])
			}
			return "", nil
		}}
}

// readTerrain reads one mod's terrain file and adds its groups to d. A group
// is one mod's: a group another mod already adds is refused naming both.
func readTerrain(r DataReader, d *Data, rel string, src []byte) error {
	held := d.Terrain
	if err := terrainKind.read(r, d, rel, src); err != nil {
		return err
	}
	for _, g := range d.Terrain.Groups[len(held.Groups):] {
		if prior, ok := held.Group(g.Group); ok {
			return g.Errorf("", "terrain group %d is added by mod %q (%s:%d) too; a group is one mod's", g.Group, prior.Mod, prior.File, prior.Line)
		}
	}
	return nil
}

// ParseTerrain reads the terrain file of the mod id.
func ParseTerrain(id, file string, data []byte) (TerrainData, error) {
	groups, err := terrainKind.parse(id, file, data)
	return TerrainData{Groups: groups}, err
}

// checkWaterJoints refuses a joint with water whose strips or water is not a
// fitting row of the file: the strips are a water row of their own with no
// secondary and no joint, held by one joint; the water is the install's or a
// water row with a shore; and one joint joins two waters.
func (d TerrainData) checkWaterJoints() error {
	held := map[int]int{}
	for _, g := range d.Groups {
		if g.Water == 0 {
			continue
		}
		bad := func(id, format string, args ...any) error {
			return g.bad("", id, "group %d: "+format, append([]any{g.Group}, args...)...)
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
