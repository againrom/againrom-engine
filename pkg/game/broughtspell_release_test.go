package game

import (
	"fmt"
	"image"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// broughtSpellMod is the open mod of otherCreatureDraft with Ice Missile taken
// by the Spells page's button and creatures of the second game placed on its
// map for the player, saved.
func broughtSpellMod(t *testing.T, creatures ...string) (*mapInspectionEdits, string) {
	t.Helper()
	s, dir, _ := otherCreatureDraft(t)
	v := slices.Index(rules.SpellCatalog(), "Ice_Missile") + 1
	if _, err := s.SetWorkspaceField(ui.ModSpellsScope, spellsGridKey, itoa(int64(v))); err != nil {
		t.Fatal(err)
	}
	// edited reports a spell the page edits: one the mod holds.
	edited := func() bool {
		return slices.ContainsFunc(s.WorkspaceFields(ui.ModSpellsScope), func(f ui.InspectionField) bool { return f.Key == "spell.mana" })
	}
	if edited() {
		t.Fatal("the page edits a spell the mod has not brought")
	}
	if f := pageField(t, s, ui.ModSpellsScope, spellOtherGameKey); !f.Action {
		t.Fatalf("the page offers no copy of the other game's spell: %+v", f)
	}
	// Brought, taken out and brought again.
	for _, key := range []string{spellOtherGameKey, "spell.remove", spellOtherGameKey} {
		pageStep(t, s, ui.ModSpellsScope, key, "")
		if edited() != (key == spellOtherGameKey) {
			t.Fatalf("after %s the page edits the spell: %t", key, edited())
		}
	}
	pageStep(t, s, ui.ModSpellsScope, "spell.mana", "4")
	if f := pageField(t, s, ui.ModSpellsScope, "spell.mana"); f.TextValue != "4" {
		t.Fatalf("the page shows the mana %q", f.TextValue)
	}
	step := s.NewRecordStep(ui.InspectionNewRecord{Kind: ui.KindUnit}, "identity")
	for i, name := range creatures {
		c := slices.IndexFunc(step.Choices, func(c ui.InspectionChoice) bool {
			_, other := otherCreatureKind.class(c.Value)
			return other && c.Label == name
		})
		if c < 0 {
			t.Fatalf("the Units palette lists no %s", name)
		}
		view, err := s.model.Map()
		if err != nil {
			t.Fatal(err)
		}
		units, done, last := len(view.Units), false, error(nil)
		for y := 20; y < 60 && !done; y++ {
			for x := 20 + 3*i; x < 60 && !done; x++ {
				_, last = s.AddRecord(ui.InspectionNewRecord{Kind: ui.KindUnit, HasCell: true, Cell: image.Pt(x, y),
					Values: []ui.InspectionFieldValue{{Key: "identity", Value: step.Choices[c].Value}}})
				done = last == nil
			}
		}
		if !done {
			t.Fatalf("no cell took %s: %v", name, last)
		}
		if _, err := s.SetFields(ui.KindUnit, units, []ui.InspectionFieldValue{{Key: "owner", Value: 1}}); err != nil {
			t.Fatal(err)
		}
	}
	saveOpenMod(t, s)
	return s, dir
}

// broughtSpellMission opens the mod's mission with a mage and answers him and
// the creature named, each of the player.
func broughtSpellMission(t *testing.T, dir string) (*FrontEnd, *ui.App, sim.Entity, func(name string) sim.Entity) {
	t.Helper()
	f := otherCreatureFront(t, dir)
	app := f.App("brought spell")
	app.Layout(1024, 768)
	party := f.ChargenParty(ui.ChargenResult{Name: "Guest", Choices: []int{0, 1, 1}, Stats: []int{25, 25, 45, 45}})
	if err := app.OpenMission(f.MissionOpenerWith(20, party)); err != nil {
		t.Fatal(err)
	}
	for k := 0; k < 16 && f.live.mission.open; k++ {
		if err := app.HeadlessKey("enter"); err != nil {
			t.Fatal(err)
		}
	}
	return f, app, releaseEntity(t, f.live, f.live.mission.ids[0]), func(name string) sim.Entity {
		t.Helper()
		for _, e := range f.live.world.Entities() {
			for row := range f.Table.Units.Len() {
				if id, _, ok := data.UnitKeyPair(f.Table.Units.EntryParams(row)); ok && id == e.TypeID && f.Table.Units.EntryName(row) == name && e.Owner == sim.SelfSlot && e.Alive() {
					return e
				}
			}
		}
		t.Fatalf("the mission holds no living %s of the player", name)
		return sim.Entity{}
	}
}

// Over the installs one press of the Spells page brings the second game's Ice
// Missile into a mod of the first: a druid of the second game hurts a foe from
// afar with it, a mage learns it from a shop's book, sees it in his book under
// its own name and picture and casts it, and SAVE and a cold LOAD keep it.
func TestReleaseASpellOfTheSecondGamePlaysInTheFirst(t *testing.T) {
	s, dir := broughtSpellMod(t, "Druid_Male2", "Wolf.2")
	d, err := s.heldRows(nil, nil, mod.SpellsFile, mod.CreaturesFile)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Spells.Rows) != 1 || !d.Spells.Rows[0].Brings() || !d.Spells.Rows[0].Imported.Val || len(d.Spells.Rows[0].Pictures()) != 2 || len(d.Spells.Rows[0].Sounds()) == 0 {
		t.Fatalf("the mod holds the spells %+v", d.Spells.Rows)
	}
	t.Logf("%+v", d.Spells.Rows[0])

	const ice = 29
	f, _, mage, find := broughtSpellMission(t, dir)
	druid, wolf := find("Druid_Male2"), find("Wolf.2")
	if druid.WeaponSpell != ice {
		t.Fatalf("the druid's staff casts %d, want %d", druid.WeaponSpell, ice)
	}
	// from is how far by stands from victim when an order first costs victim
	// health.
	// bolts counts the frames of play that draw the spell's own picture in flight.
	bolts := 0
	from := func(by, victim sim.EntityID, order sim.Command) int32 {
		t.Helper()
		hp := releaseEntity(t, f.live, victim).HP
		for n := 0; ; n++ {
			if n%100 == 0 {
				f.live.pending = append(f.live.pending, order)
			}
			f.live.tick()
			sheet := f.live.projectiles.Sheet(data.CastPicture(ice))
			if slices.ContainsFunc(f.live.savedProjectileScene(true), func(d ui.SpellBolt) bool { return sheet != nil && d.Sheet == sheet }) {
				bolts++
			}
			a, b := releaseEntity(t, f.live, by), releaseEntity(t, f.live, victim)
			if b.HP < hp {
				return max(a.X-b.X, b.X-a.X, a.Y-b.Y, b.Y-a.Y)
			}
			if n > 3000 {
				t.Fatalf("%d never hurts %d: %+v", by, victim, a)
			}
		}
	}
	if d := from(druid.ID, wolf.ID, sim.Attack(druid.ID, wolf.ID)); d < 2 || bolts == 0 {
		t.Fatalf("the druid's staff casts from %d cells and draws its missile in %d frames", d, bolts)
	}

	pool := shopBookPool(f.Table, 1<<30)
	at := slices.IndexFunc(pool, func(i ShopItem) bool { n, _ := i.Instance().BookSpell(rules.SpellGameFirst); return n == ice })
	if at < 0 {
		t.Fatal("no shop sells a book of the spell")
	}
	if scrolls := shopScrollPool(f.Table, 1<<30, rand.New(rand.NewSource(1))); !slices.ContainsFunc(scrolls, func(i ShopItem) bool { n, _, _ := sim.ScrollSpell(i.Instance()); return n == ice }) {
		t.Fatal("no shop sells a scroll of the spell")
	}
	if !f.live.world.CheatAddItem(mage.ID, sim.StackItem(pool[at].Instance(), 1)) {
		t.Fatal("the mage takes no book")
	}
	items, _ := f.live.world.CarriedItems(mage.ID)
	slot := slices.IndexFunc(items, func(i sim.ItemInstance) bool { n, _ := i.BookSpell(rules.SpellGameFirst); return n == ice })
	f.live.pending = append(f.live.pending, sim.ReadBook(mage.ID, sim.ItemSlot(slot)))
	f.live.tick()
	knows := func(e sim.Entity) bool { return e.KnownSpells&(1<<ice) != 0 }
	if e := releaseEntity(t, f.live, mage.ID); !knows(e) {
		t.Fatalf("the mage read the book and knows %#x", e.KnownSpells)
	}
	names := spellNamesFrom(f.Table, f.Words.SpellBookNames)
	shown := spellbookOf(rules.SpellGameFirst, f.live.world.Rules(), releaseEntity(t, f.live, mage.ID), mapload.SpellRules(f.Table), names, testSpellPopupWords(), nil, spellBookOrder(f.Table, spellBookRows(f.Table)))
	if i := slices.IndexFunc(shown, func(e ui.SpellEntry) bool { return e.ID == ice }); i < 0 || shown[i].Name == "" || shown[i].Name == names[1] {
		t.Fatalf("the mage's book shows %+v", shown)
	} else {
		t.Logf("the book calls it %q", shown[i].Name)
	}
	if f.Table.Mods.SpellIcons[ice] == nil {
		t.Fatal("the spell has no book icon")
	}
	mana := releaseEntity(t, f.live, mage.ID).Mana
	if d := from(mage.ID, druid.ID, sim.Cast(mage.ID, druid.ID, ice)); d < 2 {
		t.Fatalf("the mage's cast flies %d cells", d)
	}
	if left := releaseEntity(t, f.live, mage.ID).Mana; left >= mana {
		t.Fatalf("the cast left %d of %d mana", left, mana)
	}

	store := SaveStore{Dir: t.TempDir()}
	name, _ := deadPatrolSave(t, f, store)
	g := otherCreatureFront(t, dir)
	_, _, load := g.SaveSeams(store, OriginalStore{}, nil)
	open, town, err := load(localOriginalSaveToken(name))
	if err != nil || town {
		t.Fatalf("LOAD of %s: town=%t %v", name, town, err)
	}
	if err := g.App("brought spell reload").OpenMission(open); err != nil {
		t.Fatal(err)
	}
	if was, back := releaseEntity(t, f.live, mage.ID), releaseEntity(t, g.live, mage.ID); !knows(back) || back.KnownSpells != was.KnownSpells || back.Mana != was.Mana {
		t.Fatalf("LOAD has the mage with book %#x and mana %d, SAVE had %#x and %d", back.KnownSpells, back.Mana, was.KnownSpells, was.Mana)
	}
	if back := releaseEntity(t, g.live, druid.ID); back.WeaponSpell != ice {
		t.Fatalf("LOAD has the druid's staff cast %d", back.WeaponSpell)
	}
	f = g
	mana = releaseEntity(t, f.live, mage.ID).Mana
	if d := from(mage.ID, druid.ID, sim.Cast(mage.ID, druid.ID, ice)); d < 2 || releaseEntity(t, f.live, mage.ID).Mana >= mana {
		t.Fatalf("after LOAD the mage's cast flies %d cells and leaves %d of %d mana", d, releaseEntity(t, f.live, mage.ID).Mana, mana)
	}

	if _, err := s.SetWorkspaceField(ui.ModSpellsScope, "spell.remove", ""); err == nil || !strings.Contains(err.Error(), "druid_male2") {
		t.Fatalf("the spell the mod's druid casts leaves the mod: %v", err)
	}

	// The scenario pages offer a brought spell past the book's numbers.
	const blizzard = 30
	if _, err := s.SetWorkspaceField(ui.ModSpellsScope, spellsGridKey, itoa(int64(slices.Index(rules.SpellCatalog(), "Blizzard")+1))); err != nil {
		t.Fatal(err)
	}
	pageStep(t, s, ui.ModSpellsScope, spellOtherGameKey, "")
	for _, id := range []uint32{ice, blizzard} {
		if !slices.ContainsFunc(s.scriptTargets[ui.ScriptSpellParameter], func(c ui.InspectionScriptTarget) bool { return c.Value == id }) {
			t.Fatalf("the script pages offer no spell %d", id)
		}
	}

	// A SAVE while a brought area spell stands loads.
	root := os.Getenv("AGAINROM_ASSETS")
	first := spellRowsMod(t, nil, "Blizzard")
	start := func() *FrontEnd { return spellRowsFront(t, releaseFront(t), root, first) }
	area := start()
	a := area.App("brought area")
	a.Layout(1024, 768)
	if err := a.OpenMission(area.MissionOpenerWith(20, area.ChargenParty(ui.ChargenResult{Name: "Guest", Choices: []int{0, 1, 1}, Stats: []int{25, 25, 45, 45}}))); err != nil {
		t.Fatal(err)
	}
	for k := 0; k < 16 && area.live.mission.open; k++ {
		if err := a.HeadlessKey("enter"); err != nil {
			t.Fatal(err)
		}
	}
	standingAreaLoads(t, area, start, blizzard)
}

