package game

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/data"
	"againrom/pkg/formats/a2c"
	"againrom/pkg/formats/alm"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

// boundsCharacter is a stored character whose best skill level is skill.
func boundsCharacter(skill int32) storedCharacter {
	var r sim.Rules
	var c storedCharacter
	c.skillXP[data.SkillBlade] = r.SkillXP(skill / 2)
	c.skillXP[data.SkillBlade+3] = r.SkillXP(skill)
	c.hasXP = true
	return c
}

// boundsRecord is a second-game file whose best skill level is skill.
func boundsRecord(skill int32) func(t *testing.T) []byte {
	return func(t *testing.T) []byte {
		var r sim.Rules
		c := a2c.Character{
			A:       a2c.A{ID0: 1, ListKey: a2c.ListKeyAny, Name: []byte("Bound"), Unit: 2 << 6},
			Kills:   make([]byte, a2c.KillsSize),
			Hotkeys: make([]byte, a2c.HotkeysSize),
			E:       a2c.E{Money: 10, Base: [4]uint8{31, 27, 22, 26}, SkillXP: [5]uint32{2: uint32(r.SkillXP(skill))}},
		}
		b, err := a2c.Write(c)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
}

func TestSecondGameLevelBoundsFollowTheBestSkill(t *testing.T) {
	cases := []struct {
		best      int32
		low, high int32
	}{
		{0, 1, 1}, {25, 1, 1}, {26, 1, 2}, {50, 1, 2}, {51, 2, 3}, {75, 2, 3},
		{76, 3, 3}, {89, 3, 3}, {90, 3, 4}, {95, 3, 4}, {96, 4, 4}, {100, 4, 4},
	}
	f := &FrontEnd{}
	for _, c := range cases {
		want := levelBounds{c.low, c.high}
		if got := boundsAt(secondLevelBounds, c.best); got != want {
			t.Errorf("best skill %d: bounds %v, want %v", c.best, got, want)
		}
		if got := f.levelBounds(secondCharacterFiles, boundsCharacter(c.best)); got != want {
			t.Errorf("character with best skill %d: bounds %v, want %v", c.best, got, want)
		}
	}
}

func TestSecondGameMapChoiceRefusesMapsOutsideTheBounds(t *testing.T) {
	dir := t.TempDir()
	for level := uint32(0); level <= 5; level++ {
		name := "level" + string(rune('0'+level)) + ".alm"
		if err := os.WriteFile(filepath.Join(dir, name), synthSecondMap(t, "Map", 4, level), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	f, app := syntheticFrontForMapChoice(t, base.ROM2EN, "english", dir, nil)
	for _, c := range []struct {
		skill int32
		open  [6]bool
	}{
		{20, [6]bool{true, true}},
		{60, [6]bool{true, false, true, true}},
		{97, [6]bool{true, false, false, false, true, true}},
	} {
		items, _ := f.MultiplayerMapChoice(f.levelBounds(secondCharacterFiles, boundsCharacter(c.skill)))
		if len(items) != 6 {
			t.Fatalf("skill %d: %d maps listed, want 6", c.skill, len(items))
		}
		for i, item := range items {
			if item.Row.Choosable != c.open[i] {
				t.Errorf("skill %d: %s choosable %v, want %v", c.skill, item.Source, item.Row.Choosable, c.open[i])
			}
		}
	}

	items, _ := f.MultiplayerMapChoice(f.levelBounds(secondCharacterFiles, boundsCharacter(20)))
	var chosen ui.MapChoiceResult
	app.OpenMapChoice(items, ui.ScreenMenu, func(res ui.MapChoiceResult) { chosen = res })
	rows := app.HeadlessRows()
	if len(rows) != 6 || rows[2].Ink == rows[1].Ink {
		t.Fatalf("rows %+v: a map outside the bounds is not drawn apart", rows)
	}
	sessionKey(t, app, "down", "down", "enter")
	if app.Screen() == ui.ScreenMenu || chosen.OK {
		t.Fatalf("Ok on a level 2 map at skill 20 left %v with %+v", app.Screen(), chosen)
	}
	sessionKey(t, app, "up", "enter")
	if app.Screen() != ui.ScreenMenu || !chosen.OK || chosen.Chosen != "level1.alm" {
		t.Fatalf("Ok on a level 1 map at skill 20 left %v with %+v", app.Screen(), chosen)
	}
}

func TestSecondGameEntryRefusesTooWeakAndTooStrong(t *testing.T) {
	texts := map[string]map[uint8]string{
		"english": {joinTooStrong: "Character is too strong for this map.", joinTooWeak: "Character is too weak for this map."},
		// The Russian join sends the English texts (R2-ENGINE-4134).
		"ru": {joinTooStrong: "Character is too strong for this map.", joinTooWeak: "Character is too weak for this map."},
	}
	for _, tc := range []struct {
		level  uint32
		skill  int32
		kind   uint8
		choice bool
	}{{4, 20, joinTooWeak, false}, {1, 97, joinTooStrong, false}, {5, 97, joinTooWeak, true}} {
		c := sessionCases()[1]
		c.mapB = func(t *testing.T) []byte {
			return secondMissionMapOf(40, 40, secondMissionContent{gate: 2, level: tc.level})
		}
		c.record = boundsRecord(tc.skill)
		f, _, stored := sessionApp(t, c)
		file := sessionFile{store: CharacterStore{Dir: filepath.Dir(stored)}, row: secondCharacterFiles, name: c.file}
		if items := f.characterFiles(file.store).Maps(c.file); len(items) != 1 || items[0].Row.Choosable != tc.choice {
			t.Errorf("level %d at skill %d: map choice %+v, want choosable %v", tc.level, tc.skill, items, tc.choice)
		}
		for lang, want := range texts {
			f.Words.Engine = words.For(lang)
			_, err := f.newMapSession(file, c.mapAt)
			var refusal joinRefusal
			if !errors.As(err, &refusal) || refusal.kind != tc.kind || err.Error() != want[tc.kind] {
				t.Errorf("%s: level %d at skill %d refused with %v, want kind %#x %q",
					lang, tc.level, tc.skill, err, tc.kind, want[tc.kind])
			}
		}
	}
}

func TestFirstGameEntryAndMapChoiceKeepEveryMap(t *testing.T) {
	if fmt.Sprint(firstCharacterFiles.levels) != fmt.Sprint(secondLevelBounds) {
		t.Fatalf("first-game bounds %v, want the second game's %v", firstCharacterFiles.levels, secondLevelBounds)
	}
	c := sessionCases()[0]
	mapB := c.mapB
	c.mapB = func(t *testing.T) []byte {
		b := mapB(t)
		binary.LittleEndian.PutUint32(b[alm.FileHeaderSize+alm.RecordHeaderSize+alm.MetaWord74:], 4)
		return b
	}
	f, _, stored := sessionApp(t, c)
	store := CharacterStore{Dir: filepath.Dir(stored)}
	items := f.characterFiles(store).Maps(c.file)
	if len(items) != 1 || !items[0].Row.Choosable || items[0].Row.Word74 != 4 {
		t.Fatalf("first-game map choice %+v, want one choosable map with word 4", items)
	}
	file := sessionFile{store: store, row: firstCharacterFiles, name: c.file}
	if _, err := f.newMapSession(file, c.mapAt); err != nil {
		t.Fatalf("first-game entry refused: %v", err)
	}
}
