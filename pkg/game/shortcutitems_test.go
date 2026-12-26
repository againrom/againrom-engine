package game

import (
	"bytes"
	"encoding/binary"
	"slices"
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/formats/a2c"
	"againrom/pkg/formats/itempkt"
	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

func TestShortcutItemIdentitySurvivesSAV(t *testing.T) {
	for _, second := range []bool{false, true} {
		var f *FrontEnd
		if second {
			front, app, screen, _ := secondBagFront(t, secondBagSample())
			secondBagEnter(t, front, app, screen)
			f = front
		} else {
			f = currentArchiveFixture(t)
		}
		id := f.live.mission.ids[0]
		stacks, _ := f.live.world.CarriedStacks(id)
		if len(stacks) == 0 {
			t.Fatal("fixture has no item")
		}
		key := inventoryItemKeys(stacks)[0]
		f.quickSpells[8] = ui.Shortcut{Item: key}
		s, label, err := f.Snapshot(true)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := f.ExportCurrentSave(s, label)
		if err != nil {
			t.Fatal(err)
		}
		cold := &FrontEnd{InstallResources: f.InstallResources}
		open, town, err := cold.RestoreOriginal(raw)
		if err != nil || town {
			t.Fatal(town, err)
		}
		if err := cold.App("shortcut identity").OpenMission(open); err != nil {
			t.Fatal(err)
		}
		loaded, _ := cold.live.world.CarriedStacks(cold.live.mission.ids[0])
		if cold.quickSpells[8].Item != key || !slices.Contains(inventoryItemKeys(loaded), key) {
			t.Fatal("saved binding no longer identifies its item", second, key, inventoryItemKeys(loaded))
		}
	}
}

func TestShortcutSAVKeepsNineSlotsInBothGames(t *testing.T) {
	for _, game := range []base.Game{base.GameROM1, base.GameROM2} {
		t.Run(string(game), func(t *testing.T) {
			var f *FrontEnd
			bound := sim.ItemInstance{Code: 0xe10, Kind: 4}
			if game == base.GameROM1 {
				f, _ = originalCityRouteFixture(t)
			} else {
				bound = secondBagWeapon.Clone()
				bound.Effects = []sim.ItemEffect{{Kind: 0x29, Operand: 18 | 40<<16}}
				f, _, _, _ = secondBagFront(t, []sim.ItemInstance{secondBagPotion, bound})
				f.Table.ItemRecords = map[uint16]itempkt.Record{bound.Code: {Attributes: "\x01\x05\x00\x00\x00\x0d\x02"}}
			}
			want := spellSlots(17, 1, 2, 3, 4, 89, 23, 65535)
			want[8] = ui.Shortcut{Item: itemCastKey(bound)}
			f.quickSpells = want
			for cycle := 0; cycle < 2; cycle++ {
				s, label, err := f.Snapshot(false)
				if err != nil {
					t.Fatal(err)
				}
				raw, err := f.ExportCurrentSave(s, label)
				if err != nil {
					t.Fatal(err)
				}
				doc := engineSaveDocument(t, raw)
				a, err := readCurrentActions(&doc)
				if err != nil || a == nil || a.Session == nil || a.Session.ShortcutLayout != 1 {
					t.Fatal("shortcut record", err)
				}
				if game == base.GameROM1 {
					file, err := sav.Open(raw)
					if err != nil {
						t.Fatal(err)
					}
					leaf, ok, err := file.StateLeaves().ReadLeaf("/SpellBook/Shortcuts")
					first := int32(0)
					if cycle == 1 {
						first = -1
					}
					if err != nil || !ok || len(leaf.Ints) != 4 || leaf.Ints[0] != first || leaf.Ints[1] != 1 || leaf.Ints[2] != 2 || leaf.Ints[3] != 3 {
						t.Fatal("ordinary F5 to F8", leaf, err)
					}
				} else {
					checkSecondShortcutCells(t, f, raw, want, bound)
				}
				cold := &FrontEnd{InstallResources: f.InstallResources}
				if _, town, err := cold.RestoreOriginal(raw); err != nil || !town || cold.quickSpells != want {
					t.Fatal("cold SAV", cycle, town, err, cold.quickSpells)
				}
				f = cold
				if cycle == 0 {
					want[1], want[8] = want[8], want[1]
					f.quickSpells = want
				}
			}
		})
	}
}

// A key of a loaded file whose item the pack lacked finds the item once the
// pack holds it (R2-ENGINE-3088); a key bound since gives up its cell.
func TestShortcutCellFindsItsItemWhenItReturns(t *testing.T) {
	f, app, screen, _ := secondBagFront(t, []sim.ItemInstance{secondBagPotion})
	f.Table.ItemRecords = map[uint16]itempkt.Record{secondBagPotion.Code: {Attributes: "\x01\x05\x00\x00\x00\x0d\x02"}}
	secondBagEnter(t, f, app, screen)
	pack := f.shortcutPack(true, f.Table)
	at := slices.IndexFunc(pack, func(item sim.ItemInstance) bool { return item.Code == secondBagPotion.Code })
	if at < 0 {
		t.Fatal("fixture: the pack holds no potion")
	}
	cell, ok := itemCell(pack[at], f.Table)
	if !ok {
		t.Fatal("fixture: the potion has no cell")
	}
	absent := sav.SecondBuffer{A: cellItem, B: 0x7777, Data: []byte{9}}
	second := f.Town.second
	second.kept = second.kept.withCells([9]sav.SecondBuffer{absent, absent, cell})
	f.quickSpells, f.live.mission.entryQuickSpells = ui.ShortcutSlots{}, ui.ShortcutSlots{}
	f.quickSpells[1] = ui.Shortcut{Spell: 1}

	f.recallShortcutCells(f.Table)

	potion := ui.Shortcut{Item: itemCastKey(pack[at])}
	if want := (ui.ShortcutSlots{{}, {Spell: 1}, potion}); f.quickSpells != want {
		t.Fatalf("keys %+v, want %+v", f.quickSpells, want)
	}
	if entry := f.live.mission.entryQuickSpells; entry != (ui.ShortcutSlots{2: potion}) {
		t.Errorf("keys of the mission's entry %+v, want the read one alone", entry)
	}
	if cells := second.kept.cells(); cells[0].B != absent.B || cells[1].A != 0 || cells[2].A != 0 {
		t.Errorf("kept cells %+v, want the absent item's alone", cells)
	}
}

func TestCharacterShortcutSurvivesAnEmptyPack(t *testing.T) {
	c := sessionEndCases()[1]
	raw := installFile(t, c, make([]a2c.Item, a2c.WornRecords), nil)
	file, err := a2c.Read(raw)
	if err != nil {
		t.Fatal(err)
	}
	cell := sav.SecondBuffer{A: cellItem, B: eqSwordCode, Data: []byte{13, 2}}
	file.Hotkeys = sav.AppendSecondCells(nil, [9]sav.SecondBuffer{2: cell})
	raw, err = a2c.Write(file)
	if err != nil {
		t.Fatal(err)
	}
	c.record = func(*testing.T) []byte { return raw }
	f, app, dir := sessionApp(t, c)
	f.Table.ItemRecords = map[uint16]itempkt.Record{eqSwordCode: {Attributes: string(cell.Data)}}
	sessionKey(t, app, "enter", "enter", "enter", "enter", "enter")
	if f.live == nil || f.quickSpells[2] != (ui.Shortcut{}) {
		t.Fatal("expected an empty pack on entry")
	}
	mw := f.live
	id := secondMissionActor(t, mw.world).ID
	if !mw.world.CheatAddItem(id, sim.StackItem(sim.ItemInstance{Code: eqSwordCode}, 1)) {
		t.Fatal("sword refused")
	}
	f.recallShortcutCells(f.Table)
	if f.quickSpells[2].Item == "" {
		t.Fatal("F6 did not find the sword after entry")
	}
	f.quickSpells[4], f.quickSpells[2] = f.quickSpells[2], ui.Shortcut{}
	f.recallShortcutCells(f.Table)
	returnFall(t, f, id)
	if pack := f.shortcutPack(true, f.Table); len(pack) != 0 {
		t.Fatal("the fallen hero still holds items")
	}
	head, err := characterHead(onlyCharacter(t, dir, c.file))
	if err != nil {
		t.Fatal(err)
	}
	got, err := a2c.Read(head)
	if err != nil {
		t.Fatal(err)
	}
	if want := sav.AppendSecondCells(nil, [9]sav.SecondBuffer{4: cell}); !bytes.Equal(got.Hotkeys, want) {
		t.Fatalf("after death got %x, want the sword on F8 alone", got.Hotkeys)
	}
}

func TestShortcutOriginalAndOlderSessionDefaults(t *testing.T) {
	raw, newFront := spellbookCitySource(t)
	f := newFront()
	if _, _, err := f.RestoreOriginal(raw); err != nil || f.quickSpells != (ui.ShortcutSlots{}) {
		t.Fatal("original defaults", f.quickSpells, err)
	}
	file, err := sav.Open(originalContainer(sav.Magic, savedTrailer(append(savedBody(0, tenActors()), 0)), shortcutsStore(0, 1, 2, 3)))
	if err != nil {
		t.Fatal(err)
	}
	old := &currentSessionData{QuickSpells: []currentQuickSpell{{Slot: 0, ID: 89}}}
	got, err := currentQuickSpells(file, ui.ShortcutSlots{}, old)
	if err != nil || got != spellSlots(0, 89) {
		t.Fatal("old first-game residue", got, err)
	}
	old.Game = base.GameROM2
	got, err = currentQuickSpells(file, spellSlots(0, 1, 2, 3, 4), old)
	if err != nil || got != spellSlots(1, 2, 3, 4) {
		t.Fatal("old second-game ordinary cells", got, err)
	}
}

func TestShortcutItemActionsUseTheInventoryRoute(t *testing.T) {
	for _, tc := range []struct {
		name string
		item sim.ItemInstance
		kind uint8
	}{
		{"weapon", sim.ItemInstance{Code: eqSwordCode}, sim.KindEquip},
		{"armour", sim.ItemInstance{Code: eqShieldCode}, sim.KindEquip},
		{"potion", sim.ItemInstance{Code: 0xe01, Kind: 3}, sim.KindUsePotion},
		{"scroll", sim.ItemInstance{Code: 0xe10, Kind: 4, Effects: []sim.ItemEffect{{Kind: 41, Operand: 1 | 40<<16}}}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, err := sim.NewStockedWorld(1, sim.Bounds{Width: worldFixtureW, Height: worldFixtureH}, sim.ModeCanonical, sim.Terrain{}, []sim.Entity{{ID: 7, Owner: sim.SelfSlot, X: 3, Y: 3, HP: 10, MaxHP: 10}}, nil, sim.Relations{}, nil, []sim.Stock{{ID: 7, ItemInstances: []sim.ItemInstance{tc.item}}})
			if err != nil {
				t.Fatal(err)
			}
			mw := equipMission(t, w, 7, eqHero(), nil, eqDefsTable(t))
			slots := ui.ShortcutSlots{}
			mw.view.SetQuickSpells(&slots)
			a := ui.NewApp("shortcuts", nil, nil, nil)
			if err := a.OpenMission(func() (*ui.Viewer, ui.MapTick, ui.MapOrder, ui.MapCadence, ui.MapAffect, ui.MapAdvance, ui.MapAttack, ui.MapGrab, ui.MapStance, ui.MapMarch, error) {
				return mw.view, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil
			}); err != nil {
				t.Fatal(err)
			}
			a.Layout(1024, 768)
			if err := a.HeadlessSelectEntity(7); err != nil {
				t.Fatal(err)
			}
			x, y, err := a.HeadlessPackCellPoint(0)
			if err != nil {
				t.Fatal(err)
			}
			if err := a.HeadlessPointer("hover", x, y); err != nil {
				t.Fatal(err)
			}
			if err := a.HeadlessKey("shift-f4"); err != nil {
				t.Fatal(err)
			}
			if slots[0].Item == "" {
				t.Fatal("no item bound")
			}
			if err := a.HeadlessKey("f4"); err != nil {
				t.Fatal(err)
			}
			mw.equipFromPack()
			if tc.kind != 0 && (len(mw.pending) != 1 || mw.pending[0].Kind != tc.kind) {
				t.Fatal("inventory action", mw.pending)
			}
			if tc.kind == 0 {
				if len(mw.pending) != 0 {
					t.Fatal("scroll spent at arm")
				}
				mw.view.SetFogReveal(true)
				x, y, err := a.HeadlessEntityPoint(7)
				if err != nil {
					t.Fatal(err)
				}
				for _, edge := range []string{"press", "release"} {
					if err := a.HeadlessPointer(edge, x, y); err != nil {
						t.Fatal(err)
					}
				}
				if len(mw.pending) != 1 || mw.pending[0].Kind != sim.KindUseScroll {
					t.Fatal("shortcut did not arm the scroll route", mw.pending)
				}
			}
		})
	}
}