// The second game under a mod that brings the first game's spells.
func TestReleaseSecondGameKeepsTheBroughtSpellsOfTheFirst(t *testing.T) {
	root := os.Getenv("AGAINROM_ASSETS")
	secondGameRoot(t)
	t.Setenv("AGAINROM_ASSETS", otherGameAssets(t, root))
	first := releaseFront(t).Table
	t.Setenv("AGAINROM_ASSETS", root)
	secondGameBroughtSpells(t, root, first)
}

// spellRowsMod is a mod that brings the named spells of the other game by
// rows: the other game's own where from holds its table, else made-up cells.
func spellRowsMod(t *testing.T, from *mapload.Table, names ...string) string {
	t.Helper()
	dir := writeNamedEditorMod(t, t.TempDir(), "spells", "\n")
	// The mod fits either game.
	writeTestPlayInput(t, filepath.Join(dir, "mod.toml"), []byte(strings.NewReplacer(`"ambush"`, `"spells"`, `["rom1"]`, `["rom1", "rom2"]`).Replace(editorModManifest)))
	writeSpellRows(t, dir, from, names...)
	return dir
}

func writeSpellRows(t *testing.T, dir string, from *mapload.Table, names ...string) {
	t.Helper()
	var body strings.Builder
	for _, name := range names {
		cells, effects := []int32{3, 3, 2, 0, 2, 1, 10, 0, 5, 4, 0, 8, 1, 1, 0, 0, 10, 30, -1, 0, 500, 1000000}, ""
		if from != nil {
			n, ok := rules.SpellNumber(rules.SpellGameFirst, name)
			if !ok {
				t.Fatalf("the first game has no spell %s", name)
			}
			cells = from.Spells.EntryParams(n)
			if s := from.Spells.EntryStrings(n); len(s) > 0 {
				effects = s[0]
			}
		}
		fmt.Fprintf(&body, "[[spell]]\ntarget = %q\ntable = [%s]\n", name, strings.Trim(strings.ReplaceAll(fmt.Sprint(cells), " ", ", "), "[]"))
		if effects != "" {
			fmt.Fprintf(&body, "effects = %q\n", effects)
		}
	}
	writeTestPlayInput(t, filepath.Join(dir, filepath.FromSlash(mod.SpellsFile)), []byte(body.String()))
}

