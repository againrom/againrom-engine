package game

import (
	"bytes"
	"image/color"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/base"
	"againrom/pkg/data"
	"againrom/pkg/formats/reg"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/render/terrain"
	"againrom/pkg/sim"
)

// contextInspector is an editor over the test play install whose table
// holds the archer rows the archer-girl fixture edits and no speaker.
func contextInspector(t *testing.T) *MapInspector {
	t.Helper()
	x := newTestPlayFixture(t).x
	withInstallTable(x)
	return x
}

// withInstallTable gives the editor x that table, an empty tileset, and the
// install files a table read again from them needs.
func withInstallTable(x *MapInspector) {
	rows := dbCollection{
		{},
		charRow("NPC06_1", 14, 3, 1, "Bow", "", "Helm", "Mail"),
		charRow("NPC06_2", 14, 3, 1, "Bow", "", "Helm", "Mail"),
		charRow("A_PeasantGuard1", 14, 9, 2, "Bow"),
		charRow("A_PeasantGuard2", 14, 9, 2, "Bow"),
	}
	x.table = &mapload.Table{Humans: rows}
	x.tiles = &terrain.Tileset{}
	// A mod that serves install files has the table read again from them.
	x.archives.Containers.Overlay("world/data/data.bin", func() ([]byte, error) { return synth.DataBinUnitsTable(nil, nil), nil })
	x.archives.Containers.Overlay("scenario/npc.reg", func() ([]byte, error) { return synth.NPCReg(nil), nil })
}

// speakerTable is companionTable holding the speaker records 0 to 63 as well,
// as the game's launch has them: the fork a mod is admitted on checks a town
// row's npc against them.
func speakerTable(t *testing.T) *mapload.Table {
	t.Helper()
	table := companionTable(t)
	for n := int32(0); n < 64; n++ {
		if _, held := table.NPCCatalog.Faces[n]; !held {
			table.NPCCatalog.Faces[n] = data.NPCFace{}
		}
	}
	return table
}

// withInstallSpeakers is withSpeakerRecords for the records 0 to 63.
func withInstallSpeakers(t *testing.T, x *MapInspector) {
	t.Helper()
	ids := make([]int32, 64)
	for n := range ids {
		ids[n] = int32(n)
	}
	withSpeakerRecords(t, x, ids...)
}

// withSpeakerRecords gives the editor x an NPC table holding the records ids,
// in its table and in the install files a table read again from them needs, as
// the game's launch has them: the fork a mod is admitted on checks a town
// row's npc against them.
func withSpeakerRecords(t *testing.T, x *MapInspector, ids ...int32) {
	t.Helper()
	records := map[int32]int32{}
	for _, n := range ids {
		records[n] = 0
	}
	raw := synth.NPCReg(records)
	parsed, err := reg.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	catalog := data.LoadNPCCatalog(parsed)
	x.table.NPC, x.table.NPCCatalog = catalog.Defs, catalog
	x.archives.Containers.Overlay("scenario/npc.reg", func() ([]byte, error) { return raw, nil })
}

// withMission makes the mod at dir also declare a mission, so the editor's
// mission gate admits it, its script adding both files.
func withMission(t *testing.T, dir, kindFile string) {
	t.Helper()
	writeModText(t, dir, mod.MissionsFile, editorModMissions)
	writeMissionMap(t, dir)
	writeModText(t, dir, "main.star", "def init(game, settings):\n    game.data.add(\"data/missions.toml\")\n    game.data.add(\""+kindFile+"\")\n")
}

// writeMissionMap writes the map editorModMissions names on an English base.
func writeMissionMap(t *testing.T, dir string) {
	t.Helper()
	writeModText(t, dir, "mission/en/map.alm", string(synth.ALM(synth.ALMOptions{Width: 8, Height: 8, Name: "mission"})))
}

