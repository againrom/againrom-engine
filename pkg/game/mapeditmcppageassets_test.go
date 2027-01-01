package game

import (
	"bytes"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/rules"
	"againrom/pkg/ui"
)

// readShowsPage checks read mod/<page> against what the page shows: shown is,
// for a row key of the read, the page with that row shown and the key
// prefix of its fields there; each field the page shows of the row stands
// in the read's row with the value the page shows, in the page's group
// where it names one. The read gives rows rows.
func readShowsPage(t *testing.T, h modHarness, scope string, rows int, shown func(row string) (string, []ui.InspectionField)) flatPageRead {
	t.Helper()
	read := h.pageRead(t, scope, false)
	if len(read.Rows) != rows {
		t.Fatalf("read mod/%s gives %d rows, the page shows %d", scope, len(read.Rows), rows)
	}
	for _, r := range read.Rows {
		prefix, fields := shown(r.Key)
		n := 0
		for _, f := range fields {
			rest, ok := strings.CutPrefix(f.Key, prefix)
			if !ok || rest == "" || f.Picture != nil {
				continue
			}
			n++
			i := slices.IndexFunc(r.Fields, func(g modFieldRead) bool { return g.Key == rest })
			switch {
			case i < 0:
				t.Fatalf("read mod/%s row %s has no field %s: %+v", scope, r.Key, rest, r.Fields)
			case r.Fields[i].Value != pageShown(f):
				t.Fatalf("read mod/%s %s.%s = %q, the page shows %q", scope, r.Key, rest, r.Fields[i].Value, pageShown(f))
			case f.Group != "" && r.Group != f.Group:
				t.Fatalf("read mod/%s row %s is in group %q, the page shows %q", scope, r.Key, r.Group, f.Group)
			}
		}
		if n == 0 {
			t.Fatalf("the %s page shows no field of row %s", scope, r.Key)
		}
	}
	return read
}

// pageAsShown is the page of scope as it shows, its row keys "<kind>.<id>"
// prefixing their fields.
func pageAsShown(h modHarness, scope string) func(string) (string, []ui.InspectionField) {
	return func(row string) (string, []ui.InspectionField) { return row + ".", h.edits().WorkspaceFields(scope) }
}

// refusedAsHeld checks a set mod/<page> of rows that imports a picture over a
// file the mod holds already: the question is reported, nothing changes.
func refusedAsHeld(t *testing.T, h modHarness, scope string, rows []any) {
	t.Helper()
	s := h.edits()
	before, steps := workspaceBytes(s.workspace), len(s.undoWorkspace)
	msg := toolError(t, h.tool("set", map[string]any{"at": "mod/" + scope, "rows": rows}))
	if !strings.Contains(msg, "already holds") || !strings.Contains(msg, "confirmed true") {
		t.Fatalf("set mod/%s over a held picture is refused with %q", scope, msg)
	}
	if s = h.edits(); !bytes.Equal(before, workspaceBytes(s.workspace)) || len(s.undoWorkspace) != steps {
		t.Fatalf("the refused set mod/%s changed the mod or its history", scope)
	}
}

// imported checks that the draft holds the picture rel imported, with the
// bytes of the host file source.
func imported(t *testing.T, h modHarness, rel string, data []byte) {
	t.Helper()
	if got := h.edits().workspace.Project.Files[rel]; !bytes.Equal(got, data) {
		t.Fatalf("the write imported %d bytes at %s, want %d", len(got), rel, len(data))
	}
}

func TestReadWriteTerrainPage(t *testing.T) {
	h := modFieldsMod(t, pagesInstall)
	dune := groundPNG(t, "Dune.png", squaresPicture(2, 1))
	read := func(t *testing.T, h modHarness) flatPageRead {
		held, err := h.edits().heldRows(h.edits().workspace.Project, nil, mod.TerrainFile)
		if err != nil {
			t.Fatal(err)
		}
		return readShowsPage(t, h, ui.ModTerrainScope, len(held.Terrain.Groups), func(row string) (string, []ui.InspectionField) {
			group := strings.TrimPrefix(row, "ground.")
			h.set(t, ui.ModTerrainScope, terrainGridKey, group)
			return group + ".", h.edits().WorkspaceFields(ui.ModTerrainScope)
		})
	}
	flatPageCase{scope: ui.ModTerrainScope, read: read,
		setup: adds(ui.ModTerrainScope, terrainAddKey, groundPNG(t, "Glacier.png", squaresPicture(3, 2)), terrainAddKey, groundPNG(t, "Moss.png", squaresPicture(2, 2))),
		write: func(read flatPageRead) []any {
			return []any{row(read.Rows[0].Key, "name", "Ice", "kind", "2"), row(read.Rows[1].Key, "name", "Bog"),
				newRow(terrainAddKey, dune, "name", "Dune")}
		},
		finds: func(res modrt.Result) bool {
			g := res.Terrain.Groups
			return len(g) == 3 && g[0].Name == "Ice" && g[0].Class == 2 && g[1].Name == "Bog" && g[2].Name == "Dune"
		},
		refuse: []any{row("ground.14", "name", "Kept"), newRow(terrainAddKey, groundPNG(t, "wide.png", squaresPicture(8, 8)))},
		words:  "64 squares"}.round(t, h)
	form := commandReport(t, h.must("read", map[string]any{"at": "mod/terrain/ground.15"}))
	if f := readAddressField(t, form, "name"); f["min_bytes"] != float64(1) || f["max_bytes"] != float64(32) {
		t.Fatal(f)
	}
	// The new ground's picture became its strips in the write's step.
	d := h.edits().workspace.Project
	for b := range 4 {
		if d.Files[modStripFile(15, b)] == nil {
			t.Fatalf("the new ground's strip %d is not in the mod: %v", b, keysOf(d.Files))
		}
	}
}

