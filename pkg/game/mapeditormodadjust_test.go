package game

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
	"againrom/pkg/vfs"
	"againrom/pkg/words"
)

func parseMissionsFile(t *testing.T, dir string) mod.MissionData {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, mod.MissionsFile))
	if err != nil {
		t.Fatal(err)
	}
	d, err := mod.ParseMissions("ambush", mod.MissionsFile, b, func(k string) (string, bool) { return k, true }, "en")
	if err != nil {
		t.Fatalf("parse %s: %v\n%s", mod.MissionsFile, err, b)
	}
	return d
}

func TestModPageEditsRowAdjustmentsAndUndoes(t *testing.T) {
	_, e := workspaceFixture(t)
	dir := writeEditorProjectFixture(t, e)
	if err := workspaceField(e, "package", 0, dir); err != nil {
		t.Fatal(err)
	}
	s := e.Document().Edits.(*mapInspectionEdits)
	addField := func(fields []ui.InspectionField, key string) (ui.InspectionField, bool) {
		for _, f := range fields {
			if f.Key == key {
				return f, true
			}
		}
		return ui.InspectionField{}, false
	}
	if f, ok := addField(s.WorkspaceFields("package"), "adjust.0.add"); !ok || !f.Action || f.Meaning == "" {
		t.Fatalf("adjust.0.add = %+v (ok=%t), want action with help", f, ok)
	}
	for _, edit := range [][2]string{
		{"adjust.0.add", ""},
		{"adjust.0.character", "npc23"},
		{"adjust.0.body", "+5"},
		{"adjust.0.blade", ">=45"},
		{"adjust.0.fire_experience", "+5000"},
		{"adjust.0.pack", "Hard Leather Mail"},
		{"adjust.0.wear", "Iron Short Sword"},
		{"adjust.0.add", ""},
		{"adjust.1.spirit", "-3"},
	} {
		if _, err := s.SetWorkspaceField("package", edit[0], edit[1]); err != nil {
			t.Fatalf("set %s=%q: %v", edit[0], edit[1], err)
		}
	}
	fields := s.WorkspaceFields("package")
	for _, want := range []struct {
		key, parent, text string
	}{
		{"adjust.0.character", "", ""},
		{"adjust.0.body", "adjust.0.", "+5"},
		{"adjust.0.blade", "adjust.0.", ">=45"},
		{"adjust.0.blade_experience", "adjust.0.", "+5000"},
		{"adjust.0.pack", "adjust.0.", "Hard Leather Mail"},
		{"adjust.0.wear", "adjust.0.", "Iron Short Sword"},
		{"adjust.0.remove", "adjust.0.", ""},
		{"adjust.1.spirit", "adjust.1.", "-3"},
	} {
		f, ok := addField(fields, want.key)
		if !ok || f.Parent != want.parent || f.Meaning == "" {
			t.Fatalf("field %s = %+v (ok=%t), want parent %q and help", want.key, f, ok, want.parent)
		}
		if want.text != "" && f.TextValue != want.text {
			t.Fatalf("field %s TextValue = %q, want %q", want.key, f.TextValue, want.text)
		}
	}
	for _, key := range []string{"adjust.0.main_class", "adjust.0.main_sex", "party.0.main_class", "party.0.main_sex"} {
		if f, ok := addField(fields, key); !ok || len(f.Choices) != 3 || f.Choices[0].Value != 0 || f.Meaning == "" {
			t.Fatalf("%s choices: %+v", key, f)
		}
	}
	for _, bad := range [][2]string{
		{"adjust.1.character", "npc23"},
		{"adjust.0.body", "0"},
		{"adjust.0.body", "101"},
		{"adjust.0.body", "+0"},
		{"adjust.0.body", "bad"},
		{"adjust.0.blade_experience", "5000"},
		{"adjust.0.fire_experience", "-5"},
		{"adjust.0.luck", "5"},
	} {
		if _, err := s.SetWorkspaceField("package", bad[0], bad[1]); err == nil {
			t.Fatalf("invalid edit %s=%q was accepted", bad[0], bad[1])
		}
	}
	copyDir := filepath.Join(t.TempDir(), "ambush")
	if _, err := s.saveWorkspacePackage(copyDir); err != nil {
		t.Fatal(err)
	}
	wantAdjust := []mod.Adjustment{
		{
			Character:  "npc23",
			Stats:      [4]mod.AdjustValue{{On: true, Add: true, N: 5}},
			Skills:     [5]mod.AdjustValue{{On: true, AtLeast: true, N: 45}},
			Experience: [5]mod.AdjustValue{{On: true, Add: true, N: 5000}},
			RowGear:    mod.RowGear{Pack: []string{"Hard Leather Mail"}, Wear: []string{"Iron Short Sword"}},
		},
		{
			Character: mod.PartyHero,
			Stats:     [4]mod.AdjustValue{3: {On: true, Add: true, N: -3}},
		},
	}
	got := parseMissionsFile(t, copyDir)
	if !reflect.DeepEqual(got.Missions[0].Adjust, wantAdjust) {
		t.Fatalf("saved adjust = %+v, want %+v", got.Missions[0].Adjust, wantAdjust)
	}
	if _, err := s.SetWorkspaceField("package", "adjust.0.wear", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetWorkspaceField("package", "adjust.1.remove", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	got = parseMissionsFile(t, copyDir)
	if len(got.Missions[0].Adjust) != 1 || len(got.Missions[0].Adjust[0].Wear) != 0 {
		t.Fatalf("after clear+remove: %+v", got.Missions[0].Adjust)
	}
	if err := e.Key("undo"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	got = parseMissionsFile(t, copyDir)
	if len(got.Missions[0].Adjust) != 2 || got.Missions[0].Adjust[1].Character != mod.PartyHero || len(got.Missions[0].Adjust[0].Wear) != 0 {
		t.Fatalf("after one undo: %+v", got.Missions[0].Adjust)
	}
	if err := e.Key("undo"); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(s.workspace.Package.Adjust, wantAdjust) {
		t.Fatalf("after second undo: %+v, want %+v", s.workspace.Package.Adjust, wantAdjust)
	}
}

func TestModPageAdjustRoutesThroughWriteMissionAndWindowKeys(t *testing.T) {
	_, e, s, _ := graphEditFixture(t, "")
	_, must := editorMCP(t, e)
	must("set", map[string]any{"at": "mod/package", "fields": map[string]any{"adjust.0.add": ""}})
	must("set", map[string]any{"at": "mod/package", "fields": map[string]any{"adjust.0.body": "+5"}})
	if _, err := s.WriteModMission(s.workspace.Project.Missions[s.workspace.Project.Selected].Key, []ui.ModField{
		{Key: "adjust.0.add", Value: ""},
		{Key: "adjust.1.mind", Value: "40"},
		{Key: "adjust.1.main_class", Value: "fighter"},
		{Key: "adjust.1.main_sex", Value: "female"},
	}); err != nil {
		t.Fatal(err)
	}
	if len(s.workspace.Package.Adjust) != 2 || s.workspace.Package.Adjust[0].Character != mod.PartyHero {
		t.Fatalf("WriteModMission adjust = %+v", s.workspace.Package.Adjust)
	}
	other := s.workspace.Package.Adjust[1].Character
	if !e.FocusModField("adjust.0.body") {
		t.Fatal("FocusModField did not expand and focus adjust.0.body")
	}
	if err := e.Key("carddown"); err != nil {
		t.Fatal(err)
	}
	if s.workspace.Package.Adjust[0].Character != other || s.workspace.Package.Adjust[1].Character != mod.PartyHero {
		t.Fatalf("carddown did not reorder adjust blocks: %+v", s.workspace.Package.Adjust)
	}
	if err := e.Key("undo"); err != nil {
		t.Fatal(err)
	}
	if s.workspace.Package.Adjust[0].Character != mod.PartyHero || s.workspace.Package.Adjust[1].MainClass != "fighter" || s.workspace.Package.Adjust[1].MainSex != "female" {
		t.Fatalf("undo after carddown left %+v", s.workspace.Package.Adjust)
	}
	for _, lang := range []string{"english", "russian"} {
		book := words.For(lang)
		for _, id := range []string{
			"editor.mod.help.adjust.up", "editor.mod.help.adjust.down", "editor.mod.help.adjust.remove", "editor.mod.help.adjust.add",
		} {
			if text := book.Text(id); text == id || strings.TrimSpace(text) == "" {
				t.Errorf("%s missing word %q", lang, id)
			}
		}
	}
}

// documentModPage is the editor with a new mod folder open over an install
// whose carried item table holds the register folders.
func documentModPage(t *testing.T) (*mapInspectionEdits, string) {
	t.Helper()
	x, s := contextEditor(t)
	charactersInstall(t, x, "en")
	x.table.MagicItems = dbCollection{{}, {}}
	dir := filepath.Join(t.TempDir(), "authored-map")
	d, err := s.SetWorkspaceField("package", "folder", dir)
	if err != nil || d == nil {
		t.Fatalf("make %s: %v", dir, err)
	}
	return d.Edits.(*mapInspectionEdits), dir
}

func TestModDocumentTextEditsMultilineAndSavesUnchanged(t *testing.T) {
	s, folder := documentModPage(t)
	if _, err := s.SetWorkspaceField(ui.ModDocumentsScope, ui.DocumentNewKey, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetWorkspaceField(ui.ModDocumentsScope, "register.0.addtext", ""); err != nil {
		t.Fatal(err)
	}
	const scope = ui.ModDocumentsScope
	if _, err := s.SetWorkspaceField(scope, "register.0.source", "1"); err == nil {
		t.Fatal("a register with entries became a copy")
	}
	if _, err := s.SetWorkspaceField(scope, ui.DocumentNewKey, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetWorkspaceField(scope, "register.1.source", "2"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetWorkspaceField(scope, "register.0.remove", ""); err == nil {
		t.Fatal("removed the source of a copy")
	}
	// The register takes a look: a picture of each key's own size, a hovered
	// one after its plain one, and a colour.
	picture := func(w, h int) string {
		p := filepath.Join(t.TempDir(), "look.png")
		if err := os.WriteFile(p, assetPNG(t, w, h, color.RGBA{R: 90, A: 255}), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	for _, c := range []struct{ key, value, refusal string }{
		{"sheet", picture(640, 479), "640x480"},
		{"sheet", picture(640, 480), ""},
		{"left_hover", picture(56, 40), "left_hover"},
		{"left", picture(56, 40), ""},
		{"left_hover", picture(56, 40), ""},
		{"left", "", "left_hover"},
		{"left_hover", "", ""},
		{"text_color", "brown", "#rrggbb"},
		{"text_color", "#c0ffee", ""},
	} {
		_, err := s.SetWorkspaceField(scope, "register.0."+c.key, c.value)
		if c.refusal == "" && err != nil || c.refusal != "" && (err == nil || !strings.Contains(err.Error(), c.refusal)) {
			t.Fatalf("%s = %q: %v, want %q", c.key, c.value, err, c.refusal)
		}
	}
	const body = "First line\nSecond line\n\n  indented line\n"
	if _, err := s.SetWorkspaceField(ui.ModDocumentsScope, "register.0.entry.0.text", body); err != nil {
		t.Fatal(err)
	}
	fieldOf := func(s *mapInspectionEdits) (ui.InspectionField, bool) {
		for _, f := range s.WorkspaceFields(ui.ModDocumentsScope) {
			if f.Key == "register.0.entry.0.text" {
				return f, true
			}
		}
		return ui.InspectionField{}, false
	}
	field, ok := fieldOf(s)
	if !ok || !field.Wrap || field.TextLines != 8 || field.TextValue != body {
		t.Fatalf("document text field %+v (ok=%t)", field, ok)
	}
	if _, err := s.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	reopened := openInW(t, s, folder)
	var copied bool
	look := map[string]string{"sheet": "assets/documents/register1-sheet.png", "left": "assets/documents/register1-left.png", "left_hover": "", "text_color": "#c0ffee"}
	for _, field := range reopened.WorkspaceFields(scope) {
		if want, ok := look[strings.TrimPrefix(field.Key, "register.0.")]; ok && field.TextValue != want {
			t.Fatalf("saved %s is %q, want %q", field.Key, field.TextValue, want)
		}
		switch field.Key {
		case "register.1.source":
			copied = field.Value == 2 && len(field.Choices) == 3
		case "register.1.addtext", "register.1.addpicture":
			t.Fatalf("copy offers %s", field.Key)
		}
	}
	if !copied {
		t.Fatal("saved copy lost its source")
	}
	f, ok := fieldOf(reopened)
	if !ok || f.TextValue != body {
		t.Fatalf("saved document text %q, want %q", f.TextValue, body)
	}
	raw, err := os.ReadFile(filepath.Join(folder, filepath.FromSlash(mod.StringsFile("en"))))
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := mod.ParseStrings(mod.StringsFile("en"), raw)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, v := range parsed {
		found = found || v == body
	}
	if !found {
		t.Fatalf("strings file %q lacks the multiline text", raw)
	}
}

func TestAdjustDocumentsPickerWritesTheTextFieldsList(t *testing.T) {
	s, _ := documentModPage(t)
	if _, err := s.SetWorkspaceField(ui.ModDocumentsScope, ui.DocumentNewKey, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetWorkspaceField(ui.ModDocumentsScope, "register.0.addtext", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetWorkspaceField("package", "adjust.0.add", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetWorkspaceField("package", "adjust.0.documents", "1, 1.1"); err != nil {
		t.Fatal(err)
	}
	want := append([]string(nil), s.workspace.Package.Adjust[0].Documents...)
	if !reflect.DeepEqual(want, []string{"1", "1.1"}) {
		t.Fatalf("text field wrote %v", want)
	}
	if _, err := s.SetWorkspaceField("package", "adjust.0.documents", ""); err != nil {
		t.Fatal(err)
	}
	if len(s.workspace.Package.Adjust[0].Documents) != 0 {
		t.Fatalf("clear left %v", s.workspace.Package.Adjust[0].Documents)
	}
	var reg, entry int64
	for _, f := range s.WorkspaceFields("package") {
		if f.Key != "adjust.0.documents" {
			continue
		}
		for _, c := range f.Choices {
			gift, ok := documentGift(c.Value)
			if !ok {
				continue
			}
			switch gift {
			case "1":
				reg = c.Value
			case "1.1":
				entry = c.Value
			}
		}
	}
	if reg == 0 || entry == 0 {
		t.Fatalf("document picker choices lack 1 (%d) or 1.1 (%d)", reg, entry)
	}
	for _, code := range []int64{reg, entry} {
		if _, err := s.SetWorkspaceField("package", "adjust.0.documents", strconv.FormatInt(code, 10)); err != nil {
			t.Fatal(err)
		}
	}
	if got := s.workspace.Package.Adjust[0].Documents; !reflect.DeepEqual(got, want) {
		t.Fatalf("picker wrote %v, text field wrote %v", got, want)
	}
	// The wear and pack pickers store the item-table name and list the
	// display name decoded to engine text.
	weapon := int64(data.ComposeItemCode(0, 1, 0, 1))
	armour := int64(data.ComposeItemCode(0, 6, 0, 2))
	weaponRaw := []byte{0x8f, 0xe0, 0xa8, 0xa2, 0xa5, 0xe2}
	armourRaw := []byte{0x8e, 0xa4, 0xa5, 0xa6, 0xa4, 0xa0}
	s.inspector.table.Names = data.ItemNames{
		data.ItemCode(weapon): string(weaponRaw),
		data.ItemCode(armour): string(armourRaw),
	}
	s.inspector.recordOptions = nil
	weaponName, ok := s.partyItemName("weapon", weapon)
	if !ok || weaponName == "" {
		t.Fatalf("fixture weapon %#x has no table name", weapon)
	}
	armourName, ok := s.partyItemName("armour", armour)
	if !ok || armourName == "" {
		t.Fatalf("fixture armour %#x has no table name", armour)
	}
	wantLabel := plainText(fmt.Sprintf("%d: %s", weapon, vfs.DecodeText(weaponRaw)))
	listed := false
	for _, f := range s.WorkspaceFields("package") {
		if f.Key == "adjust.0.wear" {
			listed = slices.ContainsFunc(f.Choices, func(c ui.InspectionChoice) bool { return c.Value == weapon && c.Label == wantLabel })
		}
	}
	if !listed {
		t.Fatalf("the wear picker does not list the decoded display name %q", wantLabel)
	}
	for _, pick := range []struct {
		code int64
		name string
	}{{weapon, weaponName}, {armour, armourName}} {
		if _, err := s.SetWorkspaceField("package", "adjust.0.wear", ""); err != nil {
			t.Fatal(err)
		}
		if _, err := s.SetWorkspaceField("package", "adjust.0.wear", strconv.FormatInt(pick.code, 10)); err != nil {
			t.Fatal(err)
		}
		if got := s.workspace.Package.Adjust[0].Wear; !reflect.DeepEqual(got, []string{pick.name}) {
			t.Fatalf("picked item %#x stored %q, want its table name %q", pick.code, got, pick.name)
		}
	}
	cells, rest := mapload.PartyItemCells(s.workspace.Package.Adjust[0].Wear, s.inspector.table)
	if len(rest) != 0 || len(cells) != 1 {
		t.Fatalf("the game sorts the worn armour %q into cells %v and rest %q", armourName, cells, rest)
	}
	for cell, name := range cells {
		if cell < data.HumanCellArmour || name != armourName {
			t.Fatalf("the game put %q in cell %d, want an armour cell", name, cell)
		}
	}
}
