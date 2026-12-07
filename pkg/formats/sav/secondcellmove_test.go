package sav

import "testing"

func TestSecondGameUnitCommandKeepsCellMoveWord(t *testing.T) {
	doc := attackDocument(t, 11, 0x30)
	keeps := ProfileKeeps{
		Commands: map[uint32]CommandKeep{
			0x20: {CommandStrike: CommandStrike{Stamp: commandWord, CellMove: 40<<8 | 30}, Struck: true},
		},
	}
	out, changed, err := DocumentInProfile(doc, SecondGame, keeps)
	if err != nil || !changed {
		t.Fatalf("DocumentInProfile: changed=%v err=%v", changed, err)
	}
	command := documentRaw(t, out.Objects[1], "URaw184")
	got, ok := readCommandStrike(command)
	if !ok {
		t.Fatal("readCommandStrike returned false on URaw184")
	}
	if got.CellMove != 40<<8|30 || u16(command, 0xb0) != 40<<8|30 {
		t.Fatalf("URaw184 +0xb0 = %#x, read back %#x, want %#x", u16(command, 0xb0), got.CellMove, 40<<8|30)
	}
}
