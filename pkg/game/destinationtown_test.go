package game

import (
	"bytes"
	"encoding/json"
	"image"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/internal/witness"
	"againrom/pkg/base"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
)

func TestDestinationTownPlace(t *testing.T) {
	f, _, _ := secondModFront(t)
	base := townBookOf(f.Archives.Base.Profile)
	bounds := func() (image.Rectangle, bool) { return image.Rect(0, 0, 320, 240), true }
	pic := witness.Bytes(t, image.NewRGBA(image.Rect(0, 0, 12, 16)))
	var description []byte
	var install modTownInstall
	apply := func(fields string) (*townBook, error) {
		t.Helper()
		rows, _, err := mod.ParseTowns("port", mod.TownsFile, []byte("[[town]]\nid = 1\n"+fields+"\n"))
		if err != nil {
			return nil, err
		}
		if name := rows[0].Entry.Picture; name != "" {
			rows[0].PictureFile = &mod.TownDescriptionFile{Path: name, Data: pic}
		}
		if name := rows[0].Entry.Description; name == "port.json" {
			rows[0].Description = &mod.TownDescriptionFile{Path: name, Data: description}
		}
		book, _, err := layerTownBook(base, mod.TownData{Records: rows}, Campaign{}, bounds, nil, install)
		return book, err
	}
	const point = "map-point = { point = [34, 52], rect = [20, 40, 30, 30] }"
	book, err := apply(point + "\npicture = \"lamp.png\"")
	if err != nil {
		t.Fatal(err)
	}
	f.Campaign = resolved(Campaign{Towns: book}, nil)
	b := worldMapEntryBuilder{in: &f.InstallResources, assets: &worldMapAssets{desc: worldMapDescriptions["rom2"]}}
	if p, ok := b.pointBefore(33); !ok || p != image.Pt(34, 52) {
		t.Fatalf("first road: %v, %v", p, ok)
	}
	mark := book.pictures["lamp.png"]
	if mark == nil {
		t.Fatal("missing picture")
	}
	rec := secondRecord(placeTown, 1, image.Pt(34, 52))
	s := secondMapState(t, secondMapSelect, image.Pt(20, 30), rec)
	checkMark := func(want image.Image) {
		t.Helper()
		if m := s.view(worldMapViewInput{towns: book}).Missions[0]; m.Marker != want || m.MarkerAt.TopLeft {
			t.Errorf("wrong town marker at %v", s.current)
		}
	}
	checkMark(mark)
	s.aim(rec.Anchor)
	checkMark(mark)
	s.current = rec.Anchor
	checkMark(nil)
	s.current = image.Pt(20, 30)
	s.startTravel(0)
	checkMark(nil)
	s = secondMapState(t, secondMapRoute, image.Pt(20, 30), rec)
	checkMark(nil)
	if _, err := apply(`description = "rom2-town2"`); err != nil {
		t.Fatal(err)
	}
	const custom = `description = "port.json"`
	description = rom2Town2JSON
	if _, err := apply(custom); err != nil {
		t.Fatal(err)
	}
	missing := func(string) bool { return false }
	install.Sound = missing
	if _, err := apply(custom); err != nil {
		t.Fatalf("shipped sounds may be silent: %v", err)
	}
	description = bytes.Replace(rom2Town2JSON, []byte("town_kaarg/inn/kin1.wav"), []byte("port/unknown.wav"), 1)
	if _, err := apply(custom); err == nil || !strings.Contains(err.Error(), "data/towns.toml:3: description port.json") || !strings.Contains(err.Error(), "port/unknown.wav") {
		t.Fatalf("unknown sound: %v", err)
	}
	description = rom2Town2JSON
	for _, bad := range []modTownInstall{{Entry: missing}, {Track: missing}} {
		install = bad
		if _, err := apply(custom); err == nil || !strings.Contains(err.Error(), "data/towns.toml:3: description port.json") {
			t.Errorf("missing install resource: %v", err)
		}
	}
	install = modTownInstall{}
	if err := checkDestinationDescription(secondTownDescription(2), &image.Paletted{}); err == nil {
		t.Fatal("square has no gate pixels")
	}
	for _, remove := range []func(map[string]any){
		func(d map[string]any) { delete(d, "host") },
		func(d map[string]any) { d["host"].(map[string]any)["art"] = "pages" },
		func(d map[string]any) { d["host"].(map[string]any)["pages"] = "retained" },
		func(d map[string]any) { d["host"].(map[string]any)["rows"] = "chapter-hints" },
		func(d map[string]any) { d["host"].(map[string]any)["inn"] = "chapter" },
		func(d map[string]any) { d["host"].(map[string]any)["shop"] = "chapter" },
		func(d map[string]any) { delete(d["square"].(map[string]any), "enter") },
		func(d map[string]any) { delete(d["rooms"].([]any)[0].(map[string]any), "seats") },
		func(d map[string]any) { delete(d["rooms"].([]any)[0].(map[string]any), "scene") },
		func(d map[string]any) { delete(d["rooms"].([]any)[0].(map[string]any), "enter") },
		func(d map[string]any) { delete(d["rooms"].([]any)[1].(map[string]any), "enter") },
		func(d map[string]any) { delete(d["rooms"].([]any)[1].(map[string]any), "scene") },
		func(d map[string]any) { delete(d["rooms"].([]any)[1].(map[string]any), "exit") },
		func(d map[string]any) { d["rooms"] = d["rooms"].([]any)[:1] },
		func(d map[string]any) {
			for _, m := range d["mask"].(map[string]any)["bytes"].([]any) {
				if row := m.(map[string]any); row["hotspot"] == "gate" {
					row["hotspot"] = "shop"
				}
			}
		},
	} {
		var data map[string]any
		if err := json.Unmarshal(rom2Town2JSON, &data); err != nil {
			t.Fatal(err)
		}
		remove(data)
		description, err = json.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := apply(custom); err == nil || !strings.Contains(err.Error(), "data/towns.toml:3: description") {
			t.Errorf("incomplete town: %v", err)
		}
	}
	for _, field := range []string{`description = "rom1"`, `description = "unknown"`, `picture = "bad.png"`} {
		pic = nil
		if _, err := apply(field); err == nil || !strings.Contains(err.Error(), "data/towns.toml:3:") {
			t.Errorf("%s: %v", field, err)
		}
	}
	restored, err := apply("map-point = { record = true }")
	if err != nil {
		t.Fatal(err)
	}
	if e, _ := restored.catalog.Town(1); !e.MapPoint.Record {
		t.Fatal(e.MapPoint)
	}
	for _, field := range []string{
		"map-point = { object = 1 }",
		"map-point = { point = [320, 52], rect = [20, 40, 30, 30] }",
		"map-point = { point = [34, 52], rect = [20, 40, 30, 210] }",
	} {
		if _, err := apply(field); err == nil || !strings.Contains(err.Error(), "data/towns.toml:3:") || !strings.Contains(err.Error(), "record = true") {
			t.Errorf("%s: %v", field, err)
		}
	}
}