func TestReadWriteItemsPage(t *testing.T) {
	h := modFieldsMod(t, func(t *testing.T, x *MapInspector) string {
		x.setEditorMod(nil)
		x.table = fixtureItemTable(10, 5, 5)
		x.table.Materials = wholeScale{x.table.Materials.(fixtureScale)}
		itemIcons(x)
		return ""
	})
	kinds := []string{"item", "weapon", "change", "material", "factor"}
	read := func(t *testing.T, h modHarness) flatPageRead {
		rows := map[string]bool{}
		every, _ := h.edits().ModPageFields(ui.ModItemsScope)
		for _, f := range every {
			kind, rest, _ := strings.Cut(f.Key, ".")
			if id, field, _ := strings.Cut(rest, "."); slices.Contains(kinds, kind) && field != "" {
				rows[kind+"."+id] = true
			}
		}
		// The page shows one base's records at a time; every record shows in
		// the page with every row.
		return readShowsPage(t, h, ui.ModItemsScope, len(rows), func(row string) (string, []ui.InspectionField) {
			every, _ := h.edits().ModPageFields(ui.ModItemsScope)
			return row + ".", every
		})
	}
	flatPageCase{scope: ui.ModItemsScope, read: read, same: true,
		setup: adds(ui.ModItemsScope, itemsNewArmour, installValue(t, h.x, "Soft Mail"), itemsNewChange, installValue(t, h.x, "Dagger")),
		write: func(flatPageRead) []any {
			return []any{row("item.armour", "price", "55", "name.en", "Mail of Ash"), row("change.0", "price", "7")}
		},
		finds: func(res modrt.Result) bool {
			d := res.Items
			a := d.Of(mod.ItemArmour)
			return len(a) == 1 && a[0].Price == 55 && len(d.Changes) == 1 && d.Changes[0].Price != nil && *d.Changes[0].Price == 7 &&
				a[0].Name == "Mail of Ash"
		},
		refuse: []any{row("item.armour", "price", "66"), row("change.0", "price", "a lot")}, words: "a lot"}.round(t, h)

	form := commandReport(t, h.must("read", map[string]any{"at": "mod/items/change.0"}))
	for _, key := range []string{"price", "damage-min"} {
		if f := readAddressField(t, form, key); f["inherit"] != true || f["default"] == nil {
			t.Fatalf("missing inherited %s: %v", key, f)
		}
	}
	// A material the mod adds has its word, base and factors on the page and
	// goes with the records that name it.
	adds(ui.ModItemsScope, itemsNewMaterialKey, "", "factor.material-own-material.name.en", "Damascus", "factor.material-own-material.weight", "0.5")(t, h)
	added := func() []mod.FactorRow {
		d, err := h.edits().heldItems()
		if err != nil {
			t.Fatal(err)
		}
		return d.Factors.AddedMaterials()
	}
	if rows := added(); len(rows) != 1 || rows[0].Base != "Iron" || len(rows[0].Words) != 1 || rows[0].Words[0] != "Damascus" {
		t.Fatalf("the page adds %+v", rows)
	}
	h.must("set", map[string]any{"at": "mod/items", "rows": []any{map[string]any{"key": "factor.material-own-material", "remove": true}}})
	if rows := added(); len(rows) != 0 {
		t.Fatalf("the page leaves %+v", rows)
	}

	// A sprite comes in as a picture of the computer under a fresh name in
	// one step; a second picture of that name is the window's question.
	source, png := assetFile(t, "bone.png", assetPNG(t, 32, 32, color.RGBA{200, 40, 40, 255}))
	steps := len(h.edits().undoWorkspace)
	h.must("set", map[string]any{"at": "mod/items", "rows": []any{row("item.armour", "sprite", source)}})
	imported(t, h, mod.AssetsFolder+"/items/bone.png", png)
	if len(h.edits().undoWorkspace) != steps+1 {
		t.Fatal("the sprite's import is not one undo step")
	}
	other, _ := assetFile(t, "bone.png", assetPNG(t, 32, 32, color.RGBA{40, 200, 40, 255}))
	adds(ui.ModItemsScope, itemsNewWeapon, installValue(t, h.x, "Dagger"))(t, h)
	refusedAsHeld(t, h, ui.ModItemsScope, []any{row("weapon.weapon", "sprite", other)})
	// The write makes the refusals set makes: an action answered
	// confirmed with no question.
	if msg := toolError(t, h.tool("set", map[string]any{"at": "mod/items", "rows": []any{row("item.armour", "off", "confirmed")}})); !strings.Contains(msg, h.x.word("editor.mod.noquestion")) {
		t.Fatalf("an action answered confirmed is refused with %q", msg)
	}
}

