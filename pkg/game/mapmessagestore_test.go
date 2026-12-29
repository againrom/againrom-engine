package game

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/ui"
)

func TestNewMessageLeavesOtherActionsMissingPagesAlone(t *testing.T) {
	e, _, _ := scriptAddEditor(t, scriptAddLangs[0], copyPagesMap(t))
	s := copyEdits(t, e)
	owner := ui.InspectionMessageOwner{Kind: ui.KindAction, Index: 1, Key: "value0"}
	if _, page, err := s.CreateMessage(owner, "Hold.", -1); err != nil || page != 3 {
		t.Fatalf("new dialog for the second action: page %d, %v", page, err)
	}
	if _, err := s.CopyTrigger(1); err != nil {
		t.Fatal(err)
	}
	sc := wizScript(t, s.model.Bytes())
	for i, want := range [][]uint32{{1}, {3, 2}, {4, 2}} {
		for slot, page := range want {
			if got := wizNode(t, sc.Actions, sc.Triggers[i].Acts[slot]).Value[0]; got != page {
				t.Fatalf("trigger %d slot %d shows %d, want %d", i, slot, got, page)
			}
		}
	}
	if p := s.workspace.Pages; len(p) != 2 || string(p["event03.txt"]) != "<part=1>\nHold." || !bytes.Equal(p["event03.txt"], p["event04.txt"]) {
		t.Fatalf("pages after copy: %q", p)
	}

	var sections strings.Builder
	for i := 2; i <= 9; i++ {
		fmt.Fprintf(&sections, "#event%d\r\nHeld.\r\n", i)
	}
	second, _ := secondEventTextHost(t, sections.String())
	if _, err := second.SetField(ui.KindAction, 0, "value0", 1); err != nil {
		t.Fatal(err)
	}
	w := &editorWorkspaceState{Sections: "mission.txt", Pages: map[string][]byte{
		"mission.txt": []byte(sections.String() + "prefix#event1"),
	}}
	if got, err := second.freeMessage(w); err != nil || got != 10 {
		t.Fatalf("existing event1 marker without a body: new section is event%d, want event10, %v", got, err)
	}
	if _, err := second.NewMessage(ui.InspectionMessageOwner{Kind: ui.KindMessage}); err != nil {
		t.Fatal(err)
	}
	if _, ok := second.messagePage(1); ok {
		t.Fatal("the missing event1 now reads a longer key")
	}
	sc, _ = secondAuthorScript(t, second)
	if got := sc.Actions[1].Value[0]; got != 20 {
		t.Fatalf("new section is event%d, want event20", got)
	}
}

// A second-game map makes a new message as the first game's does: the
// send-event action names the first free event number, a new section at the
// end of the mission text holds it, its target opens that section, and one
// undo takes back both. A number whose header the game's substring lookup
// finds first is skipped (R2-ENGINE-050). The edited section is saved into
// the mod as the rest of the text is.
func TestSecondMapEditorCreatesAMessage(t *testing.T) {
	const file = "main/text/mission10.txt"
	host, _ := secondEventTextHost(t, "#event10\r\nTen.\r\n"+eventTextFixture)
	before, text := bytes.Clone(host.model.Bytes()), string(host.workspace.Pages[file])
	d, err := host.SetField(ui.KindAction, 0, "value0", ui.NewMessageChoice)
	if err != nil || d == nil {
		t.Fatalf("new message: %v", err)
	}
	if got := string(host.workspace.Pages[file]); got != text+"#event2\r\n\r\n" {
		t.Fatalf("new section %q", got)
	}
	if v := d.Script.Actions[0].Values[0]; v != 2 {
		t.Fatalf("the action sends event %d, want 2", v)
	}
	if target := d.Script.OpenTarget(ui.ScriptMessageParameter, 2); target == nil || target.Page != "event2" {
		t.Fatalf("event 2's target %+v", target)
	}
	if _, err := host.Undo(); err != nil || !bytes.Equal(host.model.Bytes(), before) || string(host.workspace.Pages[file]) != text {
		t.Fatalf("one undo leaves the map or the text changed: %v", err)
	}
	// A section belongs to the mission text file even when two rows
	// declare the same folder of loose pages.
	const peer = "maps/other.alm"
	draft := cloneWorkspace(host.workspace)
	draft.Project = &editorModDocument{Selected: 0, Missions: []mod.Mission{
		{Key: "here", Map: "maps/m10.alm", Number: 10, Texts: "shared"},
		{Key: "there", Map: peer, Number: 11, Texts: "shared"},
	}, Files: map[string][]byte{peer: []byte("bad")}}
	if got, err := host.freeMessage(draft); err != nil || got != 2 {
		t.Fatalf("separate section files: event%d, %v", got, err)
	}
	draft.Project.Missions[1].Number = 10
	if got, err := host.freeMessage(draft); err != nil || got != 2 || !strings.Contains(host.SaveNote(), peer) {
		t.Fatalf("shared section file: event%d, %v, %q", got, err, host.SaveNote())
	}
	if _, err := host.Redo(); err != nil || host.SaveNote() != "" {
		t.Fatalf("redo %v, warning %q", err, host.SaveNote())
	}
	if _, err := host.SetWorkspaceField("pages", "page", "event2"); err != nil {
		t.Fatal(err)
	}
	if _, err := host.SetWorkspaceField("pages", "body", "Run."); err != nil {
		t.Fatal(err)
	}
	modDir := filepath.Join(t.TempDir(), "mine")
	writeTestModManifest(t, modDir)
	if _, err := host.SaveAs(filepath.Join(modDir, "maps", "m10.alm")); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(modDir, "files", "en", filepath.FromSlash(file)))
	if err != nil || string(b) != text+"#event2\r\nRun.\r\n" {
		t.Fatalf("the mod's text %q: %v", b, err)
	}
}

