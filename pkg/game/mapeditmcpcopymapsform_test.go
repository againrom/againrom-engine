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
			args := map[string]any{"at": "records", "from": 0, "to": 1, "area": []int{9, 9, 13, 11}, "offset": []int{5, 5}, "triggers": true, "dry": dry}
			if dry {
				// A dry call answers each trigger's refusal and changes nothing.
				before := c.both()
				report := commandReport(t, c.must("copy", args))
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
			text := refusedCall(t, c.tool, c.both, "copy", args)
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
	report := commandReport(t, c.must("copy", map[string]any{"at": "records", "from": 0, "to": 1, "area": []int{9, 9, 13, 11}, "offset": []int{5, 5}, "triggers": true}))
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

	clip := c.source.newClip()
	patch, err := clip.source.CopyPatch(0, 0, 32, 32)
	if err != nil {
		t.Fatal(err)
	}
	clip.patch = &patch
	_, script, err := wizardScript(clip.source)
	if err != nil {
		t.Fatal(err)
	}
	index := -1
	for i, trigger := range script.Triggers {
		if trigger.Name == "Talk" {
			index = i
			break
		}
	}
	if index < 0 {
		t.Fatal("missing source trigger")
	}
	inspect := func(local bool) *regionPlan {
		t.Helper()
		p := &regionPlan{source: c.source.references(c.source.workspace), vars: c.source.numbers(),
			refs: map[copyReference]uint32{}, used: map[uint32]bool{}}
		var triggers []ui.ClipTrigger
		if local {
			triggers = []ui.ClipTrigger{{Index: index}}
		}
		if err := p.triggerReferences(clip, c.target, triggers); err != nil {
			t.Fatal(err)
		}
		return p
	}
	talks := c.source.workspace.Dialogues
	if talks == nil {
		t.Fatal("source lost the held dialogue")
	}
	talks["mill"] = []byte("[[node]]\nid=1\nen='Hello'\nspeaker=20007\n")
	talks["unused"] = []byte("[[")
	if p := inspect(true); p.refs[copyReference{copySpeaker, 20007}] != 20007 || len(p.Refused) != 0 {
		t.Fatalf("dialogue references %v, refused %v", p.refs, p.Refused)
	}
	talks["mill"] = []byte("[[")
	if p := inspect(true); !strings.Contains(strings.Join(p.Refused, " "), "mill.toml") {
		t.Fatalf("unreadable local dialogue: %v", p.Refused)
	}
	if p := inspect(false); len(p.Refused) != 0 {
		t.Fatalf("unselected dialogue blocked the copy: %v", p.Refused)
	}
}
