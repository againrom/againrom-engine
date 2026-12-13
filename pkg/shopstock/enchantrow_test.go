package shopstock

import "testing"

// The Inn reference states R2-ENGINE-3890's caps and fields per tag on its
// own, so the rows are compared with an independent reading.
func innReference(tag uint8, op uint32, maximum int64, a uint32) (value, limit int64, raised uint32) {
	cast, ranged := tag == 0x29, tag >= 0x2c && tag <= 0x31
	value = int64(op)
	raised = op + a
	switch {
	case cast:
		value, raised = int64(op>>16), op+a<<16
	case ranged:
		value, raised = int64(op&0xff)+int64(op>>8&0xff), op&^0xff|(op+a)&0xff
	}
	switch {
	case tag >= 2 && tag <= 5, tag >= 0x10 && tag <= 0x13:
		limit = min(maximum-value, 1)
	case tag == 8, tag == 0xb:
		limit = min(maximum-value, 20)
	case tag == 6, tag == 7, tag == 9, tag == 0xa, tag == 0xc, tag == 0xd, tag == 0xf, tag == 0x2b:
		limit = min(maximum-value, 8)
	case tag >= 0x14 && tag <= 0x25:
		limit = min(maximum-value, 5)
	case cast:
		limit = min(100-value, 8)
	case ranged:
		limit = min(maximum-value, 8)
	}
	return value, limit, raised
}

func TestEnchantRowsKeepTheShopAndInnValues(t *testing.T) {
	operands := []uint32{0, 7, 0xff, 0x1fe, 0x0305, 0x00630029, 0xffff00ff, 0x12345678}
	for tag := 0; tag < 256; tag++ {
		k := uint8(tag)
		shop := ShopTagRules.Row(k, 3, 1, 50)
		if (shop.Form == FormRange) != Ranged(k) || (shop.Form == FormCast) != (k == CastKind) || shop.Cap != 0 {
			t.Fatalf("shop row of tag %#x is %+v", k, shop)
		}
		inn := InnTagRules.Row(k, 3, 0, 120)
		for _, op := range operands {
			value, limit, raised := innReference(k, op, 120, 9)
			if got := inn.Form.Value(op); got != value || inn.Points(op) != value*3 {
				t.Fatalf("Inn tag %#x operand %#x: value %d, want %d", k, op, got, value)
			}
			if got := inn.Limit(op); got != limit {
				t.Fatalf("Inn tag %#x operand %#x: limit %d, want %d", k, op, got, limit)
			}
			if got := inn.Raise(op, 9); got != raised {
				t.Fatalf("Inn tag %#x operand %#x: raised %#x, want %#x", k, op, got, raised)
			}
		}
	}
}
