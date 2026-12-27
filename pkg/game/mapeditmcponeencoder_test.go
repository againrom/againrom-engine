package game

import (
	"encoding/json"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/rules"
	"againrom/pkg/ui"
)

type oneEncoderField struct {
	Key     string
	Kind    string
	Value   string
	Enabled *bool
}

// record and map_fields give their fields in the shape read gives them.
func TestRecordAndMapFieldsReadThroughOneFieldEncoder(t *testing.T) {
	e := agentEditor(t)
	_, must := editorMCP(t, e)
	must("add", map[string]any{"at": "map", "width": 32, "height": 32})
	added := commandReport(t, must("add", map[string]any{"at": "Unit", "x": 10, "y": 10, "values": map[string]any{"identity": 1}}))
	id := strconv.Itoa(int(added["script_id"].(float64)))
	check := func(name string, fields []oneEncoderField) map[string]oneEncoderField {
		t.Helper()
		if len(fields) == 0 {
			t.Fatalf("%s lists no field", name)
		}
		by := map[string]oneEncoderField{}
		for _, f := range fields {
			if f.Key == "" || f.Kind == "" || f.Enabled == nil {
				t.Fatalf("%s gives field %+v outside the one field shape (key, kind, value, enabled)", name, f)
			}
			by[f.Key] = f
		}
		return by
	}
	var rec struct{ Fields []oneEncoderField }
	if err := json.Unmarshal([]byte(must("read", map[string]any{"at": "Unit/0"}).Content[0].Text), &rec); err != nil {
		t.Fatal(err)
	}
	by := check("record", rec.Fields)
	var addressed struct{ Fields []oneEncoderField }
	if err := json.Unmarshal([]byte(must("read", map[string]any{"at": "tabs/0/Unit/0"}).Content[0].Text), &addressed); err != nil {
		t.Fatal(err)
	}
	if got := check("read", addressed.Fields); got["script_id"].Value != id || len(got) != len(by) {
		t.Fatal(got)
	}

	if s := by["script_id"]; s.Value != id || *s.Enabled || s.Kind != "line" && s.Kind != "number" {
		t.Fatalf("record's script_id field is %+v, want value %s and read-only", s, id)
	}
	var fields struct{ Fields []oneEncoderField }
	if err := json.Unmarshal([]byte(must("read", map[string]any{"at": "map/metadata"}).Content[0].Text), &fields); err != nil {
		t.Fatal(err)
	}
	check("metadata", fields.Fields)
}

// set mod/spells sets a spell's field and a global as the window does: the
// spells file the window's edit leaves is the file the MCP write leaves.
func TestWriteSpellsMakesTheWindowsEdit(t *testing.T) {
	setup := func(t *testing.T) (modHarness, string) {
		h := modFieldsMod(t, func(t *testing.T, x *MapInspector) string { withSpellTable(x); return "" })
		g := mapload.SpellGameOf(h.x.contextBase().table)
		for _, name := range rules.SpellCatalog() {
			if _, ok := rules.SpellNumber(g, name); ok {
				return h, name
			}
		}
		t.Fatal("no spell")
		return h, ""
	}
	win, name := setup(t)
	win.set(t, ui.ModSpellsScope, spellsGridKey, strconv.Itoa(slices.Index(rules.SpellCatalog(), name)+1))
	// set mod/spells takes the rows from the last up, the globals first.
	for _, c := range [][2]string{{spellGlobalKey + "mana_mul", "3/2"}, {"spell.mana", "20"}, {"spell.damage_min", "3"}, {"spell.damage_max", "9"}} {
		if _, err := win.edits().SetWorkspaceField(ui.ModSpellsScope, c[0], c[1]); err != nil {
			t.Fatalf("the window refuses %s = %s: %v", c[0], c[1], err)
		}
	}
	viaMCP, _ := setup(t)
	viaMCP.must("set", map[string]any{"at": "mod/spells", "rows": []any{
		row("spell."+name, "mana", "20", "damage_min", "3", "damage_max", "9"), row("global.all", "mana_mul", "3/2")}})
	want, got := win.edits().workspace.Project.Files[mod.SpellsFile], viaMCP.edits().workspace.Project.Files[mod.SpellsFile]
	if len(want) == 0 || string(want) != string(got) {
		t.Fatalf("the window's spells file:\n%s\nthe MCP write's:\n%s", want, got)
	}
}

// An empty value in a spell's picture field clears the picture, as the
// window does, and the saved mod loads without it.
func TestWriteSpellsClearsASpellPicture(t *testing.T) {
	h := modFieldsMod(t, func(t *testing.T, x *MapInspector) string { withSpellTable(x); return "" })
	g := mapload.SpellGameOf(h.x.contextBase().table)
	var name string
	for _, n := range rules.SpellCatalog() {
		if _, ok := rules.SpellNumber(g, n); ok {
			name = n
			break
		}
	}
	icon := spellPicturePNG(t, 36, 36, color.RGBA{R: 0xd0, A: 0xff})
	h.must("set", map[string]any{"at": "mod/spells", "rows": []any{row("spell."+name, "icon", hostFile(t, "Pic.png", icon), "mana", "20")}})
	if !strings.Contains(string(h.edits().workspace.Project.Files[mod.SpellsFile]), "pic.png") {
		t.Fatal("the write named no picture in the spells file")
	}
	r := h.tool("set", map[string]any{"at": "mod/spells", "rows": []any{row("spell."+name, "icon", "")}})
	if r.IsError {
		t.Fatalf("set mod/spells refuses an empty picture: %s", r.Content[0].Text)
	}
	if src := string(h.edits().workspace.Project.Files[mod.SpellsFile]); strings.Contains(src, "pic.png") || !strings.Contains(src, "mana") {
		t.Fatalf("the spells file after the clear:\n%s", src)
	}
	if _, err := h.edits().SetWorkspaceField("package", "save", ""); err != nil {
		t.Fatal(err)
	}
	_, res := h.loaded(t)
	i := spellRowIndex(res.Spells, name)
	if i < 0 || res.Spells.Rows[i].Icon.Set || res.Spells.Rows[i].Icon.Path != "" || res.Spells.Rows[i].Mana.Val != 20 {
		t.Fatalf("the loaded row %+v keeps the icon or loses the mana", res.Spells.Rows)
	}
}
