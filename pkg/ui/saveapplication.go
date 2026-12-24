package ui

import (
	"fmt"
	"math"
	"slices"

	"againrom/pkg/render/camera"
	"againrom/pkg/render/terrain"
)

// SelectionGroups is the count of numbered groups the digit row assigns.
const SelectionGroups = 10

// SaveApplicationState is the current mission application state, detached from
// the viewer. ViewX/Y are the scroll origin in cells, before the terrain
// projection's canvas translation. Native saves keep fractional origins and
// zoom; the original SAV writer must separately admit their integer-cell form.
type SaveApplicationState struct {
	Selection []uint32
	// Structures are the selected structure IDs: the one a click selected
	// while no actor is (selectedStructure), or those a LOAD selected.
	Structures []uint32
	// Groups are the present members of each numbered group.
	Groups                       [SelectionGroups][]uint32
	ViewX, ViewY, Zoom           float64
	InventoryOpen, SpellBookOpen bool
	// MinimapOpen remains a historical wire field; false no longer hides the map.
	DollOpen, WornOpen, MinimapOpen bool
	ShowHealth, FlyingHP, TimeFlow  bool
	PressedSpell                    uint32
	PeriodUS                        int
	Unpaced                         bool
	PlayerPaused                    bool
}

func (v *Viewer) projectionMinY() float64 {
	if v.proj != nil {
		return float64(v.proj.MinV)
	}
	return 0
}

// SaveApplication reads the same selection and switches used by the frame and
// command producers. Returned slices never alias the viewer's selection.
func (v *Viewer) SaveApplication() SaveApplicationState {
	s := SaveApplicationState{
		Selection: v.SelectedUnits(), InventoryOpen: v.hudShown(hudPanelPack),
		SpellBookOpen: v.hudShown(hudPanelBook), DollOpen: v.hudShown(hudPanelDoll),
		WornOpen: v.hudShown(hudPanelWorn), MinimapOpen: true,
		ShowHealth: v.HealthBarsShown(), FlyingHP: v.numeralsOn(), TimeFlow: v.TimeFlow(),
		PressedSpell: v.selectedSpell, PeriodUS: v.anim.Period(), Unpaced: v.unpaced, PlayerPaused: v.playerPaused,
	}
	s.Structures = slices.Clone(v.loadedStructures)
	if ref, ok := v.selectedStructure(); ok && !slices.Contains(s.Structures, ref.ID) {
		s.Structures = append(s.Structures, ref.ID)
		slices.Sort(s.Structures)
	}
	s.Groups = v.Groups()
	if v.cam != nil {
		s.ViewX = v.cam.X / camera.CellSize
		s.ViewY = (v.cam.Y + v.projectionMinY()) / camera.CellSize
		s.Zoom = v.cam.Zoom
	}
	return s
}

// Groups is the present units of each numbered group.
func (v *Viewer) Groups() (groups [SelectionGroups][]uint32) {
	for n := range v.groups {
		for _, e := range presentSelected(v.groups[n], v.entities) {
			groups[n] = append(groups[n], e.ID)
		}
	}
	return groups
}

// SetGroups replaces the numbered groups.
func (v *Viewer) SetGroups(groups [SelectionGroups][]uint32) {
	for n := range v.groups {
		v.groups[n] = slices.Clone(groups[n])
	}
}

func ValidateSaveApplication(s SaveApplicationState) error {
	if len(s.Selection) > 1<<16 || len(s.Structures) > 1<<16 {
		return fmt.Errorf("saved application selection exceeds 65536 actors")
	}
	for i, id := range s.Selection {
		if i > 0 && id <= s.Selection[i-1] {
			return fmt.Errorf("saved application selection is not a unique ascending entity list")
		}
	}
	for i, id := range s.Structures {
		if i > 0 && id <= s.Structures[i-1] {
			return fmt.Errorf("saved application structure selection is not a unique ascending list")
		}
	}
	for n, group := range s.Groups {
		if len(group) > 1<<16 {
			return fmt.Errorf("saved application group %d exceeds 65536 actors", n)
		}
		for i, id := range group {
			if i > 0 && id <= group[i-1] {
				return fmt.Errorf("saved application group %d is not a unique ascending entity list", n)
			}
		}
	}
	for _, x := range []float64{s.ViewX, s.ViewY, s.Zoom} {
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return fmt.Errorf("saved application camera is not finite")
		}
	}
	if s.ViewX < math.MinInt32 || s.ViewX > math.MaxInt32 || s.ViewY < math.MinInt32 || s.ViewY > math.MaxInt32 || s.Zoom < camera.ZoomMin || s.Zoom > camera.ZoomMax {
		return fmt.Errorf("saved application camera is outside its supported range")
	}
	if s.PressedSpell > math.MaxUint16 {
		return fmt.Errorf("saved application current spell exceeds uint16")
	}
	if s.PeriodUS != terrain.CadencePeriod(terrain.CadenceRung(s.PeriodUS)) {
		return fmt.Errorf("saved application cadence is outside the native ladder")
	}
	return nil
}

