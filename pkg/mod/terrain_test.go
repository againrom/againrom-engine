package mod

import (
	"image/color"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// The fixture's two rows read as groups 13 and 31 with their kinds; each bad
// row is refused at its line.
func TestTerrainRowsReadAndRefuse(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "modrt", "testdata", "mods", "snow-field", filepath.FromSlash(TerrainFile)))
	if err != nil {
		t.Fatal(err)
	}
	d, err := ParseTerrain("snow-field", TerrainFile, src)
	if err != nil {
		t.Fatal(err)
	}
	snow, ok := d.Group(13)
	ice, ok2 := d.Group(31)
	if !ok || !ok2 || snow.Class != 2 || snow.Name != "Snow" || !snow.HasMinimap || snow.Minimap.R != 0xe8 || ice.Class != 8 || ice.HasMinimap || snow.Secondary != 0 || ice.Secondary != 0 {
		t.Fatalf("rows %+v", d.Groups)
	}
	blendSrc, err := os.ReadFile(filepath.Join("..", "modrt", "testdata", "mods", "snow-blend", filepath.FromSlash(TerrainFile)))
	if err != nil {
		t.Fatal(err)
	}
	blend, err := ParseTerrain("snow-blend", TerrainFile, blendSrc)
	swamp, _ := blend.Group(25)
	edge, _ := blend.Group(26)
	if drift, ok := blend.Group(24); err != nil || !ok || drift.Class != 2 || drift.Secondary != 1 || drift.Water != 0 ||
		swamp.Class != TerrainWater || swamp.Secondary != 1 || swamp.Water != TerrainWater || swamp.WaterStrips != 26 ||
		edge.Class != TerrainWater || edge.Secondary != 0 || edge.Water != 0 {
		t.Fatalf("snow-blend rows %+v: %v", blend.Groups, err)
	}
	k, _ := ScriptDataKind(TerrainFile)
	if out, err := k.Write(TerrainFile, nil, Data{Terrain: blend}); err != nil || !strings.Contains(string(out), "secondary = \"land\"") ||
		!strings.Contains(string(out), "water = \"water\"") || !strings.Contains(string(out), "water_strips = 26") {
		t.Fatalf("written blend row:\n%s\n%v", out, err)
	} else if back, err := ParseTerrain("m", TerrainFile, out); err != nil || back.Groups[0].Secondary != 1 || !reflect.DeepEqual(back.Groups[1], TerrainGroup{RowHead: back.Groups[1].RowHead, Group: 25, Class: TerrainWater, Secondary: 1, Water: TerrainWater, WaterStrips: 26, Name: "Swamp", Minimap: swamp.Minimap, HasMinimap: true}) {
		t.Fatalf("blend row read back %+v: %v", back.Groups, err)
	}
	// A water group meets another water group of the file through a third.
	bog := "[[group]]\ngroup = 13\nkind = \"water\"\nsecondary = \"land\"\nname = \"a\"\n" +
		"[[group]]\ngroup = 14\nkind = \"water\"\nsecondary = \"sand\"\nwater = 13\nwater_strips = 15\nname = \"b\"\n" +
		"[[group]]\ngroup = 15\nkind = \"water\"\nname = \"c\"\n"
	if d, err := ParseTerrain("m", TerrainFile, []byte(bog)); err != nil || d.Groups[1].Water != 13 || d.Groups[1].WaterStrips != 15 {
		t.Fatalf("water meeting water group 13: %+v: %v", d.Groups, err)
	}
	water := func(g14 string) string {
		return "[[group]]\ngroup = 13\nkind = \"water\"\nsecondary = \"land\"\nname = \"a\"\n[[group]]\ngroup = 14\n" + g14 + "name = \"b\"\n" +
			"[[group]]\ngroup = 15\nkind = \"water\"\nname = \"c\"\n"
	}
	for _, c := range []struct{ src, want string }{
		{"[[group]]\ngroup = 12\nkind = \"grass\"\nname = \"x\"\n", "terrain.toml:2: group is 12"},
		{"[[group]]\ngroup = 32\nkind = \"grass\"\nname = \"x\"\n", "group is 32"},
		{"[[group]]\ngroup = 13\nkind = \"lava\"\nname = \"x\"\n", "terrain.toml:3: kind is \"lava\""},
		{"[[group]]\ngroup = 13\nname = \"x\"\n", "has no kind"},
		{"[[group]]\ngroup = 13\nkind = \"sand\"\nname = \"x\"\nminimap = \"red\"\n", "#rrggbb"},
		{"[[group]]\ngroup = 13\nkind = \"sand\"\nname = \"x\"\n[[group]]\ngroup = 13\nkind = \"sand\"\nname = \"y\"\n", "terrain group 13 stands twice in this file, first at line 1"},
		{"[[group]]\ngroup = 13\nkind = \"sand\"\nsecondary = \"lava\"\nname = \"x\"\n", "terrain.toml:4: secondary is \"lava\""},
		{"[[group]]\ngroup = 13\nkind = \"sand\"\nsecondary = \"water\"\nname = \"x\"\n", "secondary is \"water\""},
		{"[[group]]\ngroup = 13\nkind = \"water\"\nsecondary = \"water\"\nname = \"x\"\n", "terrain.toml:4: secondary is \"water\""},
		{water("kind = \"sand\"\nsecondary = \"land\"\nwater = \"water\"\nwater_strips = 15\n"), "terrain.toml:6: group 14 is of kind sand; only a water group meets water"},
		{water("kind = \"water\"\nsecondary = \"land\"\nwater = \"water\"\n"), "names one of water and water_strips"},
		{water("kind = \"water\"\nwater = \"water\"\nwater_strips = 15\n"), "group 14 meets water but names no secondary"},
		{water("kind = \"water\"\nsecondary = \"land\"\nwater = \"lava\"\nwater_strips = 15\n"), "terrain.toml:10: water is \"lava\""},
		{water("kind = \"water\"\nsecondary = \"land\"\nwater = 12\nwater_strips = 15\n"), "water is 12"},
		{water("kind = \"water\"\nsecondary = \"land\"\nwater = \"water\"\nwater_strips = 16\n"), "group 14: water_strips names group 16"},
		{water("kind = \"water\"\nsecondary = \"land\"\nwater = \"water\"\nwater_strips = 13\n"), "water_strips names group 13"},
		{water("kind = \"water\"\nsecondary = \"land\"\nwater = 15\nwater_strips = 15\n"), "group 14: water names group 15"},
		{water("kind = \"water\"\nsecondary = \"land\"\nwater = 16\nwater_strips = 15\n"), "group 14: water names group 16"},
		{"[[group]]\ngroup = 13\nkind = \"water\"\nsecondary = \"land\"\nwater = 14\nwater_strips = 15\nname = \"a\"\n" +
			"[[group]]\ngroup = 14\nkind = \"water\"\nsecondary = \"land\"\nwater = 13\nwater_strips = 16\nname = \"b\"\n" +
			"[[group]]\ngroup = 15\nkind = \"water\"\nname = \"c\"\n[[group]]\ngroup = 16\nkind = \"water\"\nname = \"d\"\n", "each name a joint with the other"},
		{"[[group]]\ngroup = 13\nkind = \"water\"\nsecondary = \"land\"\nwater = \"water\"\nwater_strips = 15\nname = \"a\"\n" +
			"[[group]]\ngroup = 14\nkind = \"water\"\nsecondary = \"land\"\nwater = \"water\"\nwater_strips = 15\nname = \"b\"\n" +
			"[[group]]\ngroup = 15\nkind = \"water\"\nname = \"c\"\n", "holds group 13's joint"},
	} {
		if _, err := ParseTerrain("m", TerrainFile, []byte(c.src)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: %v, want %q", c.src, err, c.want)
		}
	}
	var all Data
	r := DataReader{Mod: "a"}
	if err := readTerrain(r, &all, TerrainFile, src); err != nil {
		t.Fatal(err)
	}
	if err := readTerrain(DataReader{Mod: "b"}, &all, TerrainFile, []byte("[[group]]\ngroup = 31\nkind = \"sand\"\nname = \"x\"\n")); err == nil || !strings.Contains(err.Error(), "one mod's") {
		t.Fatalf("two mods on group 31: %v", err)
	}
}

