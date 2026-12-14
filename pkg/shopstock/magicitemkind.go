package shopstock

import "strings"

// magicItemKinds is the MagicItems row-name prefix of each class-14 kind:
// 3 Potion, 4 Scroll or SuperScroll (the second game's Elven Scroll), 5 Book
// (R2-ENGINE-709, R2-ENGINE-2670). The first game's rows hold no SuperScroll name.
var magicItemKinds = []struct {
	prefix string
	kind   uint8
}{{"Potion", 3}, {"Scroll", 4}, {"SuperScroll", 4}, {"Book", 5}}

// MagicItemKind is the item type a MagicItems row name gives by its prefix,
// or 0 when the name has none.
func MagicItemKind(name string) uint8 {
	for _, p := range magicItemKinds {
		if strings.HasPrefix(name, p.prefix) {
			return p.kind
		}
	}
	return 0
}
