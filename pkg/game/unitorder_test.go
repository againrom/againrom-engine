package game

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/base"
	"againrom/pkg/formats/alm"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

func TestUnitOrderModMovesAndStopsOneHero(t *testing.T) {
	actions := []scriptNode{
		{label: "Drop", opcode: dropActionOpcode, id: 1, tags: []uint32{5, 6}, values: []uint32{16, 16}},
		{label: "Move", opcode: 0x410b, id: 2, tags: []uint32{7, 4, 5, 6}, values: []uint32{4, 10001, 30, 16}},
		{label: "Stop", opcode: 0x410b, id: 3, tags: []uint32{7, 4}, values: []uint32{0, 10001}},
	}
	checks := []scriptNode{
		{label: "Moved", opcode: scriptprofile.UnitLeftCellOp, id: 1, tags: []uint32{4}, values: []uint32{10001}},
		{label: "One", opcode: 0x10002, id: 2, tags: []uint32{1}, values: []uint32{1}},
	}
	triggers := []alm.ScriptTrigger{
		{Name: "Go", Once: 1, Acts: []uint32{2}},
		{Name: "Wait", Once: 1, Left: []uint32{1}, Right: []uint32{2}, Acts: []uint32{3}},
	}
	plain := synth.ALM(synth.ALMOptions{Width: 40, Height: 40, Type7Payload: scriptPayload(actions, checks)})
	for _, game := range []string{"rom1", "rom2"} {
		t.Run(game, func(t *testing.T) {
			var f *FrontEnd
			if game == "rom1" {
				m, err := alm.AppendScriptRecord(plain, alm.ScriptRecord{Variables: 100, Triggers: triggers})
				if err != nil {
					t.Fatal(err)
				}
				f = globalsMillFront(t, globalsMillCopy(t, m, nil))
				openExtendedMission(t, f, 0)
			} else {
				sc := wizScript(t, plain)
				m := secondGlobalsMap(t, secondMissionContent{side: 128, actions: sc.Actions, conditions: sc.Conditions}, triggers...)
				files := secondGlobalsFiles(t, m, nil)
				delete(files, "maps/mill.dialogs/mill.toml")
				front, app, town := secondGlobalsFront(t, secondGlobalsDir(t, files))
				secondBagEnter(t, front, app, town)
				f = front
			}
			w := f.live.world
			id := f.live.mission.ids[0]
			start, _ := w.Entity(id)
			if gaps := w.Script().Unsupported(); len(gaps) != 0 {
				t.Fatalf("unsupported actions %v", gaps)
			}
			for range 128 {
				sim.Step(w, nil)
				if w.ScriptLatched(1) {
					break
				}
			}
			stopped, _ := w.Entity(id)
			if !w.ScriptLatched(0) || !w.ScriptLatched(1) || stopped.X <= start.X || stopped.X >= 30 || stopped.HasTarget {
				t.Fatalf("hero from %d,%d stopped at %d,%d with target %t, triggers %t %t", start.X, start.Y, stopped.X, stopped.Y, stopped.HasTarget, w.ScriptLatched(0), w.ScriptLatched(1))
			}
			for range 96 {
				sim.Step(w, nil)
			}
			if got, _ := w.Entity(id); got.X != stopped.X || got.Y != stopped.Y || got.HasTarget || got.HasAttackTarget {
				t.Fatalf("hero resumed at %d,%d", got.X, got.Y)
			}
			for _, other := range w.Entities() {
				if other.ID != id && (other.CommandGroup == stopped.CommandGroup || other.HasTarget) {
					t.Fatalf("another unit took the order, id %d", other.ID)
				}
			}
		})
	}
}

