package ui

import (
	"againrom/pkg/render/terrain"
	"bytes"
	"fmt"
	"image"
	"testing"
	"time"
)

func TestDamageNumeralMergeKeyAndLossControls(t *testing.T) {
	for _, tc := range []struct {
		name    string
		ticks   [2]uint64
		victims [2]uint32
		want    []int
	}{
		{"same victim and tick", [2]uint64{17, 17}, [2]uint32{1, 1}, []int{20}},
		{"next raw tick", [2]uint64{17, 18}, [2]uint32{1, 1}, []int{7, 13}},
		{"another victim", [2]uint64{17, 17}, [2]uint32{1, 2}, []int{7, 13}},
		{"same full tick", [2]uint64{16, 17}, [2]uint32{1, 1}, []int{7, 13}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := litViewer(t)
			u := numeralUnit(1, 1, 100)
			other := numeralUnit(2, 1, 100)
			push(v, at0, u, other)
			for i, amount := range []int{7, 13} {
				e := u
				if tc.victims[i] == 2 {
					e = other
				}
				v.AppendDamageMessages([]DamageMessage{{Tick: tc.ticks[i], Entity: e, AfterHP: e.HP - amount}})
				if e.ID == 1 {
					u.HP -= amount
				} else {
					other.HP -= amount
				}
			}
			push(v, at0, u, other)
			if len(v.numerals) != len(tc.want) {
				t.Fatalf("figures=%d want%d: %+v", len(v.numerals), len(tc.want), v.DamageNumeralStates())
			}
			for i, want := range tc.want {
				if v.numerals[i].damage != want {
					t.Fatalf("figure%d=%d want%d", i, v.numerals[i].damage, want)
				}
			}
			// A snapshot decrease has no causal message and must not add a figure.
			u.HP -= 5
			push(v, at0, u, other)
			for i, want := range tc.want {
				if v.numerals[i].damage != want {
					t.Fatal("snapshot fabricated damage")
				}
			}
		})
	}
}

func TestDamageNumeralMergeKeepsBirthFlightAndColour(t *testing.T) {
	v := litViewer(t)
	v.SetPeriod(100000)
	v.SetLocalOwner(1)
	u := numeralUnit(1, 1, 100)
	push(v, at0, u)
	v.AppendDamageMessages([]DamageMessage{{Tick: 4, Entity: u, AfterHP: 93}})
	u.HP = 93
	push(v, at0, u)
	first := v.numerals[0]
	glyph := bytes.Clone(first.pic.Pix)
	u.Owner = 2
	v.SetLocalOwner(2)
	v.AppendDamageMessages([]DamageMessage{{Tick: 4, Entity: u, AfterHP: 80}})
	u.HP = 80
	push(v, at0.Add(300*time.Millisecond), u)
	n := v.numerals[0]
	if len(v.numerals) != 1 || n.damage != 20 || n.born != first.born || n.colour != first.colour || n.drift != first.drift || n.off != first.off.Add(image.Pt(3, -6)) {
		t.Fatalf("merge refreshed record: %+v", v.DamageNumeralStates())
	}
	if bytes.Equal(n.pic.Pix, glyph) {
		t.Fatal("merge did not reformat installed amount")
	}
	push(v, at0.Add(time.Second+time.Nanosecond), u)
	if len(v.numerals) != 0 {
		t.Fatal("merge refreshed expiry")
	}
	v = litViewer(t)
	v.SetPeriod(100000)
	v.SetLocalOwner(u.Owner)
	push(v, at0, u)
	v.AppendDamageMessages([]DamageMessage{
		{Tick: 7, Entity: u, Text: RisingText{Words: "+27 XP", RGB: 0x60ff90, AutoSide: true, Rise: 3}},
		{Tick: 7, Entity: u, Text: RisingText{Words: "+18 XP", RGB: 0xffffff, AutoSide: true, Rise: 3}},
		{Tick: 7, Entity: u, AfterHP: 70},
		{Tick: 7, Entity: numeralUnit(1, 2, 70), AfterHP: 65},
	})
	u.HP = 65
	push(v, at0, u)
	if len(v.numerals) != 3 || v.numerals[2].damage != 15 {
		t.Fatal(v.DamageNumeralStates())
	}
	label := v.numerals[0]
	if label.damage != 0 || label.colour.R != 0x60 || label.colour.G != 255 || label.colour.B != 0x90 || label.pic == nil {
		t.Fatal("missing coloured text")
	}
	damage := v.numerals[2]
	hit := damage.pic.Bounds().Add(damage.off)
	if hit.Min.X != 16 {
		t.Fatal("damage moved", hit)
	}
	for _, line := range v.numerals[:2] {
		box := line.pic.Bounds().Add(line.off)
		if box.Max.X != 0 || box.Overlaps(hit) {
			t.Fatalf("label %v, damage %v", box, hit)
		}
	}
	if v.numerals[1].off.Y != label.off.Y-label.pic.Bounds().Dy() {
		t.Fatal("text lines overlap", v.DamageNumeralStates())
	}
	push(v, at0.Add(300*time.Millisecond), u)
	if v.numerals[0].off != label.off.Add(image.Pt(-3, -9)) {
		t.Fatal("text flight", v.DamageNumeralStates())
	}
	other := litViewer(t)
	other.SetLocalOwner(u.Owner + 1)
	other.SetPeriod(100000)
	push(other, at0, u)
	other.AppendDamageMessages([]DamageMessage{
		{Tick: 7, Entity: u, AfterHP: u.HP - 10},
		{Tick: 7, Entity: u, Text: RisingText{Words: "+27 XP", AutoSide: true, Rise: 3}},
	})
	u.HP -= 10
	push(other, at0, u)
	if len(other.numerals) != 2 {
		t.Fatal(other.DamageNumeralStates())
	}
	d, l := other.numerals[0], other.numerals[1]
	if d.drift != -1 || l.drift != 1 || d.pic.Bounds().Add(d.off).Overlaps(l.pic.Bounds().Add(l.off)) {
		t.Fatal("enemy label", other.DamageNumeralStates())
	}
	for _, tc := range []struct {
		drift int
		font  bool
		want  int
	}{{0, true, 0}, {1, true, 16}, {-1, false, -16}, {0, false, 0}, {1, false, 16}} {
		v := numeralViewer(t)
		if tc.font {
			v.SetFont(numeralFont())
		}
		v.AppendDamageMessages([]DamageMessage{{Tick: 7, Entity: u, Text: RisingText{Words: "+27 XP", Drift: tc.drift, Rise: 3}}})
		push(v, at0, u)
		if len(v.numerals) != 1 {
			t.Fatal("missing label", tc)
		}
		line := v.numerals[0]
		want := tc.want
		if tc.font && tc.drift == 0 {
			want = -line.pic.Bounds().Dx() / 2
		}
		if line.off.X != want {
			t.Fatalf("drift %d, font %t: label starts at %d, want %d", tc.drift, tc.font, line.off.X, want)
		}
	}
}

