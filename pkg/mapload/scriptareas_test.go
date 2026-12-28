package mapload

import (
	"image"
	"slices"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/scriptprofile"
)

func areaNode(opcode, id uint32, slots ...[2]uint32) alm.ScriptNode {
	n := alm.ScriptNode{Opcode: opcode, ID: id}
	for i, s := range slots {
		n.Type[i], n.Value[i] = s[0], s[1]
	}
	return n
}

// areaMap is a 40x30 map with unit 7 on cell 10,12 and unit 8 placed twice.
func areaMap() *alm.Map {
	return &alm.Map{Width: 40, Height: 30, Units: []alm.Unit{
		{Owner: 1, X: 10*256 + 128, Y: 12*256 + 3, UnitID: 7},
		{Owner: 1, X: 1 * 256, Y: 1 * 256, UnitID: 8}, {Owner: 1, X: 2 * 256, Y: 2 * 256, UnitID: 8},
	}}
}

func pair(left, right, cmp uint32) alm.ScriptTrigger {
	return alm.ScriptTrigger{Left: []uint32{left, 0, 0}, Right: []uint32{right, 0, 0}, Cmp: []uint32{cmp, 0, 0}}
}

func onlyArea(t *testing.T, sc alm.Script) (ScriptArea, ScriptPlaceNote) {
	t.Helper()
	areas, notes := ScriptAreas(areaMap(), sc, scriptprofile.OpsFirst)
	if len(areas) != 1 || len(notes) < 1 {
		t.Fatalf("areas %+v notes %+v, want one area", areas, notes)
	}
	for _, n := range notes {
		if n.Condition == areas[0].Condition && n.Node == areas[0].Node {
			return areas[0], n
		}
	}
	t.Fatalf("no note for %+v", areas[0])
	return ScriptArea{}, ScriptPlaceNote{}
}

func TestScriptAreaOfACellIsThatCell(t *testing.T) {
	sc := alm.Script{Conditions: []alm.ScriptNode{
		areaNode(14, 1, [2]uint32{ScriptX, 5}, [2]uint32{ScriptY, 6}),
		areaNode(ScriptConstant, 2, [2]uint32{ScriptInt, 1}),
	}, Triggers: []alm.ScriptTrigger{pair(1, 2, 0)}}
	a, n := onlyArea(t, sc)
	if a.Shape != AreaCell || a.Rect != image.Rect(5, 6, 6, 7) || !n.Drawn || n.Reason != "" || !a.Condition || a.Node != 0 {
		t.Fatalf("sack check: %+v %+v", a, n)
	}
	// An action's cells: instant 21 casts from one cell at another.
	sc = alm.Script{Actions: []alm.ScriptNode{areaNode(21, 4, [2]uint32{ScriptX, 1}, [2]uint32{ScriptY, 2}, [2]uint32{ScriptX, 39}, [2]uint32{ScriptY, 29}, [2]uint32{ScriptInt, 3})},
		Triggers: []alm.ScriptTrigger{{Acts: []uint32{4, 0, 0, 0}}}}
	areas, _ := ScriptAreas(areaMap(), sc, scriptprofile.OpsFirst)
	if len(areas) != 2 || areas[0].Rect != image.Rect(1, 2, 2, 3) || areas[1].Rect != image.Rect(39, 29, 40, 30) || areas[0].Condition {
		t.Fatalf("cast cells: %+v", areas)
	}
}