func TestDestinationTownLayers(t *testing.T) {
	table := readUnder(base.GameROM2, &mapload.Table{})
	bank := &FrontEnd{InstallResources: InstallResources{Table: table}}
	if err := bank.SetModCompanions(mod.CompanionData{Joins: []mod.CompanionJoin{joinOf(30, 22, 22)}}); err == nil || !strings.Contains(err.Error(), `write building = "inn" with talk and topic`) {
		t.Errorf("join: %v", err)
	}
	dir := t.TempDir()
	writeInnMod(t, dir, "shared", "[[town]]\nid = 1\nname = \"Port\"\nbrief = \"By the sea.\"\n")
	writeFileAll(t, filepath.Join(dir, "shared", "mod.toml"), []byte(`id = "shared"
title = "Port"
version = "1.0"
applies-to = ["rom1", "rom2"]
entry = "main.star"
`))
	for _, id := range []string{"rom1-en", "rom2-en"} {
		f := layerFront(t)
		if id == "rom2-en" {
			f, _, _ = secondModFront(t)
			f.Font = resolved(alphabetFont(), nil)
		}
		if _, err := f.SetModTowns(runTownModsFor(t, id, dir, "shared").Towns); err != nil {
			t.Fatal(id, err)
		}
		if e, _ := f.townEntry(1); e.Name != "Port" || e.Brief != "By the sea." {
			t.Fatalf("%s town 1: %+v", id, e)
		}
	}

	parse := func(id, fields string) mod.TownData {
		t.Helper()
		records, _, err := mod.ParseTowns(id, mod.TownsFile, []byte("[[town]]\n"+fields+"\n"))
		if err != nil {
			t.Fatal(err)
		}
		return mod.TownData{Records: records}
	}
	f, _, _ := secondModFront(t)
	f.Font = resolved(alphabetFont(), nil)
	d := parse("port", `id = 2
key = "kaarg"
hooks = "destinations"
offers = "scenario-bank"
off = false
name = "Port"
name-key = "missing"
brief-key = "port.story"`)
	mod.ResolveTownNames(d.Records, func(k string) (string, bool) { return "The port.", k == "port.story" })
	if _, err := f.SetModTowns(d); err != nil {
		t.Fatal(err)
	}
	a := &worldMapAssets{desc: worldMapDescriptions["rom2"], recordTextTried: true}
	if name, brief := a.worldMapRecordText(&f.InstallResources, "2", 2); name != "Port" || brief != "The port." {
		t.Fatalf("map: %q, %q", name, brief)
	}
	d.Records = append(d.Records, parse("other", "id = 2\nname = \"Bay\"").Records...)
	if _, err := f.SetModTowns(d); err == nil || !strings.Contains(err.Error(), "town 2 name is set by") {
		t.Fatalf("unordered names: %v", err)
	}
	for _, field := range []string{`key = "new"`, `hooks = "chapters"`, `offers = "chapter-keys"`,
		"opens-after = 20", "missions = [31]", `cite = ["source"]`} {
		key, _, _ := strings.Cut(field, " ")
		_, err := f.SetModTowns(parse("bad", "id = 3\n"+field))
		if err == nil || !strings.Contains(err.Error(), "data/towns.toml:3: town 3: "+key+" ") {
			t.Errorf("%s: %v", field, err)
		}
	}
	if _, err := f.SetModTowns(parse("bad", "id = 4\nname = \"Bay\"")); err == nil || !strings.Contains(err.Error(), "data/towns.toml:1: town 4: a new town needs key") {
		t.Errorf("new destination: %v", err)
	}
	if _, err := f.SetModTowns(parse("bad", "id = 2\nname = \"Port Ω\"")); err == nil || !strings.Contains(err.Error(), "cannot be drawn") {
		t.Errorf("unrepresentable name: %v", err)
	}
}

