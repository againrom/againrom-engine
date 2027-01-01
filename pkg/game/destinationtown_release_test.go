package game

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/ui"
)

func TestReleaseSecondKaargPlace(t *testing.T) {
	base := secondGameFront(t)
	dump, err := base.WriteBaseDump(filepath.Join(t.TempDir(), "base-dump"))
	if err != nil {
		t.Fatal(err)
	}
	var tables []byte
	for _, e := range secondBook().catalog.Towns {
		tables = fmt.Appendf(tables, "[[town]]\nid = %d\ndescription = \"assets/towns/%s.json\"\n", e.ID, e.Description)
	}
	writeFileAll(t, filepath.Join(dump.Dir, "data", "towns.toml"), tables)
	if _, err := launchModsOn(t, base, dump.Dir, dump.Base); err != nil {
		t.Fatal(err)
	}

	const rows = `[[town]]
id = 2
name = "Port"
map-point = { point = [333, 267], rect = [320, 250, 32, 32] }
picture = "assets/towns/lamp.png"
description = "assets/towns/port.json"
`
	root := t.TempDir()
	writeInnMod(t, root, "port", rows)
	dir := filepath.Join(root, "port")
	var data map[string]any
	if err := json.Unmarshal(rom2Town2JSON, &data); err != nil {
		t.Fatal(err)
	}
	data["host"].(map[string]any)["header-prefix"] = "Harbour"
	track := secondTownDescription(1).Music.Track
	data["host"].(map[string]any)["track-source"] = "description"
	data["music"].(map[string]any)["track"] = track
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	writeFileAll(t, filepath.Join(dir, "assets", "towns", "port.json"), raw)
	lamp := image.NewRGBA(image.Rect(0, 0, 9, 12))
	lamp.Set(4, 4, image.White)
	writeFramePNG(t, filepath.Join(dir, "assets", "towns", "lamp.png"), lamp)
	prepare := func(f *FrontEnd) {
		t.Helper()
		if _, err := launchModsOn(t, f, dir, f.Archives.BaseID()); err != nil {
			t.Fatal(err)
		}
	}
	kaarg := partyPlace{placeTown, 2}
	open := func(f *FrontEnd) (*ui.App, *townScreen) {
		t.Helper()
		app := f.App("port")
		app.Layout(640, 480)
		screen := f.TownScreen().(*townScreen)
		app.SetTown(screen)
		secondLaterChoose(t, app, "new game")
		c := f.Town.second
		c.current, c.available, c.bank[768] = partyPlace{}, []partyPlace{kaarg, secondMission(21)}, 30
		c.openMap(secondMission(10))
		screen.WorldMapHover(image.Pt(333, 267), true)
		return app, screen
	}
	plain := func() []byte {
		_, screen := open(secondGameFront(t))
		v := screen.WorldMapView()
		want, ok := worldMapDescriptions["rom2"].point(placeTown, 2)
		if !ok || v.Problem != "" || v.Missions[0].Anchor != want || !v.Missions[0].MarkerAt.TopLeft {
			t.Fatal("plain town marker changed")
		}
		return ui.ComposeWorldMap(v).Pix
	}
	before := plain()
	f := secondGameFront(t)
	prepare(f)
	app, screen := open(f)
	at := image.Pt(333, 267)
	v := screen.WorldMapView()
	if v.Hovered != 0 || v.Text == nil || v.Text.Name != "Port" || len(v.Route) == 0 || v.Route[len(v.Route)-1] != at {
		t.Fatal("missing port or preview", v.Problem)
	}
	if m := v.Missions[0]; m.Anchor != at || m.Marker == nil || m.Marker.Bounds() != lamp.Bounds() || m.MarkerAt.TopLeft {
		t.Fatal("wrong port picture")
	}
	screen.WorldMapClick(at)
	if travel := screen.WorldMapView(); travel.Selected != 0 || travel.Missions[0].Marker != nil {
		t.Fatal("travel kept a marker")
	}
	for tick := 0; tick < 400 && screen.AtWorldMap(); tick++ {
		screen.WorldMapTick()
	}
	square := func(s *townScreen) {
		t.Helper()
		if !s.AtTownSquare() || s.Header() != "Harbour: town 2" || s.state().current != kaarg {
			t.Fatal("wrong square", s.Header())
		}
		if got, ok := s.TownMusicTrack(); !ok || got != track {
			t.Fatalf("square track %q, want %q", got, track)
		}
		s.TownSquareActive(true)
	}
	square(screen)
	secondLaterChoose(t, app, "TAVERN")
	screen.TownSquareActive(true)
	if screen.Header() != "Harbour: tavern" || len(secondInnRows(screen)) == 0 {
		t.Fatal("inn did not open")
	}
	secondLaterChoose(t, app, secondInnExit)
	secondShopActivate(t, f, app, "SHOP")
	if !screen.AtTownShop() || screen.Header() != "Harbour: shop" {
		t.Fatal("shop did not open")
	}
	screen.CloseTip()
	if err := app.HeadlessKey("escape"); err != nil {
		t.Fatal(err)
	}
	square(screen)
	out := t.TempDir()
	saved := secondTownNamedSave(t, f, app, out, "Port")
	tail := townFieldsDoc(t, saved).SecondTail
	if tail == nil || len(tail.Locations) == 0 || tail.Locations[0].ID != 2 || tail.Locations[0].Kind != placeTown {
		t.Fatal("missing town location")
	}
	for i, want := range []uint32{370, 305, 370, 305} {
		if got := binary.LittleEndian.Uint32(tail.Locations[0].Raw[4*i:]); got != want {
			t.Fatalf("town coordinate %d = %d, want %d", i, got, want)
		}
	}
	cold, loaded := secondTownCold(t, out, secondSaveFile(t, out, "Port"), prepare)
	again := cold.TownScreen().(*townScreen)
	loaded.SetTown(again)
	square(again)
	secondLaterChoose(t, loaded, "GATES")
	if !again.AtWorldMap() || again.WorldMapView().Position != at {
		t.Fatal("gates lost the moved town")
	}
	if !bytes.Equal(before, plain()) {
		t.Fatal("the mod changed the plain map")
	}
}

