package game

import (
	"bytes"
	"strings"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/ui"
)

// A copy with triggers between a map of the extended script and one of the
// ordinary script, either way and dry or not, is refused in words before
// any edit and changes neither map.
func TestCopyBetweenMapsRefusesTriggersOfDifferentForms(t *testing.T) {
	for _, extendSource := range []bool{true, false} {
		for _, dry := range []bool{false, true} {
			c := newCopyMaps(t)
			host := c.target
			if extendSource {
				host = c.source
			}
			if _, err := host.ExtendScript(); err != nil {
				t.Fatal(err)
			}
			args := map[string]any{"from": 0, "to": 1, "area": []int{9, 9, 13, 11}, "offset": []int{5, 5}, "triggers": true, "dry": dry}
			if dry {
				// A dry call answers each trigger's refusal and changes nothing.
				before := c.both()
				report := commandReport(t, c.must("copy_between_maps", args))
				rows, _ := report["triggers"].([]any)
				if len(rows) == 0 || !bytes.Equal(before, c.both()) {
					t.Fatalf("source extended %v: the dry call answered %v", extendSource, report)
				}
				for _, r := range rows {
					if why, _ := r.(map[string]any)["refused"].(string); !strings.Contains(why, "different forms") {
						t.Fatalf("source extended %v: a dry trigger row reads %v", extendSource, r)
					}
				}
				continue
			}
			text := refusedCall(t, c.tool, c.both, "copy_between_maps", args)
			if !strings.Contains(text, "different forms") || c.e.ShownMap() != 1 {
				t.Fatalf("source extended %v, dry %v: refused with %q, map %d shown", extendSource, dry, text, c.e.ShownMap())
			}
		}
	}
}

// A trigger whose dialogue reply names a unit left behind is listed, not
// copied, and the target gains no copy of it.
func TestCopyBetweenMapsLeavesTriggerWhoseReplyNamesALeftRecord(t *testing.T) {
	c := newCopyMaps(t)
	if _, err := c.target.ExtendScript(); err != nil {
		t.Fatal(err)
	}
	c.e.ShowOpenMap(0)
	if _, err := c.source.ExtendScript(); err != nil {
		t.Fatal(err)
	}
	plan := ui.WizardTrigger{Index: -1, Name: "Talk", Pairs: []ui.WizardPair{{Left: ui.WizardNode{Opcode: 5, Types: [10]uint32{mapload.ScriptUnit}, Values: [10]uint32{10}}, Right: wizardOne}},
		Actions: []ui.WizardNode{startsDialogue("mill")}}
	owner := ui.InspectionMessageOwner{Kind: ui.KindTrigger, Index: -1, Trigger: &plan, Action: 0}
	d := twoNodeDialogue()
	d.Nodes[0].Replies[0].Actions = []ui.WizardNode{
		{Opcode: 2, Types: [10]uint32{mapload.ScriptInt}, Values: [10]uint32{1}},
		{Opcode: 3, Types: [10]uint32{mapload.ScriptUnit}, Values: [10]uint32{13}},
	}
	if _, err := c.source.WriteDialogueFor(owner, "mill", d); err != nil {
		t.Fatal(err)
	}
	c.e.ShowOpenMap(1)
	_, before := c.copiedMap(t)
	report := commandReport(t, c.must("copy_between_maps", map[string]any{"from": 0, "to": 1, "area": []int{9, 9, 13, 11}, "offset": []int{5, 5}, "triggers": true}))
	var copied, left []string
	for _, k := range []string{"triggers", "left"} {
		rows, _ := report[k].([]any)
		for _, r := range rows {
			name, _ := r.(map[string]any)["name"].(string)
			if k == "triggers" {
				copied = append(copied, name)
			} else {
				left = append(left, name)
			}
		}
	}
	if strings.Join(left, ",") != "Both,Talk" && strings.Join(left, ",") != "Talk,Both" {
		t.Fatalf("left lists %v, triggers %v", left, copied)
	}
	if strings.Contains(strings.Join(copied, ","), "Talk") {
		t.Fatalf("Talk is copied: %v", copied)
	}
	_, sc := c.copiedMap(t)
	for _, tr := range sc.Triggers {
		if tr.Name == "Talk" {
			t.Fatalf("the target holds a trigger Talk")
		}
	}
	if len(sc.Triggers) != len(before.Triggers)+len(copied) || len(c.target.DialogueNames()) != 0 {
		t.Fatalf("the target has %d triggers (was %d, copied %d) and dialogues %v", len(sc.Triggers), len(before.Triggers), len(copied), c.target.DialogueNames())
	}
}
