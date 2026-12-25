package game

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/ui"
)

// packageField returns the Maps page field key; false when absent.
func packageField(s *mapInspectionEdits, key string) (ui.InspectionField, bool) {
	for _, f := range s.WorkspaceFields("package") {
		if f.Key == key {
			return f, true
		}
	}
	return ui.InspectionField{}, false
}

// heldKeys is every text key of the open project.
func heldKeys(t *testing.T, s *mapInspectionEdits) []string {
	t.Helper()
	d, err := s.projectOrOpen()
	if err != nil {
		t.Fatal(err)
	}
	sets, err := heldTexts(s, d)
	if err != nil {
		t.Fatal(err)
	}
	return textKeys(sets)
}

// selectedRow is the project's selected mission row.
func selectedRow(s *mapInspectionEdits) mod.Mission {
	d := s.workspace.Project
	return d.Missions[d.Selected]
}

func TestInlineMissionTextFieldsShowOneLanguageAndWalkUndoRedo(t *testing.T) {
	s, _ := terrainPage(t)
	own := s.inspector.editorTextLanguage()
	other := map[string]string{"en": "ru", "ru": "en"}[own]
	field, ok := packageField(s, missionTitleKey+"."+own)
	if _, shown := packageField(s, missionTitleKey+"."+other); !ok || shown || field.Pair != "" || field.Tag != languageLabel(own) {
		t.Fatalf("mission title field of %s: %+v (%v), the %s field shown: %v", own, field, ok, other, shown)
	}
	if _, err := s.SetWorkspaceField("package", missionTitleKey+".en", "The Pass"); err != nil {
		t.Fatal(err)
	}
	row := selectedRow(s)
	k := row.TitleKey
	if want := makeTextKey(nil, missionTextBase(row, true)); k != want || row.Title != "The Pass" {
		t.Fatalf("title row %q %q, want key %q", row.TitleKey, row.Title, want)
	}
	if _, err := s.SetWorkspaceField("package", missionTitleKey+".ru", "Перевал"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetWorkspaceField("package", missionBriefKey+".en", "Hold the bridge."); err != nil {
		t.Fatal(err)
	}
	b := selectedRow(s).BriefKey
	if b == "" {
		t.Fatal("briefing key not allocated")
	}
	ruBytes := s.workspace.Project.Files[mod.StringsFile("ru")]
	if back, err := mod.ParseStrings(mod.StringsFile("ru"), ruBytes); err != nil || back[k] != "Перевал" {
		t.Fatalf("the Russian draft %q: %v", ruBytes, err)
	}
	for range 3 {
		if _, err := s.Undo(); err != nil {
			t.Fatal(err)
		}
	}
	if r := selectedRow(s); r.TitleKey != "" || r.BriefKey != "" || len(heldKeys(t, s)) != 0 {
		t.Fatalf("after three undos: row %q %q, keys %q", r.TitleKey, r.BriefKey, heldKeys(t, s))
	}
	for range 3 {
		if _, err := s.Redo(); err != nil {
			t.Fatal(err)
		}
	}
	if r := selectedRow(s); r.TitleKey != k || r.BriefKey != b || r.Title != "The Pass" {
		t.Fatalf("after redo: row %q %q %q", r.TitleKey, r.BriefKey, r.Title)
	}
	// Clearing both languages clears the citation and drops the unused key.
	if _, err := s.SetWorkspaceField("package", missionTitleKey+".ru", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetWorkspaceField("package", missionTitleKey+".en", ""); err != nil {
		t.Fatal(err)
	}
	if r := selectedRow(s); r.TitleKey != "" || slices.Contains(heldKeys(t, s), k) {
		t.Fatalf("after clearing both languages: key %q held %q", r.TitleKey, heldKeys(t, s))
	}
}

func TestEditingASharedMissionTextKeyForksIt(t *testing.T) {
	s, _ := terrainPage(t)
	own := s.inspector.editorTextLanguage()
	if _, err := s.SetWorkspaceField("package", missionTitleKey+"."+own, "Shared"); err != nil {
		t.Fatal(err)
	}
	d := s.workspace.Project
	first := d.Selected
	shared := d.Missions[first].TitleKey
	other := mod.CloneMission(d.Missions[first])
	other.Key, other.Number = "other", d.Missions[first].Number+1
	d.Missions = append(d.Missions, other)
	if _, err := s.SetWorkspaceField("package", missionTitleKey+"."+own, "Edited"); err != nil {
		t.Fatal(err)
	}
	d = s.workspace.Project
	row, rest := d.Missions[first], d.Missions[len(d.Missions)-1]
	file := d.Files[mod.StringsFile(own)]
	strs, err := mod.ParseStrings(mod.StringsFile(own), file)
	if err != nil {
		t.Fatal(err)
	}
	if rest.TitleKey != shared || strs[shared] != "Shared" || row.TitleKey == shared || strs[row.TitleKey] != "Edited" {
		t.Fatalf("shared key %q: the edited row cites %q, the other %q; strings %v", shared, row.TitleKey, rest.TitleKey, strs)
	}
}

// A mod whose mission title and briefing are typed in the inline EN/RU fields
// saves both strings files, keeps hand comments, reads in both languages and
// passes modrt.Load on both installs.
func TestInlineMissionTextsSavePublishAndShowBothLanguages(t *testing.T) {
	s, dir := terrainPage(t)
	made := tree(t, dir)
	if _, err := s.SetWorkspaceField("package", missionTitleKey+".en", "The Pass"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetWorkspaceField("package", missionTitleKey+".ru", "Перевал"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetWorkspaceField("package", missionBriefKey+".en", "Cross \"the\" pass."); err != nil {
		t.Fatal(err)
	}
	title := selectedRow(s).TitleKey
	brief := selectedRow(s).BriefKey
	if _, err := s.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	saved := tree(t, dir)
	if saved[mod.EntryName] != made[mod.EntryName] {
		t.Fatalf("the save changed the entry file:\n%s", saved[mod.EntryName])
	}
	for _, l := range textLanguages() {
		rel := mod.StringsFile(l)
		if _, ok := saved[rel]; !ok {
			t.Fatalf("the save wrote no %s: %v", rel, keysOf(saved))
		}
	}
	if rows := saved[mod.MissionsFile]; !strings.Contains(rows, strconv.Quote(title)) || !strings.Contains(rows, strconv.Quote(brief)) {
		t.Fatalf("the saved row does not cite the keys:\n%s", rows)
	}
	en := filepath.Join(dir, filepath.FromSlash(mod.StringsFile("en")))
	writeFileAll(t, en, append([]byte("# made inline\n"), saved[mod.StringsFile("en")]...))
	s = openInW(t, s, dir)
	if _, err := s.SetWorkspaceField("package", missionTitleKey+".en", "The High Pass"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(en); !strings.HasPrefix(string(b), "# made inline\n") || !strings.Contains(string(b), strconv.Quote(brief)+" = \"Cross \\\"the\\\" pass.\"\n") || !strings.Contains(string(b), strconv.Quote(title)+" = \"The High Pass\"\n") {
		t.Fatalf("the English file after the second save:\n%s", b)
	}
	for lang, want := range map[string][2]string{"en": {"The High Pass", "Cross \"the\" pass."}, "ru": {"Перевал", "Cross \"the\" pass."}} {
		d, _, err := mod.DescribeMissions(dir, "authored-map", lang)
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(d.Missions, func(m mod.Mission) bool { return m.TitleKey == title })
		if i < 0 || d.Missions[i].Title != want[0] || d.Missions[i].Brief != want[1] {
			t.Fatalf("%s: the starter's rows %+v", lang, d.Missions)
		}
	}
	out := t.TempDir()
	if _, err := s.SetWorkspaceField("package", "output", out); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetWorkspaceField("package", "publish", ""); err != nil {
		t.Fatal(err)
	}
	entries, err := mod.Resolve(out, []string{"authored-map"})
	if err != nil || len(entries) != 1 {
		t.Fatal(entries, err)
	}
	for base, want := range map[string]string{"rom1-en": "The High Pass", "rom1-ru": "Перевал"} {
		res, err := modrt.Load(entries, base, nil, modrt.Options{})
		if err != nil {
			t.Fatalf("%s: the check refused the published mod: %v", base, err)
		}
		i := slices.IndexFunc(res.Missions.Missions, func(m mod.Mission) bool { return m.TitleKey == title })
		if i < 0 || res.Missions.Missions[i].Title != want {
			t.Fatalf("%s: the published rows %+v", base, res.Missions.Missions)
		}
	}
}

// An English edit leaves an untouched empty Russian strings file as it was.
func TestInlineTextEditKeepsAnUntouchedEmptyLanguageFile(t *testing.T) {
	for _, body := range []string{"", "\r\n\r\n"} {
		s, dir := terrainPage(t)
		ru := filepath.Join(dir, filepath.FromSlash(mod.StringsFile("ru")))
		writeFileAll(t, ru, []byte(body))
		s = openInW(t, s, dir)
		if _, err := s.SetWorkspaceField("package", missionTitleKey+".en", "one"); err != nil {
			t.Fatal(err)
		}
		if _, err := s.SaveIntoMod(); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(ru)
		if err != nil || string(b) != body {
			t.Fatalf("the Russian file %q after an English edit: %q, %v", body, b, err)
		}
	}
}

// Adding a Russian text, saving and undoing removes the strings file at the
// next save; editing, saving and undoing restores the previous value.
func TestInlineTextUndoPastASaveRestoresTheStrings(t *testing.T) {
	s, dir := terrainPage(t)
	ru := filepath.Join(dir, filepath.FromSlash(mod.StringsFile("ru")))
	if _, err := s.SetWorkspaceField("package", missionTitleKey+".ru", "один"); err != nil {
		t.Fatal(err)
	}
	a := selectedRow(s).TitleKey
	if _, err := s.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(ru); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Undo(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(ru); !os.IsNotExist(err) {
		t.Fatalf("the Russian file the undone step made stays: %v", err)
	}
	if _, err := s.SetWorkspaceField("package", missionTitleKey+".ru", "один"); err != nil {
		t.Fatal(err)
	}
	a = selectedRow(s).TitleKey
	if _, err := s.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetWorkspaceField("package", missionTitleKey+".ru", "два"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	for _, step := range []func() (*ui.InspectionDocument, error){s.Undo, s.Redo, s.Undo} {
		if _, err := step(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(ru); !strings.Contains(string(b), strconv.Quote(a)+" = \"один\"") && !strings.Contains(string(b), a+" = \"один\"") {
		t.Fatalf("the Russian file after an undo past a save:\n%s", b)
	}
}

func TestMissionTextEditWritesOnlyItsOwnLanguage(t *testing.T) {
	s, _ := terrainPage(t)
	if _, err := s.SetWorkspaceField("package", missionTitleKey+".ru", "Перевал"); err != nil {
		t.Fatal(err)
	}
	k := selectedRow(s).TitleKey
	if en := s.workspace.Project.Files[mod.StringsFile("en")]; strings.Contains(string(en), k) {
		t.Fatalf("a Russian edit wrote the English strings: %q", en)
	}
	if _, err := s.SetWorkspaceField("package", missionTitleKey+".en", "The Pass"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetWorkspaceField("package", missionTitleKey+".en", ""); err != nil {
		t.Fatal(err)
	}
	if en := s.workspace.Project.Files[mod.StringsFile("en")]; strings.Contains(string(en), k) {
		t.Fatalf("clearing English left an empty entry: %q", en)
	}
}

// The X title and briefing pages of a mission map are the mission row's
// title and briefing keys: an edit on either side shows on the other, the
// save writes no page file for them, and a legacy page file without a key
// still shows.
func TestMissionMapTitleAndBriefingPagesAreTheRowsTexts(t *testing.T) {
	s, dir := terrainPage(t)
	own := s.inspector.editorTextLanguage()
	body := func(page string) ui.InspectionField {
		t.Helper()
		if _, err := s.SetWorkspaceField("pages", "page", page); err != nil {
			t.Fatal(err)
		}
		for _, f := range s.WorkspaceFields("pages") {
			if f.Key == "body" {
				return f
			}
		}
		t.Fatal("no page body field")
		return ui.InspectionField{}
	}
	if f := body("briefing.txt"); f.Label != s.inspector.word("editor.panel.briefing") {
		t.Fatalf("the text window does not name its page: %q", f.Label)
	}
	s.workspace.Pages[briefingPage] = []byte("Old page\r\n")
	if f := body("briefing.txt"); f.TextValue != "Old page\r\n" {
		t.Fatalf("a page file under a row without a key shows %q", f.TextValue)
	}
	if _, err := s.SetWorkspaceField("pages", "body", "Hold the bridge."); err != nil {
		t.Fatal(err)
	}
	if r := selectedRow(s); r.BriefKey == "" || r.Brief != "Hold the bridge." {
		t.Fatalf("the page edit left the row %q %q", r.BriefKey, r.Brief)
	}
	if f, _ := packageField(s, missionBriefKey+"."+own); f.TextValue != "Hold the bridge." {
		t.Fatalf("the mod window shows %q", f.TextValue)
	}
	if _, err := s.SetWorkspaceField("package", missionBriefKey+"."+own, "Hold the ford."); err != nil {
		t.Fatal(err)
	}
	if f := body("briefing.txt"); f.TextValue != "Hold the ford." {
		t.Fatalf("the page shows %q after the mod window edit", f.TextValue)
	}
	body("title.txt")
	if _, err := s.SetWorkspaceField("pages", "body", "The Ford"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	for name := range tree(t, dir) {
		if strings.HasSuffix(name, "/"+titlePage) || strings.HasSuffix(name, "/"+briefingPage) {
			t.Fatalf("the save wrote the page file %s", name)
		}
	}
	d, _, err := mod.DescribeMissions(dir, "authored-map", own)
	if err != nil {
		t.Fatal(err)
	}
	if i := slices.IndexFunc(d.Missions, func(m mod.Mission) bool { return m.Title == "The Ford" }); i < 0 || d.Missions[i].Brief != "Hold the ford." {
		t.Fatalf("the saved rows read %+v", d.Missions)
	}
}
