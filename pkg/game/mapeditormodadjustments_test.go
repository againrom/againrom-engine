package game

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

const adjustmentMissions = "[[mission]]\nkind = \"guest\"\nkey = \"monk\"\nnumber = 71\nmap = \"maps/monk.alm\"\nafter = 20\nadjust = [{ character = \"sellsword\", body = 45, blade = \"+10\", weapon = \"Common Iron Short Sword\", pack = [\"Common Iron Short Sword\"] }]\n[[mission]]\nkind = \"guest\"\nkey = \"second\"\nnumber = 72\nmap = \"maps/second.alm\"\nafter = 71\nadjust = [{ hero = true, spirit = \"+3\" }]\n"

const simpleAdjustmentMissions = "[[mission]]\nkind = \"guest\"\nkey = \"monk\"\nnumber = 71\nmap = \"maps/monk.alm\"\nafter = 20\nadjust = [{ character = \"sellsword\", body = 45 }]\n"

// adjustmentMod writes a mod whose mission 71 changes sellsword at its fresh
// start, with the map as the editor holds it, the character and its item.
func adjustmentMod(t *testing.T, e *ui.MapEditor, missions string) string {
	t.Helper()
	dir := writeEditorMod(t, t.TempDir(), missions)
	writeTestPlayInput(t, filepath.Join(dir, "maps", "monk.alm"), e.Document().SourceBytes)
	writeTestPlayInput(t, filepath.Join(dir, "maps", "second.alm"), e.Document().SourceBytes)
	writeTestPlayInput(t, filepath.Join(dir, "data", "characters.toml"), []byte("[[character]]\nkey = \"sellsword\"\nrow = \"Guard_1\"\nname = \"sellsword.name\"\n"))
	writeTestPlayInput(t, filepath.Join(dir, "text", "en", "strings.toml"), []byte("\"sellsword.name\" = \"Sellsword\"\n"))
	return dir
}

// adjustmentPageSetup opens a mod with an adjustment on the Character
// adjustments page; the item code names the iron short sword.
func adjustmentPageSetup(t *testing.T, missions string) (*mapInspectionEdits, string, int64) {
	t.Helper()
	f, e := workspaceFixture(t)
	withInstallTable(f.x)
	charactersInstall(t, f.x, "en")
	if c, ok := f.x.table.Weapons.(*fixtureCollection); ok {
		c.names[1] = "Short Sword"
	}
	code := int64(data.ComposeItemCode(0, 1, 0, 1))
	f.x.table.Names = data.ItemNames{data.ItemCode(code): "Iron Short Sword"}
	f.x.recordOptions, f.x.recordPictures = nil, nil
	dir := adjustmentMod(t, e, missions)
	return openInW(t, e.Document().Edits.(*mapInspectionEdits), dir), dir, code
}

