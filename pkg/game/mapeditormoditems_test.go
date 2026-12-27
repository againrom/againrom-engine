package game

import (
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/secondshop"
	"againrom/pkg/ui"
)

// itemsPage is W with a new mod folder open over the fixture item tables.
func itemsPage(t *testing.T) (*MapInspector, *mapInspectionEdits, string) {
	t.Helper()
	x, s := contextEditor(t)
	x.setEditorMod(nil)
	x.table = fixtureItemTable(10, 5, 5)
	itemIcons(x)
	dir := filepath.Join(t.TempDir(), "authored-map")
	d, err := s.SetWorkspaceField("package", "folder", dir)
	if err != nil || d == nil {
		t.Fatalf("make %s: %v", dir, err)
	}
	return x, d.Edits.(*mapInspectionEdits), dir
}

// itemIcons gives x's install the picture of each item's first pair, as the
// shipped installs do; an added weapon is served its base's picture.
func itemIcons(x *MapInspector) {
	for i, it := range x.installItems() {
		icon := packIconStream(byte(20+i), 30, 40)
		x.archives.Containers.Overlay(graphicsPrefix+data.ItemIconPath(data.ItemCode(it.code)), func() ([]byte, error) { return icon, nil })
	}
}

// itemsField is the field key of the items page with every row; false when
// the page has none.
func itemsField(s *mapInspectionEdits, key string) (ui.InspectionField, bool) {
	for _, f := range itemsEvery(s) {
		if f.Key == key {
			return f, true
		}
	}
	return ui.InspectionField{}, false
}

// itemsEvery is the items page with every row, as the page read gives it.
func itemsEvery(s *mapInspectionEdits) []ui.InspectionField {
	fields, _ := s.ModPageFields(ui.ModItemsScope)
	return fields
}

// setItems makes one edit on the items page, failing the test on a refusal.
func setItems(t *testing.T, s *mapInspectionEdits, key, value string) {
	t.Helper()
	if isSeedItemKey(key) {
		seedItem(t, s, key, value)
		return
	}
	if _, err := s.SetWorkspaceField(ui.ModItemsScope, key, value); err != nil {
		t.Fatalf("%s = %q: %v", key, value, err)
	}
}

// installValue is the choice value the page's item choices give the install
// item named name: its place among the install items, counted from 1.
func installValue(t *testing.T, x *MapInspector, name string) string {
	t.Helper()
	i := slices.IndexFunc(x.installItems(), func(it installItem) bool { return it.name == name })
	if i < 0 {
		t.Fatalf("no install item %q in %+v", name, x.installItems())
	}
	return strconv.Itoa(i + 1)
}

// modItemOf is the mod item key of the context the editor reads by.
func modItemOf(x *MapInspector, key string) (mapload.ModItem, bool) {
	if x.mod == nil || x.mod.context == nil {
		return mapload.ModItem{}, false
	}
	for _, m := range x.mod.context.table.Mods.Items {
		if m.Key == key {
			return m, true
		}
	}
	return mapload.ModItem{}, false
}

