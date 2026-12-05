package game

import (
	"encoding/binary"
	"fmt"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/words"
)

func TestMapCheckTextsReadInTheInstallLanguage(t *testing.T) {
	for _, lang := range []string{"english", "russian"} {
		t.Run(lang, func(t *testing.T) {
			book := words.For(lang)
			x := checkInspector()
			x.archives = &Archives{}
			x.archives.Base.Profile.Language = lang

			owner := built(t, cleanOptions(), nil, func(b []byte, payload func(uint32) int) {
				binary.LittleEndian.PutUint32(b[payload(6)+0x14:], 2)
			})
			rows := ofRule(findings(t, x, owner, "x"), "unit-owner")
			if len(rows) != 1 {
				t.Fatalf("unit-owner findings %+v", rows)
			}
			prefix, _, _ := strings.Cut(book.Text("editor.check.owner.unit"), "%s")
			if !strings.HasPrefix(rows[0].Text, prefix) || !strings.HasSuffix(rows[0].Text, book.Text("editor.check.note.unitowner.default")) {
				t.Errorf("the owner finding reads %q, want %q first and the mission note last", rows[0].Text, prefix)
			}

			o := cleanOptions()
			o.Units = []synth.ALMUnit{{X: 12*256 + 128, Y: 12*256 + 128, ClassID: 40, ClassSubID: 2}}
			o.Overlay = make([]uint8, 32*32)
			o.Overlay[12*32+12] = 1
			rows = ofRule(findings(t, x, built(t, o, nil, nil), "x"), "unit-terrain")
			if len(rows) != 1 {
				t.Fatalf("unit-terrain findings %+v", rows)
			}
			if want := fmt.Sprintf(book.Text("editor.check.unit.blocked"), 12, 12); rows[0].Text != want {
				t.Errorf("the terrain finding reads %q, want %q", rows[0].Text, want)
			}
			if got := cyrillic.MatchString(rows[0].Text); got != (lang == "russian") {
				t.Errorf("the terrain finding %q has Cyrillic %v in %s", rows[0].Text, got, lang)
			}
		})
	}
}
