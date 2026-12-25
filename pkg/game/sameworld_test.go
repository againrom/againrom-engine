package game

import (
	"encoding/binary"
	"hash/fnv"
	"math"
	"runtime"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/intmath"
	"againrom/pkg/mapload"
	"againrom/pkg/rules"
	"againrom/pkg/shopstock"
	"againrom/pkg/sim"
)

// platformScales is a shape or material table of synthetic factors.
type platformScales [][]float64

func (s platformScales) Len() int                     { return len(s) }
func (s platformScales) EntryName(int) string         { return "" }
func (s platformScales) EntryDoubles(i int) []float64 { return s[i] }

func platformScaleTable(step float64) platformScales {
	table := make(platformScales, 12)
	for i := range table {
		for slot := range 9 {
			table[i] = append(table[i], float64(i*3+slot+1)*step)
		}
	}
	return table
}

var platformShapes, platformMaterials = platformScaleTable(0.05), platformScaleTable(0.07)

// platformHuman is the derive of a Human whose four statistics are stat.
func platformHuman(t *testing.T, stat, xp int32, fighter bool) data.HumanOutput {
	t.Helper()
	out, err := data.DeriveHuman(data.HumanInput{Stat: [4]int32{stat, stat, stat, stat}, Experience: xp, Fighter: fighter, ManaPool: true, TrainingCap: 100})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// platformNumbers is the digest of every number the rules compute in floating
// point, over the values play reaches.
func platformNumbers(t *testing.T) uint64 {
	t.Helper()
	h := fnv.New64a()
	put := func(vs ...int64) {
		for _, v := range vs {
			_ = binary.Write(h, binary.LittleEndian, v)
		}
	}
	bits := func(name string, got float64, library func() float64) {
		put(int64(math.Float64bits(got)))
		// On amd64 the port answers what package math answered before it.
		if runtime.GOARCH == "amd64" && math.Float64bits(got) != math.Float64bits(library()) {
			t.Errorf("%s = %x, package math gives %x", name, got, library())
		}
	}
	for n := range 60000 {
		x := float64(n+1) / 5000
		bits("Log", intmath.Log(x), func() float64 { return math.Log(x) })
		bits("Log2", intmath.Log2(x), func() float64 { return math.Log2(x) })
		for _, base := range []float64{1.5, 1.2, 2} {
			bits("Pow", intmath.Pow(base, x), func() float64 { return math.Pow(base, x) })
		}
		bits("Pow", intmath.Pow(float64(n), 0.4), func() float64 { return math.Pow(float64(n), 0.4) })
	}
	for n := range 200 {
		for _, base := range []float64{1.1, 1.15} {
			bits("Pow", intmath.Pow(base, float64(n-1)), func() float64 { return math.Pow(base, float64(n-1)) })
		}
	}
	for stat := range int32(120) {
		put(int64(data.PointCost(stat)))
		for _, xp := range []int32{0, 499, 500, 1050, 1593, 1655, 5727, 100000, 7000000} {
			for _, fighter := range []bool{true, false} {
				o := platformHuman(t, stat, xp, fighter)
				put(int64(o.HealthMax), int64(o.ManaMax), int64(o.Sight), int64(o.ToHit), int64(o.DamageBase), int64(o.DamageSpread))
			}
		}
	}
	for level := range int32(170) {
		price, err := rules.SchoolPrice(level)
		xp, err2 := rules.SchoolTrainedXP(level)
		if err != nil || err2 != nil {
			t.Fatal(err, err2)
		}
		put(int64(price), int64(xp))
	}
	for n := int64(-200); n < 3000; n++ {
		put(shopstock.PointsMarkup(n, shopstock.FirstItemPrice.Cap), shopstock.SpellPrice(int32(n), int32(n%100)))
	}
	for shape := range platformShapes.Len() {
		for material := range platformMaterials.Len() {
			for v := int32(1); v < 400; v++ {
				base, spread := data.WeaponDamageScaled(platformShapes, platformMaterials, shape, material, v, 2*v+1)
				put(int64(base), int64(spread), int64(data.ItemPrice(v, platformShapes, platformMaterials, shape, material)),
					int64(data.ItemValue(v, platformShapes, platformMaterials, shape, material)))
			}
		}
	}
	return h.Sum64()
}

// platformFront opens a mission whose World holds two bands of derived Humans,
// a mage with a heal and an area of fire, and two sacks between them.
func platformFront(t *testing.T) *FrontEnd {
	t.Helper()
	f := castOrderFront(t)
	var actors []sim.Entity
	for i := range int32(8) {
		o := platformHuman(t, 24+3*i, 700*i, i%4 != 3)
		base, spread := data.WeaponDamageScaled(platformShapes, platformMaterials, int(i), 7-int(i), 6, 14)
		e := sim.Entity{ID: sim.EntityID(i + 1), X: 8 + 2*(i%4), Y: 8 + 6*(i/4), HP: o.HealthMax, MaxHP: o.HealthMax, Owner: uint32(1 + i/4),
			TokenSize: 1, TypeID: 1, Speed: o.Speed, ScanRange: uint8(o.Sight >> 8), Reaction: o.Stat[1], Mind: o.Stat[2], Spirit: o.Stat[3],
			ToHit: o.ToHit, Defence: o.Defence, DamageBase: o.DamageBase + base, DamageSpread: o.DamageSpread + spread, AttackCharge: 6, AttackRelax: 4,
			HealthRegenPeriod: 100, ManaRegenPeriod: 100, Capacity: o.Capacity, DyingTime: 40}
		if i%4 == 3 {
			e.Mana, e.MaxMana, e.KnownSpells = o.ManaMax, o.ManaMax, 1<<6|1<<3
		}
		actors = append(actors, e)
	}
	sacks := []sim.Sack{{X: 7, Y: 11, Gold: 120}, {X: 13, Y: 11, Gold: 45, Items: []uint16{0x0e01}}}
	w, err := sim.NewSummoningWorld(7, f.live.world.Bounds(), sim.ModeCanonical, sim.Terrain{}, actors, nil, sim.Relations{}, sacks, nil,
		mapload.SpellRules(f.Table), sim.GhostTemplate{})
	if err != nil {
		t.Fatal(err)
	}
	startFixtureWorld(t, f, insertFixtureRuntimeIDs(w))
	return f
}

// platformOrders are the orders of one tick: the bands walk to the sacks, take
// them, drop the thing again, and strike and cast at each other.
func platformOrders(tick int, w *sim.World) []sim.Command {
	var out []sim.Command
	if tick < 400 {
		if tick%50 == 0 {
			out = append(out, sim.PickUp(1, sim.CellPoint{X: 7, Y: 11}), sim.PickUp(5, sim.CellPoint{X: 13, Y: 11}),
				sim.MoveTo(2, sim.CellPoint{X: 16, Y: int32(8 + tick/50)}), sim.MoveTo(6, sim.CellPoint{X: 6, Y: int32(8 + tick/50)}))
		}
		return out
	}
	if tick == 400 {
		out = append(out, sim.DropCarried(5, 0, sim.CellPoint{X: 13, Y: 12}))
	}
	if tick%60 != 0 {
		return out
	}
	alive := func(id sim.EntityID) (sim.Entity, bool) {
		e, ok := w.Entity(id)
		return e, ok && e.HP > 0
	}
	for id := sim.EntityID(1); id <= 8; id++ {
		if _, ok := alive(id); !ok {
			continue
		}
		for n := range sim.EntityID(4) {
			foe := (id+n+sim.EntityID(tick/60))%4 + 1
			if id <= 4 {
				foe += 4
			}
			at, ok := alive(foe)
			if !ok {
				continue
			}
			switch {
			case id%4 != 0:
				out = append(out, sim.Attack(id, foe))
			case tick%120 == 0:
				out = append(out, sim.CastAt(id, 3, sim.CellPoint{X: at.X, Y: at.Y}))
			default:
				out = append(out, sim.Cast(id, id-1, 6))
			}
			break
		}
	}
	return out
}

// Every platform computes one World: the numbers of the rules, and a World with
// movement, loot, blows, spells and deaths, before a SAVE, after its LOAD and
// to the end, have the hashes a Windows machine pinned. The release workflow of
// each platform runs it.
func TestTheWorldIsTheSameOnEveryPlatform(t *testing.T) {
	const wantNumbers, wantSaved, wantEnd = 0xaaa576c52b3afa9c, 0xa2e9eb5bc7247b76, 0x9b47163a75679f99
	if got := platformNumbers(t); got != wantNumbers {
		t.Errorf("the numbers of the rules hash to %#x, want %#x", got, uint64(wantNumbers))
	}
	f := platformFront(t)
	const saveTick, endTick = 1200, 4000
	hurt, burnt, took := false, false, false
	run := func(w *sim.World, from, to int) {
		for tick := from; tick < to; tick++ {
			sim.Step(w, platformOrders(tick, w))
			burnt = burnt || len(w.CellEffects()) > 0
			for _, e := range w.Entities() {
				hurt = hurt || e.HP < e.MaxHP
			}
			items, _ := w.CarriedItems(5)
			took = took || len(items) > 0
		}
	}
	run(f.live.world, 0, saveTick)
	if got := f.live.world.Hash(); got != wantSaved {
		t.Errorf("the World at the SAVE hashes to %#x, want %#x", got, uint64(wantSaved))
	}
	cold := raiseSAVCold(t, f, "platform")
	run(cold.live.world, saveTick, endTick)
	fallen := 8
	for id := sim.EntityID(1); id <= 8; id++ {
		if e, ok := cold.live.world.Entity(id); ok && e.HP > 0 {
			fallen--
		}
	}
	if !hurt || !burnt || !took || fallen == 0 {
		t.Errorf("the World shows too little: hurt %v, burnt %v, took %v, fallen %d", hurt, burnt, took, fallen)
	}
	if got := cold.live.world.Hash(); got != wantEnd {
		t.Errorf("the World at the end hashes to %#x, want %#x", got, uint64(wantEnd))
	}
}