// The page adds an armour and a weapon row from install items, changes and
// switches off a shipped row, allows a material pair and switches its own
// row off; each edit is one draft step the context reads, undone and redone,
// and an undo past a save takes the saved files out again.
func TestItemsPageAddsChangesAndSwitchesOffRows(t *testing.T) {
	x, s, dir := itemsPage(t)
	made := tree(t, dir)
	steps := len(s.undoWorkspace)
	setItems(t, s, itemsNewArmour, installValue(t, x, "Soft Mail"))
	setItems(t, s, "item.armour.price", "55")
	setItems(t, s, "item.armour.shop", "2")
	setItems(t, s, itemsNewWeapon, installValue(t, x, "Dagger"))
	setItems(t, s, "weapon.weapon.price", "300")
	setItems(t, s, itemsNewChange, installValue(t, x, "Cap"))
	setItems(t, s, "change.0.defence", "12")
	setItems(t, s, "change.0.off", "")
	setItems(t, s, itemsNewMaterial, installValue(t, x, "Soft Mail"))
	pair, _ := assetFile(t, "pair.png", assetPNG(t, 24, 24, color.RGBA{90, 90, 90, 255}))
	setItems(t, s, "material.0.sprite", pair)
	// The weapon row's kind and hands, the shipped cap's for and the
	// shipped dagger's range, each a choice of words or a number.
	setItems(t, s, "weapon.weapon.kind", "5")
	setItems(t, s, "weapon.weapon.two-handed", "3")
	setItems(t, s, "change.0.for", "4")
	setItems(t, s, itemsNewChange, installValue(t, x, "Dagger"))
	setItems(t, s, "change.1.range", "4")
	if len(s.undoWorkspace) != steps+15 {
		t.Fatalf("steps %d, want 15", len(s.undoWorkspace)-steps)
	}
	if f, ok := itemsField(s, "weapon.weapon.kind"); !ok || f.Value != 5 || len(f.Choices) != 8 {
		t.Fatalf("the weapon's kind %+v", f)
	}
	if _, ok := itemsField(s, "change.0.kind"); ok {
		t.Fatal("the cap's change offers a weapon's kind")
	}
	if m, ok := modItemOf(x, "armour"); !ok || m.Price != 55 || !m.Stock {
		t.Fatalf("the context's armour %+v, %v", m, ok)
	}
	if _, ok := modItemOf(x, "weapon"); !ok {
		t.Fatal("the context has no mod weapon")
	}
	tab := x.mod.context.table
	if data.ItemMasks(tab.Armors.(data.MaskTable), 2) != ([data.ShopShapes]uint16{}) || tab.Armors.EntryParams(2)[9] == 12 {
		t.Fatalf("the shipped row switched off keeps a pair or takes the change: %v", tab.Armors.EntryParams(2))
	}
	src := string(s.workspace.Project.Files[mod.ItemsFile])
	for _, want := range []string{"[[item]]\nkey = \"armour\"", "Soft Mail", "price = 55", "[[weapon]]\nkey = \"weapon\"", "Dagger", "price = 300",
		"[[change]]\nitem = \"Cap\"", "defence = 12", "off = true", "[[material]]\nitem = \"Soft Mail\"", "Common", "Iron", "allow = true", "sprite = \"assets/items/pair.png\"",
		"kind = \"pike\"", "two-handed = true", "for = \"mage\"", "[[change]]\nitem = \"Dagger\"", "range = 4"} {
		if !strings.Contains(src, want) {
			t.Fatalf("the items file lacks %q:\n%s", want, src)
		}
	}
	if p := tab.Weapons.EntryParams(1); p[11] != 4 {
		t.Fatalf("the context's dagger %v", p)
	}
	// The dagger's change loses its last two fields and goes with them.
	setItems(t, s, "change.1.range", "")
	setItems(t, s, "change.1.price", "")
	if held, err := s.heldItems(); err != nil || len(held.Items.Changes) != 1 {
		t.Fatalf("changes %+v, %v; want only the cap's", held.Items.Changes, err)
	}
	if f, ok := itemsField(s, "material.0.tier"); !ok || f.Value != 1 || len(f.Choices) != 2 {
		t.Fatalf("the material's tier choice %+v", f)
	}
	setItems(t, s, "item.armour.off", "")
	if _, ok := itemsField(s, "item.armour.state"); !ok {
		t.Fatal("the switched-off row shows no state")
	}
	if _, ok := modItemOf(x, "armour"); ok {
		t.Fatal("the switched-off armour keeps a code")
	}
	if _, err := s.Undo(); err != nil {
		t.Fatal(err)
	}
	if _, ok := modItemOf(x, "armour"); !ok {
		t.Fatal("the undo of the switch left the armour off")
	}
	if _, err := s.Redo(); err != nil {
		t.Fatal(err)
	}
	if _, ok := modItemOf(x, "armour"); ok {
		t.Fatal("the redo did not switch the armour off")
	}
	if !slices.Equal(keysOf(made), keysOf(tree(t, dir))) {
		t.Fatal("the page wrote into the mod folder before a save")
	}
	if _, err := s.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	if got := tree(t, dir)[mod.ItemsFile]; got != string(s.workspace.Project.Files[mod.ItemsFile]) {
		t.Fatalf("the saved items file:\n%s", got)
	}
	for range 18 {
		if _, err := s.Undo(); err != nil {
			t.Fatal(err)
		}
	}
	if _, ok := modItemOf(x, "weapon"); ok {
		t.Fatal("the undo of every step keeps the weapon")
	}
	if _, err := s.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	if after := tree(t, dir); !slices.Equal(keysOf(made), keysOf(after)) {
		t.Fatalf("the save after the undo past a save holds %v, want %v", keysOf(after), keysOf(made))
	}
}