// secondTopicTalk plays the inn talk of record npc about topic to its end and
// answers its first words.
func secondTopicTalk(t *testing.T, app *ui.App, s *townScreen, npc, topic int) string {
	t.Helper()
	body := secondTopicOpen(t, s, npc, topic)
	secondInnNotice(t, app)
	return body
}

// secondTopicOpen opens the inn talk of record npc about topic and answers its
// first words. Two talks of one record share a caption, so the seat is chosen
// by its topic.
func secondTopicOpen(t *testing.T, s *townScreen, npc, topic int) string {
	t.Helper()
	seats, _ := s.innPageSeats()
	at := slices.IndexFunc(seats, func(v innSeat) bool { return v.word.npc == npc && v.word.topic == topic })
	if at < 0 {
		t.Fatalf("npc %d does not speak of %d: %v", npc, topic, secondInnRows(s))
	}
	s.SelectTownSquare(at + 1)
	s.ActivateTownSquare(at + 1)
	body, open := s.dialogueBody()
	if !open {
		t.Fatalf("the talk of npc %d about %d did not open", npc, topic)
	}
	return body
}

// secondTopics are the topics the inn page seats record npc for.
func secondTopics(s *townScreen, npc int) []int {
	var out []int
	seats, _ := s.innPageSeats()
	for _, v := range seats {
		if v.word.npc == npc {
			out = append(out, v.word.topic)
		}
	}
	return out
}

