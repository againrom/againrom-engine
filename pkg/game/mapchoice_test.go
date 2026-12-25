package game

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/base"
	"againrom/pkg/formats/alm"
	"againrom/pkg/render/menu"
	"againrom/pkg/ui"
	"againrom/pkg/vfs"
	"againrom/pkg/words"
)

func synthFirstMap(t *testing.T, name string, word70, word74 uint32) []byte {
	t.Helper()
	b := synth.ALM(synth.ALMOptions{Width: 16, Height: 16, Name: name})
	// Record 0 payload begins immediately after the 20-byte file header and
	// 20-byte type-0 record header.
	payload := alm.FileHeaderSize + alm.RecordHeaderSize
	binary.LittleEndian.PutUint32(b[payload+alm.MetaWord70:], word70)
	binary.LittleEndian.PutUint32(b[payload+alm.MetaWord74:], word74)
	return b
}

func synthSecondMap(t *testing.T, name string, word84, level88 uint32) []byte {
	t.Helper()
	meta := make([]byte, 660)
	binary.LittleEndian.PutUint32(meta[0x00:], 16)
	binary.LittleEndian.PutUint32(meta[0x04:], 16)
	copy(meta[0x44:], []byte(name))
	binary.LittleEndian.PutUint32(meta[0x84:], word84)
	binary.LittleEndian.PutUint32(meta[alm.SecondMetaLevel:], level88)

	tiles := make([]byte, 2*16*16)
	alts := make([]byte, 16*16)

	var buf bytes.Buffer
	var fh [alm.FileHeaderSize]byte
	binary.LittleEndian.PutUint32(fh[alm.FileMagicAt:], 0x0052374D)
	binary.LittleEndian.PutUint32(fh[alm.FileHeaderLength:], alm.FileHeaderSize)
	binary.LittleEndian.PutUint32(fh[alm.FileRecordCount:], 3)
	binary.LittleEndian.PutUint32(fh[alm.FileFormatVersion:], 1600)
	buf.Write(fh[:])

	writeRec := func(typeID, declared uint32, payload []byte) {
		var rh [alm.RecordHeaderSize]byte
		binary.LittleEndian.PutUint32(rh[alm.RecordTag:], 5)
		binary.LittleEndian.PutUint32(rh[alm.RecordHeaderLength:], alm.RecordHeaderSize)
		binary.LittleEndian.PutUint32(rh[alm.RecordPayloadSize:], declared)
		binary.LittleEndian.PutUint32(rh[alm.RecordTypeID:], typeID)
		buf.Write(rh[:])
		buf.Write(payload)
	}
	writeRec(alm.TypeMeta, 644, meta)
	writeRec(alm.TypeTiles, uint32(len(tiles)), tiles)
	writeRec(alm.TypeAltitude, uint32(len(alts)), alts)
	return buf.Bytes()
}

func snapshotDir(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		out[e.Name()] = b
	}
	return out
}

