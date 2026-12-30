package game

import (
	"path/filepath"
	"strings"
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
)

func TestDestinationTownLayers(t *testing.T) {
	table := readUnder(base.GameROM2, &mapload.Table{})
	bank := &FrontEnd{InstallResources: InstallResources{Table: table}}
	if err := bank.SetModCompanions(mod.CompanionData{Joins: []mod.CompanionJoin{joinOf(30, 22, 22)}}); err == nil || !strings.Contains(err.Error(), "use [[inn]]") {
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
		"off = true", "opens-after = 20", "missions = [31]", `description = "other"`,
		`picture = "mark.png"`, "map-point = { record = true }", `cite = ["source"]`} {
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
