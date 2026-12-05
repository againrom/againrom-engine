package itemrec

import (
	"reflect"
	"testing"
)

// Pairs and Effects are each other's inverse for every effect form: a plain
// effect, a cast with its power byte and a tag 0x2c..0x30 with its second
// byte; a price effect gives no pair.
func TestPairsRoundTripThroughEffects(t *testing.T) {
	in := []Effect{{Tag: 0x20, Value: 5}, {Tag: TagCast, Value: 7, Extra: 9}, {Tag: 0x2e, Value: 3, Extra: 4}}
	pairs, cast := Pairs(append([]Effect{{Tag: TagPrice, Value: 1}}, in...))
	if !cast || len(pairs) != 5 || pairs[2] != [2]byte{TagCastPower, 9} {
		t.Fatalf("pairs %v, cast %v", pairs, cast)
	}
	out, err := Effects(pairs)
	if err != nil || !reflect.DeepEqual(out, in) {
		t.Fatalf("effects %v, %v; want %v", out, err, in)
	}
	if _, err := Effects([][2]byte{{TagCast, 1}}); err != ErrPair {
		t.Fatalf("a cast with no second pair: %v", err)
	}
}

// Fit keeps whole effects only.
func TestFitKeepsWholeEffects(t *testing.T) {
	in := []Effect{{Tag: 0x20}, {Tag: TagCast}, {Tag: 0x21}}
	for max, want := range map[int]int{0: 0, 1: 1, 2: 1, 3: 2, 4: 3} {
		if got := Fit(in, max); len(got) != want {
			t.Fatalf("max %d keeps %d effects, want %d", max, len(got), want)
		}
	}
}