// A map opened under a mod reads the terrain groups, speaker records and
// character catalog the game would apply for it, built by the mod's admitted
// fork; the install's table and tileset stay as they were.
func TestEditorModContextReadsTheKindsTheGameApplies(t *testing.T) {
	t.Run("terrain", func(t *testing.T) {
		x := contextInspector(t)
		install, tiles := x.table, x.tiles
		dir := snowFieldMod(t, func(dir string) { withMission(t, dir, mod.TerrainFile) })
		want, _, err := checkSnowField(t, dir)
		if err != nil {
			t.Fatal(err)
		}
		if err := x.SetMod(dir); err != nil || x.mod.contextIssue != "" {
			t.Fatalf("open: %v %q", err, x.mod.contextIssue)
		}
		if got := x.table.ModTerrain(); got == nil || !reflect.DeepEqual(got.Groups, want.Groups) {
			t.Fatalf("terrain rows %+v, want %+v", got, want.Groups)
		}
		if x.tiles == tiles || x.tiles.Slot(4*13) == nil || x.tiles.Slot(4*31+3) == nil {
			t.Fatal("the tileset holds no strip of the mod's groups")
		}
		if rows := modBrushTerrains(x.table, x.tiles, x.inspectionUTF8); len(rows) != 2 || rows[0].Class != mapedit.GroupBrush(13) {
			t.Fatalf("brush rows %+v", rows)
		}
		if install.ModTerrain() != nil {
			t.Fatal("the install's table took the mod's rows")
		}
		x.setEditorMod(nil)
		if x.table != install || x.tiles != tiles {
			t.Fatal("closing the mod did not give back the install's context")
		}
	})
	t.Run("speakers", func(t *testing.T) {
		x := contextInspector(t)
		dir := writeEditorMod(t, t.TempDir(), editorModMissions)
		writeMissionMap(t, dir)
		start := speakerNumberStart("ambush")
		writeModText(t, dir, mod.SpeakersFile, speakerRecordText(start, speakerPictureFile(start)))
		if err := os.MkdirAll(filepath.Join(dir, "assets", "speakers"), 0o755); err != nil {
			t.Fatal(err)
		}
		speakerPNG(t, filepath.Join(dir, filepath.FromSlash(speakerPictureFile(start))), color.RGBA{R: 10, G: 200, B: 30, A: 255})
		res, err := modrt.Load([]mod.Entry{mod.Load(dir)}, "rom1-en", nil, modrt.Options{})
		if err != nil {
			t.Fatal(err)
		}
		records, _, err := mod.MergeSpeakers(res.Speakers)
		if err != nil || len(records) != 1 {
			t.Fatalf("records %v %v", records, err)
		}
		if err := x.SetMod(dir); err != nil || x.mod.contextIssue != "" {
			t.Fatalf("open: %v %q", err, x.mod.contextIssue)
		}
		e, ok := x.table.NPCCatalog.Entry(records[0].ID)
		if !ok || e.Mod != "ambush" || e.Name != "Karl" {
			t.Fatalf("catalog entry %+v %v", e, ok)
		}
	})
	t.Run("characters", func(t *testing.T) {
		x := contextInspector(t)
		dir := filepath.Join(t.TempDir(), "archer-girl")
		if err := os.CopyFS(dir, os.DirFS(filepath.Join("..", "modrt", "testdata", "mods", "archer-girl"))); err != nil {
			t.Fatal(err)
		}
		withMission(t, dir, mod.CharactersFile)
		// The archer edit, and guest-chain's sellsword in the catalog.
		edit, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(mod.CharactersFile)))
		if err != nil {
			t.Fatal(err)
		}
		key, err := os.ReadFile(filepath.Join("..", "modrt", "testdata", "mods", "guest-chain", filepath.FromSlash(mod.CharactersFile)))
		if err != nil {
			t.Fatal(err)
		}
		writeModText(t, dir, mod.CharactersFile, string(edit)+"\n"+string(key))
		own, err := os.ReadFile(filepath.Join(dir, "text", "en", "strings.toml"))
		if err != nil {
			t.Fatal(err)
		}
		writeModText(t, dir, "text/en/strings.toml", string(own)+"\"character.sellsword\" = \"Sellsword\"\n")
		res, err := modrt.Load([]mod.Entry{mod.Load(dir)}, "rom1-en", nil, modrt.Options{})
		if err != nil {
			t.Fatal(err)
		}
		_, want, _, err := mod.MergeCharacters(res.Characters, installCharacters(x.table))
		if err != nil {
			t.Fatal(err)
		}
		install := x.table
		if err := x.SetMod(dir); err != nil || x.mod.contextIssue != "" {
			t.Fatalf("open: %v %q", err, x.mod.contextIssue)
		}
		if len(want) != 1 || want[0].Key != "sellsword" || !reflect.DeepEqual(x.mod.catalog, want) || !reflect.DeepEqual(characterCatalog(x.table), want) {
			t.Fatalf("catalog %+v, want %+v", x.mod.catalog, want)
		}
		if x.table.Humans == install.Humans || len(x.table.Mods.Characters) != 1 {
			t.Fatal("the context does not hold the rows the game edits")
		}
	})
}