// checkSecondShortcutCells reads the nine cells of a second-game SAV: a spell
// is its book slot, the pack's item its word, price and effect pairs, a
// binding no cell holds an empty cell. The file without the engine's document,
// as the original writes one, brings the cells' bindings back, and a cell of
// an item the pack lacks keeps its bytes through LOAD and SAVE.
func checkSecondShortcutCells(t *testing.T, f *FrontEnd, raw []byte, want ui.ShortcutSlots, bound sim.ItemInstance) {
	t.Helper()
	tailOf := func(raw []byte) sav.SecondTail {
		t.Helper()
		file, err := sav.Open(raw)
		if err != nil {
			t.Fatal(err)
		}
		tail, err := file.SecondTail()
		if err != nil {
			t.Fatal(err)
		}
		return tail
	}
	price := binary.LittleEndian.AppendUint32(nil, uint32(bound.Price))
	stream := append(append([]byte{1}, price...), 0x0d, 2, 0x33, 0, 0x29, 18, 0x32, 40)
	bookSlots := map[uint32]uint16{1: 0, 2: 1, 3: 2, 4: 3}
	loaded := want
	for slot, cell := range tailOf(raw).Buffers {
		switch spell := want[slot].Spell; {
		case want[slot].Item != "":
			if cell.A != 2 || cell.B != bound.Code || !bytes.Equal(cell.Data, stream) {
				t.Errorf("item cell %d = %+v, want %#x % x", slot, cell, bound.Code, stream)
			}
		case spell == 89 || spell == 65535:
			loaded[slot] = ui.Shortcut{}
			if cell.A != 0 || cell.B != 0 || len(cell.Data) != 0 {
				t.Errorf("custom spell cell %d = %+v, want empty", slot, cell)
			}
		default:
			at, known := bookSlots[spell]
			if cell.A != 1 || len(cell.Data) != 0 || known && cell.B != at {
				t.Errorf("spell %d cell %d = %+v, want book slot %d", spell, slot, cell, at)
			}
		}
	}
	original := &FrontEnd{InstallResources: f.InstallResources}
	if _, town, err := original.RestoreOriginal(withoutEngineDocument(t, raw)); err != nil || !town || original.quickSpells != loaded {
		t.Fatalf("original SAV: town=%t %v\n%v\nwant\n%v", town, err, original.quickSpells, loaded)
	}
	absent := sav.SecondBuffer{A: 2, B: 0x7777, Data: []byte{9, 8, 7}}
	var cells [9]sav.SecondBuffer
	cells[5] = absent
	original.Town.second.kept = original.Town.second.kept.withCells(cells)
	original.takeShortcutCells(false, original.Table)
	s, label, err := original.Snapshot(false)
	if err != nil {
		t.Fatal(err)
	}
	again, err := original.ExportCurrentSave(s, label)
	if err != nil {
		t.Fatal(err)
	}
	if cell := tailOf(again).Buffers[5]; cell.A != absent.A || cell.B != absent.B || !bytes.Equal(cell.Data, absent.Data) {
		t.Errorf("a cell no binding is read from became %+v", cell)
	}
}
