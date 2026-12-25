package shopstock

// SackClass is an item class of a random sack.
type SackClass uint8

const (
	SackWeapon SackClass = iota
	SackArmour
	SackShield
	SackMagic
)

// sackClasses are the classes with the draw each one lies below and its tries
// for a price in range (MAGIC-285, R2-ENGINE-5809).
var sackClasses = [...]struct {
	below float64
	tries int
}{SackWeapon: {0.4, 51}, SackArmour: {0.65, 51}, SackShield: {0.8, 51}, SackMagic: {1, 21}}

// SackMagicRows is the last MagicItems row a random sack draws (MAGIC-285).
const SackMagicRows = 13

// SackItem is one item of a random sack in both games: a class, then items of
// it until one costs least to most; the last one drawn stands at any price.
// pick answers the draw of one item of a class and its price, nil for a class
// without items.
func SackItem[I any](least, most int32, rnd func() int, pick func(SackClass) func() (I, int32)) (I, bool) {
	var it I
	share, class := float64(rnd())/32767, SackWeapon
	for class < SackMagic && share >= sackClasses[class].below {
		class++
	}
	draw := pick(class)
	if draw == nil {
		return it, false
	}
	for range sackClasses[class].tries {
		var price int32
		if it, price = draw(); price >= least && price <= most {
			break
		}
	}
	return it, true
}