// A choice value the page does not offer is refused and makes no step, the
// prompt of a choice makes none either, and a number the reader refuses is
// refused under the field's label.
func TestItemsPageRefusesAFieldByTheReadersRule(t *testing.T) {
	x, s, _ := itemsPage(t)
	steps := len(s.undoWorkspace)
	for _, key := range []string{itemsNewArmour, itemsNewWeapon, itemsNewChange, itemsNewMaterial} {
		if _, err := s.SetWorkspaceField(ui.ModItemsScope, key, "1"); err == nil {
			t.Fatalf("%s: the page no longer offers a picker that adds a row", key)
		}
	}
	if len(s.undoWorkspace) != steps {
		t.Fatalf("a refused field made %d steps", len(s.undoWorkspace)-steps)
	}
	setItems(t, s, itemsNewArmour, installValue(t, x, "Cap"))
	steps = len(s.undoWorkspace)
	if _, err := s.SetWorkspaceField(ui.ModItemsScope, "item.armour.price", "a lot"); err == nil || !strings.Contains(err.Error(), x.word("editor.items.price")) {
		t.Fatalf("a price in words: %v", err)
	}
	if _, err := s.SetWorkspaceField(ui.ModItemsScope, "item.armour.stand-in", installValue(t, x, "Dagger")); err == nil {
		t.Fatal("a weapon took the stand-in of a helmet")
	}
	if len(s.undoWorkspace) != steps {
		t.Fatalf("a refused field made %d steps", len(s.undoWorkspace)-steps)
	}
}

// Every field the page shows a modder to type into holds a name or a plain
// number: a row key, game row name, file path, tier, material or mask is a
// choice, the file choice, or a picture. Each choice of install items shows
// their pictures, and every editable field has a label and a help line.
func TestItemsPageTypesOnlyNamesAndNumbers(t *testing.T) {
	x, s, _ := itemsPage(t)
	setItems(t, s, itemsNewArmour, installValue(t, x, "Soft Mail"))
	setItems(t, s, itemsNewWeapon, installValue(t, x, "Dagger"))
	setItems(t, s, itemsNewChange, installValue(t, x, "Cap"))
	setItems(t, s, itemsNewMaterial, installValue(t, x, "Soft Mail"))
	numbers := mod.ItemFactors[:]
	for _, p := range mod.WeaponParams {
		numbers = append(numbers, p.Key)
	}
	typed, choices := 0, 0
	for _, f := range itemsEvery(s) {
		if f.ReadOnly || f.Action {
			continue
		}
		if f.Label == "" || f.Meaning == "" {
			t.Errorf("field %s: label %q, help %q", f.Key, f.Label, f.Meaning)
		}
		last := f.Key[strings.LastIndex(f.Key, ".")+1:]
		switch {
		case !f.Text:
			choices++
			if len(f.Choices) == 0 {
				t.Errorf("choice %s offers nothing", f.Key)
			}
			if strings.HasPrefix(f.Key, "new.") || strings.HasSuffix(f.Key, ".stand-in") || strings.HasSuffix(f.Key, ".base") || strings.HasSuffix(f.Key, ".item") {
				if len(f.Icons) == 0 {
					t.Errorf("item choice %s shows no picture", f.Key)
				}
			}
		case len(f.Pick) != 0:
			if last != "sprite" && slices.IndexFunc(mod.DollFigures[:], func(f string) bool { return last == mod.DollKey(slices.Index(mod.DollFigures[:], f)) }) < 0 && f.Key != itemsNewTreasure {
				t.Errorf("file choice %s", f.Key)
			}
		case strings.Contains(f.Key, ".name."):
			typed++
		case slices.Contains(numbers, last):
			typed++
			if strings.Contains(f.Label, last) && f.Label != x.word("editor.items.price") {
				t.Errorf("number %s is labelled with its key: %q", f.Key, f.Label)
			}
		default:
			t.Errorf("free text field %s (%q) holds neither a name nor a number", f.Key, f.Label)
		}
	}
	if typed == 0 || choices < 10 {
		t.Fatalf("typed %d, choices %d", typed, choices)
	}
	for _, key := range []string{"item.armour.stand-in", "weapon.weapon.base", "change.0.item", "material.0.item", "material.0.tier", "material.0.material"} {
		if f, ok := itemsField(s, key); !ok || f.Text || f.Value == 0 {
			t.Errorf("%s is no chosen choice: %+v", key, f)
		}
	}
}