func TestScriptAreaOfABoxIsInclusiveAndARevertedBoxIsNone(t *testing.T) {
	box := func(x0, y0, x1, y1 uint32) alm.Script {
		return alm.Script{Conditions: []alm.ScriptNode{
			areaNode(2, 1, [2]uint32{ScriptUnit, 7}, [2]uint32{ScriptX, x0}, [2]uint32{ScriptY, y0}, [2]uint32{ScriptX, x1}, [2]uint32{ScriptY, y1}),
			areaNode(ScriptConstant, 2, [2]uint32{ScriptInt, 1}),
		}, Triggers: []alm.ScriptTrigger{pair(1, 2, 0)}}
	}
	a, _ := onlyArea(t, box(3, 4, 8, 6))
	if a.Shape != AreaBox || a.Rect != image.Rect(3, 4, 9, 7) {
		t.Fatalf("box: %+v", a)
	}
	// A corner a cut of the map left before its first cell.
	if a, _ = onlyArea(t, box(^uint32(3), 4, 8, 6)); a.Rect != image.Rect(0, 4, 9, 7) {
		t.Fatalf("box from cell -4: %+v", a)
	}
	areas, notes := ScriptAreas(areaMap(), box(8, 4, 3, 6), scriptprofile.OpsFirst)
	if len(areas) != 0 || notes[0].Reason != ReversedBox {
		t.Fatalf("reversed box: %+v %+v", areas, notes)
	}
}

func TestScriptAreaOfADistanceIsAChebyshevSquare(t *testing.T) {
	// Check 3 carries its own radius.
	sc := alm.Script{Conditions: []alm.ScriptNode{
		areaNode(3, 1, [2]uint32{ScriptUnit, 7}, [2]uint32{ScriptX, 20}, [2]uint32{ScriptY, 10}, [2]uint32{ScriptInt, 4}),
		areaNode(ScriptConstant, 2, [2]uint32{ScriptInt, 1}),
	}, Triggers: []alm.ScriptTrigger{pair(1, 2, 0)}}
	a, _ := onlyArea(t, sc)
	if a.Shape != AreaSquare || a.Radius != 4 || a.Rect != image.Rect(16, 6, 25, 15) || a.Centre != image.Pt(20, 10) {
		t.Fatalf("check 3: %+v", a)
	}
	// Check 15 takes its radius from the constant it is compared with, on
	// either side of the pair; the square is clipped to the map.
	for _, c := range []struct {
		left, right, cmp uint32
		radius           int
	}{{1, 2, 5, 6}, {1, 2, 3, 5}, {2, 1, 4, 6}, {2, 1, 2, 5}, {1, 2, 2, 6}} {
		sc := alm.Script{Conditions: []alm.ScriptNode{
			areaNode(15, 1, [2]uint32{ScriptPlayer, 1}, [2]uint32{ScriptX, 2}, [2]uint32{ScriptY, 3}),
			areaNode(ScriptConstant, 2, [2]uint32{ScriptConst, 6}),
		}, Triggers: []alm.ScriptTrigger{pair(c.left, c.right, c.cmp)}}
		a, n := onlyArea(t, sc)
		if a.Radius != c.radius || a.Rect != image.Rect(0, 0, 2+c.radius+1, 3+c.radius+1) || n.Reason != "" {
			t.Fatalf("check 15 %+v: %+v %+v", c, a, n)
		}
	}
	// Without a constant only the point is drawn.
	sc = alm.Script{Conditions: []alm.ScriptNode{
		areaNode(7, 1, [2]uint32{ScriptUnit, 7}, [2]uint32{ScriptX, 2}, [2]uint32{ScriptY, 3}),
		areaNode(19, 2, [2]uint32{ScriptInt, 50}),
	}, Triggers: []alm.ScriptTrigger{pair(1, 2, 5)}}
	a, n := onlyArea(t, sc)
	if a.Shape != AreaCell || n.Reason != PointOnly {
		t.Fatalf("check 7 without a constant: %+v %+v", a, n)
	}
}

