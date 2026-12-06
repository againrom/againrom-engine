package game

import (
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
)

// The accessors read and write the same fields on a 16-byte and a 37-byte
// head, and a head too short for a field has none.
func TestCityTokenAccessorsFollowOneLengthRule(t *testing.T) {
	short := make([]byte, 16)
	setCityTokenRuntimeID(short, 0x1234)
	if id, ok := cityTokenRuntimeID(short); !ok || id != 0x1234 {
		t.Fatalf("16-byte runtime id = %#x, %v", id, ok)
	}
	if _, ok := cityTokenIdentity(short); ok {
		t.Fatal("16-byte head has no identity")
	}
	if _, ok := cityTokenRuntimeID(make([]byte, 15)); ok {
		t.Fatal("15-byte head has no runtime id")
	}
	full := make([]byte, 37)
	setCityTokenRuntimeID(full, 7)
	setCityTokenIdentity(full, 0x30)
	if id, ok := cityTokenRuntimeID(full); !ok || id != 7 {
		t.Fatalf("37-byte runtime id = %d, %v", id, ok)
	}
	if identity, ok := cityTokenIdentity(full); !ok || identity != 0x30 {
		t.Fatalf("37-byte identity = %#x, %v", identity, ok)
	}
}

// An actor head that holds its identity and id is kept by the town walk as the
// mint walk already counts it taken.
func TestTownRuntimeIDsAdmitTheTokensMintAdmits(t *testing.T) {
	obj := cityTokenObject("Human", 9)
	setCityTokenIdentity(obj.Unit.Token, 0x40)
	loaded := &SnapshotOriginalCity{
		Document: sav.CityData{Objects: []sav.CityObjectData{obj}},
		Bindings: []SnapshotCityBinding{{Identity: 0x40, PartyID: "hero"}},
	}
	ids := townRuntimeIDs([]mapload.PartyMember{{ID: "hero"}}, loaded)
	if got := ids.kept["hero"]; got != 9 {
		t.Fatalf("kept id = %d, want 9", got)
	}
	next, err := mintCityRuntimeIDHolding(loaded.Document.Objects, ids.held)
	if err != nil || next == 9 {
		t.Fatalf("next id = %d, %v; 9 is taken", next, err)
	}
}
