package data

import (
	"testing"

	"againrom/pkg/intmath"
	"againrom/pkg/rules"
)

// formulaUnit is what the nine formulas read of a unit.
type formulaUnit struct {
	stat              [4]int32 // body, reaction, mind, spirit
	experience, skill int32
	rider             bool
}

// The nine formulas of a Human's own numbers in the plain form an author
// writes them, against DeriveHuman without terms and without load. Each row
// walks every value 0 to 200 of the statistics it reads.
func TestGameFormulas(t *testing.T) {
	power := func(v int32) float64 { return intmath.Pow(1.1, float64(v)) }
	speed := func(u formulaUnit) int32 {
		v := u.stat[1]
		if v >= 12 {
			v = v/5 + 12
		}
		if u.rider {
			v += 10
		}
		return v
	}
	one := []int32{0}
	riders := []bool{false, true}
	for _, f := range []struct {
		name               string
		reads              []int
		experience, skills []int32
		riders             []bool
		want               func(formulaUnit) int32
		got                func(HumanOutput) int32
	}{
		{"max_mana", []int{3}, []int32{0, 1, 3881, 4999, 5000, 1_000_000, 39_080_000}, one, riders[:1], func(u formulaUnit) int32 {
			growth := intmath.Log(float64(u.experience)/5000+1) / intmath.Log(1.1)
			pool := int32(float64(2*u.stat[3]) + float64(2*growth))
			return int32(float64(pool) * (1 + power(u.stat[3])/100))
		}, func(o HumanOutput) int32 { return o.ManaMax }},
		{"to_hit", []int{0, 1}, one, []int32{0, 1, 4, 5, 50, 100}, riders[:1], func(u formulaUnit) int32 {
			return int32((power(u.stat[0])+power(u.stat[1]))/5) + 3*u.skill
		}, func(o HumanOutput) int32 { return o.ToHit }},
		{"defence", []int{1}, one, one, riders[:1], func(u formulaUnit) int32 { return u.stat[1] / 3 }, func(o HumanOutput) int32 { return o.Defence }},
		{"armor", []int{0, 1}, one, one, riders[:1], func(formulaUnit) int32 { return 0 }, func(o HumanOutput) int32 { return o.Absorption }},
		{"speed", []int{1}, one, one, riders, speed, func(o HumanOutput) int32 { return o.Speed }},
		{"turn_speed", []int{1}, one, one, riders, func(u formulaUnit) int32 { return speed(u) % 256 }, func(o HumanOutput) int32 { return rules.HumanTurnRate(o.Speed) }},
		{"sight", []int{1, 2}, one, one, riders[:1], func(u formulaUnit) int32 { return (u.stat[2]+u.stat[1])*256/25 + 4*256 }, func(o HumanOutput) int32 { return o.Sight }},
		{"capacity", []int{0}, one, one, riders[:1], func(u formulaUnit) int32 { return 10*u.stat[0] + 1 }, func(o HumanOutput) int32 { return o.Capacity }},
		{"protection", []int{3}, one, one, riders[:1], func(u formulaUnit) int32 { return u.stat[3] / 2 }, func(o HumanOutput) int32 { return o.Protection[0] }},
	} {
		t.Run(f.name, func(t *testing.T) {
			check := func(u formulaUnit) {
				out := deriveHuman(t, HumanInput{Stat: u.stat, Skill: [SkillSlots]int32{1: u.skill}, Active: 1,
					Experience: u.experience, ManaPool: true, Rider: u.rider})
				if got, want := f.got(out), f.want(u); got != want {
					t.Fatalf("%+v: %d, want %d", u, got, want)
				}
			}
			for _, rider := range f.riders {
				for _, experience := range f.experience {
					for _, skill := range f.skills {
						u := formulaUnit{stat: [4]int32{30, 25, 20, 35}, experience: experience, skill: skill, rider: rider}
						for a := range int32(201) {
							u.stat[f.reads[0]] = a
							if len(f.reads) == 1 {
								check(u)
								continue
							}
							for b := range int32(201) {
								u.stat[f.reads[1]] = b
								check(u)
							}
						}
					}
				}
			}
		})
	}
	for _, tc := range []struct{ spirit, term, want int32 }{
		{20, 0, 10}, {20, 60, 70}, {20, 90, 80}, {20, -200, 0},
		{80, 0, 40}, {80, 60, 100}, {80, 90, 100}, {80, -200, 0},
	} {
		in := HumanInput{Stat: [4]int32{30, 25, 20, tc.spirit}}
		in.Terms.Protection[2] = tc.term
		if got := deriveHuman(t, in).Protection[2]; got != tc.want {
			t.Errorf("protection of Spirit %d with %d added: %d, want %d", tc.spirit, tc.term, got, tc.want)
		}
	}
}
