package alm

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

// TestNewMapBytesPerFormat pins the bytes of the new map of each format: the
// one builder writes them from the format's row of data.
func TestNewMapBytesPerFormat(t *testing.T) {
	want := map[Format]string{
		FirstFormat:  "6c0b95d7c1ac29bf40ec69f61bded5e98f700b8814ce1e2d60ac4a5a49e7f7b1",
		SecondFormat: "37d0ee791d4ab73b283e1ffdc83af70a59aa44ac8f68248dd51a56a085f9da70",
	}
	for format, sum := range want {
		spec := DefaultNewMap()
		spec.Format = format
		spec.Width, spec.Height, spec.Altitude, spec.Tile = 48, 32, 70, 0x12
		doc, err := NewMap(spec)
		if err != nil {
			t.Fatal(err)
		}
		got := sha256.Sum256(doc.Write())
		if hex.EncodeToString(got[:]) != sum {
			t.Errorf("format %d: new map hash %x, want %s", format, got, sum)
		}
	}
}