func TestDistanceBoundsKeepTheirOwnComparisons(t *testing.T) {
	sc := alm.Script{Conditions: []alm.ScriptNode{
		areaNode(15, 1, [2]uint32{ScriptPlayer, 1}, [2]uint32{ScriptX, 20}, [2]uint32{ScriptY, 20}),
		areaNode(ScriptConstant, 2, [2]uint32{ScriptConst, 3}),
		areaNode(ScriptConstant, 3, [2]uint32{ScriptConst, 8}),
	}, Triggers: []alm.ScriptTrigger{{Left: []uint32{1, 1}, Right: []uint32{2, 3}, Cmp: []uint32{4, 5}}}}
	program, _, err := FirstGameScript.CompileFrom(sc, ScriptRefs{})
	if err != nil {
		t.Fatal(err)
	}
	areas, notes := ScriptAreas(areaMap(), sc, scriptprofile.OpsFirst)
	live := ScriptConditionAreas(areaMap(), sc, scriptprofile.OpsFirst)
	if len(areas) != 2 || len(notes) != 3 || !slices.Equal(areas, live) {
		t.Fatalf("editor %+v, live %+v, notes %+v", areas, live, notes)
	}
	for i, radius := range []int{2, 8} {
		a := areas[i]
		c, ok := ConditionOf(a, sc, program.Triggers(), program.Checks())
		if a.Radius != radius || a.RadiusNode != i+1 || !ok || !c.Checked || c.Pair.Cmp != int32(4+i) || c.Pair.Right != int32(i+1) {
			t.Errorf("bound %d: area %+v, condition %+v", i, a, c)
		}
	}
}

func TestScriptAreaAroundAUnitIsTheUnitTheScriptBinds(t *testing.T) {
	check6 := func(unit uint32) alm.Script {
		return alm.Script{Conditions: []alm.ScriptNode{
			areaNode(6, 1, [2]uint32{ScriptUnit, unit}, [2]uint32{ScriptUnit, 8}),
			areaNode(ScriptConstant, 2, [2]uint32{ScriptInt, 3}),
		}, Triggers: []alm.ScriptTrigger{pair(1, 2, 5)}}
	}
	a, _ := onlyArea(t, check6(7))
	if a.Shape != AreaSquare || a.Centre != image.Pt(10, 12) || a.Radius != 3 {
		t.Fatalf("around unit 7: %+v", a)
	}
	// Two placements carry number 8: the script binds the later one.
	if a, _ := onlyArea(t, check6(8)); a.Centre != image.Pt(2, 2) {
		t.Fatalf("around unit 8: %+v", a)
	}
	for _, u := range []uint32{10001, 99} {
		areas, notes := ScriptAreas(areaMap(), check6(u), scriptprofile.OpsFirst)
		if len(areas) != 0 || notes[0].Reason != UnitNotPlaced {
			t.Fatalf("unit %d: %+v %+v", u, areas, notes)
		}
	}
}

func TestScriptAreaNotesWhatIsNotDrawn(t *testing.T) {
	sc := alm.Script{
		Conditions: []alm.ScriptNode{areaNode(5, 1, [2]uint32{ScriptUnit, 7}), areaNode(ScriptConstant, 2, [2]uint32{ScriptInt, 1})},
		Actions:    []alm.ScriptNode{areaNode(4, 1), areaNode(27, 2, [2]uint32{ScriptUnit, 7}, [2]uint32{ScriptX, 50}, [2]uint32{ScriptY, 3})},
		Triggers:   []alm.ScriptTrigger{{Left: []uint32{1, 0, 0}, Right: []uint32{2, 0, 0}, Acts: []uint32{1, 2, 9, 0}}},
	}
	areas, notes := ScriptAreas(areaMap(), sc, scriptprofile.OpsFirst)
	reasons := map[string]int{}
	for _, n := range notes {
		reasons[n.Reason]++
	}
	if len(areas) != 0 || len(notes) != 5 || reasons[NoPlace] != 3 || reasons[OutsideMap] != 1 || reasons[Unresolved] != 1 {
		t.Fatalf("areas %+v notes %+v", areas, notes)
	}
}

