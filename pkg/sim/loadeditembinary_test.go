package sim

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// The World's byte form carries the loaded bytes of carried and worn Items; a
// World with none keeps the form it had, and a row past the last cell refuses.
func TestLoadedItemBytesTravelInTheWorldForm(t *testing.T) {
	world := func() *World {
		w := mustWorld(t, 7, Bounds{Width: 8, Height: 8}, []Entity{{ID: 1, X: 2, Y: 2}})
		w.carried[0] = []ItemStack{{ItemInstance: ItemInstance{Code: 0x0101}, Count: 1}, {ItemInstance: ItemInstance{Code: 0x0202}, Count: 1}}
		w.equipment[0][0] = ItemInstance{Code: 0x0101}
		return w
	}
	bytesOf := func(w *World) []byte {
		b, err := w.MarshalBinary()
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	plain := bytesOf(world())
	if plain[0] == rom2MissionSaveFormVersion {
		t.Fatal("a World with no loaded bytes writes the section")
	}
	w := world()
	w.carried[0][1].LoadedWord, w.equipment[0][0].LoadedWord = 0x20000, 0x6c0005
	raw := bytesOf(w)
	var back World
	if err := back.UnmarshalBinary(raw); err != nil {
		t.Fatal(err)
	}
	if back.carried[0][0].LoadedWord != 0 || back.carried[0][1].LoadedWord != 0x20000 || back.equipment[0][0].LoadedWord != 0x6c0005 {
		t.Fatalf("carried %+v, worn %+v", back.carried[0], back.equipment[0][0])
	}
	if !bytes.Equal(bytesOf(&back), raw) {
		t.Fatal("the form is not canonical")
	}
	row := binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(nil, 2), uint32(0x6c0005))
	at := bytes.Index(raw, row)
	if at < 0 {
		t.Fatal("the form holds no worn row")
	}
	raw[at] = 0xff
	if err := new(World).UnmarshalBinary(raw); err == nil {
		t.Fatal("a row past the last cell reads")
	}
}
