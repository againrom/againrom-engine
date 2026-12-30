package game

import (
	"bytes"
	"slices"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/ui"
)

// linkedActionIDs is the id of the action each link of m names, -1 for none.
func linkedActionIDs(t *testing.T, m *mapedit.Editor) []int64 {
	t.Helper()
	_, sc, err := wizardScript(m)
	if err != nil {
		t.Fatal(err)
	}
	var out []int64
	for _, l := range m.ActionLinks() {
		id := int64(-1)
		if l.Action >= 0 && l.Action < len(sc.Actions) {
			id = int64(sc.Actions[l.Action].ID)
		}
		out = append(out, id)
	}
	return out
}

// On every installed map with a pointer or an outpost link: each removal of an
// action, and each removal of an action from a trigger in the wizard, leaves
// every link on the action it named.
func TestReleaseMapEditorActionLinksStay(t *testing.T) {
	x := installedInspector(t)
	archive, loose := ArchiveMaps(x.archives.Containers), x.archives.Loose
	maps, deleted, held, rewritten, refused, removals := 0, 0, 0, 0, 0, 0
	for _, entry := range x.Maps {
		if entry.Err != nil {
			continue
		}
		read := loose.ReadFile
		if entry.FromArchive {
			read = archive.Read
		}
		raw, err := read(entry.Source)
		if err != nil {
			t.Fatal(err)
		}
		e, err := mapedit.New(raw)
		if err != nil || len(e.ActionLinks()) == 0 {
			continue
		}
		maps++
		if !bytes.Equal(e.Bytes(), raw) {
			t.Fatalf("%s: the map changes with no edit", entry.Source)
		}
		before, links := linkedActionIDs(t, e), e.ActionLinks()
		for i := range e.Count(mapedit.KindAction) {
			linked := slices.ContainsFunc(links, func(l mapedit.ActionLink) bool { return l.Action == i })
			err := e.Delete(mapedit.KindAction, i)
			if linked {
				held++
				if err == nil {
					t.Fatalf("%s: linked action %d is deleted", entry.Source, i)
				}
				continue
			}
			if err != nil {
				t.Fatalf("%s: action %d: %v", entry.Source, i, err)
			}
			deleted++
			if after := linkedActionIDs(t, e); !slices.Equal(after, before) {
				t.Fatalf("%s: without action %d the links name %v, want %v", entry.Source, i, after, before)
			}
			if !e.Undo() || !bytes.Equal(e.Bytes(), raw) {
				t.Fatalf("%s: Undo of action %d does not give the bytes back", entry.Source, i)
			}
		}
		d, err := x.inspect(raw, entry.Source)
		if err != nil {
			t.Fatal(err)
		}
		h := d.Edits.(*mapInspectionEdits)
		_, sc, err := wizardScript(h.model)
		if err != nil {
			t.Fatal(err)
		}
		opened := h.model.Bytes()
		for ti, tr := range sc.Triggers {
			for ai, id := range tr.Acts {
				if id == 0 {
					continue
				}
				removals++
				plan := removedActionPlan(ti, ai, tr)
				if len(plan.Actions) == 0 {
					continue
				}
				if _, err := h.WriteTrigger(plan); err != nil {
					refused++
					continue
				}
				rewritten++
				if after := linkedActionIDs(t, h.model); !slices.Equal(after, before) {
					t.Fatalf("%s: trigger %q without action %d: the links name %v, want %v", entry.Source, tr.Name, id, after, before)
				}
				h.Undo()
				if !bytes.Equal(h.model.Bytes(), opened) {
					t.Fatalf("%s: Undo of trigger %q does not give the bytes back", entry.Source, tr.Name)
				}
			}
		}
	}
	if maps == 0 {
		t.Skip("no installed map with a pointer or an outpost link")
	}
	t.Logf("%d maps: %d actions deleted, %d held by a link; %d removals from a trigger, %d written, %d refused", maps, deleted, held, removals, rewritten, refused)
}

// removedActionPlan is trigger index of the wizard without its action slot
// drop, every other row kept.
func removedActionPlan(index, drop int, tr alm.ScriptTrigger) ui.WizardTrigger {
	plan := ui.WizardTrigger{Index: index, Name: tr.Name, Once: tr.Once}
	for k := range tr.Left {
		if tr.Left[k] != 0 {
			plan.Pairs = append(plan.Pairs, ui.WizardPair{Left: ui.WizardNode{ID: tr.Left[k], Keep: true}, Right: ui.WizardNode{ID: tr.Right[k], Keep: true}, Cmp: tr.Cmp[k]})
		}
	}
	for k, id := range tr.Acts {
		if k != drop && id != 0 {
			plan.Actions = append(plan.Actions, ui.WizardNode{ID: id, Keep: true})
		}
	}
	return plan
}