func TestReadWriteSpellsPage(t *testing.T) {
	h := modFieldsMod(t, func(t *testing.T, x *MapInspector) string { withSpellTable(x); return "" })
	g := mapload.SpellGameOf(h.x.contextBase().table)
	catalog := rules.SpellCatalog()
	var game []string
	for _, name := range catalog {
		if _, ok := rules.SpellNumber(g, name); ok {
			game = append(game, name)
		}
	}
	a, b := game[0], game[1]
	read := func(t *testing.T, h modHarness) flatPageRead {
		return readShowsPage(t, h, ui.ModSpellsScope, len(game)+1, func(row string) (string, []ui.InspectionField) {
			if row == "global.all" {
				if !h.edits().spellGlobals {
					h.set(t, ui.ModSpellsScope, spellsGlobalsKey, "")
				}
				return spellGlobalKey, h.edits().WorkspaceFields(ui.ModSpellsScope)
			}
			name := strings.TrimPrefix(row, spellFieldPrefix)
			h.set(t, ui.ModSpellsScope, spellsGridKey, strconv.Itoa(slices.Index(catalog, name)+1))
			return spellFieldPrefix, h.edits().WorkspaceFields(ui.ModSpellsScope)
		})
	}
	flatPageCase{scope: ui.ModSpellsScope, read: read, same: true,
		setup: func(*testing.T, modHarness) {},
		write: func(flatPageRead) []any {
			return []any{row("spell."+a, "mana", "20", "damage_min", "3", "damage_max", "9"), row("spell."+b, "off", "2"), row("global.all", "mana_mul", "3/2")}
		},
		finds: func(res modrt.Result) bool {
			d := res.Spells
			i, j := spellRowIndex(d, a), spellRowIndex(d, b)
			return i >= 0 && j >= 0 && d.Rows[i].Mana.Val == 20 && d.Rows[i].DamageMax.Val == 9 && d.Rows[j].Off.Val &&
				d.Global.Mana.Num == 3 && d.Global.Mana.Den == 2
		},
		refuse: []any{row("spell."+a, "mana", "21"), row("spell."+b, "range", "far")}, words: "far"}.round(t, h)

	red := color.RGBA{R: 0xd0, A: 0xff}
	icon := spellPicturePNG(t, 36, 36, red)
	steps := len(h.edits().undoWorkspace)
	h.must("set", map[string]any{"at": "mod/spells", "rows": []any{row("spell."+a, "icon", hostFile(t, "Bare.png", icon))}})
	imported(t, h, "assets/spells/bare.png", icon)
	if len(h.edits().undoWorkspace) != steps+1 {
		t.Fatal("the icon's import is not one undo step")
	}
	refusedAsHeld(t, h, ui.ModSpellsScope, []any{row("spell."+b, "icon", hostFile(t, "Bare.png", spellPicturePNG(t, 36, 36, color.RGBA{G: 0xd0, A: 0xff})))})
}

