package game

import (
	"bytes"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/rules"
	"againrom/pkg/ui"
)

// importRows is an editor whose open mod is new and whose other mod, made
// and saved by another editor at from, holds an armour with a sprite and a name in
// both languages, a weapon, a material record of that weapon (the second row
// the mod adds, since the armour is the first and a material may name it) and a global.
type importRows struct {
	modHarness
	from string
}

func newImportRows(t *testing.T, more ...func(h modHarness)) importRows {
	t.Helper()
	install := func(t *testing.T, x *MapInspector) string {
		x.setEditorMod(nil)
		x.table = fixtureItemTable(10, 5, 5)
		itemIcons(x)
		return ""
	}
	h := modFieldsMod(t, install)
	h.must("set", map[string]any{"at": "mod/globals", "rows": []any{newRow(ui.GlobalNewKey, "", "name", "goblins", "initial", "3")}})
	for _, f := range more {
		f(h)
	}
	h.set(t, "package", "save", "")
	return importRows{modFieldsMod(t, install), h.dir}
}

// items is the open mod's items as its page reads them.
func (h importRows) items(t *testing.T) mod.Data {
	t.Helper()
	s := h.edits()
	d, err := s.heldRows(s.workspace.Project, s.itemNames, itemFiles()...)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func (h importRows) call(args map[string]any) map[string]any {
	args["from_mod"] = h.from
	return args
}

// leavesModAsIs checks that a refused or dry call left the mod and its history.
func leavesModAsIs(t *testing.T, h importRows, call func()) {
	t.Helper()
	s := h.edits()
	before, steps := workspaceBytes(s.workspace), len(s.undoWorkspace)
	call()
	if s = h.edits(); !bytes.Equal(before, workspaceBytes(s.workspace)) || len(s.undoWorkspace) != steps {
		t.Fatal("the call changed the mod or its history")
	}
}

// A row the page refuses (a global's name the open mod holds) refuses the
// call in the page's words; rename gives the copy another name.
func TestImportModRowsRefusesATakenKeyAndRenameMapsIt(t *testing.T) {
	h := newImportRows(t)
	h.must("set", map[string]any{"at": "mod/globals", "rows": []any{newRow(ui.GlobalNewKey, "", "name", "goblins")}})
	args := map[string]any{"page": "globals", "keys": []string{"global.0"}}
	leavesModAsIs(t, h, func() {
		msg := toolError(t, h.tool("import_mod_rows", h.call(args)))
		if want := strings.Replace(h.x.word("editor.globals.err.twice"), "%s", "goblins", 1); !strings.Contains(msg, want) || !strings.HasPrefix(msg, "import_mod_rows changed nothing") {
			t.Fatalf("a taken name is refused with %q, want the page's %q", msg, want)
		}
	})
	args["rename"] = map[string]string{"global.0": "goblins_two"}
	h.must("import_mod_rows", h.call(args))
	s := h.edits()
	d, err := s.heldRows(s.workspace.Project, nil, mod.GlobalsFile)
	if err != nil {
		t.Fatal(err)
	}
	if g := d.Globals.Globals; len(g) != 2 || g[1].Name != "goblins_two" || g[1].Initial != 3 {
		t.Fatalf("the renamed global arrived as %+v", g)
	}
}

// spellsImport is an open mod, a saved other mod and its spell edit set.
func spellsImport(t *testing.T, edit func(r *mod.SpellRow)) (h modHarness, from, name string) {
	t.Helper()
	install := func(t *testing.T, x *MapInspector) string { withSpellTable(x); return "" }
	src := modFieldsMod(t, install)
	g := mapload.SpellGameOf(src.x.contextBase().table)
	for _, n := range rules.SpellCatalog() {
		if _, ok := rules.SpellNumber(g, n); ok && name == "" {
			name = n
		}
	}
	src.must("set", map[string]any{"at": "mod/spells", "rows": []any{row("spell."+name, "mana", "20",
		"cast", hostFile(t, "bolt-cast.16a", regCurSheet16A()), "burst", hostFile(t, "bolt-burst.16a", regCurSheet16A()))}})
	if _, err := src.edits().editKind(func(k kindFiles) error {
		return spellsRows.edits(k, nil, func(d *mod.Data) error { edit(spellRow(&d.Spells, name)); return nil })
	}); err != nil {
		t.Fatal(err)
	}
	src.set(t, "package", "save", "")
	return modFieldsMod(t, install), src.dir, name
}

func TestImportModRowsRefusesTwoSpellsAtOneKey(t *testing.T) {
	h, from, name := spellsImport(t, func(*mod.SpellRow) {})
	g := mapload.SpellGameOf(h.x.contextBase().table)
	for _, other := range rules.SpellCatalog() {
		if _, ok := rules.SpellNumber(g, other); !ok || other == name {
			continue
		}
		first, second := "spell."+name, "spell."+other
		for _, dry := range []bool{true, false} {
			leavesModAsIs(t, importRows{h, from}, func() {
				msg := toolError(t, h.tool("import_mod_rows", map[string]any{"from_mod": from, "page": "spells",
					"keys": []string{first, second}, "rename": map[string]string{first: second}, "dry": dry}))
				if !strings.Contains(msg, second) || !strings.Contains(msg, "twice") {
					t.Fatal(msg)
				}
			})
		}
		return
	}
	t.Fatal("no second spell")
}

// A spell's sheet rows and its imported mark, which the page shows as
// lines, arrive with its pictures.
func TestImportModRowsCarriesASpellsSheetRowsAndImportedMark(t *testing.T) {
	h, from, name := spellsImport(t, func(r *mod.SpellRow) {
		r.CastRow, r.BurstRow = mod.NewSpellSheet(1, 1, 20, 22, 1, 0), mod.NewSpellSheet(1, 16, 64, 64, 0, 0)
		r.Imported = mod.SpellBool{Set: true, Val: true}
	})
	icon := spellPicturePNG(t, 36, 36, color.RGBA{R: 0xd0, A: 0xff})
	h.must("set", map[string]any{"at": "mod/spells", "rows": []any{row("spell."+name, "icon", hostFile(t, "Pic.png", icon))}})
	h.must("import_mod_rows", map[string]any{"from_mod": from, "page": "spells", "keys": []string{"spell." + name}})
	s := h.edits()
	d, err := s.heldRows(s.workspace.Project, nil, mod.SpellsFile)
	if err != nil {
		t.Fatal(err)
	}
	i := spellRowIndex(d.Spells, name)
	if i < 0 {
		t.Fatal("the spell did not arrive")
	}
	r := d.Spells.Rows[i]
	if r.Icon.Set || r.Icon.Path != "" {
		t.Fatalf("the destination icon survived: %+v", r.Icon)
	}
	sheet := func(s *mod.SpellSheet) []int32 {
		var out []int32
		for _, v := range s.Ints() {
			out = append(out, v.Val)
		}
		return out
	}
	if r.CastRow == nil || r.BurstRow == nil || !r.Cast.Set || !slices.Equal(sheet(r.CastRow), []int32{1, 1, 20, 22, 1, 0, 0}) ||
		!slices.Equal(sheet(r.BurstRow), []int32{1, 16, 64, 64, 0, 0, 0}) || !r.Imported.Val {
		t.Fatalf("the spell arrived with cast_row %+v, burst_row %+v, imported %v", r.CastRow, r.BurstRow, r.Imported.Val)
	}
}

// A row showing a line the page cannot write (a spell's self_cast, kept by
// the file) refuses the call and its dry run, naming the row and the line.
func TestImportModRowsRefusesALineThePageCannotWrite(t *testing.T) {
	h, from, name := spellsImport(t, func(r *mod.SpellRow) { r.SelfCast = mod.SpellBool{Set: true, Val: true} })
	for _, dry := range []bool{true, false} {
		msg := toolError(t, h.tool("import_mod_rows", map[string]any{"from_mod": from, "page": "spells", "keys": []string{"spell." + name}, "dry": dry}))
		if !strings.Contains(msg, `"spell.`+name+`"`) || !strings.Contains(msg, "kept (casting on oneself)") {
			t.Fatalf("dry %v: the row is refused with %q", dry, msg)
		}
	}
	s := h.edits()
	if d, err := s.heldRows(s.workspace.Project, nil, mod.SpellsFile); err != nil || spellRowIndex(d.Spells, name) >= 0 {
		t.Fatalf("the refused call wrote the spell (%v)", err)
	}
}

// A body keeps each frame's time; one of one picture arrives. The fixture
// admits no body to a save, so the draft's files go to the folder.
func TestImportModRowsCarriesABodysFrameTimes(t *testing.T) {
	src := modFieldsMod(t, pagesInstall)
	bodiesInstall(t, src.x)
	src.set(t, "package", "save", "")
	src.set(t, ui.ModBodiesScope, bodiesAddKey, sheetFile(t, "Hammer Two.png", color.NRGBA{R: 0x30, G: 0x50, B: 0xc0, A: 0xff}))
	src.set(t, ui.ModBodiesScope, "body.0.picturelight", sheetFile(t, "Hammer Light.png", color.NRGBA{R: 0x60, G: 0x80, B: 0xf0, A: 0xff}))
	src.set(t, ui.ModBodiesScope, bodiesAddKey, sheetFile(t, "Axe.png", color.NRGBA{R: 0xc0, G: 0x50, B: 0x30, A: 0xff}))
	var want []int
	s := src.edits()
	if _, err := s.editKind(func(k kindFiles) error {
		return bodiesRows.edits(k, nil, func(d *mod.Data) error {
			b := &d.Bodies
			for i := range b.Bodies[0].Move.Ticks {
				b.Bodies[0].Move.Ticks[i] = i + 2
			}
			want = slices.Clone(b.Bodies[0].Move.Ticks)
			return nil
		})
	}); err != nil || len(want) < 2 {
		t.Fatal(want, err)
	}
	for rel, b := range src.edits().workspace.Project.Files {
		path := filepath.Join(src.dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h := modFieldsMod(t, pagesInstall)
	bodiesInstall(t, h.x)
	h.must("import_mod_rows", map[string]any{"from_mod": src.dir, "page": "bodies", "keys": []string{"body.0"}})
	if b := heldBodies(t, h.edits()).Bodies; len(b) != 1 || !slices.Equal(b[0].Move.Ticks, want) {
		t.Errorf("the body arrived as %+v, want move ticks %v", b, want)
	}
	h.must("import_mod_rows", map[string]any{"from_mod": src.dir, "page": "bodies", "keys": []string{"body.1"}})
	if b := heldBodies(t, h.edits()).Bodies; len(b) != 2 || b[1].Name != "axe" || b[1].HeroesLight != b[1].Heroes {
		t.Errorf("the body of one picture arrived as %+v", b)
	}
}