// RestoreSaveApplication validates every requested actor before changing any
// viewer state. The game tier calls it after restoring fog and entities, then
// pushes selection-dependent content and reapplies the current spell.
func (v *Viewer) RestoreSaveApplication(s SaveApplicationState) error {
	if err := ValidateSaveApplication(s); err != nil {
		return err
	}
	if v == nil || v.cam == nil {
		return fmt.Errorf("saved application needs a mission viewer")
	}
	var selection []uint32
	for _, id := range s.Selection {
		bound, found := false, 0
		for _, entity := range v.entities {
			if entity.ID == id {
				bound = true
				if selectableEntity(entity) {
					found++
				}
			}
		}
		if !bound || found > 1 {
			return fmt.Errorf("saved application actor %d has %d selectable viewer bindings", id, found)
		}
		// A unit too far gone to be selected leaves the selection.
		if found == 1 {
			selection = append(selection, id)
		}
	}
	v.sel = selection
	v.SetGroups(s.Groups)
	// Every listed structure stays selected (MISSION-169). One alone, that a
	// plain click could select, is also the one the panel reads.
	v.selStructure, v.loadedStructures = InspectionSubject{}, slices.Clone(s.Structures)
	if len(s.Selection) == 0 && len(s.Structures) == 1 {
		if ref := (InspectionSubject{Kind: InspectionStructure, ID: s.Structures[0]}); v.selectableStructure(ref) {
			v.selStructure = ref
		}
	}
	v.hudHidden[hudPanelPack], v.hudHidden[hudPanelBook] = !s.InventoryOpen, !s.SpellBookOpen
	v.hudHidden[hudPanelDoll], v.hudHidden[hudPanelWorn] = !s.DollOpen, !s.WornOpen
	v.healthBarsHidden, v.numeralsHidden = !s.ShowHealth, !s.FlyingHP
	v.SetTimeFlow(s.TimeFlow)
	v.SetCadenceMode(s.PeriodUS, s.Unpaced, false)
	v.setPlayerPaused(s.PlayerPaused)
	v.startArmed = false
	v.cam.Zoom = s.Zoom
	v.syncMapViewport()
	v.cam.X, v.cam.Y = s.ViewX*camera.CellSize, s.ViewY*camera.CellSize-v.projectionMinY()
	v.dropArmedOrder()
	v.selectedSpell = s.PressedSpell
	if s.PressedSpell != 0 && v.bookOffers(s.PressedSpell) && canArmAttack(v.sel, v.entities, v.localOwner) {
		v.armBookSpell()
	}
	v.applicationRestored = true
	return nil
}

// RestoreCamera moves the mission camera and nothing else. A save that recorded
// only where the player was looking must not also reinstall a selection, the
// panel switches or an armed spell, which is the rest of what
// RestoreSaveApplication does. The three assignments below are that function's
// own camera lines, unchanged, and the range test is ValidateSaveApplication's.
func (v *Viewer) RestoreCamera(x, y, zoom float64) error {
	if v == nil || v.cam == nil {
		return fmt.Errorf("saved camera needs a mission viewer")
	}
	for _, value := range []float64{x, y, zoom} {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return fmt.Errorf("saved camera is not finite")
		}
	}
	if x < math.MinInt32 || x > math.MaxInt32 || y < math.MinInt32 || y > math.MaxInt32 || zoom < camera.ZoomMin || zoom > camera.ZoomMax {
		return fmt.Errorf("saved camera is outside its supported range")
	}
	// DISARMING THE START VIEW IS WHAT MAKES THE MOVE STICK, and it is why
	// this is not three assignments a caller could inline. SetStartView arms
	// every mission open, including a LOAD, and the first Layout applies that
	// arming -- so a camera placed before Layout and not disarmed is replaced
	// by the map's own start position one frame later. RestoreSaveApplication
	// clears the same flag for the same reason. It is cleared after the range
	// test, so a refused camera leaves the opening view armed.
	v.startArmed = false
	v.cam.Zoom = zoom
	v.syncMapViewport()
	v.cam.X, v.cam.Y = x*camera.CellSize, y*camera.CellSize-v.projectionMinY()
	return nil
}

// A prepared LOAD carries its own cadence. Adopting that viewer must not write
// the process preference or replace its saved speed with the menu's default.
func (f *flow) adoptRestoredApplication(v *Viewer) bool {
	if v == nil || !v.applicationRestored {
		return false
	}
	v.applicationRestored = false
	f.rung, f.unpaced = terrain.CadenceRung(v.anim.Period()), v.unpaced
	f.stopped = v.playerPaused
	f.preferredRung, f.preferredRungSet = f.rung, true
	f.farRung = -1
	f.syncCadence(false)
	return true
}