func TestReadWriteBodiesPage(t *testing.T) {
	h := modFieldsMod(t, pagesInstall)
	club := sheetFile(t, "Club Man.png", color.NRGBA{R: 0x50, G: 0x90, B: 0x30, A: 0xff})
	read := func(t *testing.T, h modHarness) flatPageRead {
		held := heldBodies(t, h.edits())
		return readShowsPage(t, h, ui.ModBodiesScope, len(held.Bodies)+len(held.Weapons), pageAsShown(h, ui.ModBodiesScope))
	}
	flatPageCase{scope: ui.ModBodiesScope, read: read, draft: mod.BodiesFile,
		setup: func(t *testing.T, h modHarness) {
			bodiesInstall(t, h.x)
			h.set(t, ui.ModBodiesScope, bodiesAddKey, sheetFile(t, "Hammer Two.png", color.NRGBA{R: 0x30, G: 0x50, B: 0xc0, A: 0xff}))
			h.set(t, ui.ModBodiesScope, bodiesAddKey, sheetFile(t, "Axe.png", color.NRGBA{R: 0xc0, G: 0x50, B: 0x30, A: 0xff}))
		},
		write: func(flatPageRead) []any {
			return []any{row("body.0", "moveframes", "4"), row("body.1", "name", "axe_man"), newRow(bodiesAddKey, club, "idleframes", "2")}
		},
		finds: func(res modrt.Result) bool {
			b := res.Bodies.Bodies
			return len(b) == 3 && b[0].Move.Frames == 4 && b[1].Name == "axe_man" && b[2].Name == "club_man" && b[2].Idle.Frames == 2
		},
		refuse: []any{row("body.1", "name", "Kept"), row("body.0", "moveframes", "99")}, words: "small Latin letters"}.round(t, h)
	// The new body's picture came in under a fresh name in the write's step;
	// a picture of a name the mod holds is the window's question.
	if d := h.edits().workspace.Project; d.Files[mod.AssetsFolder+"/"+bodiesAssets+"/club man.png"] == nil {
		t.Fatalf("the new body's picture is not in the mod: %v", keysOf(d.Files))
	}
	refusedAsHeld(t, h, ui.ModBodiesScope, []any{row("body.0", "picturelight", sheetFile(t, "Axe.png", color.NRGBA{R: 0x10, G: 0x10, B: 0x10, A: 0xff}))})
}

// An edit that moves rows of a kind the write names otherwise than the
// write follows is refused with nothing changed: removing an added weapon
// takes the material records naming it off the page.
func TestWritePageRefusesAnEditThatMovesRowsItNames(t *testing.T) {
	h := modFieldsMod(t, func(t *testing.T, x *MapInspector) string {
		x.setEditorMod(nil)
		x.table = fixtureItemTable(10, 5, 5)
		itemIcons(x)
		return ""
	})
	// The material choice offers the added weapon after the install's items.
	adds(ui.ModItemsScope, itemsNewWeapon, installValue(t, h.x, "Dagger"), itemsNewMaterial, installValue(t, h.x, "Soft Mail"),
		itemsNewMaterial, strconv.Itoa(len(h.x.installItems())+1))(t, h)
	s := h.edits()
	before, steps := workspaceBytes(s.workspace), len(s.undoWorkspace)
	msg := toolError(t, h.tool("set", map[string]any{"at": "mod/items", "rows": []any{
		row("material.0", "allow", "2"), map[string]any{"key": "weapon.weapon", "remove": true}}}))
	if !strings.Contains(msg, "write them in another call") {
		t.Fatalf("the write is refused with %q", msg)
	}
	if s = h.edits(); !bytes.Equal(before, workspaceBytes(s.workspace)) || len(s.undoWorkspace) != steps {
		t.Fatal("the refused write changed the mod or its history")
	}
}

// Every page of ui's table of pages of rows is written by the host through
// its own edit, and every page the host writes is in the table, each add
// field one the page shows.
func TestModRowPagesAreOneTable(t *testing.T) {
	for _, r := range workspaceScopes {
		p, listed := ui.ModRowPageOf(r.scope)
		if written := r.rows != nil; written != listed {
			t.Errorf("%s: written whole %v, in ui's table %v", r.scope, written, listed)
		}
		if listed && p.Rows == "" {
			t.Errorf("%s: no row help", r.scope)
		}
	}
	keys := map[string][]string{
		ui.ModTerrainScope: {terrainAddKey}, ui.ModCharactersScope: {"new", "change", companionsAddKey}, ui.ModItemsScope: {itemsNewTreasure, itemsNewThing, itemsNewMaterialKey},
		ui.ModBodiesScope: {bodiesAddKey, bodiesWeaponKey}, ui.ModCompanionsScope: {companionsAddKey},
		ui.ModSettingsScope: {settingsAddKey}, ui.ModSpeakersScope: {speakersAddKey}, ui.ModGlobalsScope: {ui.GlobalNewKey},
		ui.ModTownsScope: {"add", "add.hire", "offer.N.addwhen", "inn.N.addwhen"}, ui.ModScreensScope: {screensAddKey, screensActionKey, "screen.N.addline"}}
	for scope, want := range keys {
		p, _ := ui.ModRowPageOf(scope)
		var got []string
		for _, a := range p.Adds {
			got = append(got, a.Name())
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s adds by %v in ui's table, the page by %v", scope, got, want)
		}
	}
}
