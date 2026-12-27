package ui

// Pathfinding is an optional display overlay. It never changes route execution.
func (v *Viewer) SetPathfinding(show bool) { v.showPathfinding = show }
func (v *Viewer) PathfindingShown() bool   { return v.showPathfinding }

// displayedPathSegments are the legs the frame draws: every unit's with the
// debug mode of the map, else the selected units' with the option.
func (v *Viewer) displayedPathSegments() []pathSegment {
	if v.beginMapDebug() {
		return v.mapDebugSegments()
	}
	if !v.showPathfinding {
		return nil
	}
	return v.pathScreenSegments()
}
