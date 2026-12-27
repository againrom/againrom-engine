package sav

import (
	"reflect"
	"testing"
)

func writeWorldSack(s *stream, cell uint16, runtimeID uint32, gold uint32) {
	s.obj("Sack")
	s.token(cell, 128, 128, runtimeID, 0, 0)
	s.u32(gold)
	s.u32(0) // Contents
	s.u32(0) // Contents1C
	s.u32(0) // Contents20
}

func writeWorldBuilding(s *stream, cell uint16, runtimeID uint32, authored uint16) {
	s.obj("Building")
	s.token(cell, 128, 128, runtimeID, 0, authored)
	s.raw(22, 0)
	s.u8(1)
	s.u16(100)
	s.u16(100)
	s.u16(0)
	s.u8(1)
	s.u8(1)
	s.u8(0)
	s.u32(1)
	s.u32(0)
}

func writeWorldCaster(s *stream, cell uint16, runtimeID uint32) {
	s.obj("VirtualCaster")
	s.token(cell, 128, 128, runtimeID, 0, 0)
	s.u8(3)
	s.raw(6, 0)
}

func TestWorldListsKeepEmptySackSlotsInTheDocument(t *testing.T) {
	_, campaign := campaignProjectionFixture()
	first := walkFixture{mapName: "10.alm", mission: 10, chars: []wantChar{hero()},
		sacks: func(s *stream) {
			s.u32(2)
			s.null()
			writeWorldSack(s, 0x0302, 100, 17)
		}}
	first.tail = append(literalStateStore(literalWorldDirectories()), campaign...)
	file := first.file()
	f, err := Open(file)
	if err != nil {
		t.Fatal(err)
	}
	sacks, present, err := f.GroundSacks()
	if err != nil || !present || len(sacks) != 1 || sacks[0].Cell != 0x0302 || sacks[0].Gold != 17 {
		t.Fatalf("first game ground sacks = %+v, %t, %v", sacks, present, err)
	}
	doc, err := DecodeDocumentData(file)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.World.Sacks) != 2 || doc.World.Sacks[0] != 0 || doc.World.Sacks[1] == 0 {
		t.Fatalf("first game sack roots = %v", doc.World.Sacks)
	}
	again, err := EncodeDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := DecodeDocumentData(again)
	if err != nil || !reflect.DeepEqual(reloaded.World.Sacks, doc.World.Sacks) {
		t.Fatalf("first game sack roots changed: %v, %v", reloaded.World.Sacks, err)
	}

	second := secondMissionFixture()
	second.tail = append(secondCanonicalStore(t, true), secondTownTail().bytes()...)
	second.buildings = func(s *stream) {
		s.u32(2)
		s.null()
		writeWorldBuilding(s, 0x0605, 90, 52)
	}
	second.spellEffects = func(s *stream) {
		s.u32(2)
		s.null()
		s.bareSpellEffect(0x11, 0x22)
	}
	second.sacks = func(s *stream) {
		s.u32(2)
		s.null()
		writeWorldSack(s, 0x0302, 100, 17)
	}
	second.extra = func(s *stream) {
		s.u32(2)
		s.null()
		writeWorldCaster(s, 0x0402, 200)
	}
	file = second.file()
	f, err = Open(file)
	if err != nil {
		t.Fatal(err)
	}
	buildings, _, err := f.Buildings()
	if err != nil || len(buildings) != 1 || buildings[0].AuthoredID != 52 || buildings[0].Health != 100 {
		t.Fatalf("second game buildings = %+v, %v", buildings, err)
	}
	effects, _, err := f.SpellEffects()
	if err != nil || len(effects) != 1 || effects[0].SE40 != 0x11 || effects[0].SE41 != 0x22 {
		t.Fatalf("second game spell effects = %+v, %v", effects, err)
	}
	casters, err := f.VirtualCasters()
	if err != nil || len(casters) != 1 || casters[0].Reach != 3 || casters[0].Cell != 0x0402 {
		t.Fatalf("second game virtual casters = %+v, %v", casters, err)
	}
	doc, err = DecodeDocumentData(file)
	if err != nil {
		t.Fatal(err)
	}
	for name, list := range map[string][]uint16{
		"buildings": doc.World.Buildings,
		"effects":   doc.World.Effects,
		"extra":     doc.World.Extra,
	} {
		if len(list) != 1 || list[0] == 0 {
			t.Fatalf("second game %s roots = %v", name, list)
		}
	}
	if len(doc.World.Sacks) != 2 || doc.World.Sacks[0] != 0 || doc.World.Sacks[1] == 0 {
		t.Fatalf("second game sack roots = %v", doc.World.Sacks)
	}
	again, err = EncodeDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err = DecodeDocumentData(again)
	if err != nil {
		t.Fatal(err)
	}
	for name, pair := range map[string][2][]uint16{
		"buildings": {doc.World.Buildings, reloaded.World.Buildings},
		"effects":   {doc.World.Effects, reloaded.World.Effects},
		"sacks":     {doc.World.Sacks, reloaded.World.Sacks},
		"extra":     {doc.World.Extra, reloaded.World.Extra},
	} {
		if !reflect.DeepEqual(pair[0], pair[1]) {
			t.Fatalf("second game %s roots changed: %v -> %v", name, pair[0], pair[1])
		}
	}
}