// The terrain kind's writer in the kind table writes rows that read back
// equal; a changed row is rewritten in place, a removed one leaves, a new one
// is appended, and every byte outside them stays: comments, spacing, order.
func TestTerrainWriterKeepsTheSource(t *testing.T) {
	k, ok := ScriptDataKind(TerrainFile)
	if !ok {
		t.Fatal("no kind reads the terrain file")
	}
	src := []byte("# snow and ice\n\n[[group]]\ngroup   = 13 # first\nkind    = \"grass\"\nname    = \"Snow\"\nminimap = \"#E8F0F8\"\n\n# the cold one\n[[group]]\ngroup = 31\nkind = \"mountain\"\nname = \"Ice\"\n\n[[group]]\ngroup = 20\nkind = \"sand\"\nname = \"Dune\"\n")
	d, err := ParseTerrain("m", TerrainFile, src)
	if err != nil {
		t.Fatal(err)
	}
	same, err := k.Write(TerrainFile, src, Data{Terrain: d})
	if err != nil || string(same) != string(src) {
		t.Fatalf("an unchanged write: %v\n%s", err, same)
	}
	groups := d.Groups
	groups[1].Name, groups[1].HasMinimap, groups[1].Minimap = "Глетчер", true, color.RGBA{R: 0x10, G: 0x20, B: 0x30, A: 0xff}
	groups = append(groups[:2], TerrainGroup{Group: 14, Class: 9, Name: "Lake \"blue\""})
	out, err := k.Write(TerrainFile, src, Data{Terrain: TerrainData{Groups: groups}})
	if err != nil {
		t.Fatal(err)
	}
	want := "# snow and ice\n\n[[group]]\ngroup   = 13 # first\nkind    = \"grass\"\nname    = \"Snow\"\nminimap = \"#E8F0F8\"\n\n# the cold one\n[[group]]\ngroup = 31\nkind = \"mountain\"\nname = \"Глетчер\"\n\nminimap = \"#102030\"\n[[group]]\ngroup = 14\nkind = \"water\"\nname = \"Lake \\\"blue\\\"\"\n"
	if string(out) != want {
		t.Fatalf("written\n%s\nwant\n%s", out, want)
	}
	back, err := ParseTerrain("m", TerrainFile, out)
	if err != nil || len(back.Groups) != 3 || back.Groups[1].Name != "Глетчер" || back.Groups[2].Name != "Lake \"blue\"" || back.Groups[2].Class != 9 {
		t.Fatalf("read back %+v: %v", back.Groups, err)
	}
	fresh, err := k.Write(TerrainFile, nil, Data{Terrain: TerrainData{Groups: groups[2:]}})
	if err != nil || string(fresh) != "[[group]]\ngroup = 14\nkind = \"water\"\nname = \"Lake \\\"blue\\\"\"\n" {
		t.Fatalf("a new file: %v\n%s", err, fresh)
	}
	if _, err := (DataKind{Name: "x"}).Write("x", nil, Data{}); err == nil {
		t.Fatal("a kind with no writer wrote")
	}
}
