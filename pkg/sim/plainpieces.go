package sim

import "slices"

// plainPiece reports a piece that states neither weight nor operands: the
// World's item table gives them by its code. What reads the operands of a worn
// piece answers otherwise for a plain one: a blow at a flyer (refusesFlyerWeapon),
// the weapon a death leaves on the body (innateWeapon), the basis an exchange
// moves (applyNativeEquipmentChange). A record states them for every piece.
func plainPiece(p *ItemInstance) bool {
	return !p.WeightPresent && p.SourceEquipment.Class == 0
}

// eachPiece visits the worn and then the carried pieces of actor i. n counts
// them, and an empty place has no number.
func (w *World) eachPiece(i int, visit func(n int, p *ItemInstance)) {
	n := 0
	next := func(p *ItemInstance) {
		if !p.Empty() {
			visit(n, p)
			n++
		}
	}
	if i < len(w.equipment) {
		for slot := range w.equipment[i] {
			next(&w.equipment[i][slot])
		}
	}
	if i < len(w.carried) {
		for k := range w.carried[i] {
			next(&w.carried[i][k].ItemInstance)
		}
	}
}

// oddPieces are the pieces of actor i that are plain where his are not, or
// the other way round.
func (w *World) oddPieces(i int, plain bool) (out []int) {
	w.eachPiece(i, func(n int, p *ItemInstance) {
		if plainPiece(p) != plain {
			out = append(out, n)
		}
	})
	return out
}

// restorePieces makes plain again the pieces of actor i that kind k has plain.
func (w *World) restorePieces(i int, k ActorKind) {
	if i < len(w.carried) {
		w.carried[i] = slices.Clone(w.carried[i])
	}
	w.eachPiece(i, func(n int, p *ItemInstance) {
		if slices.Contains(k.Pieces, n) != k.Own() {
			w.unstatePiece(p)
		}
	})
}

// unstatePiece makes p plain. A piece the item table gives another weight than
// it states, one of a mod's own material and one of the object registry stay,
// for the load, the table or the registry has no other place for the value.
func (w *World) unstatePiece(p *ItemInstance) {
	if p.Code != 0 && p.ObjectID == 0 && p.Own == 0 && p.WeightPresent && p.Weight == w.itemWeightOf(p.Code) {
		p.Weight, p.WeightPresent, p.SourceEquipment = 0, false, SourceEquipment{}
	}
}

// PlainSack names the plain pieces of the sack on Cell, y<<8|x. Without Pieces
// they are all of them.
type PlainSack struct {
	Cell   uint16
	Pieces []int `json:",omitempty"`
	// Kindless are the pieces of equipment among them without an item kind, as
	// a script gives one: their record is built with the kind of its class.
	Kindless []int `json:",omitempty"`
}

// PlainSacks are the sacks of w that hold plain pieces.
func (w *World) PlainSacks() (out []PlainSack) {
	for i := range w.sacks {
		s := &w.sacks[i]
		row := PlainSack{Cell: plainSackCell(s)}
		for n := range s.ItemInstances {
			if plainPiece(&s.ItemInstances[n]) {
				row.Pieces = append(row.Pieces, n)
				if p := &s.ItemInstances[n]; p.Kind == 0 && equipmentCode(p.Code) {
					row.Kindless = append(row.Kindless, n)
				}
			}
		}
		if len(row.Pieces) == 0 {
			continue
		}
		if len(row.Pieces) == len(s.ItemInstances) {
			row.Pieces = nil
		}
		out = append(out, row)
	}
	return out
}

// RestorePlainSacks makes the pieces rows name plain again. A row without its
// sack changes nothing.
func (w *World) RestorePlainSacks(rows []PlainSack) {
	at := make(map[uint16]PlainSack, len(rows))
	for _, r := range rows {
		at[r.Cell] = r
	}
	w.sacks = slices.Clone(w.sacks)
	for i := range w.sacks {
		s := &w.sacks[i]
		row, held := at[plainSackCell(s)]
		if !held {
			continue
		}
		s.ItemInstances = slices.Clone(s.ItemInstances)
		for n := range s.ItemInstances {
			if row.Pieces == nil || slices.Contains(row.Pieces, n) {
				w.unstatePiece(&s.ItemInstances[n])
			}
			if slices.Contains(row.Kindless, n) {
				s.ItemInstances[n].Kind = 0
			}
		}
	}
}

// equipmentCode reports the code of a weapon, a shield or armour.
func equipmentCode(code uint16) bool { return code&0xf00 >= 0x100 && code&0xf00 <= 0xc00 }

// PlainCodes are the codes of weapons, shields and armour whose row of the item
// table has no operands. A World builds them for its recorded units, and what
// such a unit puts on needs them (sourceConstructItem).
func (w *World) PlainCodes() (out []uint16) {
	for _, row := range w.itemWeights {
		if row.Constructor.Class == 0 && equipmentCode(row.Code) {
			out = append(out, row.Code)
		}
	}
	return out
}

// RestorePlainCodes takes the operands from the rows of codes.
func (w *World) RestorePlainCodes(codes []uint16) {
	w.itemWeights = slices.Clone(w.itemWeights)
	for i := range w.itemWeights {
		if row := &w.itemWeights[i]; slices.Contains(codes, row.Code) {
			row.Constructor = SourceEquipment{}
		}
	}
}

func plainSackCell(s *Sack) uint16 { return uint16(s.Y)<<8 | uint16(s.X) }
