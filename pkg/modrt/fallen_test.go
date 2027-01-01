package modrt

import (
	"strings"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/modui"
	"againrom/pkg/rules"
)

// unmoved is a state that takes no change.
type unmoved struct{ modui.Act }

func (unmoved) Modify(rules.Target, rules.Field, int64) (int64, bool) { return 0, false }

// A change refused on a fallen unit says that he has fallen.
func TestAChangeOnAFallenUnitSaysHeFell(t *testing.T) {
	loaded, err := Load(makeMods(t, map[string]map[string]string{"practice": {mod.ManifestName: practiceManifest,
		EntryName: "def act(p):\n    modify_gold(p.hero, 1)\ndef page(v):\n    return ui.window('W', ui.button('b', 'B', on_press=act))\nui.entry('game', 'W', page)\n"}}),
		"rom1-en", nil, Options{})
	if err != nil || len(loaded.Views) != 1 {
		t.Fatal(err, loaded.PageErrors)
	}
	for hp, want := range map[int32]string{0: "mods.act.fallen mapdebug.gold", 5: "mods.act.value mapdebug.gold"} {
		view := modui.View{Snapshot: modui.Snapshot{HasHero: true, Hero: rules.Unit{ID: 1, HP: hp}}}
		page, err := loaded.Views[0].Fill(view)
		if err != nil {
			t.Fatal(err)
		}
		got, err := loaded.Views[0].Press(view, page.Children[0], -1, modui.Press{State: unmoved{}, Word: func(s string) string {
			if strings.HasPrefix(s, "mods.act.") {
				return s + " %s"
			}
			return s
		}})
		if said := strings.Join(got.Messages, " "); err != nil || said != want {
			t.Errorf("health %d: %q, want %q (%v)", hp, said, want, err)
		}
	}
}