// A picture the item layer's rule takes is imported under assets/items as
// the row's sprite in one step and shown on the page; a picture over the
// rule's side is refused in its words.
func TestItemsPageImportsASpriteByTheLayersRule(t *testing.T) {
	x, s, _ := itemsPage(t)
	setItems(t, s, itemsNewArmour, installValue(t, x, "Soft Mail"))
	steps := len(s.undoWorkspace)
	big, _ := assetFile(t, "big.png", assetPNG(t, maxModIconSide+1, 8, color.RGBA{200, 40, 40, 255}))
	if _, err := s.SetWorkspaceField(ui.ModItemsScope, "item.armour.sprite", big); err == nil || !strings.Contains(err.Error(), "pixels on each side") {
		t.Fatalf("an oversized picture: %v", err)
	}
	source, png := assetFile(t, "bone.png", assetPNG(t, 32, 32, color.RGBA{200, 40, 40, 255}))
	setItems(t, s, "item.armour.sprite", source)
	rel := mod.AssetsFolder + "/items/bone.png"
	if string(s.workspace.Project.Files[rel]) != string(png) || len(s.undoWorkspace) != steps+1 {
		t.Fatalf("the sprite's draft: files %v, steps %d", keysOf(s.workspace.Project.Files), len(s.undoWorkspace)-steps)
	}
	if f, ok := itemsField(s, "item.armour.sprite"); !ok || f.TextValue != rel || len(f.Pick) != 1 {
		t.Fatalf("the sprite field %+v", f)
	}
	f, ok := itemsField(s, "item.armour.look")
	if !ok || f.Picture == nil || f.Picture.Bounds().Dx() != 32 || f.Picture.RGBAAt(4, 4) != (color.RGBA{200, 40, 40, 255}) {
		t.Fatalf("the sprite is not shown: %+v", f)
	}

	// A treasure is added from a picture in one step, priced and named on
	// the page, and the map editor's item choices offer it.
	x.contextBase().table.MagicItems = treasureMagicItems()
	cup, _ := assetFile(t, "cup.png", assetPNG(t, 40, 40, color.RGBA{220, 180, 40, 255}))
	steps = len(s.undoWorkspace)
	setItems(t, s, itemsNewTreasure, cup)
	if f, ok := itemsField(s, "treasure.treasure.sprite"); !ok || f.TextValue != mod.AssetsFolder+"/items/cup.png" || len(s.undoWorkspace) != steps+1 {
		t.Fatalf("the new treasure's sprite %+v, steps %d", f, len(s.undoWorkspace)-steps)
	}
	setItems(t, s, "treasure.treasure.price", "250")
	setItems(t, s, "treasure.treasure.name.en", "Gold Cup")
	m, ok := modItemOf(x, "treasure")
	if !ok || !m.Treasure || m.Price != 250 {
		t.Fatalf("the context's treasure %+v %v", m, ok)
	}
	if !slices.ContainsFunc(x.recordCatalog("item"), func(c ui.InspectionChoice) bool { return c.Value == int64(m.Code) }) {
		t.Fatalf("the item choices do not offer the treasure %#x", m.Code)
	}
	setItems(t, s, "treasure.treasure.remove", "true")
	if _, ok := itemsField(s, "treasure.treasure.price"); ok {
		t.Fatal("the removed treasure is still listed")
	}
}

// The party of a mission offers a weapon the page adds before a save, by the
// name the page gives it.
func TestItemsPageWeaponIsOfferedToTheParty(t *testing.T) {
	x, n, _ := itemsPage(t)
	code := int64(data.ComposeItemCode(0, 1, 0, 5))
	setItems(t, n, itemsNewWeapon, installValue(t, x, "Dagger"))
	setItems(t, n, "weapon.weapon.name.en", "Star Blade")
	writtenParty(t, n)
	for _, f := range n.WorkspaceFields("package") {
		if f.Key == "party.0.weapon" {
			if !slices.ContainsFunc(f.Choices, func(c ui.InspectionChoice) bool { return c.Value == code }) {
				t.Fatalf("weapon choices %+v", f.Choices)
			}
			return
		}
	}
	t.Fatal("no party weapon field")
}

