package sim

import (
	"reflect"
	"testing"
)

func TestWitnessActorsKeepTheirFields(t *testing.T) {
	mage := Entity{ID: 7, X: 3, Y: 4, HP: 100, MaxHP: 100, Mana: 1000, MaxMana: 1000,
		Speed: 10, ScanRange: 20, TokenSize: 1, Owner: SelfSlot, Mind: 100,
		AttackCharge: 8, AttackRelax: 4, KnownSpells: uint32(1) << 5, GainsXP: true}
	if got := witnessMage(7, 3, 4, 5); !reflect.DeepEqual(got, mage) {
		t.Fatalf("witness mage %+v, want %+v", got, mage)
	}
	unit := Entity{ID: 8, X: 5, Y: 6, HP: 1000, MaxHP: 1000, Speed: 10,
		ScanRange: 20, TokenSize: 1, Domain: DomainGhost, Owner: 2}
	if got := witnessUnit(8, 5, 6, DomainGhost, 2); !reflect.DeepEqual(got, unit) {
		t.Fatalf("witness unit %+v, want %+v", got, unit)
	}
}
