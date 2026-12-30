package data

import (
	"fmt"

	"againrom/pkg/formats/reg"
	"againrom/pkg/sim"
)

// MapRegistry is what the engine takes from the installed map.reg: the
// Terrain cost table and the [Path Finding] route values.
type MapRegistry struct {
	Costs [11]byte
	Path  sim.PathFinding
	Scan  sim.Scanning
}

// maxRegKeyName is the longest key name the registry stores; a longer name is
// cut to it, and the original's lookup compares that many characters.
const maxRegKeyName = 15

// NotRegistry is the error of a file that holds no whole registry. The values
// a reader returns beside it are its defaults.
type NotRegistry struct{ error }

// OriginalGuardRange reads [Scanning] MinimalGuardRange of the installed
// ai.reg, 10 when the key is missing (AI-793, R2-ENGINE-3007).
func OriginalGuardRange(raw []byte) (int32, error) {
	r, err := reg.Parse(raw)
	if err != nil {
		return 10, NotRegistry{err}
	}
	if value, found := r.GetInt("Scanning", "MinimalGuardRange"[:maxRegKeyName]); found {
		return value, nil
	}
	return 10, nil
}

// OriginalMapRegistry reads the installed map.reg. ALM-TERR-043 fixes both
// missing-key defaults and byte narrowing for the Terrain costs; a missing or
// non-integer [Path Finding] key holds its shipped value.
func OriginalMapRegistry(raw []byte) (MapRegistry, error) {
	out := MapRegistry{Costs: [11]byte{255, 8, 8, 9, 14, 6, 12, 11, 16, 8, 6}, Path: sim.ShippedPathFinding(), Scan: sim.ShippedScanning()}
	r, err := reg.Parse(raw)
	if err != nil {
		return out, NotRegistry{err}
	}
	for i, key := range [...]string{"CostLand", "CostGrass", "CostFlowers", "CostSand", "CostCracked", "CostStones", "CostSavanna", "CostMountain", "CostWater", "CostRoad"} {
		if value, found := r.GetInt("Terrain", key); found {
			out.Costs[i+1] = byte(value)
			if out.Costs[i+1] == 0 {
				return out, fmt.Errorf("[Terrain] %s %d: the engine takes 1 to 255", key, value)
			}
		}
	}
	for key, into := range map[string]*int32{
		"SpeedMultiplier":       &out.Path.SpeedMultiplier,
		"StaticScanAhead":       &out.Path.StaticScanAhead,
		"DynamicScanAhead":      &out.Path.DynamicScanAhead,
		"StaticRefreshRate":     &out.Path.StaticRefreshRate,
		"DynamicRefreshRate":    &out.Path.DynamicRefreshRate,
		"DynamicByStaticLookup": &out.Path.DynamicByStaticLookup,
		"StaticIsntNeeded":      &out.Path.StaticIsntNeeded,
	} {
		if value, found := r.GetInt("Path Finding", key[:min(len(key), maxRegKeyName)]); found {
			*into = value
		}
	}
	if value, found := r.GetInt("Scanning", "ScanShift"); found {
		out.Scan.ScanShift = value
	}
	if m := out.Path.SpeedMultiplier; m < sim.MinSpeedMultiplier || m > sim.MaxSpeedMultiplier {
		return out, fmt.Errorf("[Path Finding] SpeedMultiplier %d: the engine takes %d to %d", m, sim.MinSpeedMultiplier, sim.MaxSpeedMultiplier)
	}
	if s := out.Scan.ScanShift; s < sim.MinScanShift || s > sim.MaxScanShift {
		return out, fmt.Errorf("[Scanning] ScanShift %d: the engine takes %d to %d", s, sim.MinScanShift, sim.MaxScanShift)
	}
	return out, nil
}
