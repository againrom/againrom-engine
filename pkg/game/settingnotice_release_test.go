package game

import (
	"path/filepath"
	"strings"
	"testing"

	"againrom/pkg/ui"
)

// Each settings key posts the installed line for the new state on the map display.
// The lines come from main.txt except for automatic casting in patch.txt.
// The speed step posts line 108 plus the speed index from main.txt.
func TestReleaseSettingKeysPostInstalledStateLines(t *testing.T) {
	f := releaseFront(t)
	f.SetDeterministicFrames(true)
	f.Options = OptionsStore{Path: filepath.Join(t.TempDir(), "options.txt")}
	f.LoadOptions()
	raw, err := f.Archives.Containers.ReadFile(MainTextPath)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(f.textCode().Bytes(raw)), "\r\n")
	mainLines := func(first, last int) []string {
		t.Helper()
		if len(lines) <= last {
			t.Fatalf("main.txt holds %d lines, want the setting lines to %d", len(lines), last)
		}
		for i := first; i <= last; i++ {
			if lines[i] == "" || f.Words.SettingNotice[i] != lines[i] {
				t.Fatalf("SettingNotice[%d] = %q, want installed main.txt[%d] %q", i, f.Words.SettingNotice[i], i, lines[i])
			}
		}
		return lines[first : last+1]
	}
	speed := mainLines(108, 116)
	support := ui.GameOptionAutoHealing
	var notices []string
	if len(support.Offers(f.optionColumn())) != 0 {
		notices = mainLines(218, 220)
	} else {
		support = ui.GameOptionAutoCast
		patch, err := openInstallContainers(f.Archives, patchArchive)
		if err != nil {
			t.Fatal(err)
		}
		table := LoadTextTable(patch, patchTextPath, f.textCode())
		notices = make([]string, 4)
		for level := 1; level <= 3; level++ {
			row := 115 + level - 1
			line, ok := table.At(row)
			if !ok || line == "" || f.Words.AutoCastNotices[level-1] != line {
				t.Fatalf("AutoCastNotices[%d] = %q, want installed patch.txt[%d] %q", level-1, f.Words.AutoCastNotices[level-1], row, line)
			}
			notices[level] = line
		}
	}

	a := f.App("setting notices")
	a.SetCutscenes(nil)
	party := f.ChargenParty(ui.ChargenResult{Name: "Notice witness", Choices: []int{1, 0, 3}, Stats: []int{31, 27, 24, 29}})
	if err := a.OpenMission(f.MissionOpenerWith(20, party)); err != nil {
		t.Fatal(err)
	}
	a.Layout(640, 480)
	view := f.live.view
	// A mission's opening notice holds the map arm's input until dismissed.
	dismiss := func() {
		t.Helper()
		for i := 0; i < 8 && view.NoticeOpen(); i++ {
			if err := a.HeadlessKey("enter"); err != nil {
				t.Fatal(err)
			}
		}
		if view.NoticeOpen() {
			t.Fatal("a notice stays open over the map")
		}
	}
	// A notice the advance raises on the pressing frame holds that frame's
	// input, so a press that met one is repeated once it is dismissed.
	tapKey := func(key string) {
		t.Helper()
		for try := 0; try < 4; try++ {
			dismiss()
			if err := a.HeadlessKey(key); err != nil {
				t.Fatal(err)
			}
			if !view.NoticeOpen() {
				return
			}
		}
		t.Fatalf("key %s never met an open map", key)
	}

	for _, tc := range []struct {
		key    string
		option ui.GameOption
		lines  []string
	}{
		{"ctrl-w", ui.GameOptionRetreat, mainLines(94, 96)},
		{"ctrl-f", ui.GameOptionFormation, mainLines(97, 99)},
		{"ctrl-h", ui.GameOptionHealth, mainLines(100, 101)},
		{"ctrl-l", ui.GameOptionDamage, mainLines(102, 103)},
		{"ctrl-n", ui.GameOptionDayNight, mainLines(104, 105)},
		{"ctrl-o", ui.GameOptionSmoothing, mainLines(106, 107)},
		{"ctrl-u", support, notices},
	} {
		t.Run(tc.key, func(t *testing.T) {
			for press := 0; press < 3; press++ {
				tapKey(tc.key)
				state := f.gameOptionValues(true)[tc.option]
				got := view.MessageLines()
				if len(got) == 0 {
					t.Fatalf("%s press %d: no line posted", tc.key, press)
				}
				if state < 0 || state >= len(tc.lines) || tc.lines[state] == "" {
					t.Fatalf("%s press %d: unexpected state %d", tc.key, press, state)
				}
				if last := got[len(got)-1]; last.Text != tc.lines[state] {
					t.Fatalf("%s press %d: posted %q for state %d, want %q",
						tc.key, press, last.Text, state, tc.lines[state])
				}
			}
		})
	}

	// The speed step: index 4 is the default, so one press up posts index 5.
	tapKey("numpad-plus")
	got := view.MessageLines()
	if last := got[len(got)-1]; last.Text != speed[5] {
		t.Fatalf("speed up posted %q, want main.txt[113] %q", last.Text, speed[5])
	}
}
