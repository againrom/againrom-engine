package game

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/base"
	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/formats/sav"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
	"againrom/pkg/vfs"
)

// secondMissionStore is a mission file's state store with the keys the EN
// mission files hold (R2-SESSION-244): in battle, View 8/29, Selection [1],
// the given speed, open book and pressed slot.
func secondMissionStore(speed, bookOpen, pressed int32) []byte {
	return synth.Reg(0x11, secondMissionStoreNodes(speed, bookOpen, pressed))
}

// secondMissionWholeStore is secondMissionStore with the Character, Fog and
// Projectiles directories each EN mission file holds, nine in all: the
// store the complete document decode admits. Each of shots is a Prj
// directory with its sixteen keys (R2-SESSION-244), and FreeIndex follows
// the last.
func secondMissionWholeStore(speed, bookOpen, pressed int32, shots ...sim.SavedProjectile) []byte {
	leaf := func(name string, v int32) synth.RegNode { return synth.RegNode{Name: name, Kind: 0x02, Int: v} }
	ids, free := []int32{}, int32(0)
	var dirs []synth.RegNode
	for _, p := range shots {
		ids, free = append(ids, int32(p.ID)), int32(p.ID)+1
		var keys []synth.RegNode
		for i, v := range [...]int32{p.X, p.Y, p.Z, p.Picture, p.Dir, p.Phase, p.LastAction, p.Action, p.ActionDir, p.ActionTarget, p.ActionX, p.ActionY, p.ActionZ, p.ActionPhase, p.ActionSegments, p.ActionSpell} {
			keys = append(keys, leaf(projectileFieldNames[i], v))
		}
		dirs = append(dirs, synth.RegNode{Name: "Prj" + strconv.Itoa(int(p.ID)), Kind: 0x01, Children: keys})
	}
	nodes := append(secondMissionStoreNodes(speed, bookOpen, pressed),
		synth.RegNode{Name: "Character", Kind: 0x01, Children: []synth.RegNode{{Name: "Name", Kind: 0x00, Str: "Hero"}}},
		synth.RegNode{Name: "Fog", Kind: 0x01, Children: []synth.RegNode{
			{Name: "Data", Kind: 0x06, Ints: []int32{1600}}, {Name: "FirstState", Kind: 0x02}}},
		synth.RegNode{Name: "Projectiles", Kind: 0x01, Children: []synth.RegNode{
			leaf("FreeIndex", free), {Name: "IDs", Kind: 0x06, Ints: ids}}})
	nodes = append(nodes, dirs...)
	slices.SortFunc(nodes, func(a, b synth.RegNode) int { return strings.Compare(a.Name, b.Name) })
	return synth.Reg(0x11, nodes)
}

func secondMissionStoreNodes(speed, bookOpen, pressed int32) []synth.RegNode {
	leaf := func(name string, v int32) synth.RegNode { return synth.RegNode{Name: name, Kind: 0x02, Int: v} }
	return []synth.RegNode{
		{Name: "CurrentState", Kind: 0x01, Children: []synth.RegNode{leaf("InBattle", 1)}},
		{Name: "GameOptions", Kind: 0x01, Children: []synth.RegNode{
			leaf("Wimpy", 0), leaf("ShowHP", 0), leaf("FlyingHP", 1), leaf("Formation", 1),
			leaf("Speed", speed), leaf("ShowTimeFlow", 1),
		}},
		{Name: "Inventory", Kind: 0x01, Children: []synth.RegNode{leaf("IsOpen", 0)}},
		{Name: "Objects", Kind: 0x01, Children: []synth.RegNode{{Name: "Selection", Kind: 0x06, Ints: []int32{1}}}},
		{Name: "SpellBook", Kind: 0x01, Children: []synth.RegNode{
			leaf("IsOpen", bookOpen), leaf("Pressed", pressed), {Name: "Shortcuts", Kind: 0x06, Ints: []int32{}},
		}},
		{Name: "View", Kind: 0x01, Children: []synth.RegNode{leaf("X", 8), leaf("Y", 29)}},
	}
}

// secondMissionFile is a mission-like second-game file in mission 10: the
// hero's Player and an empty world half, the store and the mission tail.
func secondMissionFile(hero secondOriginalHero, store []byte) []byte {
	return labelledContainer(sav.SecondGame.Magic, "mission", secondSavedDocument(10, 44, &hero, true),
		append(store, secondSavedTail(0, [2]uint32{10, placeMission})...))
}