func syntheticFrontForMapChoice(t *testing.T, profileID, lang, dir string, extra []MapEntry) (*FrontEnd, *ui.App) {
	t.Helper()
	profile, ok := base.Find(profileID)
	if !ok {
		t.Fatalf("missing profile %s", profileID)
	}
	loose, err := vfs.Open(nil, []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	dm, err := DirMaps(dir, loose)
	if err != nil {
		t.Fatal(err)
	}
	maps := append(BuildMapList(dm, nil), extra...)
	f := &FrontEnd{
		InstallResources: InstallResources{
			Archives: &Archives{Base: base.Match{Profile: profile}},
			Maps:     maps,
		},
	}
	f.Words.Engine = words.For(lang)
	app := ui.NewApp("map choice", &menu.Assets{}, MapPickerRows(maps, 0, "", false), nil)
	app.Layout(640, 480)
	return f, app
}

func TestMultiplayerMapChoiceFiltersFirstGameAndCountsBadFiles(t *testing.T) {
	dir := t.TempDir()
	write := func(rel string, data []byte) {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("single0.alm", synthFirstMap(t, "Solo Zero", 0, 1))
	write("single1.alm", synthFirstMap(t, "Solo One", 1, 2))
	write("multi2.alm", synthFirstMap(t, "Duel", 2, 3))
	write("multi4.alm", synthFirstMap(t, "Arena", 4, 5))
	write("corrupt.alm", []byte("not an alm map"))
	trunc := synthFirstMap(t, "Cut", 4, 2)
	write("truncated.alm", trunc[:len(trunc)-40])
	write("sub/nested.alm", synthFirstMap(t, "Nested", 4, 1))
	write("readme.txt", []byte("ignored"))

	before := snapshotDir(t, dir)

	kept, failed, err := MultiplayerMapsFromDir(dir, MultiplayerMapRuleOf(base.GameROM1))
	if err != nil {
		t.Fatal(err)
	}
	if failed != 2 {
		t.Fatalf("failed = %d, want 2 bad maps counted", failed)
	}
	var sources []string
	for _, e := range kept {
		sources = append(sources, e.Source)
	}
	if want := []string{"multi2.alm", "multi4.alm"}; !reflect.DeepEqual(sources, want) {
		t.Fatalf("first-game multiplayer maps = %v, want %v", sources, want)
	}

	// Campaign archive and mission rows mixed into f.Maps are never listed.
	extra := []MapEntry{
		{Source: "10.alm", FromArchive: true, Word70: 4},
		{Source: "10.alm", Mission: 10, Word70: 4},
	}
	f, app := syntheticFrontForMapChoice(t, base.ROM1EN, "english", dir, extra)
	var chosen ui.MapChoiceResult
	if bad := f.OpenMultiplayerMapChoice(app, ui.ScreenMenu, func(res ui.MapChoiceResult) { chosen = res }); bad != 2 {
		t.Fatalf("OpenMultiplayerMapChoice failed = %d, want 2", bad)
	}
	rows := app.HeadlessRows()
	if len(rows) != 2 || rows[0].Text != "multi2.alm - Duel" || rows[1].Text != "multi4.alm - Arena" {
		t.Fatalf("first-game rows = %+v, want Duel and Arena without level text", rows)
	}
	if err := app.HeadlessKey("down"); err != nil {
		t.Fatal(err)
	}
	if err := app.HeadlessKey("enter"); err != nil {
		t.Fatal(err)
	}
	if app.Screen() != ui.ScreenMenu || !chosen.OK || chosen.Chosen != "multi4.alm" {
		t.Fatalf("Ok returned screen=%v res=%+v, want ScreenMenu multi4.alm", app.Screen(), chosen)
	}

	chosen = ui.MapChoiceResult{Chosen: "stale", OK: true}
	f.OpenMultiplayerMapChoice(app, ui.ScreenMenu, func(res ui.MapChoiceResult) { chosen = res })
	if err := app.HeadlessKey("escape"); err != nil {
		t.Fatal(err)
	}
	if app.Screen() != ui.ScreenMenu || chosen.OK || chosen.Chosen != "" {
		t.Fatalf("Cancel returned screen=%v res=%+v, want ScreenMenu none", app.Screen(), chosen)
	}
	if after := snapshotDir(t, dir); !reflect.DeepEqual(before, after) {
		t.Fatal("map choice modified files in the map directory")
	}
}

func TestMultiplayerMapChoiceListsSecondGameWithLevelAndCountsBadFiles(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, data []byte) {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("low0.alm", synthSecondMap(t, "Valley", 0, 1))
	write("low1.alm", synthSecondMap(t, "Fort", 1, 3))
	write("high2.alm", synthSecondMap(t, "Keep", 2, 1))
	write("high4.alm", synthSecondMap(t, "Citadel", 4, 5))
	write("broken.alm", []byte("bad bytes"))

	before := snapshotDir(t, dir)

	kept, failed, err := MultiplayerMapsFromDir(dir, MultiplayerMapRuleOf(base.GameROM2))
	if err != nil {
		t.Fatal(err)
	}
	if failed != 1 {
		t.Fatalf("failed = %d, want 1", failed)
	}
	var sources []string
	for _, e := range kept {
		sources = append(sources, e.Source)
	}
	if want := []string{"high2.alm", "high4.alm"}; !reflect.DeepEqual(sources, want) {
		t.Fatalf("second-game multiplayer maps = %v, want %v", sources, want)
	}

	for _, tc := range []struct {
		id, lang string
		wantRows []string
	}{
		{
			base.ROM2EN, "english",
			[]string{"Keep\t16x16\tEasy", "Citadel\t16x16\tLevel 5"},
		},
		{
			base.ROM2RU, "russian",
			[]string{"Keep\t16x16\tЛегкий", "Citadel\t16x16\tУровень 5"},
		},
	} {
		t.Run(tc.id, func(t *testing.T) {
			f, app := syntheticFrontForMapChoice(t, tc.id, tc.lang, dir, nil)
			var chosen ui.MapChoiceResult
			if bad := f.OpenMultiplayerMapChoice(app, ui.ScreenMenu, func(res ui.MapChoiceResult) { chosen = res }); bad != 1 {
				t.Fatalf("failed = %d, want 1", bad)
			}
			rows := app.HeadlessRows()
			if len(rows) != len(tc.wantRows) {
				t.Fatalf("rows = %+v, want %v", rows, tc.wantRows)
			}
			for i, want := range tc.wantRows {
				if rows[i].Text != want {
					t.Errorf("row %d = %q, want %q", i, rows[i].Text, want)
				}
			}
			if err := app.HeadlessKey("down"); err != nil {
				t.Fatal(err)
			}
			if err := app.HeadlessKey("enter"); err != nil {
				t.Fatal(err)
			}
			if app.Screen() != ui.ScreenMenu || !chosen.OK || chosen.Chosen != "high4.alm" {
				t.Fatalf("Ok returned screen=%v res=%+v, want high4.alm", app.Screen(), chosen)
			}

			chosen = ui.MapChoiceResult{Chosen: "stale", OK: true}
			f.OpenMultiplayerMapChoice(app, ui.ScreenMenu, func(res ui.MapChoiceResult) { chosen = res })
			if err := app.HeadlessKey("escape"); err != nil {
				t.Fatal(err)
			}
			if app.Screen() != ui.ScreenMenu || chosen.OK || chosen.Chosen != "" {
				t.Fatalf("Cancel returned screen=%v res=%+v, want none", app.Screen(), chosen)
			}
		})
	}
	if after := snapshotDir(t, dir); !reflect.DeepEqual(before, after) {
		t.Fatal("map choice modified files in the map directory")
	}

	// Map size subtracts the 16-tile border (MENU-067) and levels 1..4 use the
	// localized difficulty names.
	for _, tc := range []struct {
		w, h int
		want string
	}{
		{256, 256, "240x240"},
		{144, 144, "128x128"},
		{80, 80, "64x64"},
	} {
		if got := mapSizeText(tc.w, tc.h); got != tc.want {
			t.Errorf("mapSizeText(%d, %d) = %q, want %q", tc.w, tc.h, got, tc.want)
		}
	}
}

func TestMultiplayerMapChoiceWordsFollowInstallLanguage(t *testing.T) {
	for _, tc := range []struct {
		id, lang                string
		title, ok, cancel, none string
		colN, colS, colL        string
		chat, players           string
		levels                  [4]string
	}{
		{base.ROM1EN, "english", "Select Map", "OK", "Cancel", "No maps", "Map name", "Size", "Level", "Chat", "Players", [4]string{"Easy", "Medium", "Hard", "Horror!"}},
		{base.ROM1RU, "russian", "Выбор карты", "ОК", "Отмена", "Нет карт", "Название карты", "Размер", "Уровень", "Чат", "Игроки", [4]string{"Легкий", "Средний", "Сложный", "Ужас!"}},
		{base.ROM2EN, "english", "Select map to play", "OK", "Cancel", "No maps", "Map name", "Size", "Level", "Chat", "Players", [4]string{"Easy", "Medium", "Hard", "Horror!"}},
		{base.ROM2RU, "russian", "Выбор карты", "ОК", "Отмена", "Нет карт", "Название карты", "Размер", "Уровень", "Чат", "Игроки", [4]string{"Легкий", "Средний", "Сложный", "Ужас!"}},
	} {
		profile, ok := base.Find(tc.id)
		if !ok {
			t.Fatalf("missing profile %s", tc.id)
		}
		f := &FrontEnd{InstallResources: InstallResources{Archives: &Archives{Base: base.Match{Profile: profile}}}}
		f.Words.Engine = words.For(tc.lang)
		want := ui.MapChoiceWords{
			Extras:   tc.id == base.ROM2EN || tc.id == base.ROM2RU,
			Title:    encodeEngineWord(tc.title, 0),
			OK:       encodeEngineWord(tc.ok, 0),
			Cancel:   encodeEngineWord(tc.cancel, 0),
			Empty:    encodeEngineWord(tc.none, 0),
			ColName:  encodeEngineWord(tc.colN, 0),
			ColSize:  encodeEngineWord(tc.colS, 0),
			ColLevel: encodeEngineWord(tc.colL, 0),
			Chat:     encodeEngineWord(tc.chat, 0),
			Players:  encodeEngineWord(tc.players, 0),
		}
		if tc.id == base.ROM2RU {
			want.RefusedText = "~"
		}
		if got := f.mapChoiceWords(); got != want {
			t.Errorf("%s: words = %+v, want %+v", tc.id, got, want)
		}
		if got := f.mapChoiceLevelWords(); got != tc.levels {
			t.Errorf("%s: levels = %+v, want %+v", tc.id, got, tc.levels)
		}
		// The install's own words are in its font's bytes, the rows in UTF-8.
		for i, w := range tc.levels {
			f.Words.MapLevels[i] = encodeEngineWord(w, 0)
		}
		if got := f.mapChoiceLevelWords(); got != tc.levels {
			t.Errorf("%s: the install's levels = %+v, want %+v", tc.id, got, tc.levels)
		}
		if level := f.Words.Engine.Text("mapchoice.level"); !strings.Contains(level, "%d") {
			t.Errorf("%s: mapchoice.level = %q, want %%d placeholder", tc.id, level)
		}
	}
}

// The connection boxes' titles, prompt, list heads and buttons are the
// dialogs table's lines, and the protocol row is the word given; a table
// without a line leaves that word to the box's default.
func TestConnectionWordsAreTheDialogsTableLines(t *testing.T) {
	src := installFixture{DialogsTextPath: textFile(152, map[int]string{0: "ok", 1: "cancel", 83: "games", 85: "players",
		86: "create", 87: "join", 116: "prompt#two", 142: "create or join", 146: "select", 149: "settings"})}
	got := connectionWordsOf(LoadTextTable(src, DialogsTextPath, TextCode{}), "row")
	want := ui.ConnectionWords{Select: "select", Protocol: "row", Settings: "settings", Prompt: "prompt#two",
		CreateOrJoin: "create or join", Games: "games", Players: "players", Join: "join", Create: "create", OK: "ok", Cancel: "cancel"}
	if got != want {
		t.Fatalf("words %+v, want %+v", got, want)
	}
	if got := connectionWordsOf(nil, "row"); got != (ui.ConnectionWords{Protocol: "row"}) {
		t.Fatalf("no table gives %+v", got)
	}
	for _, lang := range []string{"english", "russian"} {
		if words.For(lang).Text("connect.protocol") == "" {
			t.Errorf("%s: no protocol row word", lang)
		}
	}
}