// The Character adjustments page reads every adjustment of the mod's missions
// and writes it back unchanged.
func TestAdjustmentsPageRoundTripsAMissionsFileUnchanged(t *testing.T) {
	n, dir, _ := adjustmentPageSetup(t, adjustmentMissions)
	before, err := os.ReadFile(filepath.Join(dir, mod.MissionsFile))
	if err != nil {
		t.Fatal(err)
	}
	fields, kinds := n.ModPageFields(ui.ModAdjustmentsScope)
	shown := map[string]string{}
	for _, f := range fields {
		shown[f.Key] = pageShown(f)
	}
	if shown["adjust.monk.0.character"] == "" || shown["adjust.monk.0.body"] != "45" || shown["adjust.monk.0.blade"] != "+10" ||
		shown["adjust.second.0.character"] != "-1" || shown["adjust.second.0.spirit"] != "+3" {
		t.Fatalf("the page shows %v", shown)
	}
	if things := n.ModContents()[ui.ModPageName(ui.ModAdjustmentsScope)]; len(things) != 2 || things[0].Key != "adjust.monk.0" || things[1].Key != "adjust.second.0" {
		t.Fatalf("the left list shows %+v", things)
	}
	var rows []ui.ModPageRow
	at := map[string]int{}
	for _, f := range fields {
		r, ok := ui.ModRowOf(f.Key, kinds)
		if !ok || r.Field == "" || f.Action {
			continue
		}
		i, found := at[r.Row]
		if !found {
			i = len(rows)
			at[r.Row] = i
			rows = append(rows, ui.ModPageRow{Key: r.Row})
		}
		rows[i].Fields = append(rows[i].Fields, ui.ModField{Key: r.Field, Value: shown[f.Key]})
	}
	if len(rows) != 2 {
		t.Fatalf("the page shows %d rows, want 2: %+v", len(rows), rows)
	}
	if _, _, err := n.WriteModPage(ui.ModAdjustmentsScope, rows, false); err != nil {
		t.Fatalf("the page write: %v", err)
	}
	copyDir := filepath.Join(t.TempDir(), "ambush")
	if _, err := n.saveWorkspacePackage(copyDir); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(copyDir, mod.MissionsFile))
	if err != nil || !bytes.Equal(got, before) {
		t.Fatalf("the page changed %s:\n%s", mod.MissionsFile, got)
	}
}

// The Character adjustments page writes the chosen strength and sword to an
// adjustment of a mission.
func TestAdjustmentsPageWritesTheChosenStrengthAndSword(t *testing.T) {
	n, _, code := adjustmentPageSetup(t, simpleAdjustmentMissions)
	fields, _ := n.ModPageFields(ui.ModAdjustmentsScope)
	found := false
	for _, f := range fields {
		if f.Key == "adjust.monk.0.pack" {
			for _, c := range f.Choices {
				found = found || c.Value == code
			}
		}
	}
	if !found {
		t.Fatalf("the pack picker lacks the sword code %#x", code)
	}
	if _, err := n.SetWorkspaceField(ui.ModAdjustmentsScope, "adjust.monk.0.body", "+10"); err != nil {
		t.Fatalf("the strength edit: %v", err)
	}
	if _, err := n.SetWorkspaceField(ui.ModAdjustmentsScope, "adjust.monk.0.pack", strconv.FormatInt(code, 10)); err != nil {
		t.Fatalf("the sword edit: %v", err)
	}
	for _, edit := range [][2]string{{"0.another", ""}, {"1.main_class", "2"}, {"1.main_sex", "1"}} {
		if _, err := n.SetWorkspaceField(ui.ModAdjustmentsScope, "adjust.monk."+edit[0], edit[1]); err != nil {
			t.Fatal(edit, err)
		}
	}
	fields, _ = n.ModPageFields(ui.ModAdjustmentsScope)
	heads := map[string]bool{}
	for _, f := range fields {
		if f.Key == "adjust.monk.0.character" || f.Key == "adjust.monk.1.character" {
			heads[f.Group] = true
		}
	}
	if len(heads) != 2 {
		t.Fatalf("adjustment headings: %v", heads)
	}
	copyDir := filepath.Join(t.TempDir(), "ambush")
	if _, err := n.saveWorkspacePackage(copyDir); err != nil {
		t.Fatal(err)
	}
	got := parseMissionsFile(t, copyDir)
	if len(got.Missions) != 1 || len(got.Missions[0].Adjust) != 2 {
		t.Fatalf("saved missions %+v", got.Missions)
	}
	if b := got.Missions[0].Adjust[1]; b.Character != "sellsword" || b.MainClass != "mage" || b.MainSex != "male" {
		t.Fatalf("second adjustment %+v", b)
	}
	a := got.Missions[0].Adjust[0]
	if a.Character != "sellsword" || a.Stats[0] != (mod.AdjustValue{On: true, Add: true, N: 10}) {
		t.Fatalf("saved adjustment %+v", a)
	}
	if len(a.Pack) != 1 || a.Pack[0] != "Common Iron Short Sword" {
		t.Fatalf("saved pack %q", a.Pack)
	}
}