// secondMissionStatedFile is secondMissionFile with every directory of the
// store and with what each file of the original states: the owner word of the
// diplomacy and the record and block of the cell the hero stands on.
func secondMissionStatedFile(t *testing.T, hero secondOriginalHero) []byte {
	t.Helper()
	doc, err := sav.DecodeDocumentData(secondMissionFile(hero, secondMissionWholeStore(4, 0, -1)))
	if err != nil {
		t.Fatal(err)
	}
	cell := uint16(hero.cell[0]) | uint16(hero.cell[1])<<8
	binary.LittleEndian.PutUint32(doc.World.Session.DiplomacyHeader[4:], 0x50000001)
	appendSecondDocCell(&doc, sav.DocumentCellData{Cell: cell, Cost: 8, GroundActor: hero.key}, hero.key, 0, [6]byte{}, cell)
	doc.World.Blocks = append(doc.World.Blocks, sav.BlockRecord{Cell: cell, Dyn: 0x60, Static: 0x20})
	raw, err := sav.EncodeDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// secondMissionMap is a second-game map of w by h zero tiles with no
// objects, units or script nodes: version 1300, the 660-byte type-0 record
// and the first game's other nine records in the corpus order. The type-7
// body is its three count words; a second-game map with no script still
// runs the second game's script state, which holds the campaign bank.
func secondMissionMap(w, h int) []byte { return secondMissionMapOf(w, h, secondMissionContent{}) }

// secondMissionContent is what a fixture mission holds beyond the empty map:
// type-4 objects, type-7 action nodes, type-11c records, files of the main
// archive, the mission font, without which a notice takes no input, and the
// map's side: 40 cells when zero, which leaves the fallback drop off the map,
// the mission's number, 10 when zero, type-6 placements and Humans rows the
// table holds at the given rows, the rows between them empty. graphics are
// files of the graphics archive, which is absent when there are none.
// players is the type-5 roster's record count, one when zero, and stances
// the relation words its records hold, by record and column. creatures are
// Units rows the table holds at the given rows, the rows between them empty,
// and spells replace the fixture's spell rows at the given ids.
type secondMissionContent struct {
	players int
	stances map[[2]int]uint16
	// costs gives the table the costs of terrain, as an install does: a mission
	// begun with them holds cell planes.
	costs bool
	// names and participants replace a roster record's name and its
	// participant word, by record.
	names        map[int]string
	participants map[int]uint32
	objects      []alm.Object
	actions      []alm.ScriptNode
	// conditions are the type-7 condition nodes.
	conditions []alm.ScriptNode
	// scenario are more files of the scenario archive, other missions maps.
	scenario   []synth.File
	pointers   []alm.StructureAction
	innWords   [][3]uint32
	shopStocks []alm.ShopStock
	buildings  dbCollection
	main       []synth.File
	graphics   []synth.File
	font       bool
	// terrain gives the install its table of cell costs, which every real one
	// has. With it the LOAD of a file with secondMissionWholeStore makes the cell
	// planes each mission of an install has.
	terrain   bool
	side      int
	mission   int
	units     []alm.Unit
	humans    map[int]dbEntry
	creatures map[int]dbEntry
	spells    map[int]dbEntry
	casters   []alm.Enchantment
	// gate is type-0 dword 0x84 and level dword 0x88; outposts are type-10
	// records.
	gate     uint32
	level    uint32
	outposts [][4]uint32
	// extended is the appended extended script record, nil for none.
	extended *alm.ScriptRecord
	// with edits the front end after its table is read, as a mod's load.
	with func(*FrontEnd)
}

// secondMissionMapOf is secondMissionMap with c's objects, action nodes and
// type-11c records; the type-11 record follows type 7 when c has any.
func secondMissionMapOf(w, h int, c secondMissionContent) []byte {
	le := binary.LittleEndian
	meta := make([]byte, 660)
	le.PutUint32(meta[0x00:], uint32(w))
	le.PutUint32(meta[0x04:], uint32(h))
	players := max(c.players, 1)
	for _, u := range c.units {
		players = max(players, int(u.Owner))
	}
	le.PutUint32(meta[0x1c:], uint32(players))
	le.PutUint32(meta[0x20:], uint32(len(c.objects)))
	le.PutUint32(meta[0x24:], uint32(len(c.units)))
	le.PutUint32(meta[0x34:], uint32(len(c.innWords)))
	le.PutUint32(meta[0x38:], uint32(len(c.shopStocks)))
	le.PutUint32(meta[0x3c:], uint32(len(c.pointers)))
	le.PutUint32(meta[0x30:], uint32(len(c.outposts)))
	le.PutUint32(meta[0x84:], c.gate)
	le.PutUint32(meta[alm.SecondMetaLevel:], c.level)
	copy(meta[0x44:], "second")
	group := make([]byte, 76*players)
	copy(group[0x0c:], "Self")
	for i := 1; i < players; i++ {
		copy(group[76*i+0x0c:], "Player"+strconv.Itoa(i+1))
	}
	for at, w := range c.stances {
		le.PutUint16(group[76*at[0]+alm.GroupRelations+2*at[1]:], w)
	}
	for i, name := range c.names {
		copy(group[76*i+0x0c:76*i+0x2c], append([]byte(name), make([]byte, 0x20)...))
	}
	for i, p := range c.participants {
		le.PutUint32(group[76*i+4:], p)
	}
	var objects []byte
	for _, o := range c.objects {
		rec := make([]byte, 20)
		le.PutUint32(rec[0x00:], o.X)
		le.PutUint32(rec[0x04:], o.Y)
		le.PutUint32(rec[0x08:], o.Kind)
		le.PutUint16(rec[0x0c:], o.Field0C)
		le.PutUint32(rec[0x0e:], o.Field0E)
		le.PutUint16(rec[0x12:], o.Field12)
		objects = append(objects, rec...)
	}
	var script []byte
	for _, family := range [][]alm.ScriptNode{c.actions, c.conditions} {
		script = le.AppendUint32(script, uint32(len(family)))
		for _, n := range family {
			rec := make([]byte, 796)
			copy(rec, n.Label)
			le.PutUint32(rec[0x40:], n.Opcode)
			le.PutUint32(rec[0x44:], n.ID)
			for k := range n.Value {
				le.PutUint32(rec[0x4c+4*k:], n.Value[k])
				le.PutUint32(rec[0x74+4*k:], n.Type[k])
			}
			script = append(script, rec...)
		}
	}
	script = append(script, make([]byte, 4)...)
	var units []byte
	for _, u := range c.units {
		rec := make([]byte, 48)
		le.PutUint32(rec[0x00:], u.X)
		le.PutUint32(rec[0x04:], u.Y)
		le.PutUint16(rec[0x08:], uint16(u.ClassID))
		le.PutUint16(rec[0x0a:], u.ClassSubID)
		le.PutUint32(rec[0x0c:], u.Flags)
		le.PutUint32(rec[0x10:], u.DefID)
		le.PutUint32(rec[0x14:], u.ServerID)
		le.PutUint32(rec[0x18:], u.Owner)
		le.PutUint16(rec[0x24:], 0xffff)
		le.PutUint16(rec[0x28:], u.UnitID)
		le.PutUint32(rec[0x2c:], u.GroupID)
		units = append(units, rec...)
	}
	var pointers []byte
	for _, row := range c.innWords {
		for _, v := range row {
			pointers = le.AppendUint32(pointers, v)
		}
	}
	for _, s := range c.shopStocks {
		rec := make([]byte, 84)
		le.PutUint32(rec[0:], s.ID)
		for i, cat := range s.Categories {
			w := alm.ShopStockWords
			le.PutUint32(rec[w[0]+4*i:], cat.Mask)
			le.PutUint32(rec[w[1]+4*i:], cat.MinPrice)
			le.PutUint32(rec[w[2]+4*i:], cat.MaxPrice)
			le.PutUint32(rec[w[3]+4*i:], cat.Draws)
			le.PutUint32(rec[w[4]+4*i:], cat.Quantity)
		}
		pointers = append(pointers, rec...)
	}
	for _, r := range c.pointers {
		pointers = le.AppendUint32(le.AppendUint32(le.AppendUint32(pointers, r.ID), r.Gate), r.Position)
	}
	casters := le.AppendUint32(nil, uint32(len(c.casters)))
	for _, r := range c.casters {
		casters = le.AppendUint32(le.AppendUint32(le.AppendUint32(casters, r.Tag), r.X), r.Y)
		casters = le.AppendUint16(le.AppendUint16(le.AppendUint16(casters, r.A), r.B), r.C)
		casters = le.AppendUint32(le.AppendUint32(casters, r.SpellRaw), uint32(len(r.Elements)))
		for _, el := range r.Elements {
			casters = le.AppendUint16(le.AppendUint16(le.AppendUint16(casters, el.Kind), el.Low), el.High)
		}
	}
	var outposts []byte
	for _, r := range c.outposts {
		for _, v := range r {
			outposts = le.AppendUint32(outposts, v)
		}
	}
	payloads := map[int][]byte{0: meta, 1: make([]byte, 2*w*h), 2: make([]byte, w*h), 3: make([]byte, w*h),
		4: objects, 5: group, 6: units, 7: script, 8: nil, 9: casters, 10: outposts, 11: pointers}
	order := []int{0, 1, 2, 3, 5, 4, 9, 8, 6, 7}
	if len(c.outposts) != 0 {
		order = append(order, 10)
	}
	if len(pointers) != 0 {
		order = append(order, 11)
	}
	out := make([]byte, 20)
	le.PutUint32(out[0:], 0x0052374D)
	le.PutUint32(out[4:], 20)
	le.PutUint32(out[12:], uint32(len(order)))
	le.PutUint32(out[16:], 1300)
	for _, typeID := range order {
		p := payloads[typeID]
		hdr := make([]byte, 20)
		le.PutUint32(hdr[0:], 7)
		le.PutUint32(hdr[4:], 20)
		le.PutUint32(hdr[8:], uint32(len(p)))
		le.PutUint32(hdr[12:], uint32(typeID))
		out = append(append(out, hdr...), p...)
	}
	if c.extended != nil {
		ext, err := alm.AppendScriptRecord(out, *c.extended, alm.SecondFormat)
		if err != nil {
			panic(err)
		}
		return ext
	}
	return out
}

// secondMissionFront is a second-game front over a 40x40 mission 10 map.
func secondMissionFront(t *testing.T) *FrontEnd {
	t.Helper()
	return secondMissionFrontOf(t, secondMissionContent{})
}

// secondMissionFrontOf is secondMissionFront over a mission holding c.
func secondMissionFrontOf(t *testing.T, c secondMissionContent) *FrontEnd {
	t.Helper()
	f := currentPoolFixtureFront(t)
	dir := t.TempDir()
	path := filepath.Join(dir, ScenarioArchive)
	side := 40
	if c.side != 0 {
		side = c.side
	}
	mission := 10
	if c.mission != 0 {
		mission = c.mission
	}
	b := synth.Archive(append([]synth.File{{Path: strconv.Itoa(mission) + ".alm", Data: secondMissionMapOf(side, side, c)}, {Path: "npc.reg", Data: synth.NPCReg(nil)}}, c.scenario...))
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	paths := []string{path}
	if len(c.main) != 0 {
		paths = append(paths, filepath.Join(dir, MainArchive))
		if err := os.WriteFile(paths[1], synth.Archive(c.main), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if len(c.graphics) != 0 {
		paths = append(paths, filepath.Join(dir, GraphicsArchive))
		if err := os.WriteFile(paths[len(paths)-1], synth.Archive(c.graphics), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if c.terrain {
		paths = append(paths, filepath.Join(dir, WorldArchive))
		if err := os.WriteFile(paths[len(paths)-1], synth.Archive([]synth.File{{Path: "data/map.reg", Data: synth.Reg(0, nil)}}), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	fs, err := vfs.Open(paths, nil)
	if err != nil {
		t.Fatal(err)
	}
	f.Archives.Containers = fs
	profile, ok := base.Find(base.ROM2EN)
	if !ok {
		t.Fatal("missing ROM2 profile")
	}
	f.Archives.Base = base.Match{Profile: profile}
	if c.font {
		f.Font = resolved(missionFont(), nil)
	}
	// The second game's spell table has 29 rows; Slow is the last, a speed
	// effect with no damage.
	rows := dbCollection{{}}
	for id := 1; id <= 29; id++ {
		p := make([]int32, 19)
		p[1], p[4], p[6], p[8], p[16], p[17], p[18] = 1, 1, 10, 1, 1, 1, 1
		row := dbEntry{name: "spell", params: p}
		if id == 29 {
			p[14], p[16], p[17] = 5, 0, 0
			row.strings = []string{"speed=-3:duration 40"}
		}
		rows = append(rows, row)
	}
	for id, row := range c.spells {
		rows[id] = row
	}
	f.Table.Spells = rows
	if c.costs {
		costs := defaultTerrainCosts
		f.Table.TerrainCosts = &costs
	}
	if c.buildings != nil {
		f.Table.Buildings = c.buildings
	}
	if len(c.humans) != 0 {
		humans := slices.Clone(f.Table.Humans.(dbCollection))
		for row, e := range c.humans {
			for len(humans) <= row {
				humans = append(humans, dbEntry{})
			}
			humans[row] = e
		}
		f.Table.Humans = humans
	}
	if len(c.creatures) != 0 {
		units := slices.Clone(f.Table.Units.(dbCollection))
		for row, e := range c.creatures {
			for len(units) <= row {
				units = append(units, dbEntry{})
			}
			units[row] = e
		}
		f.Table.Units = units
	}
	f.Table = readUnder(base.GameROM2, f.Table)
	if c.with != nil {
		c.with(f)
	}
	return f
}

// secondMissionLoad LOADs name from dir into a fresh second-game front
// whose save directory is dir.
func secondMissionLoad(t *testing.T, dir, name string) (*FrontEnd, *ui.App) {
	t.Helper()
	return secondMissionLoadOf(t, secondMissionContent{}, dir, name)
}

// secondMissionLoadOf is secondMissionLoad over a mission holding c.
func secondMissionLoadOf(t *testing.T, c secondMissionContent, dir, name string) (*FrontEnd, *ui.App) {
	t.Helper()
	f := secondMissionFrontOf(t, c)
	app := f.App("second-mission")
	app.Layout(1024, 768)
	// The second game lists its own directory, its originals among them.
	save, list, load := f.SaveSeams(SaveStore{Dir: dir}, OriginalStore{}, nil)
	app.SetSaveSeams(save, list, load)
	groundAppLoad(t, app, list, name)
	return f, app
}

// savesOfGame is dir's saves of game g as the save scan admits them, the
// second game's Bsg& files among the engine's documents, newest first, but
// for skip.
func savesOfGame(dir string, g base.Game, selector int, skip ...string) []SaveEntry {
	var out []SaveEntry
	for _, e := range scanSaves(saveScan{Dir: dir, Game: g}) {
		if !slices.Contains(skip, e.Name) {
			out = append(out, SaveEntry{Name: e.Name, Label: e.rowLabel(selector), Mod: e.Mod})
		}
	}
	return out
}

// secondSaveFiles is savesOfGame for the second game.
func secondSaveFiles(dir string, skip ...string) ([]SaveEntry, error) {
	return savesOfGame(dir, base.GameROM2, 0, skip...), nil
}

// secondMissionLoadFile writes b as game0001.sav and LOADs it.
func secondMissionLoadFile(t *testing.T, b []byte) (*FrontEnd, *ui.App, string) {
	t.Helper()
	return secondMissionLoadFileOf(t, secondMissionContent{}, b)
}

// secondMissionLoadFileOf is secondMissionLoadFile over a mission holding c.
func secondMissionLoadFileOf(t *testing.T, c secondMissionContent, b []byte) (*FrontEnd, *ui.App, string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "game0001.sav"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	f, app := secondMissionLoadOf(t, c, dir, "game0001.sav")
	return f, app, dir
}

// secondMissionFixtureHero is the fixture hero at cell 11/21 with his staff
// in the hand and nothing else worn, as the EN game0004 hero.
func secondMissionFixtureHero() secondOriginalHero {
	h := secondFixtureHero()
	h.held, h.worn, h.cell = &h.worn[0], nil, [2]uint8{11, 21}
	return h
}

// secondMissionRealHero is secondMissionFixtureHero with the kind word every
// hero of the game has: the wielded weapon's class 2 of a mage's.
func secondMissionRealHero() secondOriginalHero {
	h := secondMissionFixtureHero()
	h.identity = 21
	return h
}

// secondMissionActor is the player's one living actor.
func secondMissionActor(t *testing.T, w *sim.World) sim.Entity {
	t.Helper()
	var hero sim.Entity
	n := 0
	for _, e := range w.Entities() {
		if w.HumanOwner(e.Owner) && e.Alive() {
			hero, n = e, n+1
		}
	}
	if n != 1 {
		t.Fatalf("%d living actors of the player, want the hero", n)
	}
	return hero
}

// secondMissionState is what a LOAD of the fixture hero shows: the hero's
// place, pools, attributes, skills, holdings and book, and the first frame.
type secondMissionState struct {
	x, y, hp, maxHP, mana, maxMana int32
	attributes                     [4]int32
	skills                         [6]int32
	known                          uint32
	book                           sim.BookState
	held                           uint16
	carried                        []uint16
	view                           ui.SaveApplicationState
}

func secondMissionStateOf(t *testing.T, f *FrontEnd) secondMissionState {
	t.Helper()
	w := f.live.world
	e := secondMissionActor(t, w)
	eq, _ := w.Equipped(e.ID)
	carried, _ := w.Carried(e.ID)
	party := f.LiveParty()
	if len(party) != 1 {
		t.Fatalf("party %d, want the hero", len(party))
	}
	h := party[0].Hero
	view, ok := f.LiveApplication()
	if !ok {
		t.Fatal("no live application")
	}
	s := secondMissionState{x: e.X, y: e.Y, hp: e.HP, maxHP: e.MaxHP, mana: e.Mana, maxMana: e.MaxMana,
		attributes: [4]int32{h.Body, h.Reaction, h.Mind, h.Spirit}, known: uint32(e.KnownSpells), book: e.Book.State,
		held: eq[0], carried: slices.Clone(carried), view: view}
	for i, v := range e.Skill {
		s.skills[i] = int32(v)
	}
	return s
}

// The fixture mission file LOADs its hero with his values, and its first
// frame follows the state store: View 8/29, the hero selected, the book open
// or closed, the inventory closed and Speed 4 or 8 as the 62 or 31 ms period
// (R2-SESSION-244, R2-ENGINE-620).
func TestSecondMissionFileLoadsTheHeroAndTheFirstFrame(t *testing.T) {
	for _, c := range []struct {
		speed, open, pressed int32
		period               int
		spell                uint32
	}{{4, 0, -1, 62000, 0}, {8, 1, 6, 31000, 21}} {
		f, _, _ := secondMissionLoadFile(t, secondMissionFile(secondMissionFixtureHero(), secondMissionStore(c.speed, c.open, c.pressed)))
		s := secondMissionStateOf(t, f)
		e := secondMissionActor(t, f.live.world)
		if s.x != 11 || s.y != 21 || s.hp != 29 || s.maxHP != 29 || s.mana != 75 || s.maxMana != 75 {
			t.Fatalf("hero place and pools %+v", s)
		}
		if s.attributes != [4]int32{19, 15, 43, 25} || s.skills[4] != 20 || s.skills[5] != 10 {
			t.Fatalf("hero attributes %v skills %v", s.attributes, s.skills)
		}
		if s.held != 0x812d || !slices.Equal(s.carried, []uint16{0x812d}) {
			t.Fatalf("hero holds %#x carries %v", s.held, s.carried)
		}
		if s.known != 1<<24|1<<27 || s.book != sim.BookPresent {
			t.Fatalf("book %#x state %v", s.known, s.book)
		}
		v := s.view
		if !slices.Equal(v.Selection, []uint32{uint32(e.ID)}) || v.ViewX != 8 || v.ViewY != 29 || v.InventoryOpen ||
			v.SpellBookOpen != (c.open != 0) || v.PeriodUS != c.period || v.PressedSpell != c.spell {
			t.Fatalf("speed %d first frame %+v", c.speed, v)
		}
	}
}

// A changed attribute and a changed position in the file reach the loaded
// hero.
func TestSecondMissionFileLoadFollowsTheFile(t *testing.T) {
	hero := secondMissionFixtureHero()
	hero.stats[sav.StatMind], hero.cell = 44, [2]uint8{3, 5}
	f, _, _ := secondMissionLoadFile(t, secondMissionFile(hero, secondMissionStore(4, 0, -1)))
	s := secondMissionStateOf(t, f)
	if s.attributes[2] != 44 || s.x != 3 || s.y != 5 {
		t.Fatalf("mind %d at %d/%d, want 44 at 3/5", s.attributes[2], s.x, s.y)
	}
}

// A mission file whose whole document decodes, as each EN mission file's
// does, LOADs mission 10 with its hero. No claim places the second game's
// Player formation block, so the file keeps the partial import and its
// Groups keep their per-slot modes.
func TestSecondMissionFileWithTheWholeStoreLoads(t *testing.T) {
	raw := secondMissionFile(secondMissionFixtureHero(), secondMissionWholeStore(4, 0, -1))
	if _, err := sav.DecodeDocumentData(raw); err != nil {
		t.Fatalf("the fixture's document does not decode: %v", err)
	}
	f := secondMissionFront(t)
	if _, town, err := f.RestoreOriginal(raw); err != nil || town {
		t.Fatalf("LOAD: town %v, %v", town, err)
	}
	loaded, _, _ := secondMissionLoadFile(t, raw)
	if n := loaded.live.mission.state.Number; n != 10 {
		t.Fatalf("mission %d, want 10", n)
	}
	s := secondMissionStateOf(t, loaded)
	if s.x != 11 || s.y != 21 || s.hp != 29 || s.mana != 75 || s.held != 0x812d {
		t.Fatalf("hero %+v", s)
	}
	if name := loaded.LiveParty()[0].Name; name != "Hero" {
		t.Fatalf("the loaded hero is named %q, want the store's Character/Name", name)
	}
	if groups, _, present := loaded.live.world.SavedGroups(); !present || len(groups) != 1 {
		t.Fatalf("%d saved Groups, present %v", len(groups), present)
	}
}

// After a mission file's LOAD our SAVE writes our own document; its cold
// LOAD shows the same hero, book and first frame and the next order runs to
// the same World.
func TestSecondMissionFileSaveColdLoadAndNextOrder(t *testing.T) {
	hero, install := secondMissionRealHero(), secondMissionContent{terrain: true}
	hero.spells, hero.bookSlots = []uint8{24, 29}, 30
	f, app, dir := secondMissionLoadFileOf(t, install, secondMissionFile(hero, secondMissionWholeStore(8, 1, 6)))
	loaded := secondMissionStateOf(t, f)
	if loaded.known != 1<<24|1<<29 || loaded.book != sim.BookPresent {
		t.Fatalf("a book holding Slow %#x state %v", loaded.known, loaded.book)
	}
	if err := app.HeadlessKey("escape"); err != nil {
		t.Fatal(err)
	}
	if err := app.HeadlessGameMenuAction("save"); err != nil {
		t.Fatal(err)
	}
	entries, err := secondSaveFiles(dir, "game0001.sav")
	if err != nil || len(entries) != 1 {
		t.Fatalf("our SAVE: %+v %v: %s", entries, err, app.HeadlessMessage())
	}
	written, err := os.ReadFile(filepath.Join(dir, entries[0].Name))
	if err != nil {
		t.Fatal(err)
	}
	checkSecondMissionFile(t, written, 10)
	if err := os.Remove(filepath.Join(dir, "game0001.sav")); err != nil {
		t.Fatal(err)
	}
	cold, _ := secondMissionLoadOf(t, install, dir, entries[0].Name)
	got := secondMissionStateOf(t, cold)
	want := secondMissionStateOf(t, f)
	if got.known != want.known || got.book != want.book || got.x != want.x || got.y != want.y || got.attributes != want.attributes ||
		got.hp != want.hp || got.mana != want.mana || got.held != want.held || !slices.Equal(got.carried, want.carried) {
		t.Fatalf("cold LOAD %+v, want %+v", got, want)
	}
	if got.view.ViewX != want.view.ViewX || got.view.ViewY != want.view.ViewY || got.view.SpellBookOpen != want.view.SpellBookOpen ||
		got.view.PeriodUS != want.view.PeriodUS || got.view.PressedSpell != want.view.PressedSpell || len(got.view.Selection) != 1 {
		t.Fatalf("cold first frame %+v, want %+v", got.view, want.view)
	}
	assertMissionWorldEqual(t, f.live.world, cold.live.world, "the cold LOAD")
	id := uint32(secondMissionActor(t, f.live.world).ID)
	f.live.enqueue(id, 15, 21)
	cold.live.enqueue(uint32(secondMissionActor(t, cold.live.world).ID), 15, 21)
	for range 32 {
		f.live.tick()
		cold.live.tick()
		assertMissionWorldEqual(t, f.live.world, cold.live.world, fmt.Sprintf("the next order, tick %d", f.live.world.Tick()))
	}
	if e := secondMissionActor(t, cold.live.world); e.X == 11 {
		t.Fatal("the hero did not move")
	}
}

// A projectile a mission file carries without a driver does not refuse our
// SAVE, alone or beside a driven one: the document leaves it out, and the
// cold LOAD holds and continues only the driven one.
func TestSecondMissionFileSaveLeavesAnUndrivenProjectileOut(t *testing.T) {
	for _, driven := range []bool{false, true} {
		f, app, dir := secondMissionLoadFile(t, secondMissionFile(secondMissionFixtureHero(), secondMissionStore(4, 0, -1)))
		if f.live.world.SavedWorldEffectDrivers() != nil {
			t.Fatal("the fixture already drives an effect")
		}
		w := f.live.world
		w.SetSavedProjectiles(sim.SavedProjectiles{FreeIndex: 8, IDs: []uint16{7}, Items: []sim.SavedProjectile{{ID: 7}}})
		want := []uint16{}
		if driven {
			hero := secondMissionActor(t, w)
			id, ok := w.ReleaseCast(sim.CastRecord{Caster: hero.ID, Picture: 1, Phases: 1, Segments: 40,
				X: int32(hero.X)*256 + 128, Y: int32(hero.Y)*256 + 128, AimX: int32(hero.X+8)*256 + 128, AimY: int32(hero.Y)*256 + 128, Owner: 3})
			if !ok || len(w.SavedProjectiles().Items) != 2 || len(w.SavedWorldEffectDrivers().Projectiles) != 1 {
				t.Fatalf("driven %v: the cast built %d, %v: %+v", driven, id, ok, w.SavedProjectiles())
			}
			want = []uint16{id}
		}
		if err := app.HeadlessKey("escape"); err != nil {
			t.Fatal(err)
		}
		if err := app.HeadlessGameMenuAction("save"); err != nil {
			t.Fatal(err)
		}
		entries, err := secondSaveFiles(dir, "game0001.sav")
		if err != nil || len(entries) != 1 {
			t.Fatalf("driven %v: our SAVE: %+v %v: %s", driven, entries, err, app.HeadlessMessage())
		}
		cold, _ := secondMissionLoad(t, dir, entries[0].Name)
		got := cold.live.world.SavedProjectiles()
		ids := []uint16{}
		for _, p := range got.Items {
			ids = append(ids, p.ID)
		}
		if !slices.Equal(ids, want) || !slices.Equal(append([]uint16{}, got.IDs...), want) {
			t.Fatalf("driven %v: the cold LOAD holds %v, IDs %v, want %v", driven, ids, got.IDs, want)
		}
		if !driven {
			continue
		}
		if owners := cold.live.world.ProjectileOwners(); !slices.Equal(owners, []sim.ProjectileOwner{{ID: want[0], Owner: 3}}) {
			t.Errorf("the cold LOAD has the owners %+v, want player 3's projectile", owners)
		}
		raw, err := os.ReadFile(filepath.Join(dir, entries[0].Name))
		if err != nil {
			t.Fatal(err)
		}
		older := beforeKeptRows(t, raw)
		for _, file := range []struct {
			name  string
			raw   []byte
			owner uint32
		}{{"the rows alone", withoutEngineLeaf(t, raw), 3}, {"an older file", older, 3}, {"an older file without the copy", withoutEngineLeaf(t, older), 0}} {
			drivers := secondMissionLoadBytesOf(t, secondMissionContent{}, file.raw).live.world.SavedWorldEffectDrivers()
			if drivers == nil || len(drivers.Projectiles) != 1 || drivers.Projectiles[0].ID != want[0] || drivers.Projectiles[0].Owner != file.owner {
				t.Errorf("%s: the LOAD has the drivers %+v, want projectile %d of player %d", file.name, drivers, want[0], file.owner)
			}
		}
		start := got.Items[0]
		for range 4 {
			f.live.tick()
			cold.live.tick()
		}
		var live sim.SavedProjectile
		for _, p := range w.SavedProjectiles().Items {
			if p.ID == want[0] {
				live = p
			}
		}
		moved := cold.live.world.SavedProjectiles().Items
		if len(moved) != 1 || moved[0].X == start.X || moved[0].X != live.X || moved[0].Y != live.Y {
			t.Fatalf("the cold LOAD's projectile %+v from %+v, the live one %+v", moved, start, live)
		}
	}
}

// A cast of Slow, the spell past the book's slots, never refuses our SAVE:
// at each tick from the order through the wind-up, the release and the
// effect's life, the SAVE writes and its cold LOAD holds the cast and the
// effect, and continues as the live World does.
func TestSecondMissionFileSlowCastSavesAndColdLoads(t *testing.T) {
	hero, install := secondMissionRealHero(), secondMissionContent{terrain: true}
	hero.spells, hero.bookSlots = []uint8{24, 29}, 30
	f, _, dir := secondMissionLoadFileOf(t, install, secondMissionFile(hero, secondMissionWholeStore(4, 0, -1)))
	save, _, _ := f.SaveSeams(SaveStore{Dir: dir}, OriginalStore{}, nil)
	caster := secondMissionActor(t, f.live.world)
	if why := f.live.world.BookSpellRefusal(caster.ID, caster.ID, 29); why != "" {
		t.Fatalf("Slow on the hero is refused: %s", why)
	}
	f.live.pending = append(f.live.pending, sim.Cast(caster.ID, caster.ID, 29))
	// The order given in a pause and saved there, whole and without the copy.
	raw := savedMission(t, f)
	paused := []*FrontEnd{secondMissionLoadBytesOf(t, install, raw), secondMissionLoadBytesOf(t, install, withoutEngineLeaf(t, raw))}
	saved := map[string]bool{}
	selected, slowed := false, false
	var prior *FrontEnd
	for range 24 {
		f.live.tick()
		w := f.live.world
		for i, run := range paused {
			run.live.tick()
			assertMissionWorldEqual(t, w, run.live.world, fmt.Sprintf("tick %d: the cast of a pause, file %d (0 whole, 1 a damaged copy)", w.Tick(), i))
		}
		if prior != nil {
			prior.live.tick()
			assertMissionWorldEqual(t, w, prior.live.world, fmt.Sprintf("tick %d: the prior cold LOAD's next tick", w.Tick()))
		}
		selected = selected || secondMissionActor(t, w).AdmittedBookSpell == 29
		slowed = slowed || slices.ContainsFunc(w.ActiveEffects(), func(e sim.ActiveEffect) bool { return e.Spell == 29 })
		if _, err := save(true); err != nil {
			t.Fatalf("tick %d: our SAVE: %v", w.Tick(), err)
		}
		// A SAVE drops the empty Groups of the World it writes.
		for _, run := range paused {
			run.live.world.PruneGroupsForSave()
		}
		entries, err := secondSaveFiles(dir, "game0001.sav")
		if err != nil {
			t.Fatal(err)
		}
		name := ""
		for _, e := range entries {
			if !saved[e.Name] {
				name = e.Name
			}
		}
		if name == "" {
			t.Fatalf("tick %d: our SAVE wrote nothing", w.Tick())
		}
		saved[name] = true
		cold, _ := secondMissionLoadOf(t, install, dir, name)
		assertMissionWorldEqual(t, w, cold.live.world, fmt.Sprintf("tick %d: the cold LOAD", w.Tick()))
		prior = cold
	}
	if !selected || !slowed {
		t.Fatalf("the cast selected Slow %v and slowed the hero %v", selected, slowed)
	}
}

// The book page shows the cells of the second game's slot table: a book
// holding Slow (row 29) shows 24 cells and none for Slow (R2-ENGINE-619).
func TestSecondBookPageLeavesSlowOut(t *testing.T) {
	var table []sim.SpellRule
	for id := uint16(1); id <= 29; id++ {
		table = append(table, sim.SpellRule{ID: id})
	}
	e := sim.Entity{KnownSpells: 1<<24 | 1<<29}
	rows := data.SpellPresentationOf(rules.SpellGameSecond).BookRows
	book, fixed := selectedSpellbook(testFirstGame, sim.Rules{}, []sim.Entity{e}, table, nil, ui.Words{}, nil, rows)
	if !fixed || len(book) != 24 {
		t.Fatalf("%d cells fixed %t, want the 24 of the table", len(book), fixed)
	}
	for _, c := range book {
		if c.ID == 29 {
			t.Fatal("the page shows Slow")
		}
	}
}

// LOAD then SAVE of a second-game file writes the same Pressed book slot.
func TestSecondMissionFileSaveKeepsPressedSlot(t *testing.T) {
	const pressed = 18
	_, app, dir := secondMissionLoadFile(t, secondMissionFile(secondMissionFixtureHero(), secondMissionStore(4, 0, pressed)))
	if err := app.HeadlessKey("escape"); err != nil {
		t.Fatal(err)
	}
	if err := app.HeadlessGameMenuAction("save"); err != nil {
		t.Fatal(err)
	}
	entries, err := secondSaveFiles(dir, "game0001.sav")
	if err != nil || len(entries) != 1 {
		t.Fatalf("our SAVE: %+v %v: %s", entries, err, app.HeadlessMessage())
	}
	written, err := os.ReadFile(filepath.Join(dir, entries[0].Name))
	if err != nil {
		t.Fatal(err)
	}
	sf, err := sav.Open(written)
	if err != nil {
		t.Fatal(err)
	}
	value, present, err := sf.StateLeaves().ReadLeaf("/SpellBook/Pressed")
	if err != nil || !present || value.Int != pressed {
		t.Fatalf("Pressed %+v %v %v, want %d", value, present, err, pressed)
	}
}