func TestReleaseSecondKaargMod(t *testing.T) {
	plain, _, _, _ := secondTownTwo(t)
	save := func() []byte {
		t.Helper()
		s, _, err := plain.Snapshot(false)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := plain.ExportCurrentSave(s, "Port")
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	current := save()
	plain.Town.camp = Campaign{}
	if !bytes.Equal(current, save()) {
		t.Fatal("the installed campaign changed the plain town save")
	}

	dir := filepath.Join(t.TempDir(), "kaarg")
	if err := os.CopyFS(dir, os.DirFS("../../docs/mods/examples/kaarg")); err != nil {
		t.Fatal(err)
	}
	writeFileAll(t, filepath.Join(dir, "maps", "jetty.alm"), secondMissionMap(128, 128))
	writeFileAll(t, filepath.Join(dir, "data", "missions.toml"), []byte(`[[mission]]
kind = "campaign"
key = "jetty"
number = 33
map = "maps/jetty.alm"
map-point = { point = [300, 300], rect = [290, 290, 20, 20] }
Payment = 37
`))
	path := filepath.Join(dir, "data", "towns.toml")
	rows, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	writeFileAll(t, path, append(rows, `
[[inn]]
topic = 31
npc = 2108
off = true

[[inn]]
topic = 33
npc = 2108
kind = 3
town = 2
stages = [30]
talk = "jetty"
when = [{ companion = "npc22", in = "met" }]
`...))
	writeFileAll(t, filepath.Join(dir, "dialogs", "jetty.toml"), []byte(`[[node]]
id = 1
en = "Guard the jetty."
ru = "Охраняйте пристань."
`))
	prepare := func(f *FrontEnd) {
		t.Helper()
		if _, err := launchModsOn(t, f, dir, f.Archives.BaseID()); err != nil {
			t.Fatal(err)
		}
	}
	f := secondGameFront(t)
	prepare(f)
	_, app, screen, _ := secondTownTwoOf(t, f)
	card := func(f *FrontEnd) {
		t.Helper()
		name, brief := "Lantern Port", "A lamp burns for every ship still at sea."
		if f.Archives.BaseID() == "rom2-ru" {
			name, brief = "Порт Огней", "На берегу горит фонарь за каждый корабль в море."
		}
		got, text := f.worldMapAssets().worldMapRecordText(&f.InstallResources, "2", 2)
		if got != EncodeModLines(name, f.textSelector()) || text != EncodeModLines(brief, f.textSelector()) {
			t.Fatalf("map: %q, %q", got, text)
		}
	}
	card(f)
	secondLaterChoose(t, app, "TAVERN")
	screen.TownSquareActive(true)
	check := func(joined bool) {
		t.Helper()
		rows := secondInnRows(screen)
		for _, talk := range []string{"TALK 2110", "TALK 2108"} {
			if slices.Contains(rows, talk) != joined {
				t.Fatalf("joined %v: %s in %v", joined, talk, rows)
			}
		}
	}
	check(false)
	secondPageTalk(t, f, app, "TALK 22")
	check(true)
	secondTopicTalk(t, app, screen, 2110, 120)
	check(true)
	secondLaterChoose(t, app, "TALK 2108")
	if !bytes.Contains(f.Town.talk.payload, []byte(": 37")) {
		t.Fatalf("offer: %q", f.Town.talk.payload)
	}
	secondInnNotice(t, app)
	if !f.Town.second.has(secondMission(33)) {
		t.Fatal("the talk did not open the jetty")
	}
	if err := app.HeadlessKey("escape"); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	raw := secondTownNamedSave(t, f, app, out, "Port")
	actions := townLeaf(t, raw, sav.NativeActionsPath)
	if len(actions) == 0 || f.Town.Chapter() != 0 || bytes.Contains(actions, []byte(`"OfferLabels"`)) {
		t.Fatalf("bank town actions before load: %.300q", actions)
	}
	cold, loaded := secondTownCold(t, out, secondSaveFile(t, out, "Port"), prepare)
	again := secondTownNamedSave(t, cold, loaded, t.TempDir(), "Port")
	if got := townLeaf(t, again, sav.NativeActionsPath); cold.Town.Chapter() != 0 || !bytes.Equal(got, actions) {
		t.Fatalf("bank town actions after load: %.300q, want %.300q", got, actions)
	}
	card(cold)
	if !cold.Town.second.has(secondMission(33)) || cold.Town.campaignPayment(33) != 37 || !slices.Contains(secondCarriedIdentities(cold), 22) {
		t.Fatal("cold load lost the mission, payment or companion")
	}
	before := cold.Town.Gold()
	for pass := 1; pass <= 2; pass++ {
		c := cold.Town.second
		c.current = secondMission(33)
		w := secondGameScriptWorld(t, nil, nil)
		w.SetROM2ScenarioState(c.bank)
		if line := bankComplete(cold, winInput{n: 33, w: w}, &winState{}); line != "" || cold.Town.Gold() != before+37 {
			t.Fatalf("win %d: %s, gained %d", pass, line, cold.Town.Gold()-before)
		}
	}
}

// Two jobs of one NPC record come in turn, the second in the visit that takes
// the first; the first lasts one main mission and leaves the map when mission
// 30 is won, in a mission a cold load opened, and the second stays.
func TestReleaseSecondInnJobsTakeTurnsAndTheFirstLeavesTheMap(t *testing.T) {
	root := t.TempDir()
	writeInnMod(t, root, "pier", `[[inn]]
topic = 31
npc = 2108
off = true

[[inn]]
mission = "pier"
npc = 2108
town = 2
stages = [30, 40]
order = 2
talk = "pier"

[[inn]]
mission = "jetty"
npc = 2108
town = 2
stages = [30]
order = 1
lasts = 1
talk = "jetty"
`)
	dir := filepath.Join(root, "pier")
	rows := ""
	for name, n := range map[string]int{"jetty": 33, "pier": 35} {
		writeFileAll(t, filepath.Join(dir, "maps", name+".alm"), secondMissionMap(128, 128))
		writeFileAll(t, filepath.Join(dir, "dialogs", name+".toml"), fmt.Appendf(nil, "[[node]]\nid = 1\nen = %q\nru = %q\n", "Guard the "+name+".", "Guard the "+name+"."))
		rows += fmt.Sprintf("[[mission]]\nkind = \"campaign\"\nkey = %q\nnumber = %d\nmap = \"maps/%s.alm\"\nmap-point = { point = [%d, 300], rect = [%d, 290, 20, 20] }\n", name, n, name, n*10, n*10-10)
	}
	writeFileAll(t, filepath.Join(dir, "data", "missions.toml"), []byte(rows))
	prepare := func(f *FrontEnd) {
		t.Helper()
		if _, err := launchModsOn(t, f, dir, f.Archives.BaseID()); err != nil {
			t.Fatal(err)
		}
	}
	f := secondGameFront(t)
	prepare(f)
	_, app, screen, _ := secondTownTwoOf(t, f)
	speaks := func(s *townScreen, want ...int) {
		t.Helper()
		if got := secondTopics(s, 2108); !slices.Equal(got, want) {
			t.Fatalf("npc 2108 speaks of %v, want %v", got, want)
		}
	}
	secondLaterChoose(t, app, "TAVERN")
	screen.TownSquareActive(true)
	speaks(screen, 33)
	if body := secondTopicTalk(t, app, screen, 2108, 33); !strings.Contains(body, "Guard the jetty.") {
		t.Fatalf("the first job says %q", body)
	}
	speaks(screen, 35)
	if err := app.HeadlessKey("escape"); err != nil || !screen.AtTownSquare() {
		t.Fatal("the page did not close", err)
	}
	out := t.TempDir()
	secondTownNamedSave(t, f, app, out, "Jobs")

	cold, loaded := secondTownCold(t, out, secondSaveFile(t, out, "Jobs"), prepare)
	again := cold.TownScreen().(*townScreen)
	loaded.SetTown(again)
	again.TownSquareActive(true)
	secondLaterChoose(t, loaded, "TAVERN")
	again.TownSquareActive(true)
	speaks(again, 35)
	if body := secondTopicTalk(t, loaded, again, 2108, 35); !strings.Contains(body, "Guard the pier.") {
		t.Fatalf("the second job says %q", body)
	}
	c := cold.Town.second
	if !c.has(secondMission(33)) || !c.has(secondMission(35)) {
		t.Fatalf("the map holds %v", c.available)
	}
	if !c.has(secondMission(30)) {
		c.available = append(c.available, secondMission(30))
	}
	// A mission a load opened has no town screen behind it.
	c.current, c.offers = secondMission(30), nil
	w := secondGameScriptWorld(t, nil, nil)
	w.SetROM2ScenarioState(c.bank)
	if line := bankComplete(cold, winInput{n: 30, w: w}, &winState{}); line != "" || c.bank[768] != 40 {
		t.Fatalf("the win: %s, stage %d", line, c.bank[768])
	}
	if c.has(secondMission(33)) || !c.has(secondMission(35)) || cold.Offered == 33 {
		t.Fatalf("after mission 30 the map holds %v and offers %d", c.available, cold.Offered)
	}
}

// In the inn of town 2 one record speaks of two topics and one of them plays
// once: heard, it is gone from the open page, from the next visit and from a
// cold load, and the other stays. A mission the mod's row names by its key is
// handed out, reached and won.
func TestReleaseSecondInnTalkPlaysOnceAndGivesAMissionByKey(t *testing.T) {
	root := t.TempDir()
	writeInnMod(t, root, "pier", `[[inn]]
topic = 39
npc = 2110
town = 2
stages = [30]
talk = "tide"

[[inn]]
topic = 120
npc = 2110
town = 2
stages = [30]
talk = "song"
once = true

[[inn]]
topic = 31
npc = 2108
off = true

[[inn]]
mission = "jetty"
npc = 2108
town = 2
stages = [30]
talk = "guard"
`)
	dir := filepath.Join(root, "pier")
	writeFileAll(t, filepath.Join(dir, "maps", "jetty.alm"), secondMissionMap(128, 128))
	writeFileAll(t, filepath.Join(dir, "data", "missions.toml"), []byte(`[[mission]]
kind = "campaign"
key = "jetty"
number = 33
map = "maps/jetty.alm"
map-point = { point = [300, 300], rect = [290, 290, 20, 20] }
Payment = 37
`))
	for name, words := range map[string]string{"tide": "The tide turns.", "song": "One song, one time.", "guard": "Guard the jetty."} {
		writeFileAll(t, filepath.Join(dir, "dialogs", name+".toml"), fmt.Appendf(nil, "[[node]]\nid = 1\nen = %q\nru = %q\n", words, words))
	}
	prepare := func(f *FrontEnd) {
		t.Helper()
		if _, err := launchModsOn(t, f, dir, f.Archives.BaseID()); err != nil {
			t.Fatal(err)
		}
	}
	f := secondGameFront(t)
	prepare(f)
	_, app, screen, _ := secondTownTwoOf(t, f)
	enter := func(app *ui.App, s *townScreen, want ...int) {
		t.Helper()
		secondLaterChoose(t, app, "TAVERN")
		s.TownSquareActive(true)
		if got := secondTopics(s, 2110); !slices.Equal(got, want) {
			t.Fatalf("npc 2110 speaks of %v, want %v", got, want)
		}
	}
	leave := func() {
		t.Helper()
		if err := app.HeadlessKey("escape"); err != nil || !screen.AtTownSquare() {
			t.Fatal("the page did not close", err)
		}
	}
	enter(app, screen, 39, 120)
	if len(f.Town.reports) != 0 {
		t.Fatalf("an unheard talk is marked: %+v", f.Town.reports)
	}
	if body := secondTopicTalk(t, app, screen, 2110, 120); !strings.Contains(body, "One song, one time.") {
		t.Fatalf("the once talk says %q", body)
	}
	if got := secondTopics(screen, 2110); !slices.Equal(got, []int{39}) {
		t.Fatalf("on the open page npc 2110 speaks of %v", got)
	}
	leave()
	enter(app, screen, 39)
	if body := secondTopicTalk(t, app, screen, 2110, 39); !strings.Contains(body, "The tide turns.") {
		t.Fatalf("the other talk says %q", body)
	}
	leave()
	heard := modReportStore{"pier": {{Talk: "topic 120 npc 2110", Played: true}}}
	out := t.TempDir()
	if _, mark := savedMark(t, secondTownNamedSave(t, f, app, out, "Pier")); !reflect.DeepEqual(mark.Reports, heard) {
		t.Fatalf("the mod mark holds reports %+v", mark.Reports)
	}

	cold, loaded := secondTownCold(t, out, secondSaveFile(t, out, "Pier"), prepare)
	again := cold.TownScreen().(*townScreen)
	loaded.SetTown(again)
	again.TownSquareActive(true)
	enter(loaded, again, 39)
	if body := secondTopicTalk(t, loaded, again, 2110, 39); !strings.Contains(body, "The tide turns.") {
		t.Fatalf("after LOAD the other talk says %q", body)
	}
	if body := secondTopicTalk(t, loaded, again, 2108, 33); !strings.Contains(body, "Guard the jetty.") {
		t.Fatalf("the mission talk says %q", body)
	}
	c, before := cold.Town.second, cold.Town.Gold()
	if !c.has(secondMission(33)) {
		t.Fatal("the talk did not hand the jetty out")
	}
	c.current = secondMission(33)
	w := secondGameScriptWorld(t, nil, nil)
	w.SetROM2ScenarioState(c.bank)
	if line := bankComplete(cold, winInput{n: 33, w: w}, &winState{}); line != "" || cold.Town.Gold() != before+37 {
		t.Fatalf("the win: %s, gained %d", line, cold.Town.Gold()-before)
	}
}

// The example lantern adds a fourth town to the installed second game: the win
// of mission 20 puts it on the world map, the party travels there and back, its
// shop draws by record 1, its talk is heard once, and a save made on its square
// opens there again, or in Kaarg without the mod.
func TestReleaseSecondLanternTown(t *testing.T) {
	prepare := func(f *FrontEnd) {
		t.Helper()
		if _, err := launchModsOn(t, f, filepath.Join("..", "..", "docs", "mods", "examples", "lantern"), f.Archives.BaseID()); err != nil {
			t.Fatal(err)
		}
	}
	f := secondGameFront(t)
	prepare(f)
	if line, err := f.AdvanceLine(20); err != nil || !strings.Contains(line, "opens the world map: ") || !strings.HasSuffix(line, ", town 4") {
		t.Fatalf("the check of mission 20 says %q (%v)", line, err)
	}
	f = secondGameFront(t)
	prepare(f)
	_, app, s, _ := secondTownTwoOf(t, f)
	c, lantern := f.Town.second, secondTown(4)
	c.current, c.available, c.bank[768] = secondMission(20), []partyPlace{secondMission(20), secondTown(2)}, 20
	w := secondGameScriptWorld(t, nil, nil)
	w.SetROM2ScenarioState(c.bank)
	if line := bankComplete(f, winInput{n: 20, w: w}, &winState{}); line != "" || c.has(lantern) {
		t.Fatalf("the win of mission 20: %q, the list %v", line, c.available)
	}
	at := slices.IndexFunc(s.WorldMapView().Missions, func(m ui.WorldMapMission) bool { return m.Kind == placeTown && m.Number == 4 })
	if at < 0 || s.WorldMapView().Missions[at].Anchor != image.Pt(333, 267) {
		t.Fatalf("the map after the win shows %+v", s.WorldMapView().Missions)
	}
	secondLaterChoose(t, app, "town 4")
	if c.current != lantern || !s.AtTownSquare() || c.shop.location != 1 || !slices.ContainsFunc(c.shop.shelves[:], func(shelf []ShopItem) bool { return len(shelf) != 0 }) {
		t.Fatalf("the party is at %v, the shop draws by record %d", c.current, c.shop.location)
	}
	if track, ok := s.TownMusicTrack(); !ok || track != "b16.wav" {
		t.Fatalf("the square plays %q", track)
	}
	secondLaterChoose(t, app, "TAVERN")
	s.TownSquareActive(true)
	if rows := secondTopics(s, 2110); !slices.Equal(rows, []int{120}) {
		t.Fatalf("npc 2110 speaks of %v", rows)
	}
	secondTopicTalk(t, app, s, 2110, 120)
	if rows := secondTopics(s, 2110); len(rows) != 0 {
		t.Fatalf("the talk is offered again: %v", rows)
	}
	secondLaterChoose(t, app, "EXIT", "GATES", "town 2")
	if c.current != secondTown(2) {
		t.Fatalf("the way back ends at %v", c.current)
	}
	secondLaterChoose(t, app, "GATES", "town 4")
	out := t.TempDir()
	raw := secondTownNamedSave(t, f, app, out, "Lantern")

	cold, loaded := secondTownCold(t, out, secondSaveFile(t, out, "Lantern"), prepare)
	again := cold.TownScreen().(*townScreen)
	loaded.SetTown(again)
	if at := cold.Town.second.current; at != lantern || cold.Town.second.has(lantern) {
		t.Fatalf("the save opens at %v of %v", at, cold.Town.second.available)
	}
	secondLaterChoose(t, loaded, "TAVERN")
	again.TownSquareActive(true)
	if rows := secondTopics(again, 2110); len(rows) != 0 {
		t.Fatalf("after LOAD the talk is offered again: %v", rows)
	}

	bare := secondGameFront(t)
	_, town, err := bare.RestoreOriginal(raw)
	if !town {
		t.Fatal("LOAD without the mod", err)
	}
	name, _ := bare.worldMapAssets().worldMapRecordText(&bare.InstallResources, "2", 2)
	want := ui.ModMismatchRow{Kind: ui.ModMismatchTownMoved, What: "lantern", Current: strings.TrimRight(strings.TrimSpace(asciiLabel([]byte(name), bare.textSelector())), ".")}
	if rows := movedTowns(t, err); !slices.Equal(rows, []ui.ModMismatchRow{want}) || bare.Town.second.current != secondTown(2) {
		t.Fatalf("without the mod the party is at %v, the window says %+v, want %+v", bare.Town.second.current, rows, want)
	}
}

// The example kaarg-burnt closes Kaarg on the installed second game: a save
// made there after mission 90 opens there, its inn works, the gates lead to a
// map without the town, and the druids give missions 100 and 110. Without the
// mod Kaarg is on the map again.
func TestReleaseSecondBurntKaarg(t *testing.T) {
	prepare := func(f *FrontEnd) {
		t.Helper()
		if _, err := launchModsOn(t, f, filepath.Join("..", "..", "docs", "mods", "examples", "kaarg-burnt"), f.Archives.BaseID()); err != nil {
			t.Fatal(err)
		}
	}
	f := secondGameFront(t)
	prepare(f)
	_, app, _, _ := secondTownTwoOf(t, f)
	c, kaarg, druids := f.Town.second, secondTown(2), secondTown(3)
	c.available, c.bank[768], c.bank[896+90] = []partyPlace{kaarg, druids}, 100, 1
	out := t.TempDir()
	raw := secondTownNamedSave(t, f, app, out, "Burnt")

	cold, loaded := secondTownCold(t, out, secondSaveFile(t, out, "Burnt"), prepare)
	s := cold.TownScreen().(*townScreen)
	loaded.SetTown(s)
	if c = cold.Town.second; c.current != kaarg {
		t.Fatalf("the save opens at %v", c.current)
	}
	secondLaterChoose(t, loaded, "TAVERN", "EXIT", "GATES")
	onMap := func(id int) bool {
		return slices.ContainsFunc(s.WorldMapView().Missions, func(m ui.WorldMapMission) bool { return m.Kind == placeTown && m.Number == id })
	}
	if !s.AtWorldMap() || onMap(2) || !onMap(3) {
		t.Fatalf("the map out of the closed town shows %+v", s.WorldMapView().Missions)
	}
	secondLaterChoose(t, loaded, "town 3", "TAVERN")
	for _, n := range []int{100, 110} {
		c.bank[768] = int32(n)
		secondLaterChoose(t, loaded, "EXIT", "TAVERN")
		s.TownSquareActive(true)
		if rows := secondTopics(s, 2006); !slices.Equal(rows, []int{n}) {
			t.Fatalf("at stage %d npc 2006 speaks of %v", n, rows)
		}
		if secondTopicTalk(t, loaded, s, 2006, n); !c.has(secondMission(n)) {
			t.Fatalf("the talk about mission %d puts nothing on the map: %v", n, c.available)
		}
	}

	bare := secondGameFront(t)
	if _, town, _ := bare.RestoreOriginal(raw); !town {
		t.Fatal("LOAD without the mod opens no town")
	}
	if at := bare.Town.second; at.current != kaarg || !slices.Contains(at.destinations(), kaarg) {
		t.Fatalf("without the mod the party is at %v of %v", at.current, at.destinations())
	}
}