// A letter the font cannot show, and a NUL, are refused in both games'
// pages, by one check, in the same words.
func TestBothMapEditorsRefuseALetterTheFontCannotShowAlike(t *testing.T) {
	second, _ := secondEventTextHost(t, eventTextFixture)
	_, e := workspaceFixture(t)
	first := e.Document().Edits.(*mapInspectionEdits)
	for _, text := range []string{"日", "a\x00b"} {
		var refusals []string
		for _, row := range []struct {
			host *mapInspectionEdits
			page string
		}{{first, "event01.txt"}, {second, "event5"}} {
			if _, err := row.host.SetWorkspaceField("pages", "page", row.page); err != nil {
				t.Fatal(err)
			}
			image := bytes.Clone(row.host.workspaceImage)
			_, err := row.host.SetWorkspaceField("pages", "body", text)
			if err == nil || !bytes.Equal(image, row.host.workspaceImage) {
				t.Fatalf("%s: %q is kept: %v", row.page, text, err)
			}
			refusals = append(refusals, err.Error())
		}
		if refusals[0] != refusals[1] {
			t.Fatalf("the games refuse %q in other words: %q", text, refusals)
		}
	}
}

// The first game's pages window lists the pages the map holds, each with the
// actions that show it, and a page's number in the list opens it, as the
// second game's lists its sections.
func TestFirstMapPagesWindowListsItsPagesAndTheirReaders(t *testing.T) {
	_, e := workspaceFixture(t)
	workspacePage(t, e, "event02.txt", "Second page")
	workspacePage(t, e, "briefing.txt", "Go north")
	s := e.Document().Edits.(*mapInspectionEdits)
	if _, err := s.AddScript("Action"); err != nil {
		t.Fatal(err)
	}
	action := s.model.Count(mapedit.KindAction) - 1
	if _, err := s.SetField("Action", action, "value0", 2); err != nil {
		t.Fatal(err)
	}
	x := s.inspector
	var labels []string
	for _, c := range s.WorkspaceFields("pages")[0].Choices {
		labels = append(labels, c.Label)
	}
	want := []string{plainText("Briefing: " + x.word("editor.text.unnamed")), plainText("Message 2: " + fmt.Sprintf(x.word("editor.node.action"), action+1))}
	if !slices.Equal(labels, want) {
		t.Fatalf("page choices %q, want %q", labels, want)
	}
	if _, err := s.SetWorkspaceField("pages", "page", "2"); err != nil {
		t.Fatal(err)
	}
	if body := s.WorkspaceFields("pages")[1].TextValue; body != "Second page" {
		t.Fatalf("page 2 shows %q", body)
	}
}

