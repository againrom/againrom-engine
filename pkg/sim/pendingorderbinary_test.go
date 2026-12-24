package sim

import (
	"bytes"
	"testing"
)

// A computer unit holding each kind of pending order, alone and beside a
// cast's recovery, is read back from the byte form in both games, and a
// damaged form never panics.
func TestPendingOrderFormReadsBackInBothGames(t *testing.T) {
	rows := []struct {
		name  string
		order PendingOrder
	}{
		{"release", PendingOrder{Kind: PendingRelease}},
		{"pickup", PendingOrder{Kind: PendingPickup, X: 7, Y: 5}},
		{"pickup completion", PendingOrder{Kind: PendingPickupComplete}},
		{"actor cast", PendingOrder{Kind: PendingActorCast, Target: 2, Spell: 1}},
		{"cell cast", PendingOrder{Kind: PendingCellCast, X: 7, Y: 5, Spell: 1}},
		{"scroll", PendingOrder{Kind: PendingScroll}},
		{"collect", PendingOrder{Kind: PendingCollect, X: 7, Y: 5}},
	}
	for _, dialect := range []ScriptDialect{ScriptROM1, ScriptROM2} {
		for n := range 2 * len(rows) {
			row, recovery := rows[n%len(rows)], uint16(n/len(rows)*3)
			s, err := newScript(dialect, nil, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			w := scriptWorld(t, s, []Entity{
				{ID: 1, Owner: 2, X: 5, Y: 5, HP: 10, MaxHP: 10},
				{ID: 2, Owner: 3, X: 9, Y: 5, HP: 10, MaxHP: 10},
			})
			w.spells = []SpellRule{hlArrow()}
			if dialect == ScriptROM2 {
				AssignSecondGameArms(w.spells)
			}
			switch row.order.Kind {
			case PendingPickupComplete:
				if !w.CompleteSackPickup(1) {
					t.Fatalf("%d %s: completion refused", dialect, row.name)
				}
			case PendingScroll:
				w.scrollCasts = []ScrollCast{{Caster: 1, Target: 2, Item: ItemInstance{Code: 0xe10, Kind: 4, Price: 50, Effects: []ItemEffect{{Kind: 41, Operand: uint32(w.spells[0].ID) | 60<<16}}}}}
				w.entities[0].PendingOrder = row.order
			default:
				w.entities[0].PendingOrder = row.order
			}
			w.entities[0].CastWait = recovery
			raw, err := w.MarshalBinary()
			if err != nil {
				t.Fatalf("%d %s: write: %v", dialect, row.name, err)
			}
			var cold World
			if err := cold.UnmarshalBinary(raw); err != nil {
				t.Fatalf("%d %s: read: %v", dialect, row.name, err)
			}
			again, err := cold.MarshalBinary()
			if err != nil || !bytes.Equal(again, raw) || cold.Hash() != w.Hash() || cold.entities[0].PendingOrder != w.entities[0].PendingOrder {
				t.Fatalf("%d %s: read back differs (%v)", dialect, row.name, err)
			}
			// Every damaged byte of one World per game: an error, or a World.
			for i := 0; i < len(raw) && row.order.Kind == PendingRelease && recovery == 0; i++ {
				bad := bytes.Clone(raw)
				bad[i] ^= 0xff
				var broken World
				_ = broken.UnmarshalBinary(bad)
			}
		}
	}
}