// Every signature a claim states names one type code per slot, a cell as an
// X slot then a Y slot, and every named operation the authoring list offers
// has one.
func TestScriptSignaturesAreWellFormed(t *testing.T) {
	for _, condition := range []bool{true, false} {
		for _, op := range ScriptOperations(condition) {
			sig, ok := ScriptSignature(condition, op.Opcode, 4)
			if ScriptOperationNamed(condition, op.Opcode) && !ok {
				t.Errorf("condition %v opcode %d: named %v, signature %v", condition, op.Opcode, ScriptOperationNamed(condition, op.Opcode), ok)
			}
			for s, slot := range sig {
				if slot.Type > ScriptStructure || (slot.Type == ScriptX) != (s+1 < len(sig) && sig[s+1].Type == ScriptY && sig[s+1].Role == "") {
					t.Errorf("condition %v opcode %d slot %d: %+v", condition, op.Opcode, s, sig)
				}
				if slot.Type != ScriptNone && slot.Type != ScriptY && slot.Role == "" {
					t.Errorf("condition %v opcode %d slot %d has no role", condition, op.Opcode, s)
				}
			}
		}
	}
	for _, c := range ScriptGroupCommands {
		sig, ok := ScriptSignature(false, ScriptGroupCommand, c)
		groupSlot := 9
		if c == 15 {
			groupSlot = 1 // Follow stores the group after the command, as the shipped nodes do
		}
		if !ok || sig[0].Type != ScriptConst || sig[groupSlot].Type != ScriptGroup || c == 15 && sig[9].Type != ScriptNone {
			t.Errorf("group command %d: %+v", c, sig)
		}
	}
	if _, ok := ScriptSignature(false, ScriptGroupCommand, 6); ok {
		t.Error("group command 6 has no case and no signature")
	}
}

// Each area names the parameter slots its shape comes from: a box's four
// coordinates, a cell's two, a check 3 radius in its own slot, a check 15
// radius in the constant with the bias its comparison gives, and none for a
// square around a unit.
func TestScriptAreaNamesTheSlotsItComesFrom(t *testing.T) {
	sc := alm.Script{Conditions: []alm.ScriptNode{
		areaNode(2, 1, [2]uint32{ScriptUnit, 7}, [2]uint32{ScriptX, 3}, [2]uint32{ScriptY, 4}, [2]uint32{ScriptX, 8}, [2]uint32{ScriptY, 6}),
		areaNode(ScriptConstant, 2, [2]uint32{ScriptInt, 1}),
		areaNode(3, 3, [2]uint32{ScriptUnit, 7}, [2]uint32{ScriptX, 20}, [2]uint32{ScriptY, 10}, [2]uint32{ScriptInt, 4}),
		areaNode(15, 4, [2]uint32{ScriptPlayer, 1}, [2]uint32{ScriptX, 12}, [2]uint32{ScriptY, 13}),
		areaNode(ScriptConstant, 5, [2]uint32{ScriptConst, 6}),
		areaNode(6, 6, [2]uint32{ScriptUnit, 7}, [2]uint32{ScriptUnit, 8}),
	}, Actions: []alm.ScriptNode{areaNode(27, 1, [2]uint32{ScriptUnit, 7}, [2]uint32{ScriptX, 30}, [2]uint32{ScriptY, 3})},
		Triggers: []alm.ScriptTrigger{
			{Left: []uint32{1, 3, 4}, Right: []uint32{2, 2, 5}, Cmp: []uint32{0, 0, 3}, Acts: []uint32{1, 0, 0, 0}},
			{Left: []uint32{5, 0, 0}, Right: []uint32{4, 0, 0}, Cmp: []uint32{2, 0, 0}},
			pair(6, 5, 5),
		}}
	areas, _ := ScriptAreas(areaMap(), sc, scriptprofile.OpsFirst)
	type want struct {
		slots                  [4]int
		radiusNode, slot, bias int
	}
	got := map[string]want{}
	for _, a := range areas {
		got[areaKey(a)] = want{a.Slots, a.RadiusNode, a.RadiusSlot, a.RadiusBias}
	}
	for key, w := range map[string]want{
		"T0 C0": {[4]int{1, 2, 3, 4}, -1, -1, 0},
		"T0 C2": {[4]int{1, 2, -1, -1}, 2, 3, 0},
		"T0 C3": {[4]int{1, 2, -1, -1}, 4, 0, 1},
		"T0 A0": {[4]int{1, 2, -1, -1}, -1, -1, 0},
		"T1 C3": {[4]int{1, 2, -1, -1}, 4, 0, 1},
		"T2 C5": {[4]int{-1, -1, -1, -1}, -1, -1, 0},
	} {
		if g, ok := got[key]; !ok || g != w {
			t.Errorf("%s: got %+v (%v), want %+v; all %+v", key, g, ok, w, areas)
		}
	}
}