// A second-game map played outside the campaign is read by the game from
// quest.txt, which holds no briefing and no sub-objective (R2-ENGINE-5588).
// Its Map panel says the game shows it no briefing and no sub-objectives,
// and the check names each action that sets a sub-objective's state there
// alone.
func TestSecondMapOutsideTheCampaignSaysItHasNoBriefing(t *testing.T) {
	host, _ := secondEventTextHost(t, eventTextFixture)
	x := host.inspector
	outside := ui.MapSourceKey(ui.SourceScenario, "second.alm")
	campaign := ui.MapSourceKey(ui.SourceScenario, "10.alm")
	d, err := x.inspect(secondFixtureMap(), outside)
	if err != nil {
		t.Fatal(err)
	}
	outHost := d.Edits.(*mapInspectionEdits)
	noBriefing := x.word("editor.panel.nobriefing")
	if f := outHost.MapFacts(); f.HasBriefing || f.NoBriefing != noBriefing {
		t.Fatalf("outside-campaign facts: briefing %v no briefing %q, want false and %q", f.HasBriefing, f.NoBriefing, noBriefing)
	}
	c, err := x.inspect(secondFixtureMap(), campaign)
	if err != nil {
		t.Fatal(err)
	}
	if f := c.Edits.(*mapInspectionEdits).MapFacts(); !f.HasBriefing || f.NoBriefing != "" {
		t.Fatalf("campaign facts: briefing %v no briefing %q, want true and empty", f.HasBriefing, f.NoBriefing)
	}
	if _, err := outHost.AddRecord(ui.InspectionNewRecord{Kind: ui.KindAction}); err != nil {
		t.Fatal(err)
	}
	if err := outHost.model.SetScriptNode(mapedit.KindAction, 0, "Open", scriptprofile.ObjectiveOp,
		mapedit.ScriptParam{Type: mapload.ScriptInt, Value: 1}, mapedit.ScriptParam{Type: mapload.ScriptInt, Value: 1}); err != nil {
		t.Fatal(err)
	}
	rows := ofRule(findings(t, x, outHost.model, outside), "outside-campaign")
	if len(rows) != 1 || rows[0].Error || rows[0].Kind != ui.KindAction || rows[0].Index != 0 ||
		rows[0].Text != x.word("editor.check.outsidecampaign") {
		t.Fatalf("outside-campaign findings %+v, want one warning on action 0", rows)
	}
	same, err := mapedit.New(outHost.model.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if rows := ofRule(findings(t, x, same, campaign), "outside-campaign"); len(rows) != 0 {
		t.Fatalf("campaign map outside-campaign findings %+v", rows)
	}
}

// The Map panel of either game states the briefing and each sub-objective,
// and the pages window adds, edits, reorders and removes sub-objectives in
// the store the game reads: the second game's sections of the mission
// text, the first game's page files (R2-ENGINE-890, DIV-6220). The game's
// reader over the store takes the line-break row 0 and the rows left;
// action 36's numbers choose a sub-objective and a state.
func TestMapPanelListsAndEditsTheSubObjectivesOfBothGames(t *testing.T) {
	second, _ := secondEventTextHost(t, eventTextFixture)
	_, e := workspaceFixture(t)
	workspacePage(t, e, "briefing.txt", "Go north.")
	first := e.Document().Edits.(*mapInspectionEdits)
	for _, tc := range []struct {
		name string
		s    *mapInspectionEdits
		task missionTextPages
		src  func(w *editorWorkspaceState) missionSource
	}{
		{"first", first, missionTextPages{}, func(w *editorWorkspaceState) missionSource {
			src := missionSource{}
			for name, b := range w.Pages {
				src["main/text/battle/m1/"+name] = b
			}
			return src
		}},
		{"second", second, missionTextPages{sections: true}, func(w *editorWorkspaceState) missionSource {
			return missionSource{"main/text/mission1.txt": w.Pages[w.Sections]}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, st := tc.s, tc.s.row().messages
			var d *ui.InspectionDocument
			set := func(n int, key, value string) {
				t.Helper()
				if _, err := s.SetWorkspaceField("pages", "page", st.objectivePage(n)); err != nil {
					t.Fatal(err)
				}
				var err error
				if d, err = s.SetWorkspaceField("pages", key, value); err != nil || d == nil {
					t.Fatalf("sub-objective %d %s %q: %v", n, key, value, err)
				}
			}
			texts := func() []string {
				var out []string
				for _, o := range s.MapFacts().Objectives {
					out = append(out, strings.TrimSpace(o.Text))
				}
				return out
			}
			set(1, "body", "Find the sack.")
			set(2, "body", "Reach the elder.")
			set(3, "body", "Rest.")
			f := s.MapFacts()
			if !f.HasBriefing || f.BriefingPage != st.task || strings.TrimSpace(f.Briefing) != "Go north." || f.NewObjective != st.objectivePage(4) {
				t.Fatalf("briefing facts %v %q %q, new %q", f.HasBriefing, f.BriefingPage, f.Briefing, f.NewObjective)
			}
			if got, want := texts(), []string{"Find the sack.", "Reach the elder.", "Rest."}; !slices.Equal(got, want) {
				t.Fatalf("sub-objectives %q, want %q", got, want)
			}
			// A trigger per sub-objective whose action 36 names it.
			names := []string{"Sack", "Elder", "Rest"}
			for k, name := range names {
				open := ui.WizardNode{Opcode: scriptprofile.ObjectiveOp, Types: [10]uint32{mapload.ScriptInt, mapload.ScriptInt}, Values: [10]uint32{uint32(k + 1), 1}}
				if _, err := s.WriteTrigger(ui.WizardTrigger{Index: -1, Name: name, Pairs: []ui.WizardPair{{Left: wizardOne, Right: wizardOne}}, Actions: []ui.WizardNode{open}}); err != nil {
					t.Fatal(err)
				}
			}
			named := func() map[string]uint32 {
				_, sc, err := wizardScript(s.model)
				if err != nil {
					t.Fatal(err)
				}
				byID := map[uint32]uint32{}
				for _, n := range sc.Actions {
					if n.Opcode == scriptprofile.ObjectiveOp {
						byID[n.ID] = n.Value[0]
					}
				}
				out := map[string]uint32{}
				for _, tr := range sc.Triggers {
					for _, id := range tr.Acts {
						if v, ok := byID[id]; ok && slices.Contains(names, tr.Name) {
							out[tr.Name] = v
						}
					}
				}
				return out
			}
			lostNote := func() string {
				for _, f := range s.WorkspaceFields("pages") {
					if f.Key == "objectivelost" {
						return f.TextValue
					}
				}
				return ""
			}
			set(3, "order", "1")
			if got := named(); got["Sack"] != 2 || got["Elder"] != 3 || got["Rest"] != 1 || lostNote() != "" {
				t.Fatalf("after the move the actions name %v, note %q", got, lostNote())
			}
			// One Undo takes back the move of the texts and of the numbers.
			if _, err := s.Undo(); err != nil {
				t.Fatal(err)
			}
			if got := named(); got["Sack"] != 1 || got["Elder"] != 2 || got["Rest"] != 3 || texts()[0] != "Find the sack." {
				t.Fatalf("after Undo the actions name %v, texts %q", got, texts())
			}
			if _, err := s.Redo(); err != nil {
				t.Fatal(err)
			}
			set(2, "body", " ")
			if got, want := texts(), []string{"Rest.", "Reach the elder."}; !slices.Equal(got, want) {
				t.Fatalf("after the move and the removal %q, want %q", got, want)
			}
			if got, note := named(), lostNote(); got["Elder"] != 2 || got["Rest"] != 1 || got["Sack"] != 2 ||
				!strings.Contains(note, "Sack") || strings.Contains(note, "Elder") || strings.Contains(note, "Rest") {
				t.Fatalf("after the removal the actions name %v, note %q", got, note)
			}
			if got, want := tc.task.objectiveLabels(tc.src(s.workspace), TextCode{}, 1), []string{"", "Rest.", "Reach the elder."}; !slices.Equal(got, want) {
				t.Fatalf("the game reads %q, want %q", got, want)
			}
			var objectives, states []uint32
			for _, target := range d.Script.Targets[ui.ScriptObjectiveParameter] {
				objectives = append(objectives, target.Value)
			}
			for _, target := range d.Script.Targets[ui.ScriptObjectiveStateParameter] {
				states = append(states, target.Value)
			}
			if !slices.Equal(objectives, []uint32{1, 2}) || !slices.Equal(states, []uint32{1, 2, 4}) {
				t.Fatalf("action 36 offers sub-objectives %v and states %v", objectives, states)
			}
			for slot, want := range []uint32{ui.ScriptObjectiveParameter, ui.ScriptObjectiveStateParameter} {
				if kind := d.Script.Catalog.ParameterKind(false, 36, [10]uint32{mapload.ScriptInt, mapload.ScriptInt}, slot); kind != want {
					t.Fatalf("action 36 slot %d has kind %d, want %d", slot, kind, want)
				}
			}
		})
	}
}
