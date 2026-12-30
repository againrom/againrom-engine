package sim

import (
	"bytes"
	"encoding/hex"
	"reflect"
	"strings"
	"testing"
)

// Each entity section writes the bytes its form has always had, reads them
// back into the same entity, and refuses a row twice and an index past the
// World.
func TestEntitySectionsKeepTheirBytes(t *testing.T) {
	for _, tc := range []struct {
		rows formSection
		base func(*Entity)
		set  func(*Entity)
		want string
	}{
		{blessMarkRows, nil, func(e *Entity) { e.blessPrepared = 4 }, "0300000000000000"},
		{cellMoveWordRows, nil, func(e *Entity) { e.CellMoveWord = 0x0102 }, "02010000"},
		{areaHitRows, nil, func(e *Entity) { e.AreaHitCount = -2 }, "feffffff"},
		{summonKeyRows, nil, func(e *Entity) { e.summonKey = 3 }, "03000000"},
		{actorKindRows, nil, func(e *Entity) { e.KindWord, e.MainSkill = 0x0102, 3 }, "020103000000"},
		{purseRows, nil, func(e *Entity) { e.Purse = 300 }, "2c010000"},
		{beyondBookRows, func(e *Entity) { e.KnownSpells, e.Book.State = 1<<29, BookPresent },
			func(e *Entity) { *e.Book.Slot(29) = BookSpell{Range: 5, Defensive: 1, ManaCost: 10} },
			"05010a00"},
		{deathItemRows, nil, func(e *Entity) { e.DeathItem = DeathItemRoll{Chance: 1, Min: 2, Max: 3, Mask: 4} },
			"01000000020000000300000004000000"},
		{walkRefreshRows, func(e *Entity) { e.HasTarget = true },
			func(e *Entity) { e.Walk = WalkRefresh{Age: 1, Searches: 2, Waited: true, NextX: -1, NextY: 4} },
			"010202ffffffff04000000"},
		{corpseDecayedRows, func(e *Entity) { e.HP, e.Decay = -10, DecayFallen }, func(e *Entity) { e.CorpseDecayed = true }, ""},
		{rewardMarkRows, nil, func(e *Entity) { e.SuppressRewards = true }, ""},
		{autoSeriesRows, nil, func(e *Entity) { e.AutoSpells = AutoSpellsOf(18, 6) }, "1206" + strings.Repeat("00", 30)},
		{handOverMarkRows, nil, func(e *Entity) { e.HandedOver = true }, ""},
	} {
		t.Run(tc.rows.what, func(t *testing.T) {
			world := func() *World {
				w := mustStockedWorld(t, 1, []Entity{{ID: 1, X: 3, Y: 3}, {ID: 2, X: 6, Y: 6}}, nil)
				w.tick = 5
				if tc.base != nil {
					tc.base(&w.entities[1])
				}
				return w
			}
			w, next := world(), world()
			tc.set(&w.entities[1])
			want, err := hex.DecodeString("01000000" + tc.want)
			if err != nil {
				t.Fatal(err)
			}
			if got := tc.rows.write(w, nil); !bytes.Equal(got, want) || len(got) != tc.rows.size {
				t.Fatalf("section %x of %d byte rows, want %x", got, tc.rows.size, want)
			}
			if len(tc.rows.write(next, nil)) != 0 {
				t.Fatal("a World without the fact wrote a row")
			}
			if tc.rows.read(world(), append(bytes.Clone(want), want...)) {
				t.Error("one entity named twice was read")
			}
			past := bytes.Clone(want)
			past[0] = 2
			if tc.rows.read(world(), past) {
				t.Error("an index past the World was read")
			}
			if !tc.rows.read(next, want) || !reflect.DeepEqual(next.entities, w.entities) {
				t.Errorf("the section read back as %+v", next.entities[1])
			}
		})
	}
}
