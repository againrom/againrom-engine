package game

import (
	"errors"
	"image"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/internal/firstgame"
	"againrom/pkg/audio"
	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/savename"
	"againrom/pkg/shopstock"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// spellWeapons are the weapons the editor makes: the item, the spell its
// recipe names and the words the spell's choice ends in.
var spellWeapons = []struct {
	item  string
	spell int64
	word  string
}{
	{"Iron Short Sword", 25, "editor.cast.weapon.kill"},
	{"Wood Short Bow", 21, "editor.cast.weapon.blow"},
	{"Iron Long Sword", 14, "editor.cast.weapon.blow"},
	{"Wood Short Bow", int64(shopstock.CastOnStruck(8)), "editor.cast.weapon.struck"},
}

// walkingClass is a creature class of the install that walks the ground, so
// that its body can be raised.
func walkingClass(t *testing.T, x *MapInspector) int64 {
	t.Helper()
	raw, err := x.archives.Containers.ReadFile("scenario/20.alm")
	if err != nil {
		t.Fatal(err)
	}
	m, err := alm.Open(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range m.Units {
		domain, err := mapload.UnitDomain(u, x.table)
		if u.ClassID >= 0x1a && mapload.Resolve(u, x.table).Found() && err == nil && domain == sim.DomainGround {
			return int64(u.ClassID)
		}
	}
	t.Fatal("mission 20 places no walking creature")
	return 0
}

// spellWeaponMod makes, with the calls of the editor's windows, a mod whose
// map lays the weapons at the party's drop cell beside two enemies.
func spellWeaponMod(t *testing.T) string {
	t.Helper()
	root := newMapMod(t)
	x := installedInspector(t)
	if err := x.SetMod(filepath.Join(root, newMapModID)); err != nil {
		t.Fatal(err)
	}
	unit := classIdentity(t, x, walkingClass(t, x))
	e := x.Editor()
	if err := e.Open(newMapSource(32, 32)); err != nil {
		t.Fatal(err)
	}
	e.Layout(1280, 800)
	s := e.Document().Edits.(*mapInspectionEdits)
	do := func(name string, d *ui.InspectionDocument, err error) {
		t.Helper()
		if err != nil || d == nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	d, err := s.SetDropCell(image.Pt(12, 16))
	do("drop cell", d, err)
	for i, enemy := range []struct {
		at image.Point
		hp int64
	}{{image.Pt(18, 16), 30000}, {image.Pt(19, 18), 1}} {
		d, err = s.AddUnitIdentity(enemy.at, unit)
		do("enemy", d, err)
		d, err = s.SetField("Unit", i, "hp", enemy.hp)
		do("health", d, err)
	}
	for i, w := range spellWeapons {
		made, err := data.ResolveWeapon(w.item, x.table.Shapes, x.table.Materials, x.table.Weapons)
		if err != nil {
			t.Fatal(err)
		}
		d, err = s.AddSack(image.Pt(11+i, 17), int64(made.Code))
		do("sack", d, err)
		d, err = s.AddItemRecipe(ui.KindSack, i, 1)
		do("recipe", d, err)
		fields := s.Fields(ui.KindSack, i)
		choices := fields[fieldIndex(t, fields, "recipe1.spell")].Choices
		at := slices.IndexFunc(choices, func(c ui.InspectionChoice) bool { return c.Value == w.spell })
		if at < 0 || !strings.Contains(choices[at].Label, x.word(w.word)) {
			t.Fatalf("the choice of spell %d does not say when it works: %v", w.spell, choices)
		}
		d, err = s.SetField(ui.KindSack, i, "recipe1.spell", w.spell)
		if _, struck := shopstock.CastSpell(uint16(w.spell)); struck {
			// The original's map holds no such weapon: the editor asks to extend.
			if need := (*ui.ScriptFormNeeded)(nil); !errors.As(err, &need) {
				t.Fatalf("an original map took the poisoned weapon: %v", err)
			}
			d, err = s.ExtendScript()
			do("extend", d, err)
			d, err = s.SetField(ui.KindSack, i, "recipe1.spell", w.spell)
			if foldScript(s.model.Clone()) == nil {
				t.Fatal("the extended map with the poisoned weapon folds into an original one")
			}
		}
		do("spell", d, err)
		d, err = s.SetField(ui.KindSack, i, "recipe1.power", 40)
		do("power", d, err)
	}
	if err := pastNotice(e, "saveas"); err != nil || e.Dirty() {
		t.Fatalf("Save into the mod: %v", err)
	}
	if saved := mapFiles(t, root); len(saved) != 1 || filepath.Ext(saved[0]) != extendedMapExt {
		t.Fatalf("the mod holds the maps %v, want one %s", saved, extendedMapExt)
	}
	return root
}

// mapFiles are the map files under root.
func mapFiles(t *testing.T, root string) (out []string) {
	t.Helper()
	err := filepath.WalkDir(root, func(path string, _ fs.DirEntry, err error) error {
		if err == nil && isMapExt(filepath.Ext(path), strings.EqualFold) {
			out = append(out, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// spellWeaponPeers is one mission on two machines fed the same commands.
type spellWeaponPeers struct {
	fronts [2]*FrontEnd
	apps   [2]*ui.App
}

func (p spellWeaponPeers) world() *sim.World { return p.fronts[0].live.world }

// play sends cmds to both machines and steps them until done, comparing their
// states on every step.
func (p spellWeaponPeers) play(t *testing.T, what string, done func(w *sim.World) bool, cmds ...sim.Command) {
	t.Helper()
	for _, f := range p.fronts {
		f.live.pending = append(f.live.pending, cmds...)
	}
	for range 600 {
		for _, app := range p.apps {
			if err := app.HeadlessStep(); err != nil {
				t.Fatal(err)
			}
		}
		if a, b := p.world(), p.fronts[1].live.world; a.Tick() != b.Tick() || a.Hash() != b.Hash() {
			t.Fatalf("%s: the two machines part at tick %d", what, a.Tick())
		}
		if done(p.world()) {
			return
		}
	}
	t.Fatalf("%s: not reached", what)
}

// heldSpells are the spells of the weapon hero holds and of those in his pack.
func heldSpells(w *sim.World, hero sim.EntityID) (hand uint16, pack []uint16) {
	worn, _ := w.EquippedItems(hero)
	hand, _, _ = worn[0].CastSpell()
	carried, _ := w.CarriedItems(hero)
	for _, item := range carried {
		if spell, _, ok := item.CastSpell(); ok {
			pack = append(pack, spell)
		}
	}
	return hand, pack
}

// deathCries is a speech device that keeps the cell of each death cry.
type deathCries []image.Point

func (*deathCries) Play(audio.Sample, audio.Placement) {}

func (c *deathCries) RequestSample(_ audio.Sample, r audio.Request) audio.Voice {
	if r.Source == "unit-death" {
		*c = append(*c, r.SourceFine.Div(256))
	}
	return nil
}

// TestReleaseWeaponSpellsOfAModPlaySaveAndLoad plays the weapons in a
// mission: the ghost of the killed one, who cries once, the bow's storm, the
// sword's spray and the other bow's poison on the one it wounds, with no cloud.
// A SAVE and cold LOAD in the middle of each keeps it, the weapon in hand and
// those in the pack.
func TestReleaseWeaponSpellsOfAModPlaySaveAndLoad(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	root := spellWeaponMod(t)
	var p spellWeaponPeers
	for i := range p.fronts {
		p.fronts[i], p.apps[i] = startArmsMission(t, root)
	}
	hero := p.fronts[0].live.mission.ids[0]
	enemy := func(w *sim.World, unit uint16) sim.EntityID {
		for _, e := range w.Entities() {
			if e.MapUnitID == unit && e.Alive() {
				return e.ID
			}
		}
		t.Fatalf("no enemy %d stands", unit)
		return 0
	}
	for i := range spellWeapons {
		p.play(t, "pick up", func(w *sim.World) bool {
			_, pack := heldSpells(w, hero)
			return len(pack) == i+1
		}, sim.PickUp(hero, sim.CellPoint{X: int32(11 + i), Y: 17}))
	}

	var cries deathCries
	p.fronts[0].live.view.SetSpeechAudio(&cries)
	words := p.fronts[0].live.view.Words()
	ghosts := func(w *sim.World) (n int) {
		for _, e := range w.Entities() {
			if e.Owner == p.fronts[0].live.localSlot && e.Domain == sim.DomainGhost && e.Alive() {
				n++
			}
		}
		return n
	}
	for i, want := range []func(w *sim.World) int{
		ghosts,
		func(w *sim.World) int { return len(w.CellEffects()) },
		func(w *sim.World) int { return len(w.NativeSpellDeliverySaveStates()) },
		func(w *sim.World) int { return len(w.ActiveEffects()) },
	} {
		spell, struck := shopstock.CastSpell(uint16(spellWeapons[i].spell))
		carried, _ := p.world().CarriedItems(hero)
		slot := slices.IndexFunc(carried, func(item sim.ItemInstance) bool { got, _, ok := item.CastSpell(); return ok && got == spell })
		lines, ok := castWeaponInfoLines(carried[slot], p.fronts[0].Table, words)
		if says := slices.Contains(lines, "#"+words.ItemOnKill); !ok || says != (spell == 25) {
			t.Fatalf("spell %d: the card says %q", spell, lines)
		}
		if struck {
			// Poison Cloud at power 40 takes 2 * (40/30 + 1) health a pulse.
			for _, want := range []string{words.Hover[spellLabelDamage] + ": 4", words.Hover[spellLabelDuration] + ": " + spellDurationPair(128, 128, "-"), "#" + words.ItemOnStruck} {
				if !slices.Contains(lines, want) {
					t.Fatalf("the poisoned bow's card says %q, want %q", lines, want)
				}
			}
		}
		p.play(t, "equip", func(w *sim.World) bool { hand, _ := heldSpells(w, hero); return hand == spell }, sim.Equip(hero, sim.ItemSlot(slot), 1))
		victim := enemy(p.world(), []uint16{2, 1, 1, 1}[i])
		var at image.Point
		p.play(t, spellWeapons[i].item, func(w *sim.World) bool {
			if e, ok := w.Entity(victim); ok {
				at = image.Pt(int(e.X), int(e.Y))
			}
			return want(w) != 0
		}, sim.Attack(hero, victim))

		saved := guestMissionSave(t, p.fronts[0])
		if ext := saveExtOf(saved); ext != savename.Extended {
			t.Fatalf("a mission with a poisoned bow is saved as %s", ext)
		}
		cold, _ := coldMissionFront(t, guestFront(t, root, newMapModID), saved)
		if struck {
			for _, w := range []*sim.World{p.world(), cold.live.world} {
				worn, _ := w.EquippedItems(hero)
				if e := w.ActiveEffects(); len(e) != 1 || e[0].Target != victim || e[0].Magnitude != -4 || len(w.CellEffects()) != 0 || !worn[0].CastsOnStruck() {
					t.Fatalf("effects %+v and %d clouds, want the poison of the struck one %d", e, len(w.CellEffects()), victim)
				}
			}
		}
		hand, pack := heldSpells(p.world(), hero)
		coldHand, coldPack := heldSpells(cold.live.world, hero)
		if want(cold.live.world) != want(p.world()) || coldHand != hand || !slices.Equal(coldPack, pack) || len(pack) != len(spellWeapons)-1 {
			t.Fatalf("spell %d: LOAD holds %d of %d in the field, %d and %v of %d and %v in hand and pack", spell,
				want(cold.live.world), want(p.world()), coldHand, coldPack, hand, pack)
		}
		halt := []sim.Command{sim.MoveTo(hero, sim.CellPoint{X: 12, Y: 20})}
		p.play(t, "leave", func(w *sim.World) bool { return spell == 25 || want(w) == 0 }, halt...)
		if spell == 25 && !slices.Equal(cries, []image.Point{at}) {
			t.Fatalf("death cries %v, want one at %v", cries, at)
		}
		sim.Step(cold.live.world, halt)
		for n := 0; spell != 25 && want(cold.live.world) != 0; n++ {
			if n == 600 {
				t.Fatalf("spell %d never ends after LOAD", spell)
			}
			sim.Step(cold.live.world, nil)
		}
	}
	carryStruckBow(t, p.fronts[0], hero)
}

// carryStruckBow writes f's hero, the poisoned bow in his hand, to a character
// file: the next entry of the running game and the file alone both hold the
// bow whole, and the original's part of the file a plain one at its price.
func carryStruckBow(t *testing.T, f *FrontEnd, hero sim.EntityID) {
	t.Helper()
	worn, _ := f.live.world.EquippedItems(hero)
	bow, plain := worn[0], worn[0].Clone()
	plain.Effects = nil
	plain.Price = mapload.RepriceItemInstance(plain, f.Table)
	cloud := bow.Clone()
	cloud.Effects[0].Operand = shopstock.PackCast(8, 40)
	if want := mapload.RepriceItemInstance(cloud, f.Table); !bow.CastsOnStruck() || bow.Price != want || want <= plain.Price {
		t.Fatalf("the poisoned bow costs %d, with the cloud %d, with no spell %d", bow.Price, want, plain.Price)
	}
	c := sessionCases()[0]
	file := sessionFile{store: CharacterStore{Dir: t.TempDir(), Now: sessionNow}, row: f.files().characters, name: c.file, carried: sessionCarries{}}
	dir := file.store.path(file.row)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, c.file), c.record(t), 0o600); err != nil {
		t.Fatal(err)
	}
	maps, _ := MultiplayerMaps(f.Maps, f.files().multiplayerMaps)
	enter := func(carried sessionCarries) sim.ItemInstance {
		t.Helper()
		file.carried = carried
		for _, m := range maps {
			if s, err := f.newMapSession(file, m.Source); err == nil {
				if len(carried) == 0 && carried != nil {
					if line := f.writeSession(s, f.live.mission.state); line != "" {
						t.Fatal(line)
					}
					file.name = s.file.name
				}
				return s.party[0].WornItems[0]
			}
		}
		t.Fatalf("no multiplayer map of %d takes the hero", len(maps))
		return sim.ItemInstance{}
	}
	carried := sessionCarries{}
	enter(carried)
	if got := enter(carried); !got.CastsOnStruck() || got.Price != bow.Price {
		t.Fatalf("the next map's bow is %+v, want %+v", got, bow)
	}
	if got := enter(nil); !got.CastsOnStruck() || got.Code != bow.Code || got.Price != bow.Price {
		t.Fatalf("the file's bow is %+v, want %+v", got, bow)
	}
	original, records, err := splitCharacter(onlyCharacter(t, dir, file.name))
	if err != nil || records == nil {
		t.Fatalf("the hero with the poisoned bow has no extended file: %v", err)
	}
	stored, err := file.row.read(f, original)
	if err != nil {
		t.Fatal(err)
	}
	if got := stored.items.worn[0]; len(got.Effects) != 0 || got.Code != bow.Code || got.Price != plain.Price {
		t.Fatalf("the original's part holds the bow %+v, want %+v", got, plain)
	}
}
