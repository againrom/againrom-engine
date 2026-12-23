package game

import (
	"bytes"
	"encoding/json"
	"image"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"againrom/internal/firstgame"
	"againrom/pkg/ui"
)

// A scenario on the mission screen writes the whole screen as a picture, lists
// the units the player sees and the screen's texts in UTF-8, moves the view
// with an arrow key and finds a menu row by the text a capture listed.
func TestReleaseHeadlessMissionScreenIsSeenReadAndDriven(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	f := releaseFront(t)
	f.SetDeterministicFrames(true)
	f.Markers = Markers{}
	app := f.App("mission screen frame")
	t.Cleanup(app.StopAudio)
	f.ConfigureSaveSeams(app, SaveStore{Dir: t.TempDir()}, OriginalStore{}, nil)
	entry := missionEntryScenario(t, 10, "")
	entry.Steps[2].Character = &HeadlessCharacter{Name: "Wanderer"}
	if err := RunHeadlessScenario(f, app, entry, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	run := func(steps ...HeadlessStep) []HeadlessEvent {
		t.Helper()
		var out bytes.Buffer
		if err := RunHeadlessScenario(f, app, HeadlessScenario{Version: 11, Steps: steps}, &out, io.Discard); err != nil {
			t.Fatal(err)
		}
		var events []HeadlessEvent
		for _, line := range bytes.Split(bytes.TrimSpace(out.Bytes()), []byte("\n")) {
			var e HeadlessEvent
			if err := json.Unmarshal(line, &e); err != nil {
				t.Fatal(err)
			}
			events = append(events, e)
		}
		return events
	}
	frame := func(name string) (HeadlessStep, string) {
		path := filepath.Join(dir, name)
		return HeadlessStep{Command: "frame", Path: path}, path
	}
	black := func(p image.Image, x, y int) bool {
		r, g, b, _ := p.At(x, y).RGBA()
		return r|g|b == 0
	}

	for n := 0; !app.HeadlessNoticeOpen(); n++ {
		if n > 600 {
			t.Fatal("mission 10 opens no dialogue")
		}
		if err := app.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
	}
	shot, talk := frame("dialogue.png")
	spoken := run(shot, HeadlessStep{Command: "capture", Name: "dialogue"})[1]
	if len(spoken.Text) == 0 || !strings.Contains(string(mustJSON(spoken.Text)), `"dialogue"`) {
		t.Fatalf("the dialogue is not listed: %v", spoken.Text)
	}
	for n := 0; app.HeadlessNoticeOpen(); n++ {
		if n > 60 {
			t.Fatal("the dialogue does not close")
		}
		if err := app.HeadlessActivate("notice"); err != nil {
			t.Fatal(err)
		}
	}

	v := f.live.view
	shot, first := frame("map.png")
	seen := run(shot, HeadlessStep{Command: "capture", Name: "map"})[1]
	mask, err := v.HeadlessShroudMask()
	if err != nil {
		t.Fatal(err)
	}
	picture := readPNG(t, first)
	dark, lit := 0, 0
	for y := 0; y < v.Camera().ViewH; y += 3 {
		for x := 0; x < v.Camera().ViewW; x += 3 {
			switch {
			case mask.RGBAAt(x, y).A == 255 && black(picture, x, y):
				dark++
			case mask.RGBAAt(x, y).A == 0 && !black(picture, x, y):
				lit++
			}
		}
	}
	if dark < 1000 || lit < 1000 {
		t.Fatalf("the map picture shows %d fogged and %d seen points", dark, lit)
	}
	if box := differingBox(picture, readPNG(t, talk)); box.Dx() < 200 || box.Dy() < 100 {
		t.Fatalf("the dialogue covers only %v of the picture", box)
	}
	own := false
	for _, u := range seen.Units {
		if !utf8.ValidString(u.Name) || strings.ContainsRune(u.Name, utf8.RuneError) || u.MaxHP <= 0 {
			t.Fatalf("unit %+v", u)
		}
		own = own || u.Own && u.Name == "Wanderer" && u.HP > 0 && !u.Hostile
	}
	if !own {
		t.Fatalf("the hero is not among the units seen: %+v", seen.Units)
	}

	before := v.Camera().X + v.Camera().Y
	moved := false
	for _, key := range []string{"right", "down", "left", "up"} {
		run(HeadlessStep{Command: "key", Key: key, Ticks: 10})
		moved = moved || v.Camera().X+v.Camera().Y != before
	}
	if !moved {
		t.Fatal("no arrow key moved the view")
	}

	shot, _ = frame("menu.png")
	menu := run(HeadlessStep{Command: "open_menu", Target: "game"}, shot, HeadlessStep{Command: "capture", Name: "menu"})[2]
	var rows []ui.HeadlessTextLine
	for _, line := range menu.Text {
		if strings.ContainsRune(line.Text, utf8.RuneError) {
			t.Fatalf("text %q", line.Text)
		}
		if line.Place == "row" && !line.Off {
			rows = append(rows, line)
		}
	}
	if len(rows) == 0 {
		t.Fatalf("the menu lists no row: %v", menu.Text)
	}
	run(HeadlessStep{Command: "activate", Target: strings.ToLower(rows[len(rows)-1].Text)})
	if app.Screen() != ui.ScreenMap {
		t.Fatalf("%q left the screen at %s", rows[len(rows)-1].Text, app.Screen())
	}
}
