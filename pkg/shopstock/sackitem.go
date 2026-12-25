package shopstock

import "slices"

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

type SackPiece struct {
	Row, Class, Material int
}

// SackPieces keeps each key in order of first appearance (ITEM-224).
type SackPieces struct {
	rows      []int
	classes   map[int][]int
	materials map[[2]int][]int
}

// Add reports whether this is the first entry for the triple.
func (p *SackPieces) Add(piece SackPiece) bool {
	if p.classes == nil {
		p.classes = make(map[int][]int)
		p.materials = make(map[[2]int][]int)
	}
	row, class := piece.Row, piece.Class
	pair := [2]int{row, class}
	if slices.Contains(p.materials[pair], piece.Material) {
		return false
	}
	if len(p.classes[row]) == 0 {
		p.rows = append(p.rows, row)
	}
	if len(p.materials[pair]) == 0 {
		p.classes[row] = append(p.classes[row], class)
	}
	p.materials[pair] = append(p.materials[pair], piece.Material)
	return true
}

// PieceRange draws from [First, End) followed by Extra, retrying misses.
// The zero value draws directly from the available keys.
type PieceRange struct {
	First, End int
	Extra      []int
}

func (r PieceRange) pick(keys []int, intn func(int) int) int {
	if r.End == 0 && len(r.Extra) == 0 {
		return keys[intn(len(keys))]
	}
	for {
		key := r.First + intn(r.End-r.First+len(r.Extra))
		if key >= r.End {
			key = r.Extra[key-r.End]
		}
		if slices.Contains(keys, key) {
			return key
		}
	}
}

type PieceDraw struct {
	Rows, Classes PieceRange
	Materials     func(row, class int) PieceRange
	Refuse        func(row int) bool
}

// Draw retries a refused row only after drawing all three keys (R2-ENGINE-6882).
func (p *SackPieces) Draw(d PieceDraw, intn func(int) int) func() SackPiece {
	allowed := func(row int) bool { return d.Refuse == nil || !d.Refuse(row) }
	if !slices.ContainsFunc(p.rows, allowed) {
		return nil
	}
	return func() SackPiece {
		for {
			row := d.Rows.pick(p.rows, intn)
			class := d.Classes.pick(p.classes[row], intn)
			var span PieceRange
			if d.Materials != nil {
				span = d.Materials(row, class)
			}
			material := span.pick(p.materials[[2]int{row, class}], intn)
			if allowed(row) {
				return SackPiece{row, class, material}
			}
		}
	}
}