// An armour and a weapon added on the page by choices and typed names save
// into the items file and the language files, publish and load with the
// names in both languages, and the launch's data check takes them.
func TestItemsPageAddedRowsRoundTrip(t *testing.T) {
	x, s, dir := itemsPage(t)
	setItems(t, s, itemsNewArmour, installValue(t, x, "Chain Mail"))
	setItems(t, s, "item.armour.name.en", "Bone Mail")
	setItems(t, s, "item.armour.name.ru", "Костяная броня")
	source, _ := assetFile(t, "bone.png", assetPNG(t, 32, 32, color.RGBA{200, 40, 40, 255}))
	setItems(t, s, "item.armour.sprite", source)
	setItems(t, s, itemsNewWeapon, installValue(t, x, "Dagger"))
	setItems(t, s, "weapon.weapon.name.en", "Star Blade")
	setItems(t, s, "weapon.weapon.name.ru", "Звёздный клинок")
	if _, err := s.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	saved := tree(t, dir)
	for file, wants := range map[string][]string{
		mod.ItemsFile:         {"key = \"armour\"", "Chain Mail", "key = \"weapon\"", "Dagger"},
		mod.StringsFile("en"): {"Bone Mail", "Star Blade"},
		mod.StringsFile("ru"): {"Костяная броня", "Звёздный клинок"},
	} {
		for _, want := range wants {
			if !strings.Contains(saved[file], want) {
				t.Fatalf("the saved %s lacks %q:\n%s", file, want, saved[file])
			}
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
	for game, want := range map[string][2]string{"rom1-en": {"Bone Mail", "Star Blade"}, "rom1-ru": {"Костяная броня", "Звёздный клинок"}} {
		res, err := modrt.Load(entries, game, nil, modrt.Options{})
		if err != nil {
			t.Fatalf("%s: %v", game, err)
		}
		armours, weapons := res.Items.Of(mod.ItemArmour), res.Items.Of(mod.ItemWeapon)
		if len(armours) != 1 || len(weapons) != 1 {
			t.Fatalf("%s: the published items %+v", game, res.Items)
		}
		armour, weapon := armours[0], weapons[0]
		if armour.Key != "armour" || armour.StandIn != "Chain Mail" || weapon.Key != "weapon" || weapon.Base != "Dagger" {
			t.Fatalf("%s: the published rows %+v, %+v", game, armour, weapon)
		}
		if armour.Name != want[0] || weapon.Name != want[1] {
			t.Fatalf("%s: the published names %q, %q, want %q", game, armour.Name, weapon.Name, want)
		}
		tab := fixtureItemTable(10, 5, 5)
		tab.Spells = nil
		res.Data.Missions = mod.MissionData{}
		if _, err := itemFront(tab).SetModData(res.Data); err != nil {
			t.Fatalf("%s: the launch's check refused the published mod: %v", game, err)
		}
	}
}

// A mod made on the page alone, applying to both games, saves through the
// project writer with no entry-file edit, publishes, loads and passes the
// launch's data check; the first game's stock generator and the second
// game's shop both offer its armour.
func TestItemsPageModPublishesAndShopsOfferIt(t *testing.T) {
	x, s, dir := itemsPage(t)
	made := tree(t, dir)
	if _, err := s.SetWorkspaceField("package", "applies-to", "0"); err != nil {
		t.Fatal(err)
	}
	setItems(t, s, itemsNewArmour, installValue(t, x, "Soft Mail"))
	setItems(t, s, "item.armour.price", "55")
	setItems(t, s, "item.armour.shop", "2")
	source, _ := assetFile(t, "bone.png", assetPNG(t, 32, 32, color.RGBA{200, 40, 40, 255}))
	setItems(t, s, "item.armour.sprite", source)
	if _, err := s.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	saved := tree(t, dir)
	if saved[mod.EntryName] != made[mod.EntryName] {
		t.Fatalf("the save changed the entry file:\n%s", saved[mod.EntryName])
	}
	if _, ok := saved[mod.AssetsFolder+"/items/bone.png"]; !ok {
		t.Fatalf("the saved folder %v", keysOf(saved))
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
	for _, game := range []string{"rom1-en", "rom2-en"} {
		res, err := modrt.Load(entries, game, nil, modrt.Options{})
		if err != nil {
			t.Fatalf("%s: %v", game, err)
		}
		if len(res.Items.Rows) != 1 || res.Items.Rows[0].Sprite == "" {
			t.Fatalf("%s: the published items %+v", game, res.Items)
		}
		if _, _, err := mod.ItemSprite.ReadIn(entries[0].Dir, res.Items.Rows[0].Sprite); err != nil {
			t.Fatalf("%s: the packed sprite: %v", game, err)
		}
		tab := fixtureItemTable(10, 5, 5)
		tab.Spells = nil
		res.Data.Missions = mod.MissionData{}
		if _, err := itemFront(tab).SetModData(res.Data); err != nil {
			t.Fatalf("%s: the launch's check refused the published mod: %v", game, err)
		}
		i := slices.IndexFunc(tab.Mods.Items, func(m mapload.ModItem) bool { return m.Key == "armour" })
		if i < 0 {
			t.Fatalf("%s: no mod item %+v", game, tab.Mods.Items)
		}
		item := tab.Mods.Items[i]
		if game == "rom1-en" {
			shop := NewShop(5000)
			shop.Generate(tab, 7)
			if !slices.ContainsFunc(shop.Shelf(ShelfArmour), func(it ShopItem) bool { return it.Code == data.ItemCode(item.Code) && it.Price == 55 }) {
				t.Fatalf("the first game's shop %+v", shop.Shelf(ShelfArmour))
			}
			continue
		}
		tables, _ := secondShopTables(tab)
		if !slices.ContainsFunc(tables.Stocked, func(it secondshop.Item) bool { return it.Price == 55 }) {
			t.Fatalf("the second game's stock %+v", tables.Stocked)
		}
	}
	if b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(mod.ItemsFile))); err != nil || !strings.Contains(string(b), "shop = true") {
		t.Fatalf("the saved items file %q, %v", b, err)
	}
}

// The overview's Items line counts what the Items page lists: an added
// Two records made from one game item are two list rows: the page's groups
// are one per record in both languages, and itemThings counts them. The
// materials and tiers of the tables are rows beside them.
func TestItemsPageListsTwoRecordsOfOneGameItemAsTwoRows(t *testing.T) {
	for _, lang := range []string{"en", "ru"} {
		x, s, _ := itemsPage(t)
		x.archives.Base.Profile.Language = map[string]string{"en": "english", "ru": "russian"}[lang]
		for _, add := range []struct{ key, item string }{{itemsNewArmour, "Soft Mail"}, {itemsNewArmour, "Soft Mail"},
			{itemsNewWeapon, "Dagger"}, {itemsNewWeapon, "Dagger"}, {itemsNewMaterial, "Soft Mail"}, {itemsNewMaterial, "Soft Mail"},
			{itemsNewChange, "Cap"}, {itemsNewChange, "Cap"}} {
			setItems(t, s, add.key, installValue(t, x, add.item))
		}
		setItems(t, s, "material.1.tier", "2")
		var groups []string
		for _, f := range itemsEvery(s) {
			if f.Group != "" && !strings.HasPrefix(f.Key, "factor.") && !slices.Contains(groups, f.Group) {
				groups = append(groups, f.Group)
			}
		}
		if len(groups) != 8 {
			t.Fatalf("%s: the Items page lists %d rows %q, want 8", lang, len(groups), groups)
		}
		// Two material rows of one item are told apart by what they say, not by a number.
		var materials []string
		for _, g := range groups {
			if strings.Contains(g, "Soft Mail") && strings.Contains(g, ":") && (strings.Contains(g, "Material") || strings.Contains(g, "Материал")) {
				materials = append(materials, g)
			}
		}
		forbidden := map[string]string{"en": "forbidden", "ru": "запрещен"}[lang]
		if len(materials) != 2 || materials[0] == materials[1] || strings.Contains(strings.Join(materials, "|"), "(2)") || !strings.Contains(materials[1], forbidden) || !strings.Contains(materials[0], forbidden) {
			t.Fatalf("%s: the two material rows read %q, want each to name its tier, material and %q state", lang, materials, forbidden)
		}
		held, err := s.heldRows(s.workspace.Project, s.itemNames, mod.ItemsFile)
		if err != nil {
			t.Fatal(err)
		}
		if got := itemThings(held.Items); got != 8 {
			t.Fatalf("%s: itemThings %d, want 8", lang, got)
		}
	}
}

// A key with no row id or no field is refused and makes no draft step.
func TestItemsPageRefusesAMalformedRowKey(t *testing.T) {
	x, s, _ := itemsPage(t)
	setItems(t, s, itemsNewArmour, installValue(t, x, "Cap"))
	steps := len(s.undoWorkspace)
	for _, key := range []string{"item", "item.armour", "item..price", "item.armour.", "nothing.armour.price"} {
		if _, err := s.SetWorkspaceField(ui.ModItemsScope, key, "1"); err == nil {
			t.Fatalf("%q was taken", key)
		}
	}
	if len(s.undoWorkspace) != steps {
		t.Fatalf("a refused key made %d steps", len(s.undoWorkspace)-steps)
	}
}

// shownItemsField is the field key of the items page as it shows.
func shownItemsField(t *testing.T, s *mapInspectionEdits, key string) ui.InspectionField {
	t.Helper()
	for _, f := range s.WorkspaceFields(ui.ModItemsScope) {
		if f.Key == key {
			return f
		}
	}
	t.Fatalf("the items page shows no %s", key)
	return ui.InspectionField{}
}

// The page shows the chosen base's grid, a tier a column and a material a
// row. An empty cell takes a picture and becomes a pair the mod allows, a
// game cell is switched off, each one draft step through the items file;
// once the install holds a figure sheet of the base, its empty cells are
// shut and a picture for one is refused.
func TestItemsPageGridMakesAPairWhereTheDollDrawsIt(t *testing.T) {
	x, s, _ := itemsPage(t)
	var base ui.InspectionField
	at := -1
	for _, sl := range shownItemsField(t, s, itemsSlotKey).Choices {
		setItems(t, s, itemsSlotKey, strconv.FormatInt(sl.Value, 10))
		base = shownItemsField(t, s, itemsBaseKey)
		if at = slices.IndexFunc(base.Choices, func(c ui.InspectionChoice) bool { return strings.HasPrefix(c.Label, "Soft armour") }); at >= 0 {
			break
		}
	}
	if at < 0 {
		t.Fatalf("the base choice %+v", base)
	}
	setItems(t, s, itemsBaseKey, strconv.FormatInt(base.Choices[at].Value, 10))
	grid := shownItemsField(t, s, itemsGridKey)
	if len(grid.ColHeads) != 2 || len(grid.RowHeads) != 3 || len(grid.Choices) != 6 {
		t.Fatalf("the grid has %d columns, %d rows, %d cells", len(grid.ColHeads), len(grid.RowHeads), len(grid.Choices))
	}
	var empty, game []int64
	for _, c := range grid.Choices {
		switch {
		case grid.Icons[c.Value] != nil:
			game = append(game, c.Value)
		case grid.Marks[c.Value] == "+":
			empty = append(empty, c.Value)
		}
	}
	if len(empty) < 2 || len(game) == 0 {
		t.Fatalf("the grid's empty cells %v, game cells %v", empty, game)
	}
	steps := len(s.undoWorkspace)
	setItems(t, s, itemsGridKey, strconv.FormatInt(empty[0], 10))
	shownItemsField(t, s, itemsCellSprite)
	pair, _ := assetFile(t, "pair.png", assetPNG(t, 24, 24, color.RGBA{90, 90, 90, 255}))
	setItems(t, s, itemsCellSprite, pair)
	setItems(t, s, itemsGridKey, strconv.FormatInt(game[0], 10))
	setItems(t, s, itemsCellOff, "")
	if len(s.undoWorkspace) != steps+2 {
		t.Fatalf("steps %d, want 2", len(s.undoWorkspace)-steps)
	}
	src := string(s.workspace.Project.Files[mod.ItemsFile])
	for _, want := range []string{"[[material]]\nitem = \"Soft Mail\"", "allow = true", "sprite = \"assets/items/pair.png\"", "allow = false"} {
		if !strings.Contains(src, want) {
			t.Fatalf("the items file lacks %q:\n%s", want, src)
		}
	}
	grid = shownItemsField(t, s, itemsGridKey)
	if !slices.Contains(grid.Ticked, empty[0]) || grid.Icons[empty[0]] == nil || grid.Marks[game[0]] == "" {
		t.Fatalf("the grid after the edits: ticked %v, marks %v", grid.Ticked, grid.Marks)
	}
	it, _ := installFind(x.installItems(), "Soft Mail")
	sheet := packIconStream(9, 30, 40)
	x.archives.Containers.Overlay(graphicsPrefix+data.ItemFigureLayerPath(data.FigureDirWomanMage, data.ItemCode(it.code)), func() ([]byte, error) { return sheet, nil })
	grid = shownItemsField(t, s, itemsGridKey)
	if len(grid.Shut) != 0 || grid.Marks[empty[1]] != "+" {
		t.Fatalf("a cell of a row the doll draws is shut: %v", grid.Shut)
	}
	setItems(t, s, itemsGridKey, strconv.FormatInt(empty[1], 10))
	second, _ := assetFile(t, "second.png", assetPNG(t, 24, 24, color.RGBA{60, 90, 90, 255}))
	setItems(t, s, itemsCellSprite, second)

	// An added armour's grid: its own item is the common iron cell, and an
	// empty cell takes a picture as a material record of its key, which the
	// context makes an item of the row.
	setItems(t, s, itemsNewArmour, installValue(t, x, "Soft Mail"))
	grid = shownItemsField(t, s, itemsGridKey)
	own := int64(itemCellValue(data.ModItemShape, data.ModItemMaterial))
	if grid.Icons[own] == nil || grid.Marks[2] != "+" || len(grid.Choices) != 6 {
		t.Fatalf("the added armour's grid: icons %v, marks %v", grid.Icons, grid.Marks)
	}
	setItems(t, s, itemsGridKey, strconv.FormatInt(own, 10))
	if slices.ContainsFunc(s.WorkspaceFields(ui.ModItemsScope), func(f ui.InspectionField) bool { return f.Key == itemsCellOff }) {
		t.Fatal("the row's own item offers a switch of its own")
	}
	setItems(t, s, itemsGridKey, "2")
	third, _ := assetFile(t, "third.png", assetPNG(t, 24, 24, color.RGBA{90, 60, 90, 255}))
	setItems(t, s, itemsCellSprite, third)
	if len(s.undoWorkspace) != steps+5 {
		t.Fatalf("steps %d, want 5", len(s.undoWorkspace)-steps)
	}
	src = string(s.workspace.Project.Files[mod.ItemsFile])
	if !strings.Contains(src, "[[material]]\nitem = \"armour\"\ntier = \"Rare\"\nmaterial = \"Iron\"\nallow = true") {
		t.Fatalf("the items file:\n%s", src)
	}
	var codes []data.ItemCode
	for _, m := range x.mod.context.table.Mods.Items {
		if m.Key == "armour" {
			codes = append(codes, data.ItemCode(m.Code))
		}
	}
	if len(codes) != 2 || codes[1] != data.ComposeItemCode(0, 7, 1, codes[0].D()) {
		t.Fatalf("the context's armour items %v", codes)
	}
	if grid = shownItemsField(t, s, itemsGridKey); !slices.Contains(grid.Ticked, 2) {
		t.Fatalf("the added pair is not ticked: %v", grid.Ticked)
	}
}

// The grid lists the materials in the owner's order, whichever order the
// install's Materials scale names them in.
func TestItemsGridListsMaterialsInTheOwnersOrder(t *testing.T) {
	x, s, _ := itemsPage(t)
	code := []string{"Iron", "Bronze", "Steel", "Silver", "Gold", "Mithrill", "Adamantium", "Meteoric",
		"Wood", "Magic Wood", "Leather", "Hard Leather", "Dragon Leather", "Bone", "Crystal", "None"}
	doubles := make([][]float64, len(code))
	for i := range doubles {
		doubles[i] = []float64{0, 0, 1, 1, 1, 1, 1, 1, 0}
	}
	x.contextBase().table.Materials = fixtureScale{names: code, doubles: doubles}
	s.chooseItemBase("install:Soft Mail", 0)
	grid := shownItemsField(t, s, itemsGridKey)
	want := []string{"Bronze", "Iron", "Steel", "Mithril", "Adamantium", "Meteorite", "Crystal", "Silver", "Gold",
		"Leather", "Hard leather", "Dragon leather", "Wood", "Magic wood", "Bone", "No material"}
	if !slices.Equal(grid.RowHeads, want) {
		t.Fatalf("the grid's material rows %q, want %q", grid.RowHeads, want)
	}
}

// The slot choice lists each slot once, the base choice only that slot's
// bases, and a base shows the grid at once.
func TestItemsPageSlotThenBase(t *testing.T) {
	_, s, _ := itemsPage(t)
	slot := shownItemsField(t, s, itemsSlotKey)
	slots, bases, grids := map[string]bool{}, map[string]bool{}, 0
	for _, c := range slot.Choices {
		if slots[c.Label] {
			t.Fatalf("the slot choice lists %q twice", c.Label)
		}
		slots[c.Label] = true
		setItems(t, s, itemsSlotKey, strconv.FormatInt(c.Value, 10))
		if got := shownItemsField(t, s, itemsSlotKey).Value; got != c.Value {
			t.Fatalf("slot %q chosen, %d shown", c.Label, got)
		}
		base := shownItemsField(t, s, itemsBaseKey)
		if len(base.Choices) == 0 {
			t.Fatalf("slot %q lists no base", c.Label)
		}
		for _, b := range base.Choices {
			if bases[b.Label] {
				t.Fatalf("base %q is listed under two slots", b.Label)
			}
			bases[b.Label] = true
		}
		if strings.HasSuffix(base.Choices[0].Label, "/6") {
			grids++
			if grid := shownItemsField(t, s, itemsGridKey); len(grid.Choices) != 6 {
				t.Fatalf("slot %q shows a grid of %d cells, want 6", c.Label, len(grid.Choices))
			}
		}
	}
	if grids == 0 {
		t.Fatal("no slot showed a grid")
	}
}

func TestPositionsPageMovesAndAssignsAnItem(t *testing.T) {
	x, s, dir := itemsPage(t)
	set := func(key, value string) {
		t.Helper()
		if _, err := s.SetWorkspaceField(ui.ModPositionsScope, key, value); err != nil {
			t.Fatalf("%s = %q: %v", key, value, err)
		}
	}
	set("position.cloak.fighter", "5")
	set("new.position", "")
	set("position.position.name.en", "Sash")
	set("position.position.name.ru", "Пояс")
	set("position.position.mage", "6")
	set("position.position.add.item", installValue(t, x, "Soft Mail"))
	if _, err := s.SetWorkspaceField(ui.ModPositionsScope, "position.position.remove", ""); err == nil {
		t.Fatal("removed an occupied position")
	}
	setItems(t, s, "item.armour.position", "2")
	setItems(t, s, "item.armour.position", "6")
	set("position.position.key", "sash")
	if _, err := s.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	src := tree(t, dir)[mod.ItemsFile]
	for _, want := range []string{"[[position]]", "fighter = 5", "mage = 6", "Sash", "Пояс", "position = \"sash\""} {
		if !strings.Contains(src, want) {
			t.Fatalf("missing %q in %s", want, src)
		}
	}
}
