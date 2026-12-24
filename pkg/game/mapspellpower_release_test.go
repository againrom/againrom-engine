package game

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"againrom/internal/firstgame"
	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// scrollCode is the code of an installed item that is a scroll.
func scrollCode(t *testing.T, table *mapload.Table) int64 {
	t.Helper()
	for code := uint16(0x0e01); code < 0x0e40; code++ {
		if mapload.ItemInstanceFromCode(code, table).Kind == 4 {
			return int64(code)
		}
	}
	t.Fatal("the install has no scroll")
	return 0
}

// powerTraps are the cells of the two Shield traps. A trap takes any walker
// (UNIT-M10ENTRY-055), and the enemy follows the hero from the east. Both lie
// west of the way, so the enemy cuts the corner between them: one that crossed
// the first would carry its Shield, and the sword could not wound him.
var powerTraps = [2]image.Point{{X: 9, Y: 17}, {X: 9, Y: 21}}

func trapPoint(i int) sim.CellPoint {
	return sim.CellPoint{X: int32(powerTraps[i].X), Y: int32(powerTraps[i].Y)}
}

// powerMod makes, with the calls of the editor's windows, a mod whose map has
// two Shield traps, of powers 255 and 170, and lays a sword and a scroll with
// a Fire Arrow of power 255 beside an enemy. The second trap then loses its
// mark in the file: it is the record an older editor writes.
func powerMod(t *testing.T) string {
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
	do := func(_ *ui.InspectionDocument, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	do(s.SetDropCell(image.Pt(12, 16)))
	do(s.AddUnitIdentity(image.Pt(18, 16), unit))
	do(s.SetField("Unit", 0, "hp", 30000))
	// A blow casts only when it wounds, so the sword must pass the armour.
	do(s.SetField("Unit", 0, "defence", 1))
	do(s.SetField("Unit", 0, "absorption", 1))
	refused := func(kind ui.RecordKind, index int, key string) {
		t.Helper()
		if _, err := s.SetField(kind, index, key, 256); err == nil || !strings.Contains(err.Error(), "0..255") {
			t.Fatalf("%s %d %s 256: %v, want a refusal naming 0..255", kind, index, key, err)
		}
	}
	for i, power := range []int64{255, 170} {
		do(s.AddRecord(ui.InspectionNewRecord{Kind: ui.KindEnchantment, HasCell: true, Cell: powerTraps[i], Values: []ui.InspectionFieldValue{
			{Key: "template", Value: int64(mapedit.SpellConstructor(0))}, {Key: "spell", Value: 18}, {Key: "power", Value: power}}}))
		refused(ui.KindEnchantment, i, "power")
	}
	sword, err := data.ResolveWeapon("Iron Short Sword", x.table.Shapes, x.table.Materials, x.table.Weapons)
	if err != nil {
		t.Fatal(err)
	}
	for i, code := range []int64{int64(sword.Code), scrollCode(t, x.table)} {
		do(s.AddSack(image.Pt(11+i, 17), code))
		do(s.AddItemRecipe(ui.KindSack, i, 1))
		do(s.SetField(ui.KindSack, i, "recipe1.spell", 1))
		do(s.SetField(ui.KindSack, i, "recipe1.power", 255))
		refused(ui.KindSack, i, "recipe1.power")
	}
	if err := pastNotice(e, "saveas"); err != nil || e.Dirty() {
		t.Fatalf("Save into the mod: %v", err)
	}
	raw, err := os.ReadFile(newMapModTarget(root))
	if err != nil {
		t.Fatal(err)
	}
	marked, plain := []byte{18, 0, 170, 0x80}, []byte{18, 0, 170, 0}
	if bytes.Count(raw, marked) != 1 || bytes.Count(raw, []byte{18, 0, 255, 0x80}) != 1 {
		t.Fatal("the map file does not hold the two marked traps")
	}
	if err := os.WriteFile(newMapModTarget(root), bytes.Replace(raw, marked, plain, 1), 0o600); err != nil {
		t.Fatal(err)
	}
	return root
}

// TestReleaseSpellPower255OfAModPlaysSavesAndLoads plays the map before and
// after a cold LOAD: the author's trap casts at 255, the one with no mark at
// 100, the sword's blow and the scroll deal what a Fire Arrow of power 255
// deals, and the cards and prices state it.
func TestReleaseSpellPower255OfAModPlaysSavesAndLoads(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	root := powerMod(t)
	f, _ := startArmsMission(t, root)
	hero := f.live.mission.ids[0]
	until := func(w *sim.World, what string, done func() bool, cmds ...sim.Command) {
		t.Helper()
		for range 900 {
			sim.Step(w, cmds)
			if cmds = nil; done() {
				return
			}
		}
		t.Fatalf("%s: not reached", what)
	}
	// laid are the pack's slots that hold the author's two items; scroll is
	// the slot of the one of kind 4, sword of the other, -1 for none.
	laid := func(w *sim.World, hero sim.EntityID) (scroll, sword int, held []sim.ItemInstance) {
		scroll, sword = -1, -1
		items, _ := w.CarriedItems(hero)
		for i, item := range items {
			if _, _, ok := item.CastSpell(); !ok {
				continue
			}
			held = append(held, item)
			if item.Kind == 4 {
				scroll = i
			} else {
				sword = i
			}
		}
		return scroll, sword, held
	}
	w := f.live.world
	for i := range 2 {
		until(w, "pick up", func() bool { _, _, held := laid(w, hero); return len(held) == i+1 }, sim.PickUp(hero, sim.CellPoint{X: int32(11 + i), Y: 17}))
	}
	var arrow sim.SpellRule
	for _, rule := range mapload.SpellRules(f.Table) {
		if rule.ID == 1 {
			arrow = rule
		}
	}
	low, high := sim.SpellDamagePair(mapload.SpellGameOf(f.Table), mapload.TableRules(f.Table), arrow, 255)
	if low <= int64(arrow.DamageMax) || high <= low {
		t.Fatalf("a Fire Arrow of power 255 deals %d-%d", low, high)
	}
	cold, coldHero := coldMissionFront(t, guestFront(t, root, newMapModID), guestMissionSave(t, f))
	for _, game := range []struct {
		name string
		w    *sim.World
		hero sim.EntityID
	}{{"played", w, hero}, {"loaded", cold.live.world, coldHero}} {
		w, hero := game.w, game.hero
		tails := w.CellTails()
		if len(tails) != 2 || tails[0].Bytes[1] != 255 || tails[0].Capped || tails[1].Bytes[1] != 170 || !tails[1].Capped {
			t.Fatalf("%s: traps %+v", game.name, tails)
		}
		_, _, held := laid(w, hero)
		if len(held) != 2 {
			t.Fatalf("%s: the pack holds %d of the two items", game.name, len(held))
		}
		for _, item := range held {
			if spell, power, _ := item.CastSpell(); spell != 1 || power != 255 || item.Price <= 0 {
				t.Fatalf("%s: spell %d of power %d at price %d", game.name, spell, power, item.Price)
			}
			if lines, ok := castWeaponInfoLines(item, f.Table, f.live.view.Words()); ok {
				if card := strings.Join(lines, "\n"); !strings.Contains(card, strconv.FormatInt(low, 10)) || !strings.Contains(card, strconv.FormatInt(high, 10)) {
					t.Fatalf("%s: the card does not state %d-%d: %q", game.name, low, high, card)
				}
			}
		}
		armour := func() int32 { e, _ := w.Entity(hero); return e.Absorption }
		bare := armour()
		until(w, game.name+" trap 255", func() bool { return armour() != bare }, sim.MoveTo(hero, trapPoint(0)))
		if got := armour() - bare; got != 255/10+3 {
			t.Fatalf("%s: the trap of 255 gives a Shield of %d", game.name, got)
		}
		whole := armour()
		until(w, game.name+" trap 170", func() bool { return armour() != whole }, sim.MoveTo(hero, trapPoint(1)))
		if got := armour() - bare; got != 100/10+3 {
			t.Fatalf("%s: the trap with no mark gives a Shield of %d", game.name, got)
		}
		var foe sim.EntityID
		for _, e := range w.Entities() {
			if e.MapUnitID == 1 {
				foe = e.ID
			}
		}
		health := func() int64 { e, _ := w.Entity(foe); return int64(e.HP) }
		target, _ := w.Entity(foe)
		fire := int16(target.Protection[0])
		low, high := sim.ResistedSpellDamage(low, fire), sim.ResistedSpellDamage(high, fire)
		before := health()
		scroll, _, _ := laid(w, hero)
		until(w, game.name+" scroll", func() bool { return health() < before }, sim.UseScroll(hero, sim.ItemSlot(scroll), foe))
		if got := before - health(); got < low || got > high {
			t.Fatalf("%s: the scroll deals %d, want %d-%d", game.name, got, low, high)
		}
		_, sword, _ := laid(w, hero)
		until(w, game.name+" equip", func() bool { _, _, held := laid(w, hero); return len(held) == 0 }, sim.Equip(hero, sim.ItemSlot(sword), 1))
		if e, _ := w.Entity(hero); e.WeaponSpell != 1 || e.WeaponSpellLevel != 255 {
			t.Fatalf("%s: the sword in hand casts spell %d at %d", game.name, e.WeaponSpell, e.WeaponSpellLevel)
		}
		before = health()
		until(w, game.name+" blow", func() bool {
			struck := before - health()
			before = health()
			return struck >= low
		}, sim.Attack(hero, foe))
	}
	m := cold.live.mission.state.Map
	if _, whole := m.Enchantments[0].CellPower(); !whole || m.Enchantments[1].SpellRaw>>16 != 170 || m.Enchantments[0].SpellRaw>>16 != 255|uint32(alm.WholePowerMark) {
		t.Fatalf("map records %+v", m.Enchantments[:2])
	}
}
