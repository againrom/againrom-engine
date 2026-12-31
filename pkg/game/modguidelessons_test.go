package game

import (
	"os"
	"strings"
	"testing"

	"againrom/pkg/modui"
)

// The "Lessons" script of the guide, cut from the page as it stands, takes a
// lesson's price on a press.
func TestGuideLessonsScriptTakesGoldOnAPress(t *testing.T) {
	for _, guide := range []string{"MODS.md", "MODS.ru.md"} {
		for _, base := range []string{"rom1-en", "rom2-ru"} {
			raw, err := os.ReadFile("../../docs/mods/" + guide)
			if err != nil {
				t.Fatal(err)
			}
			_, after, found := strings.Cut(strings.ReplaceAll(string(raw), "\r\n", "\n"), "```python\ndef lessons(v):")
			script, _, closed := strings.Cut(after, "\n```")
			if !found || !closed {
				t.Fatal(guide, "holds no lessons script")
			}
			entry := townPageMod(t, base, "def lessons(v):"+script+"\n").Views[0]
			f, s := shopRoom(t, nil)
			townPotionMember(&f.Carried[0], f.Table)
			_, snap := s.TownModSnapshot(entry.Hero != "")
			view := modui.View{Snapshot: snap}
			page, err := entry.Fill(view)
			if err != nil {
				t.Fatal(guide, base, err)
			}
			level := s.memberValues(f.Carried[0], 0).Skills[0].Value
			gold := f.Town.Gold()
			pressed := false
			for _, row := range page.Children {
				if row.ID != "one" {
					continue
				}
				pressed = true
				answer, err := entry.Press(view, row, -1, modui.Press{State: s.ModAct(), Word: func(key string) string { return key }})
				if err != nil || len(answer.Messages) != 0 {
					t.Fatal(guide, base, answer.Messages, err)
				}
			}
			if want := int(gold) - 25*(int(level)+1); !pressed || int(f.Town.Gold()) != want {
				t.Fatalf("%s %s: gold %v after the press, want %v", guide, base, f.Town.Gold(), want)
			}
		}
	}
}
