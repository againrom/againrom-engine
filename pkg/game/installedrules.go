package game

import (
	"cmp"
	"crypto/sha256"
	"encoding/binary"
	"maps"
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/formats/databin"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// Rule strings can contain arbitrary install bytes. Frame them before any
// text conversion, like the variable-length numeric rows.
type ruleBytes []byte

func (b *ruleBytes) cells(values ...int32) {
	*b = binary.LittleEndian.AppendUint32(*b, uint32(len(values)))
	for _, v := range values {
		*b = binary.LittleEndian.AppendUint32(*b, uint32(v))
	}
}

func (b *ruleBytes) word(s string) {
	*b = binary.LittleEndian.AppendUint32(*b, uint32(len(s)))
	*b = append(*b, s...)
}

func (b ruleBytes) sum() uint64 {
	sum := sha256.Sum256(b)
	return binary.LittleEndian.Uint64(sum[:])
}

func installedRules(d *Definitions, f *databin.File, pictures []flightPictureRow, units []flightClassRow, classes *data.UnitClasses) mapload.RuleDigest {
	t := d.Table
	var terrain, guard, items, shots, actors, bodies ruleBytes
	path, scan := sim.ShippedPathFinding(), sim.ShippedScanning()
	if t.Build.Path != nil {
		path = *t.Build.Path
	}
	if t.Build.Scan != nil {
		scan = *t.Build.Scan
	}
	// A present Terrain table also enables the constructor and overlay planes.
	costs := t.TerrainCostTable()
	terrain = append(terrain, costs[:]...)
	terrain.cells(boolInt32(t.TerrainCosts != nil), scan.ScanShift, path.StaticScanAhead, path.DynamicScanAhead,
		path.StaticRefreshRate, path.DynamicRefreshRate, path.SpeedMultiplier, path.DynamicByStaticLookup, path.StaticIsntNeeded)
	guard.cells(t.Build.GuardFloor())
	for _, code := range slices.Sorted(maps.Keys(t.ItemRecords)) {
		r := t.ItemRecords[code]
		items.cells(int32(code), int32(r.Flags), boolInt32(r.HasPrice), int32(r.Price))
		items.word(r.Attributes)
	}
	for _, p := range pictures {
		shots.cells(p.ID, boolInt32(p.Homes), int32(p.Phases))
	}
	slices.SortStableFunc(units, func(a, b flightClassRow) int { return cmp.Compare(a.ID, b.ID) })
	for _, u := range units {
		actors.cells(u.ID, u.Projectile, u.ShootDelay, u.TileSize, u.CenterX, u.CenterY, u.SelectionWidth, u.SelectionHeight)
		actors.cells(u.ShootOffset...)
		if t.FlightInputs == nil {
			if c, ok := classes.ByID(u.ID); ok {
				actors.cells(int32(len(c.Anim().AttackTrack)))
			}
		}
	}
	for i := range d.Bodies.Len() {
		base := d.Bodies.Entry(i)
		for _, shield := range []bool{false, true} {
			for _, mage := range []bool{false, true} {
				class, matched := data.HeroBodyClass(data.HeroBodyName(base, shield, mage, false))
				bodies.cells(class, boolInt32(matched))
			}
		}
	}
	return mapload.RuleDigest{
		DataBin: definitionSum(f), Map: terrain.sum(), Guard: guard.sum(), Items: items.sum(),
		NPC: placementSum(t.NPCCatalog), Bodies: bodies.sum(), Projectiles: shots.sum(), Units: actors.sum(),
	}
}

func placementSum(c *data.NPCCatalog) uint64 {
	var b ruleBytes
	var ids []int32
	for _, e := range c.Entries {
		ids = append(ids, e.ID)
	}
	slices.Sort(ids)
	for _, id := range slices.Compact(ids) {
		row, direct := c.Defs.ServerID(id)
		hero := c.Defs.Hero(id)
		_, _, composed := c.Defs.ComposedArchetype(id, false, false)
		if !direct && !hero && !composed {
			continue
		}
		b.cells(id, row, boolInt32(direct), boolInt32(hero), boolInt32(composed))
		if composed {
			for _, mage := range []bool{false, true} {
				for _, female := range []bool{false, true} {
					m, f, _ := c.Defs.ComposedArchetype(id, mage, female)
					b.cells(boolInt32(m), boolInt32(f))
				}
			}
		}
	}
	return b.sum()
}

// Titles and the Buildings and Magic labels are display text. Other row
// names can select definitions. Keep every cell, including unknown columns.
func definitionSum(f *databin.File) uint64 {
	var b ruleBytes
	for _, c := range f.Collections {
		b.cells(int32(c.ID), int32(c.Len()))
		for _, row := range c.Entries {
			if c.ID != databin.Buildings && c.ID != databin.Magic {
				b.word(row.Name)
			}
			b.cells(int32(len(row.Strings)))
			for _, s := range row.Strings {
				b.word(s)
			}
			b.cells(row.Params...)
			b.word(string(row.Raw))
			b.cells(row.Params2...)
		}
	}
	return b.sum()
}
