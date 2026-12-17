package sim

import "testing"

// TestScriptDistanceReadsEveryCoordinateAsAByte is the pure function's table:
// scriptDistance masks each coordinate to its low byte before subtracting
// (R2-ENGINE-4150, TRIG-DIST-014).
func TestScriptDistanceReadsEveryCoordinateAsAByte(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name           string
		ax, ay, bx, by int32
		want           int64
	}{
		{"an X above 255 is its low byte", 0x200, 1, 1, 1, 1},
		{"a Y above 255 is its low byte", 1, 0x100, 1, 1, 1},
		{"both of the first point's coordinates masked", 0x201, 0x101, 1, 1, 0},
		{"both of the second point's coordinates masked", 5, 5, 0x10a, 0x10a, 5},
		{"a byte apart at the top of the range", 255, 0, 0, 255, 255},
		{"the same cell", 3, 4, 3, 4, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := scriptDistance(tc.ax, tc.ay, tc.bx, tc.by); got != tc.want {
				t.Errorf("scriptDistance(%d, %d, %d, %d) is %d, want %d",
					tc.ax, tc.ay, tc.bx, tc.by, got, tc.want)
			}
		})
	}
}

// TestACheckDistanceOfACentrePast255MeasuresItsLowByte is check 3 through the
// script runtime: the unit stands at (1,1) and the centre (0x201,0x101) masks to
// the same cell, so a limit of 0 is satisfied (R2-ENGINE-4150).
func TestACheckDistanceOfACentrePast255MeasuresItsLowByte(t *testing.T) {
	t.Parallel()

	s := mustScript(t, []ScriptCheck{{Op: ScriptCheckWithin, Register: caRegister,
		Unit: caSubject, HasUnit: true, Args: [scriptParams]int32{0x201, 0x101, 0}}}, nil, nil)
	w := caStockedWorld(t, s, nil)
	scriptTicks(w, caTicks, nil)
	if got := w.ScriptRegister(caRegister); got != 1 {
		t.Errorf("register %d is %d, want 1 — the centre's coordinates mask to the unit's cell",
			caRegister, got)
	}
}