func TestDamageNumeralLifeAtEveryShippedSpeed(t *testing.T) {
	for i, ms := range []int{125, 100, 83, 71, 62, 50, 41, 35, 31} {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			v := numeralViewer(t)
			if got := terrain.SpeedIndexPeriod(i); got != ms*1000 {
				t.Fatalf("speed%d period%d want%d", i, got, ms*1000)
			}
			v.SetPeriod(terrain.SpeedIndexPeriod(i))
			v.SetLocalOwner(1)
			u := numeralUnit(1, 1, 100)
			push(v, at0, u)
			v.AppendDamageMessages([]DamageMessage{{Tick: 1, Entity: u, AfterHP: 93}})
			u.HP = 93
			push(v, at0, u)
			for tick := 1; tick <= 1000/ms; tick++ {
				push(v, at0.Add(time.Duration(tick*ms)*time.Millisecond), u)
			}
			n := v.numerals[0]
			want := image.Pt(16+1000/ms, -48-2*(1000/ms))
			if n.off != want {
				t.Fatalf("speed%d %dms drift=%v want%v", i, ms, n.off, want)
			}
			push(v, at0.Add(time.Second), u)
			if len(v.numerals) != 1 {
				t.Fatal("inclusive 1000ms boundary lost")
			}
			push(v, at0.Add(time.Second+time.Nanosecond), u)
			if len(v.numerals) != 0 {
				t.Fatal("life became a speed-dependent tick budget")
			}
			t.Logf("speed%d dt%dms nominal ticks%d..%d offset%v", i, ms, 1000/ms, 1000/ms+1, want)
		})
	}
}

func TestDamageNumeralCatchUpOffsetsFollowRawTicks(t *testing.T) {
	v := litViewer(t)
	u := numeralUnit(1, 1, 100)
	v.SetLocalOwner(1)
	push(v, at0, u)
	v.AppendDamageMessages([]DamageMessage{{Tick: 17, Entity: u, AfterHP: 93}, {Tick: 18, Entity: numeralUnit(1, 1, 93), AfterHP: 80}})
	v.SetLightClock(19)
	u.HP = 80
	push(v, at0, u)
	if len(v.numerals) != 2 || v.numerals[0].off != image.Pt(18, -52) || v.numerals[1].off != image.Pt(17, -50) {
		t.Fatal("catch-up figures lost their tick offsets", v.DamageNumeralStates())
	}
}

func TestDamageNumeralKeepsWholeApplicationAmount(t *testing.T) {
	v := numeralViewer(t)
	u := numeralUnit(1, 1, 100000)
	push(v, at0, u)
	v.AppendDamageMessages([]DamageMessage{{Tick: 1, Entity: u, AfterHP: 30000}})
	u.HP = 30000
	push(v, at0, u)
	if len(v.numerals) != 1 || v.numerals[0].damage != 70000 {
		t.Fatal("damage amount narrowed", v.DamageNumeralStates())
	}
}