func spellRowsFront(t *testing.T, f *FrontEnd, root, dir string) *FrontEnd {
	t.Helper()
	f.SetDeterministicFrames(true)
	entries, err := mod.Resolve(filepath.Dir(dir), []string{filepath.Base(dir)})
	if err != nil {
		t.Fatal(err)
	}
	res, err := modrt.Load(entries, BaseID(InspectInstall(root)), nil, modrt.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.SetMods(res.Rules, res.Set, false); err != nil {
		t.Fatal(err)
	}
	if _, err := f.SetModData(res.Data); err != nil {
		t.Fatal(err)
	}
	return f
}

// standingAreaLoads casts spell at a cell by the mage of f's mission and, while
// its area stands, SAVEs; a cold LOAD stands the same areas.
func standingAreaLoads(t *testing.T, f *FrontEnd, cold func() *FrontEnd, spell uint16) {
	t.Helper()
	id := f.live.mission.ids[0]
	for n := 0; len(f.live.world.CellEffects()) != 0; n++ {
		if n > 3000 {
			t.Fatal("an earlier area never leaves")
		}
		f.live.tick()
	}
	if !f.live.world.CheatSpell(id, spell) {
		t.Fatalf("the mage takes no spell %d", spell)
	}
	m := releaseEntity(t, f.live, id)
	for n := 0; len(f.live.world.CellEffects()) == 0; n++ {
		if n%100 == 0 {
			f.live.pending = append(f.live.pending, sim.CastAt(id, sim.SpellID(spell), sim.CellPoint{X: m.X, Y: m.Y - 4}))
		}
		f.live.tick()
		if n > 1000 {
			t.Fatalf("spell %d stands no area: %+v", spell, releaseEntity(t, f.live, id))
		}
	}
	store := SaveStore{Dir: t.TempDir()}
	save, _, _ := f.SaveSeams(store, OriginalStore{}, nil)
	name, err := save(true)
	if err != nil {
		t.Fatalf("SAVE with spell %d standing: %v", spell, err)
	}
	g := cold()
	_, _, load := g.SaveSeams(store, OriginalStore{}, nil)
	open, _, err := load(localOriginalSaveToken(name))
	if err == nil {
		err = g.App("area reload").OpenMission(open)
	}
	if err != nil {
		t.Fatalf("LOAD with spell %d standing: %v", spell, err)
	}
	if got, want := len(g.live.world.CellEffects()), len(f.live.world.CellEffects()); got != want {
		t.Fatalf("LOAD with spell %d stands %d areas, SAVE had %d", spell, got, want)
	}
	for range 100 {
		g.live.tick()
	}
}

// secondGameBroughtSpells is the second game under a mod that brings both its
// brought spells: their areas SAVE and LOAD; the character file keeps them; a
// town SAVE loaded after the mod dropped one takes that one alone.
func secondGameBroughtSpells(t *testing.T, root string, first *mapload.Table) {
	const fire, cloud = 30, 31
	dir := spellRowsMod(t, first, "Fire_Sacrifice", "Freezing_Cloud")
	f, app := secondGeneratedMage(t, false)
	spellRowsFront(t, f, root, dir)
	for _, target := range []string{"TAVERN", "TALK 517"} {
		if err := app.HeadlessActivate(target); err != nil {
			t.Fatal(err)
		}
	}
	for app.HeadlessActivate("notice") == nil {
	}
	if err := app.HeadlessActivate("EXIT"); err != nil {
		t.Fatal(err)
	}
	front := func() *FrontEnd { return spellRowsFront(t, secondGameFront(t), root, dir) }
	// mission loads town by the Load page of a new front and goes on to a
	// mission with the party it answers.
	mission := func(town []byte) *FrontEnd {
		t.Helper()
		saved := t.TempDir()
		writeTestPlayInput(t, filepath.Join(saved, "game0001.sav"), town)
		f := front()
		a := f.App("brought mission")
		a.Layout(1024, 768)
		saves := SaveStore{Dir: saved, Selector: f.textSelector()}
		f.ConfigureSaveSeams(a, saves, OriginalStore{}, nil)
		_, list, _ := f.SaveSeams(saves, OriginalStore{}, nil)
		if err := headlessOpenLoad(a); err != nil {
			t.Fatal(err)
		}
		if err := a.HeadlessActivate(list()[0].Label); err != nil {
			t.Fatal(err)
		}
		if a.HeadlessActivate("GATES") != nil {
			// The list of what the changed mods took is shown first.
			if err := a.HeadlessKey("enter"); err != nil {
				t.Fatal(err)
			}
			if err := a.HeadlessActivate("GATES"); err != nil {
				t.Fatal(err)
			}
		}
		if err := a.HeadlessActivate("mission 10"); err != nil {
			t.Fatal(err)
		}
		for range 20 {
			if err := a.HeadlessStep(); err != nil {
				t.Fatal(err)
			}
		}
		dismissSecondMissionDialogue(t, a, f.live)
		return f
	}

	mage := &f.Carried[0]
	known := mage.KnownSpells
	mask := uint32(1<<fire | 1<<cloud)
	brought := sim.BroughtSpells(rules.SpellGameSecond, mapload.SpellRules(f.Table))
	for _, spell := range []uint16{fire, cloud} {
		r := sim.BookReader{Alive: true, Mage: true, Book: mage.Book, Known: mage.KnownSpells, Game: rules.SpellGameSecond, Brought: brought}
		sim.ReadBookSpell(&r, spell, mapload.SpellRules(f.Table), func(sim.BookReader) bool { return true })
		mage.Book, mage.KnownSpells = r.Book, r.Known
	}
	if brought != mask || mage.KnownSpells != known|mask {
		t.Fatalf("the mod brings %#x and the mage knows %#x of %#x", brought, mage.KnownSpells, known)
	}
	mage.AutoSpells, f.quickSpells[0] = sim.AutoSpellsOf(cloud), ui.Shortcut{Spell: cloud}
	town := modTownSave(t, f)

	// The character file keeps both.
	store := CharacterStore{Dir: t.TempDir()}
	res := ui.ChargenResult{Name: "Aeryn", Choices: []int{0, 1, 1}, Stats: []int{21, 22, 23, 24}}
	name, err := f.storeCharacter(store, res)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := os.ReadFile(filepath.Join(store.Dir, "rom2", name))
	if err != nil {
		t.Fatal(err)
	}
	stored, err := secondStoredCharacter(f, doc)
	if err != nil {
		t.Fatal(err)
	}
	hero := f.Carried[0]
	stored.doc, stored.hero, stored.spells = doc, &hero, hero.KnownSpells
	if doc, err = secondCharacterRecord(f, stored, 0); err != nil {
		t.Fatal(err)
	}
	if stored, err = secondStoredCharacter(f, doc); err != nil || stored.spells != hero.KnownSpells {
		t.Fatalf("the character file keeps %#x of %#x: %v", stored.spells, hero.KnownSpells, err)
	}
	if p := f.storedParty(stored); p[0].KnownSpells != hero.KnownSpells || p[0].Book.Validate(p[0].KnownSpells) != nil {
		t.Fatalf("the filed mage enters with %#x in book state %d", p[0].KnownSpells, p[0].Book.State)
	}

	load := func(f *FrontEnd) error {
		_, inTown, err := f.RestoreOriginal(town)
		if !inTown {
			t.Fatalf("town LOAD: %v", err)
		}
		return err
	}
	same := front()
	err = load(same)
	if err != nil || same.Carried[0].KnownSpells != known|mask || same.Carried[0].AutoSpells.Only() != cloud {
		t.Fatalf("the unchanged mod's LOAD: %#x auto %d, %v", same.Carried[0].KnownSpells, same.Carried[0].AutoSpells.Only(), err)
	}
	for _, spell := range []uint16{fire, cloud} {
		standingAreaLoads(t, mission(town), front, spell)
	}

	writeSpellRows(t, dir, first, "Fire_Sacrifice")
	next := front()
	err = load(next)
	rows := modLoadRows(t, err)
	got := next.Carried[0]
	if want := []ui.ModMismatchRow{{Kind: ui.ModMismatchSpell, Who: asciiLabel([]byte(got.Name), next.textSelector()), What: "Freezing_Cloud"}}; !reflect.DeepEqual(rows, want) {
		t.Fatalf("rows %+v, want %+v", rows, want)
	} else if EncodeInstallText(rows[0].Who, next.textSelector()) != got.Name {
		// The list holds UTF-8, the party the bytes of the install.
		t.Fatalf("the list reads the name %x as %q", got.Name, rows[0].Who)
	}
	if got.KnownSpells != known|1<<fire || !got.AutoSpells.Empty() || next.quickSpells[0] != (ui.Shortcut{}) {
		t.Fatalf("after the mod dropped the spell the mage knows %#x, auto %d, quick %+v", got.KnownSpells, got.AutoSpells.Only(), next.quickSpells[0])
	}
	live := mission(town)
	ms := SaveStore{Dir: t.TempDir()}
	file, _ := deadPatrolSave(t, live, ms)
	cold := front()
	_, _, open := cold.SaveSeams(ms, OriginalStore{}, nil)
	opener, _, err := open(localOriginalSaveToken(file))
	if err == nil {
		err = cold.App("dropped reload").OpenMission(opener)
	}
	if err != nil {
		t.Fatalf("mission LOAD after the drop: %v", err)
	}
}
