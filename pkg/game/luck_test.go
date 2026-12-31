package game

import (
	"fmt"
	"path/filepath"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
)

// The example luck pays the sum of the starter for a kill of the party, by the
// percent of the starter.
func TestLuckPaysByTheStarter(t *testing.T) {
	entries, err := mod.Resolve(filepath.Join("..", "..", "docs", "mods", "examples"), []string{"luck"})
	if err != nil {
		t.Fatal(err)
	}
	for _, base := range []string{"rom1-en", "rom2-ru"} {
		for _, tc := range []struct {
			luck   string
			nobody bool
			paid   int64
		}{{"100", false, 70}, {"0", false, 0}, {"100", true, 0}} {
			res, err := modrt.Load(entries, base, []mod.SettingFlag{{Mod: "luck", Key: "luck", Value: tc.luck}, {Mod: "luck", Key: "gold", Value: "70"}},
				modrt.Options{Report: func(s string) { t.Error(s) }})
			if err != nil || len(res.PageErrors) != 0 {
				t.Fatal(err, res.PageErrors)
			}
			w, blow := unitBlow(t, 2)
			var lines []rules.UnitText
			blow.Texts = &lines
			if tc.nobody {
				blow.Party = nil
			}
			before := w.Balance(sim.SelfSlot)
			res.Rules.Decision(rules.Kill).Decide(blow, false)
			if paid := w.Balance(sim.SelfSlot) - before; paid != tc.paid || (len(lines) == 1) != (tc.paid != 0) {
				t.Fatal(base, tc, paid, lines)
			}
			if tc.paid != 0 && (lines[0].Text.Words != fmt.Sprint("+", tc.paid) || lines[0].Text.RGB != 0xffd040) {
				t.Fatal(base, lines)
			}
		}
	}
}
