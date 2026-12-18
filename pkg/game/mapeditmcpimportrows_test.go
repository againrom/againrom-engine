package game

import (
	"bytes"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strconv"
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
	from   string
	sprite []byte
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
	source, png := assetFile(t, "bone.png", assetPNG(t, 32, 32, color.RGBA{200, 40, 40, 255}))
	h.must("write_items", map[string]any{"rows": []any{
		newRow(itemsNewArmour, installValue(t, h.x, "Soft Mail"), "name.en", "Mail of Ash", "name.ru", "Пепельная кольчуга", "price", "55", "sprite", source),
		newRow(itemsNewWeapon, installValue(t, h.x, "Dagger"), "name.en", "Star Blade")}})
	h.must("write_items", map[string]any{"rows": []any{newRow(itemsNewMaterial, strconv.Itoa(len(h.x.installItems())+2))}})
	h.must("write_globals", map[string]any{"rows": []any{newRow(ui.GlobalNewKey, "", "name", "goblins", "initial", "3")}})
	for _, f := range more {
		f(h)
	}
	h.set(t, "package", "save", "")
	return importRows{modFieldsMod(t, install), h.dir, png}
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

// Rows with a picture and texts arrive as one undo step: the armour with
// its sprite's bytes and its name in both languages, the weapon under the
// key the page makes beside the open mod's own weapon, and the material
// naming the copied weapon, not the open mod's one of the same key.
func TestImportModRowsCopiesRowsWithPicturesAndTextsAsOneUndoStep(t *testing.T) {
	h := newImportRows(t)
	h.must("write_items", map[string]any{"rows": []any{newRow(itemsNewWeapon, installValue(t, h.x, "Dagger"), "name.en", "Own Blade")}})
	steps := len(h.edits().undoWorkspace)
	r := commandReport(t, h.must("import_mod_rows", h.call(map[string]any{"page": "items", "keys": []string{"material.0", "item.armour", "weapon.weapon"}})))
	if len(h.edits().undoWorkspace) != steps+1 {
		t.Fatalf("the import took %d undo steps", len(h.edits().undoWorkspace)-steps)
	}
	keys, _ := r["rows"].(map[string]any)
	weapon, _ := keys["weapon.weapon"].(string)
	if weapon == "" || weapon == "weapon.weapon" || keys["item.armour"] == nil || keys["material.0"] == nil {
		t.Fatalf("the result's rows %v", r["rows"])
	}
	d := h.items(t)
	armours, materials := d.Items.Of(mod.ItemArmour), d.Items.Of(mod.ItemMaterial)
	if len(armours) != 1 || armours[0].Name != "Mail of Ash" || armours[0].Price != 55 || d.Strings["ru"][armours[0].NameKey] != "Пепельная кольчуга" {
		t.Fatalf("the armour arrived as %+v", armours)
	}
	if got := h.edits().workspace.Project.Files[armours[0].Sprite]; !bytes.Equal(got, h.sprite) {
		t.Fatalf("the sprite %s holds %d bytes, want %d", armours[0].Sprite, len(got), len(h.sprite))
	}
	if len(d.Items.Of(mod.ItemWeapon)) != 2 || len(materials) != 1 || "weapon."+materials[0].Item != weapon {
		t.Fatalf("the material names %+v, the copied weapon is %s", materials, weapon)
	}
	h.must("undo", map[string]any{})
	if d := h.items(t); len(d.Items.Of(mod.ItemArmour)) != 0 || len(d.Items.Of(mod.ItemWeapon)) != 1 || len(d.Items.Of(mod.ItemMaterial)) != 0 {
		t.Fatal("one undo did not take the whole import back")
	}
}

// A row the page refuses (a global's name the open mod holds) refuses the
// call in the page's words; rename gives the copy another name.
func TestImportModRowsRefusesATakenKeyAndRenameMapsIt(t *testing.T) {
	h := newImportRows(t)
	h.must("write_globals", map[string]any{"rows": []any{newRow(ui.GlobalNewKey, "", "name", "goblins")}})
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

// A choice naming a row the call does not copy and the open mod does not
// hold refuses, naming it; rename points it at a row of the open mod.
func TestImportModRowsRefusesADanglingReferenceAndRenameMapsIt(t *testing.T) {
	h := newImportRows(t)
	args := map[string]any{"page": "items", "keys": []string{"material.0"}}
	leavesModAsIs(t, h, func() {
		if msg := toolError(t, h.tool("import_mod_rows", h.call(args))); !strings.Contains(msg, `"weapon.weapon"`) || !strings.Contains(msg, "rename") {
			t.Fatalf("a dangling reference is refused with %q", msg)
		}
	})
	r := commandReport(t, h.must("write_items", map[string]any{"rows": []any{
		newRow(itemsNewWeapon, installValue(t, h.x, "Dagger"), "name.en", "First"), newRow(itemsNewWeapon, installValue(t, h.x, "Dagger"), "name.en", "Second")}}))
	rows, _ := r["rows"].([]any)
	second, _ := rows[1].(string)
	args["rename"] = map[string]string{"weapon.weapon": second}
	h.must("import_mod_rows", h.call(args))
	if m := h.items(t).Items.Of(mod.ItemMaterial); len(m) != 1 || "weapon."+m[0].Item != second {
		t.Fatalf("the material names %+v, want %s", m, second)
	}
}

// A picture the open mod holds with other bytes refuses in the import's
// words and changes nothing; replace true replaces it.
func TestImportModRowsReplacesAHeldPictureOnlyWithReplace(t *testing.T) {
	h := newImportRows(t)
	other, old := assetFile(t, "bone.png", assetPNG(t, 32, 32, color.RGBA{40, 200, 40, 255}))
	h.must("write_items", map[string]any{"rows": []any{newRow(itemsNewArmour, installValue(t, h.x, "Soft Mail"), "sprite", other)}})
	rel := mod.AssetsFolder + "/items/bone.png"
	args := map[string]any{"page": "items", "keys": []string{"item.armour"}}
	leavesModAsIs(t, h, func() {
		msg := toolError(t, h.tool("import_mod_rows", h.call(args)))
		if want := strings.SplitN(h.x.word("editor.asset.replace"), "%s", 2)[0]; !strings.Contains(msg, want) || !strings.Contains(msg, "replace true") {
			t.Fatalf("a held picture is refused with %q", msg)
		}
	})
	if !bytes.Equal(h.edits().workspace.Project.Files[rel], old) {
		t.Fatal("the refused import changed the held picture")
	}
	args["replace"] = true
	h.must("import_mod_rows", h.call(args))
	if !bytes.Equal(h.edits().workspace.Project.Files[rel], h.sprite) || len(h.items(t).Items.Rows) != 2 {
		t.Fatal("import_mod_rows with replace did not replace the picture and add the row")
	}
}

// dry lists the rows, files, texts and renames and changes nothing.
func TestImportModRowsDryListsAndChangesNothing(t *testing.T) {
	h := newImportRows(t)
	var r map[string]any
	leavesModAsIs(t, h, func() {
		r = commandReport(t, h.must("import_mod_rows", h.call(map[string]any{"page": "items", "keys": []string{"item.armour", "weapon.weapon", "material.0"}, "dry": true})))
	})
	rows, _ := r["rows"].([]any)
	files, _ := r["files"].([]any)
	texts, _ := r["texts"].([]any)
	if r["dry"] != true || len(rows) != 3 || len(files) != 1 || len(texts) < 3 {
		t.Fatalf("the dry call lists %v", r)
	}
	if file, _ := files[0].(map[string]any); file["row"] != "item.armour" || file["file"] != mod.AssetsFolder+"/items/bone.png" {
		t.Fatalf("the dry call lists the file %v", files[0])
	}
}

// An armour, a weapon and a change of a game item that from_mod switches
// off arrive switched off.
func TestImportModRowsCarriesRowsSwitchedOff(t *testing.T) {
	h := newImportRows(t, func(h modHarness) {
		h.must("write_items", map[string]any{"rows": []any{newRow(itemsNewChange, installValue(t, h.x, "Dagger"), "price", "9")}})
		h.must("write_items", map[string]any{"rows": []any{row("item.armour", "off", ""), row("weapon.weapon", "off", ""), row("change.0", "off", "")}})
	})
	r := commandReport(t, h.must("import_mod_rows", h.call(map[string]any{"page": "items", "keys": []string{"item.armour", "weapon.weapon", "change.0"}})))
	keys, _ := r["rows"].(map[string]any)
	d := h.items(t).Items
	for _, k := range []string{"item.armour", "weapon.weapon"} {
		copied, _ := keys[k].(string)
		if _, key, _ := strings.Cut(copied, "."); key == "" || !rowOff(d, key) {
			t.Errorf("%s arrived as %s, switched on", k, copied)
		}
	}
	if i := slices.IndexFunc(d.Changes, func(c mod.ItemChange) bool { return c.Price != nil && *c.Price == 9 }); i < 0 || d.Changes[i].Off == nil || !*d.Changes[i].Off {
		t.Errorf("the change arrived as %+v", d.Changes)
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
	src.must("write_spells", map[string]any{"rows": []any{row("spell."+name, "mana", "20",
		"cast", hostFile(t, "bolt-cast.16a", regCurSheet16A()), "burst", hostFile(t, "bolt-burst.16a", regCurSheet16A()))}})
	if _, err := src.edits().editSpells(src.x.contextBase().table, func(d *mod.SpellData) error { edit(spellRow(d, name)); return nil }); err != nil {
		t.Fatal(err)
	}
	src.set(t, "package", "save", "")
	return modFieldsMod(t, install), src.dir, name
}

// A spell's sheet rows and its imported mark, which the page shows as
// lines, arrive with its pictures.
func TestImportModRowsCarriesASpellsSheetRowsAndImportedMark(t *testing.T) {
	h, from, name := spellsImport(t, func(r *mod.SpellRow) {
		r.CastRow, r.BurstRow = mod.NewSpellSheet(1, 1, 20, 22, 1, 0), mod.NewSpellSheet(1, 16, 64, 64, 0, 0)
		r.Imported = mod.SpellBool{Set: true, Val: true}
	})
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
	sheet := func(s *mod.SpellSheet) []int32 {
		var out []int32
		for _, v := range s.Ints() {
			out = append(out, v.Val)
		}
		return out
	}
	if r.CastRow == nil || r.BurstRow == nil || !r.Cast.Set || !slices.Equal(sheet(r.CastRow), []int32{1, 1, 20, 22, 1, 0}) ||
		!slices.Equal(sheet(r.BurstRow), []int32{1, 16, 64, 64, 0, 0}) || !r.Imported.Val {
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
		return s.editBodies(k.w, func(b *mod.BodyData) error {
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