func TestEditorModContextFollowsSecondGameProfile(t *testing.T) {
	x := contextInspector(t)
	profile := base.Profile{Game: base.GameROM2, StraightCone: [5][]int32{2: {-1, -1, 0, 1, 2}}}
	x.archives.Base.Profile = profile

	// Build a second-game data.bin: widen the armor entry's raw block from 10
	// to 14 bytes so ROM1Layout refuses it and ROM2Layout accepts it.
	var db synth.DataBin
	db.Rows[synth.DataBinArmors] = []synth.DataBinRow{{Name: "Mail", Params: []int32{1}}}
	raw := db.Bytes()
	marker := []byte("Mail")
	at := bytes.Index(raw, marker)
	if at < 0 {
		t.Fatal("fixture: armor row missing")
	}
	// After name: u16 param count (2) + 1*i32 (4) + 10 raw bytes.
	insertAt := at + len(marker) + 2 + 4 + 10
	rom2DataBin := append(append(append([]byte(nil), raw[:insertAt]...), 0, 0, 0, 0), raw[insertAt:]...)

	x.archives.Containers.Overlay("world/data/data.bin", func() ([]byte, error) { return rom2DataBin, nil })
	x.archives.Containers.Overlay("world/data/itemname.pkt", func() ([]byte, error) { return make([]byte, 9), nil })
	x.archives.Containers.Overlay("main/text/note.txt", func() ([]byte, error) { return []byte("base"), nil })

	res := modrt.Result{
		Files: mod.FileData{
			Files: []mod.InstallFile{{
				Mod:     "test-mod",
				File:    "files/common/main/text/note.txt",
				Address: "main/text/note.txt",
				Kind:    mod.FileText,
				Bytes:   []byte("modded"),
			}},
		},
	}
	f, _, err := x.admittedFork(res, nil)
	if err != nil {
		t.Fatalf("admittedFork: %v", err)
	}
	if f == nil || f.Table == nil {
		t.Fatal("admittedFork returned no table")
	}
	if got := mapload.TableEdition(f.Table).Game; got != base.GameROM2 {
		t.Errorf("table game = %q, want %q", got, base.GameROM2)
	}
	if got := f.Table.Armors.EntryName(1); got != "Mail" {
		t.Errorf("Armors[1] = %q, want Mail", got)
	}
	if f.Table.ItemRecords == nil {
		t.Error("ItemRecords = nil, want parsed itemname.pkt")
	}
	if !reflect.DeepEqual(f.Table.Build.StraightCone, sim.StraightCone(profile.StraightCone)) {
		t.Errorf("StraightCone = %+v, want %+v", f.Table.Build.StraightCone, sim.StraightCone(profile.StraightCone))
	}
}

// The front end a mod is admitted on in the editor carries every field the
// launch's carries: both are the one builder's resources over the install's
// archives and table, so a font, sound bank or picture a later mod kind reads
// is set in the fork as it is at the launch. Each field of the fork is held
// exactly where the launch's, built over the same fixture install, is held.
func TestEditorForkCarriesEveryFieldTheLaunchSets(t *testing.T) {
	x := contextInspector(t)
	c, err := x.installCampaign()
	if err != nil {
		t.Fatal(err)
	}
	table := *x.table
	launch, _ := newInstallResources(installInputs{Root: x.archives.Root, Share: readInstallShare(x.archives),
		Defs: &Definitions{Table: &table}, Campaign: c})
	f, _, err := x.admittedFork(modrt.Result{}, nil)
	if err != nil || f == nil {
		t.Fatalf("admittedFork: %v", err)
	}
	fork, held := reflect.ValueOf(f.InstallResources), reflect.ValueOf(launch)
	for i := 0; i < held.NumField(); i++ {
		name := held.Type().Field(i).Name
		if held.Field(i).IsZero() != fork.Field(i).IsZero() {
			t.Errorf("%s: the launch's is zero %v, the fork's is zero %v", name, held.Field(i).IsZero(), fork.Field(i).IsZero())
		}
	}
}