func areaKey(a ScriptArea) string {
	k := "A"
	if a.Condition {
		k = "C"
	}
	return "T" + string(rune('0'+a.Trigger)) + " " + k + string(rune('0'+a.Node))
}

// Each comparison code, with the check on either side of the pair, reads the
// square the game reads: the check holds while d < c or d >= c with the check
// on the left, so those two stop one short of the constant (TRIG-CMP-006).
func TestScriptAreaRadiusBiasOfEachComparison(t *testing.T) {
	const c = 6
	// bias[code] with the check on the left; the constant on the left mirrors
	// the code.
	left := [6]int{0, 0, 0, 1, 1, 0}
	mirror := [6]int{0, 1, 3, 2, 5, 4}
	for code := range left {
		for _, constLeft := range []bool{false, true} {
			want, l, r := left[code], uint32(1), uint32(2)
			if constLeft {
				want, l, r = left[mirror[code]], 2, 1
			}
			sc := alm.Script{Conditions: []alm.ScriptNode{
				areaNode(15, 1, [2]uint32{ScriptPlayer, 1}, [2]uint32{ScriptX, 20}, [2]uint32{ScriptY, 10}),
				areaNode(ScriptConstant, 2, [2]uint32{ScriptConst, c}),
			}, Triggers: []alm.ScriptTrigger{pair(l, r, uint32(code))}}
			a, _ := onlyArea(t, sc)
			if a.RadiusBias != want || a.Radius != c-want || a.RadiusSlot != 0 {
				t.Errorf("code %d constant on the left %v: radius %d bias %d slot %d, want bias %d", code, constLeft, a.Radius, a.RadiusBias, a.RadiusSlot, want)
			}
		}
	}
}

// The second game's check 2 is a box of four inclusive corner scalars, and its
// distance checks measure the first game's distance (R2-ENGINE-4150): both
// games draw the same box and the same square.
func TestScriptAreasOfBothGamesAreTheSame(t *testing.T) {
	sc := alm.Script{Conditions: []alm.ScriptNode{
		areaNode(2, 1, [2]uint32{ScriptUnit, 7}, [2]uint32{ScriptX, 3}, [2]uint32{ScriptY, 4}, [2]uint32{ScriptX, 8}, [2]uint32{ScriptY, 6}),
		areaNode(ScriptConstant, 2, [2]uint32{ScriptInt, 1}),
	}, Triggers: []alm.ScriptTrigger{pair(1, 2, 0)}}
	for ops, name := range map[scriptprofile.Ops]string{scriptprofile.OpsFirst: "first", scriptprofile.OpsSecond: "second"} {
		boxes, _ := ScriptAreas(areaMap(), sc, ops)
		if len(boxes) != 1 || boxes[0].Shape != AreaBox || boxes[0].Rect != image.Rect(3, 4, 9, 7) {
			t.Fatalf("%s game check 2: %+v", name, boxes)
		}
	}
	metric := alm.Script{Conditions: []alm.ScriptNode{
		areaNode(7, 1, [2]uint32{ScriptUnit, 7}, [2]uint32{ScriptX, 3}, [2]uint32{ScriptY, 4}),
		areaNode(ScriptConstant, 2, [2]uint32{ScriptInt, 1}),
	}, Triggers: []alm.ScriptTrigger{pair(1, 2, 0)}}
	first, _ := ScriptAreas(areaMap(), metric, scriptprofile.OpsFirst)
	second, _ := ScriptAreas(areaMap(), metric, scriptprofile.OpsSecond)
	if len(first) != 1 || first[0].Shape != AreaSquare || !slices.Equal(first, second) {
		t.Fatalf("check 7: first game %+v, second %+v", first, second)
	}
}