func TestUnitOrderEditorAndMCPRoundTrip(t *testing.T) {
	for _, lang := range scriptAddLangs {
		for _, game := range []string{"rom1", "rom2"} {
			t.Run(game+"-"+lang.name, func(t *testing.T) {
				l, b := lang, triggerMap(t)
				if game == "rom2" {
					host := secondAuthorHost(t)
					if _, err := host.AddRecord(ui.InspectionNewRecord{Kind: ui.KindTrigger}); err != nil {
						t.Fatal(err)
					}
					l.profile.Game, b = base.GameROM2, host.model.Bytes()
				}
				e, _, word := scriptAddEditor(t, l, b)
				e.Fit()
				if game == "rom2" {
					e.Select(trigRecord(t, e, "Trigger", 0), true)
				} else {
					wizNewTrigger(t, e, "Wait")
				}
				wizPress(t, e, "+action", 0)
				open := func(key string) []string {
					r, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlField, N: wizField(t, e, key)})
					trigClick(t, e, r, ok, key)
					list := e.DropdownChoices()
					_ = e.Key("escape")
					return list
				}
				label := word("editor.wizard.a.unitorder")
				choices := open("a0.item")
				off, _ := scriptprofile.OpRow(e.Document().Script.Profile().Ops, false, 16)
				offWord := off.Word
				if key := off.ReadyPresets()[0].Word; key != "" {
					offWord = key
				}
				if i := slices.Index(choices, word(offWord)); i < 0 || i+1 >= len(choices) || choices[i+1] != label {
					t.Fatalf("unit section %q", choices)
				}
				trigChoose(t, e, wizField(t, e, "a0.item"), label)
				units := open("a0.p0")
				const heroes = 235 // 10001 to 10235, the roles a hero can have
				if len(units) < heroes {
					t.Fatalf("missing hero choices: %d rows", len(units))
				}
				trigChoose(t, e, wizField(t, e, "a0.p0"), units[len(units)-heroes+3]) // the hero numbers end the list; this is 10004
				commands := open("a0.p1")
				if len(commands) != 12 {
					t.Fatalf("commands %q", commands)
				}
				trigChoose(t, e, wizField(t, e, "a0.p1"), commands[4])
				if e.WizardField("a0.p2") < 0 {
					t.Fatal("move has no destination")
				}
				trigChoose(t, e, wizField(t, e, "a0.p1"), word("editor.command.0"))
				r, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlPopupButton, N: 0})
				trigClick(t, e, r, ok, "Apply")
				r, ok = e.FindControl(ui.ControlQuery{Role: ui.ControlPromptButton, N: 0})
				trigClick(t, e, r, ok, "Extend")
				_, must := editorMCP(t, e)
				must("add", map[string]any{"at": "Trigger", "name": "Go", "actions": []any{
					map[string]any{"item": "a.unitorder", "params": []any{10001, 4, []int{20, 25}}},
					map[string]any{"item": "a.unitorder", "params": []int{10001, 15, 10004, 3}},
					map[string]any{"item": "a.unitorder", "params": []int{10001, 0}},
				}})
				path := filepath.Join(t.TempDir(), "order.almx")
				if _, err := formHost(e).SaveAs(path); err != nil {
					t.Fatal(err)
				}
				saved, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				back, _, _ := scriptAddEditor(t, l, saved)
				sc := back.Document().Script
				if !sc.Extended || len(sc.Actions) < 4 {
					t.Fatal("missing extended script")
				}
				for k, want := range [][10]uint32{{0, 10004}, {4, 10001, 20, 25}, {15, 10001, 10004, 3}, {0, 10001}} {
					if n := sc.Actions[len(sc.Actions)-4+k]; n.Opcode != 0x410b || n.Values != want {
						t.Fatalf("action %d got %+v, want %v", k, n, want)
					}
				}
				back.Select(trigRecord(t, back, "Trigger", len(sc.Triggers)-2), true)
				if lines := trigLines(back); !strings.Contains(lines, label) || !strings.Contains(lines, word("editor.command.0")) {
					t.Fatalf("saved trigger %q", lines)
				}
			})
		}
	}
}
