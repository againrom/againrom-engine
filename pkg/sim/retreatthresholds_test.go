package sim

import "testing"

func TestRetreatThresholds(t *testing.T) {
	both := RetreatThresholds{Withdraw: 10, Wimpy: 5}
	for _, tc := range []struct {
		thresholds      RetreatThresholds
		hp              int32
		backsOff, flees bool
	}{
		{both, 11, false, false},
		{both, 10, true, false},
		{both, 9, true, false},
		{both, 6, true, false},
		{both, 5, true, true},
		{both, 4, true, true},
		{RetreatThresholds{}, 1, false, false},
	} {
		if got := tc.thresholds.BacksOff(tc.hp); got != tc.backsOff {
			t.Errorf("%+v.BacksOff(%d) = %t, want %t", tc.thresholds, tc.hp, got, tc.backsOff)
		}
		if got := tc.thresholds.Flees(tc.hp); got != tc.flees {
			t.Errorf("%+v.Flees(%d) = %t, want %t", tc.thresholds, tc.hp, got, tc.flees)
		}
	}

	actor := engFighter(1, SelfSlot, 8, 8)
	actor.MaxHP = 79
	actor.SetRetreatThresholds(both)
	for _, tc := range []struct {
		name string
		w    *World
		want RetreatThresholds
	}{
		{"first game", engWorld(t, engRel(t), actor), RetreatThresholds{Withdraw: 23}},
		{"second game", secondWorld(t, 1, engBounds, nil, actor), RetreatThresholds{Wimpy: 23}},
	} {
		tc.w.SetRetreatMode(SelfSlot, RetreatModeHigh)
		if got := tc.w.entities[0].RetreatThresholds(); got != tc.want {
			t.Errorf("%s high thresholds = %+v, want %+v", tc.name, got, tc.want)
		}
	}
}