// layerSecondTowns is the second game's book under the town rows of text, in
// which a line of three dashes begins the rows of a later mod.
func layerSecondTowns(text string, warn func(error)) (*townBook, mod.TownData, error) {
	d := mod.TownData{Order: mod.Precedence{"later": {"isles"}}}
	for i, part := range strings.Split(text, "---\n") {
		rows, offers, err := mod.ParseTowns([]string{"isles", "later"}[i], mod.TownsFile, []byte(part))
		if err != nil {
			return nil, d, err
		}
		d.Records, d.Offers = append(d.Records, rows...), append(d.Offers, offers...)
	}
	book, _, err := layerTownBook(secondBook(), d, Campaign{},
		func() (image.Rectangle, bool) { return image.Rect(0, 0, 320, 240), true }, func(s string) (string, error) { return s, nil },
		modTownInstall{Mission: func(n int) bool { return n <= 110 }, Warn: warn})
	return book, d, err
}

// A mod adds a town to the second game whole or is refused at the line to mend.
// The town opens by a win and is never in the campaign's own list. Its inn
// shows the rows of mods alone, its shop draws by the record it names, and a
// mission left returns there.
func TestSecondGameTakesATownOfAMod(t *testing.T) {
	const whole = `[[town]]
id = 4
key = "lantern"
name = "Lantern"
map-point = { point = [150, 120], rect = [140, 110, 30, 30] }
description = "rom2-town2"
opens-after = 20
`
	var warned []string
	apply := func(text string) (*townBook, error) {
		t.Helper()
		book, _, err := layerSecondTowns(text, func(err error) { warned = append(warned, err.Error()) })
		return book, err
	}
	for _, c := range []struct{ old, new, want string }{
		{`key = "lantern"`, "", "1: town 4: a new town needs key"},
		{`key = "lantern"`, `key = "kaarg"`, `3: town 4 cannot take key "kaarg"`},
		{`name = "Lantern"`, "", "1: town 4: a new town needs name"},
		{"map-point = { point = [150, 120], rect = [140, 110, 30, 30] }", "", "1: town 4: a new town needs map-point"},
		{"{ point = [150, 120], rect = [140, 110, 30, 30] }", "{ record = true }", "5: town 4: map-point of a new town"},
		{"point = [150, 120]", "point = [350, 120]", "5: map-point: "},
		{`description = "rom2-town2"`, "", "1: town 4: a new town needs description"},
		{"rom2-town2", "rom1", "6: town 4: description must name"},
		{"opens-after = 20", "", "1: town 4: a new town needs opens-after"},
		{"opens-after = 20", "opens-after = 0", "7: town 4: opens-after names no mission 0"},
		{"opens-after = 20", "opens-after = 120", "7: town 4: opens-after names no mission 120"},
		{"opens-after = 20", "stock = 4", "7: town 4: stock must be 0 to 3"},
		{"opens-after = 20", "opens-after = 20\ncloses-after = 20", "8: town 4: closes-after = 20 must name a mission won after mission 20"},
		{"opens-after = 20", "missions = [31]", "7: town 4: missions cannot assign jobs"},
		{"opens-after = 20", `hooks = "chapters"`, "7: town 4: hooks cannot change"},
		{"id = 4", "id = 65536", "1: town 65536: id must be at most 65535"},
		{whole, "[[town]]\nid = 4\noff = true\n", "1: town 4 is switched off, but no layer holds it"},
		{whole, "[[town]]\nid = 3\nstock = 1\n", "3: town 3: stock cannot change"},
		{whole, whole + "---\n[[town]]\nid = 4\nkey = \"other\"\n", `3: town 4: key cannot change. Omit it or use "lantern"`},
	} {
		if _, err := apply(strings.Replace(whole, c.old, c.new, 1)); err == nil || !strings.Contains(err.Error(), "data/towns.toml:"+c.want) {
			t.Errorf("%s for %s: %v, want %q", c.new, c.old, err, c.want)
		}
	}

	book, err := apply(whole + `stock = 1

[[inn]]
topic = 120
npc = 2110
town = 4
stages = [30]

[[inn]]
topic = 121
npc = 2110
stages = [30]

[[inn]]
topic = 122
npc = 2110
town = 4
stages = [20]
`)
	if err != nil {
		t.Fatal(err)
	}
	if len(warned) != 1 || !strings.Contains(warned[0], "never in town 4 at stages [20]; the town opens after mission 20") {
		t.Errorf("warnings %q", warned)
	}
	c, lantern := newSecondCampaign(), secondTown(4)
	c.bindRows(book)
	c.current, c.available, c.bank[768] = partyPlace{}, []partyPlace{secondMission(30)}, 30
	if n := c.enteredWithoutMap(); n != 30 {
		t.Errorf("before the win the map is passed for %d, want 30", n)
	}
	c.bank[896+20] = 1
	if n := c.enteredWithoutMap(); n != 0 || !slices.Equal(c.destinations(), []partyPlace{secondMission(30), lantern}) || c.has(lantern) {
		t.Errorf("after the win: mission %d opens, destinations %v of %v", n, c.destinations(), c.available)
	}
	topics := func(id int) (out []int) {
		c.current = secondTown(id)
		for _, o := range innOffers(c.offerRows(), c.offerState()) {
			if o.npc == 2110 || id == 4 {
				out = append(out, o.topic)
			}
		}
		return out
	}
	if here, there := topics(4), topics(3); !slices.Equal(here, []int{120, 121}) || !slices.Contains(there, 121) || slices.Contains(there, 120) {
		t.Errorf("the inn of the new town says %v, of town 3 %v", here, there)
	}
	for id, want := range map[int]int{2: 2, 3: 3, 4: 1} {
		if c.current = secondTown(id); c.shopRecord() != want {
			t.Errorf("the shop of town %d draws by record %d, want %d", id, c.shopRecord(), want)
		}
	}
	c.current = lantern
	if !c.leaveTown() || c.current != (partyPlace{}) || !c.returnFrom(30, false) || c.current != lantern || c.has(lantern) {
		t.Errorf("a mission left puts the party at %v, the list is %v", c.current, c.available)
	}
	for n, open := range map[int]bool{20: false, 30: true} {
		at := secondCampaignAt(n, n)
		if at.passTowns(book, n, nil); slices.Contains(at.destinations(), lantern) != open {
			t.Errorf("before the win of mission %d the town is open: %v, want %v", n, !open, open)
		}
	}
}
