package game

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/data"
	"againrom/pkg/formats/reg"
	"againrom/pkg/formats/textinput"
	"againrom/pkg/mod"
	"againrom/pkg/render/terrain"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
	"againrom/pkg/vfs"
)

// passageFS places the town at (2,3), 10 at (2,13) and 20 at (32,23).
func passageFS(t *testing.T) *vfs.FS {
	t.Helper()
	dir := t.TempDir()
	write := func(name string, files []synth.File) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, synth.Archive(files), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	mask := image.NewPaletted(image.Rect(0, 0, 640, 480), worldMapPalette)
	for x := 2; x <= 32; x++ {
		mask.SetColorIndex(x, 23, 1)
	}
	for y := 3; y <= 23; y++ {
		mask.SetColorIndex(2, y, 1)
	}
	for _, p := range []image.Point{{2, 3}, {32, 23}, {2, 13}} {
		mask.SetColorIndex(p.X, p.Y, 2)
	}
	object := func(name string, x, y int32) synth.RegNode {
		return synth.RegNode{Name: name, Kind: kindDir, Children: []synth.RegNode{
			{Name: "MapPoint", Kind: kindIntArray, Ints: []int32{x, y}},
			{Name: "MapRect", Kind: kindIntArray, Ints: []int32{x - 1, y - 1, 3, 3}}}}
	}
	registry := synth.Reg(kindRoot, []synth.RegNode{
		{Name: "General", Kind: kindDir, Children: []synth.RegNode{{Name: "ObjectCount", Kind: kindInt, Int: 3}}},
		object("MapObject1", 2, 3), object("MapObject2", 32, 23), object("MapObject3", 2, 13),
		{Name: "MissionObjects", Kind: kindDir, Children: []synth.RegNode{
			{Name: "Mission10", Kind: kindInt, Int: 3},
			{Name: "Mission20", Kind: kindInt, Int: 2},
			{Name: "Mission30", Kind: kindInt, Int: 2}}},
	})
	scenario := []synth.File{{Path: "globalmap.reg", Data: registry}, {Path: "npc.reg", Data: synth.NPCReg(nil)}}
	for _, n := range []int{10, 20, 30} {
		scenario = append(scenario, synth.File{Path: strconv.Itoa(n) + ".alm", Data: synth.ALM(synth.ALMOptions{Width: 24, Height: 24})})
	}
	main := write(MainArchive, []synth.File{{Path: "graphics/global.map/gmap.bmp", Data: synth.BMP24(image.NewRGBA(image.Rect(0, 0, 640, 480)))}})
	graphics := write(GraphicsArchive, []synth.File{{Path: "global.map/pathmap.bmp", Data: synth.BMP8(mask)}})
	fsys, err := vfs.Open([]string{main, graphics, write(ScenarioArchive, scenario)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return fsys
}

// passageRows are 11 and 12 between 10 and 20, each with its own lines.
func passageRows(eleven, twelve string) string {
	return `[[mission]]
kind = "campaign"
key = "first"
number = 10
AutoGetMission = 11
[[mission]]
kind = "campaign"
key = "east"
number = 11
map = "maps/east.alm"
AutoGetMission = 12
` + eleven + `[[mission]]
kind = "campaign"
key = "west"
number = 12
map = "maps/west.alm"
AutoGetMission = 20
` + twelve
}

// passageFront plays passageFS with the rows src; empty is no mod. Rows 11
// and 12 carry title and briefing files; the text keys name west.*.
func passageFront(t *testing.T, src string) *FrontEnd {
	t.Helper()
	f := winRouteFirstFront(t, mod.MissionData{})
	f.Archives.Containers = passageFS(t)
	f.Tiles = &terrain.Tileset{}
	npcReg, err := reg.Parse(synth.Reg(0x11, []synth.RegNode{
		{Name: "npc22", Kind: 0x01, Children: []synth.RegNode{
			{Name: "Flags", Kind: 0x00, Str: "Hero,Mage,!MySex,Start"}, {Name: "DataBinID", Kind: 0x02, Int: 26}}},
		{Name: "npc23", Kind: 0x01, Children: []synth.RegNode{
			{Name: "Flags", Kind: 0x00, Str: "Hero,Mage,!MySex,Start"}, {Name: "DataBinID", Kind: 0x02, Int: 26}}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	npcs := data.LoadNPCCatalog(npcReg)
	f.Table.NPC, f.Table.NPCCatalog = npcs.Defs, npcs
	f.Table.Mods.Catalog = mod.InstallCharacters([]int32{22, 23})
	if src == "" {
		return f
	}
	f.Table.Mods.Set = mod.Set{Base: "rom1-en", Mods: []mod.SetEntry{{ID: "flow", Version: "1", Digest: "synthetic"}}}
	words := map[string]string{"west.title": "WEST ROW", "west.brief": "The west row's briefing.", "west.ru": "Прямая дорога", "west.rub": "Ёлка у ворот: «ключ» —\nпод камнем"}
	look := func(k string) (string, bool) { v, ok := words[k]; return v, ok }
	d, err := mod.ParseMissions("flow", mod.MissionsFile, []byte(src), look, "en")
	if err != nil {
		t.Fatal(err)
	}
	files := map[int][2]string{11: {"EAST ROAD", "The east road waits."}, 12: {"WEST FILE", "The west file's briefing."}}
	for i := range d.Missions {
		if d.Missions[i].Map != "" {
			d.Missions[i].MapBytes = synth.ALM(synth.ALMOptions{Width: 24, Height: 24, Name: d.Missions[i].Key})
		}
		if w, ok := files[d.Missions[i].Number]; ok {
			d.Missions[i].TextFiles = map[string][]byte{"title.txt": []byte(w[0]), "briefmap.txt": []byte(w[1])}
		}
	}
	if _, err := f.SetModMissions(d); err != nil {
		t.Fatal(err)
	}
	return f
}

// winPassage wins the live mission n and acknowledges the win.
func winPassage(t *testing.T, f *FrontEnd, n int) ui.NoticeDest {
	t.Helper()
	if f.liveMission != n {
		t.Fatalf("plays %d, want %d", f.liveMission, n)
	}
	f.live.mission.outcome = sim.OutcomeWon
	dest, line, open := continueMission(frontTransitions{f}, n, f.live.mission.state, listAdvance)()
	t.Logf("win %d: %v %q", n, dest, line)
	if dest == ui.NoticeToMission && open != nil {
		if _, _, _, _, _, _, _, _, _, _, err := open(); err != nil {
			t.Fatalf("the win of %d opens its successor: %v", n, err)
		}
	}
	return dest
}

// atOnce asserts that the win opened mission n with no world map between,
// as the installed mission 20 opens when no road leads to it.
func atOnce(t *testing.T, f *FrontEnd, dest ui.NoticeDest, n int) {
	t.Helper()
	if dest != ui.NoticeToMission || f.liveMission != n {
		t.Fatalf("the win went to %v playing %d, want mission %d at once", dest, f.liveMission, n)
	}
}

// passageScreen is the town screen a passage stands on.
func passageScreen(t *testing.T, f *FrontEnd, dest ui.NoticeDest) *townScreen {
	t.Helper()
	if dest != ui.NoticeToTown {
		t.Fatalf("the win went to %v, want the town screen's world map", dest)
	}
	s := f.TownScreen().(*townScreen)
	if !s.AtWorldMap() {
		t.Fatal("the town screen is not at the world map")
	}
	return s
}

// briefOf asserts mission n's text alone and continues into n.
func briefOf(t *testing.T, s *townScreen, n int) {
	t.Helper()
	v := s.WorldMapView()
	if len(v.Missions) != 1 || v.Missions[0].Number != n || len(v.Route) != 0 {
		t.Fatalf("brief of %d: missions %+v route %v", n, v.Missions, v.Route)
	}
	if v.HideScrolls || !v.ScrollHovered || v.Hovered != 0 || v.Missions[0].Problem != "" {
		t.Fatalf("brief of %d: the scroll is not open with its text: %+v", n, v)
	}
	if !v.NoTownCard || !v.HideParty {
		t.Fatalf("brief of %d: the text page kept the town card or shield", n)
	}
	act := s.WorldMapChoose()
	if act.Open == nil {
		t.Fatalf("Enter did not open mission %d: %+v", n, act)
	}
	if _, _, _, _, _, _, _, _, _, _, err := act.Open(); err != nil {
		t.Fatalf("open %d: %v", n, err)
	}
}

// mainRoad is the main party's road as the fixture draws it, with no Ball
// picture: the colour the world map drew before roads had colours.
var mainRoad = color.RGBA{R: 245, G: 214, B: 76, A: 255}

// paletteColor is the road palette's colour name.
func paletteColor(t *testing.T, name string) color.RGBA {
	t.Helper()
	c, ok := mod.RouteColorNamed(name)
	if !ok {
		t.Fatalf("no palette colour %q", name)
	}
	return c
}

// crossOf asserts the destination Cross alone at at, drawn in want: no
// route, the party where it stood; it walks the animation and answers.
func crossOf(t *testing.T, s *townScreen, at image.Point, n int, want color.RGBA) {
	t.Helper()
	v := s.WorldMapView()
	if len(v.Route) != 0 || !v.CrossOnly || !v.HideParty || !v.NoTownCard || v.Selected != 0 || len(v.Missions) != 1 || v.Missions[0].Number != n || v.Missions[0].Anchor != at {
		t.Fatalf("cross of %d: route %v crossOnly %t selected %d missions %+v, want the Cross at %v", n, v.Route, v.CrossOnly, v.Selected, v.Missions, at)
	}
	// The Cross's fallback dot is read on its rim, outside the task flag's
	// smaller dot at the same point, with the town scrolls folded away.
	under := v
	under.HideScrolls = true
	if got := ui.ComposeWorldMap(under).RGBAAt(at.X+4, at.Y); got != want {
		t.Fatalf("cross of %d drawn in %v, want %v", n, got, want)
	}
	stood := v.Position
	for i := 0; i < 4000; i++ {
		if w := s.WorldMapView(); w.Position != stood || len(w.Route) != 0 {
			t.Fatalf("cross of %d: party moved to %v or a route %v appeared", n, w.Position, w.Route)
		}
		if act := s.WorldMapTick(); act.Open != nil {
			if _, _, _, _, _, _, _, _, _, _, err := act.Open(); err != nil {
				t.Fatalf("open %d: %v", n, err)
			}
			return
		}
	}
	t.Fatalf("the Cross at %d never arrived", n)
}

// roadOf asserts the road from from to to drawn in want, walks it and
// answers it. The colour is read at the road's first stamp, with the party's
// flag that stands on it moved off the map.
func roadOf(t *testing.T, s *townScreen, from, to image.Point, n int, want color.RGBA) []image.Point {
	t.Helper()
	v := s.WorldMapView()
	if !v.NoTownCard || v.Selected != 0 || len(v.Missions) != 1 || v.Missions[0].Number != n {
		t.Fatalf("road to %d selected %d, no town %t, missions %+v", n, v.Selected, v.NoTownCard, v.Missions)
	}
	if len(v.Route) < 2 || v.Route[0] != from || v.Route[len(v.Route)-1] != to {
		t.Fatalf("road to %d = %v, want %v to %v", n, v.Route, from, to)
	}
	route := v.Route
	full := v
	full.RouteShown, full.Position, full.HideScrolls = len(v.Route), image.Pt(-99, -99), true
	if got := ui.ComposeWorldMap(full).RGBAAt(from.X, from.Y); got != want {
		t.Fatalf("road to %d drawn in %v, want %v", n, got, want)
	}
	for i := 0; i < 4000; i++ {
		if act := s.WorldMapTick(); act.Open != nil {
			if _, _, _, _, _, _, _, _, _, _, err := act.Open(); err != nil {
				t.Fatalf("open %d: %v", n, err)
			}
			return route
		}
	}
	t.Fatalf("the road to %d never arrived", n)
	return nil
}

// The owner's chain 10, 11, 12, 20. The installed campaign walks 10 to 20
// as the base did. With 11 and 12 between, a mission without a road opens
// at once unless its row's passage says otherwise, a link walks from the previous link's point, and the main party
// walks to 20 from 10, the last mission with a point it won, also when it
// played 11 or 12 itself and when the game is loaded inside 12.
func TestPassageWalksEachPartyFromItsLastPoint(t *testing.T) {
	ten, twenty := image.Pt(2, 13), image.Pt(32, 23)
	base := passageFront(t, "")
	openMissionFlow(t, base, 10)
	road := roadOf(t, passageScreen(t, base, winPassage(t, base, 10)), ten, twenty, 20, mainRoad)
	if want := worldMapRoute(base.worldMapAssets().mode(0).graph, ten, twenty, worldMapFallbackStep); !reflect.DeepEqual(road, want) {
		t.Fatalf("installed road %v, want %v", road, want)
	}
	at11, at12 := "map-point = { point = [12, 23], rect = [10, 21, 5, 5] }\n", "map-point = { point = [22, 23], rect = [20, 21, 5, 5] }\n"
	npc22, npc23 := "party = \"npc22\"\n", "party = \"npc23\"\n"
	asMap, asBrief := "passage = \"map\"\n", "passage = \"brief\"\n"
	// Each companion's party walks in its own palette colour by its key; a
	// row's route_color overrides it for the walk to that mission. A row the
	// automatic link reaches with no road and no passage opens at once, as
	// the installed 20 does.
	violet, magenta, orange := paletteColor(t, "violet"), paletteColor(t, "magenta"), paletteColor(t, "orange")
	for _, c := range []struct {
		name, eleven, twelve string
		walk12, load         bool
		companion            [2]int
		start11              string
		road12               color.RGBA
	}{
		{"11 a companion's with a point and none to leave from", npc22 + at11, npc23, false, false, [2]int{22, 23}, "cross", color.RGBA{}},
		{"11 the same with passage map", npc22 + at11 + asMap, npc23, false, false, [2]int{22, 23}, "cross", color.RGBA{}},
		{"links without points", npc22, npc23, false, false, [2]int{22, 23}, "", color.RGBA{}},
		{"11 without a point with passage brief", npc22 + asBrief, npc23, false, false, [2]int{22, 23}, "brief", color.RGBA{}},
		{"links with points, loaded inside 12", npc22 + at11 + asMap, npc23 + at12, true, true, [2]int{22, 23}, "cross", magenta},
		{"links with points, 12's row names its road's colour", npc22 + at11, npc23 + at12 + "route_color = \"orange\"\n", true, false, [2]int{22, 23}, "cross", orange},
		{"12 the main party's without a point", npc22, "", false, false, [2]int{22, 0}, "", color.RGBA{}},
		{"11 and 12 the main party's without points", "", "", false, false, [2]int{0, 0}, "", color.RGBA{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			rows := passageRows(c.eleven, c.twelve)
			f := passageFront(t, rows)
			openMissionFlow(t, f, 10)
			plays := func() {
				t.Helper()
				for i, npc := range c.companion {
					if npc != 0 && f.liveMission == 11+i && (len(f.liveParty) != 1 || f.liveParty[0].CompanionNPC != npc) {
						t.Fatalf("mission %d plays %s, want npc%d", 11+i, winRouteParty(f.liveParty), npc)
					}
				}
			}
			switch dest := winPassage(t, f, 10); c.start11 {
			case "cross":
				crossOf(t, passageScreen(t, f, dest), image.Pt(12, 23), 11, violet)
			case "brief":
				briefOf(t, passageScreen(t, f, dest), 11)
			default:
				atOnce(t, f, dest, 11)
			}
			plays()
			if dest := winPassage(t, f, 11); c.walk12 {
				crossOf(t, passageScreen(t, f, dest), image.Pt(22, 23), 12, c.road12)
			} else {
				atOnce(t, f, dest, 12)
			}
			if f.liveMission != 12 {
				t.Fatalf("12's passage opened %d", f.liveMission)
			}
			plays()
			if c.load {
				g := passageFront(t, rows)
				open, town, err := g.RestoreOriginal(guestMissionSave(t, f))
				if err != nil || town {
					t.Fatalf("LOAD inside 12: %t %v", town, err)
				}
				if _, _, _, _, _, _, _, _, _, _, err = open(); err != nil {
					t.Fatal(err)
				}
				f = g
			}
			got := roadOf(t, passageScreen(t, f, winPassage(t, f, 12)), ten, twenty, 20, mainRoad)
			if !reflect.DeepEqual(got, road) {
				t.Fatalf("road 12 to 20 %v, want the road 10 to 20 %v", got, road)
			}
			if f.liveMission != 20 {
				t.Fatalf("arrival opened %d, want 20", f.liveMission)
			}
		})
	}
}

// The text screen shows a row's own title and briefing, else its texts
// folder's files, else the default.
func TestPassageBriefShowsTheRowsTextFirst(t *testing.T) {
	f := passageFront(t, passageRows("party = \"npc22\"\npassage = \"brief\"\n", "party = \"npc23\"\ntitle = \"west.title\"\nbriefing = \"west.brief\"\npassage = \"brief\"\n"))
	text := func(s *townScreen, n int, title, brief string) {
		t.Helper()
		v := s.WorldMapView()
		if len(v.Missions) != 1 || v.Missions[0].Number != n || v.Missions[0].Title != title || !strings.Contains(v.Missions[0].Briefing, brief) {
			t.Fatalf("the text of %d is %+v, want %q %q", n, v.Missions, title, brief)
		}
	}
	openMissionFlow(t, f, 10)
	s := passageScreen(t, f, winPassage(t, f, 10))
	text(s, 11, "EAST ROAD", "The east road waits.")
	briefOf(t, s, 11)
	s = passageScreen(t, f, winPassage(t, f, 11))
	text(s, 12, "WEST ROW", "The west row's briefing.")
	m := worldMapEntryBuilder{assets: s.art.worldMap(), in: s.in}.record(worldMapEntry{place: partyPlace{id: 20}, text: "mission-files", point: "registry"})
	if m.Title != "Mission 20" || m.Briefing != "Briefing unavailable" {
		t.Fatalf("mission 20 without a row or files reads %q %q, want the default", m.Title, m.Briefing)
	}
}

// A brief passage is a black screen with the row's title and text near its
// centre, no map, and a press anywhere opens the mission.
func TestPassageBriefIsABlackTextScreen(t *testing.T) {
	f := passageFront(t, passageRows("party = \"npc22\"\npassage = \"brief\"\n", ""))
	openMissionFlow(t, f, 10)
	s := passageScreen(t, f, winPassage(t, f, 10))
	v := s.WorldMapView()
	pic := ui.ComposeWorldMap(v)
	if !v.Brief || pic.RGBAAt(5, 5) != (color.RGBA{A: 255}) || pic.RGBAAt(320, 20) != (color.RGBA{A: 255}) {
		t.Fatalf("the text screen is brief %t with corner %v", v.Brief, pic.RGBAAt(5, 5))
	}
	if act := s.WorldMapClick(image.Pt(5, 5)); act.Open == nil {
		t.Fatalf("a press on the text screen did not open the mission: %+v", act)
	}
}

// A row's own Russian title and briefing reach the world map in the install's
// byte alphabet, so the font draws the same letters the author wrote, each
// line of the briefing a line of its own; so are the lines of a dialogue's
// page and of its replies.
func TestWorldMapCaptionOfARowReadsBackAsItsRussianText(t *testing.T) {
	f := passageFront(t, passageRows("", "party = \"npc23\"\ntitle = \"west.ru\"\nbriefing = \"west.rub\"\npassage = \"brief\"\n"))
	m := worldMapEntryBuilder{assets: f.worldMapAssets(), in: &f.InstallResources}.record(worldMapEntry{place: partyPlace{id: 12}, text: "mission-files", point: "registry"})
	read := func(s string) string {
		var out []rune
		for _, b := range []byte(s) {
			r, ok := textinput.DecodeByte(b, f.InstallResources.textSelector())
			if !ok {
				t.Fatalf("byte %#x of %q is no letter", b, s)
			}
			out = append(out, r)
		}
		return string(out)
	}
	if got := read(m.Title); got != "Прямая дорога" {
		t.Fatalf("title reads %q", got)
	}
	lines := strings.Split(m.Briefing, "\r\n")
	if len(lines) != 2 || read(lines[0]) != "Елка у ворот: \"ключ\" -" || read(lines[1]) != "под камнем" {
		t.Fatalf("briefing reads %q", m.Briefing)
	}
	mw, v := interactiveMissionFile(t, "[[node]]\nid = 1\nen = \"Find him.\\nHe lives.\"\n\n[[reply]]\nen = \"Yes.\\nNow.\"\n\n[[reply]]\nen = \"No.\"\n")
	if text, _, _ := v.NoticeState(); text != "Find him.\r\nHe lives." {
		t.Fatalf("the dialogue's page reads %q", text)
	}
	if rows := mw.mission.dialogue.rows; len(rows) != 2 || rows[0].text != "Yes.\r\nNow." || rows[1].text != "No." {
		t.Fatalf("the replies read %+v", rows)
	}
}

// A companion party walks from the places its members hold: a won mission
// with a point sets its member's place, and without one it gets the
// destination cross alone.
func TestPassageCompanionWalksFromItsLastWonPointAcrossATown(t *testing.T) {
	missions := mod.MissionData{Missions: []mod.Mission{
		{Number: 12, Party: []mod.GuestMember{{Character: "npc23"}}},
		{Number: 30},
		{Number: 33, Party: []mod.GuestMember{{Character: "npc23"}}},
	}}
	point := func(p partyPlace) bool {
		return p.kind == placeMission && (p.id == 12 || p.id == 30 || p.id == 33)
	}
	for _, c := range []struct {
		name             string
		won12            bool
		origins          []partyPlace
		walks, crossOnly bool
	}{
		{"12 won with a point", true, []partyPlace{{placeMission, 12}}, true, false},
		{"no won point anywhere", false, nil, false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			var locations characterLocations
			if c.won12 {
				locations.set("npc:23", partyPlace{placeMission, 12})
			}
			won := func(n int) bool { return n == 30 || c.won12 && n == 12 }
			p := passageOf(missions, Campaign{}, won, 30, 33, point, locations)
			if !reflect.DeepEqual(p.origins, c.origins) || p.kind != passageMap || p.crossOnly != c.crossOnly {
				t.Fatalf("passage 30 to 33: origins %v kind %d crossOnly %t, want origins %v map crossOnly %t", p.origins, p.kind, p.crossOnly, c.origins, c.crossOnly)
			}
			walks := len(p.origins) > 0 && point(p.origins[0]) && point(partyPlace{placeMission, 33})
			if c.walks != walks {
				t.Fatalf("road of 30 to 33: %t", walks)
			}
		})
	}
}
