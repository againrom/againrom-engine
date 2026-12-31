package game

import (
	"bytes"
	"encoding/json"
	"image"
	"path/filepath"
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
		"off = true", "opens-after = 20", "missions = [31]", `cite = ["source"]`} {
		key, _, _ := strings.Cut(field, " ")
		_, err := f.SetModTowns(parse("bad", "id = 3\n"+field))
		if err == nil || !strings.Contains(err.Error(), "data/towns.toml:3: town 3: "+key+" ") {
			t.Errorf("%s: %v", field, err)
		}
	}
	if _, err := f.SetModTowns(parse("bad", "id = 4\nname = \"Bay\"")); err == nil || !strings.Contains(err.Error(), "data/towns.toml:1: town 4: id") {
		t.Errorf("new destination: %v", err)
	}
	if _, err := f.SetModTowns(parse("bad", "id = 2\nname = \"Port Ω\"")); err == nil || !strings.Contains(err.Error(), "cannot be drawn") {
		t.Errorf("unrepresentable name: %v", err)
	}
}
