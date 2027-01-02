package game

import (
	"encoding/binary"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"againrom/pkg/formats/sav"
	"againrom/pkg/random"
	"againrom/pkg/render/terrain"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// OriginalStateData retains the full signed application domains. A native
// boolean or clamped speed is a display interpretation, not authority to
// replace the original value during conversion.
type OriginalStateData struct {
	Wimpy, ShowHP, FlyingHP, Formation, Speed, ShowTimeFlow int32
	InventoryOpen, BookOpen, Pressed, ViewX, ViewY          int32
	Selection                                               []uint32
	// Groups are the runtime IDs of Objects/Group0 to Group9.
	Groups [sav.ObjectGroups][]uint32
}

// SnapshotApplicationState is additive native persistence. Original and Baseline
// preserve source values only while their actual UI producer remains unchanged.
// The current value is always View, never the historical Document state store.
type SnapshotApplicationState struct {
	// LocalOnly captures the three presentation settings of a native mission.
	// Other application fields come from the document when exporting SAV.
	LocalOnly     bool
	Version       uint32
	View          ui.SaveApplicationState
	Baseline      ui.SaveApplicationState
	Original      OriginalStateData
	WimpyBaseline int
}

const applicationStateVersion uint32 = 1

// localOnlyApplicationView retains only the three presentation settings. Other
// fields are neutral valid metadata, not a second native application contract.
func localOnlyApplicationView(v ui.SaveApplicationState) ui.SaveApplicationState {
	return ui.SaveApplicationState{ShowHealth: v.ShowHealth, FlyingHP: v.FlyingHP, TimeFlow: v.TimeFlow,
		Zoom: 1, PeriodUS: terrain.CadencePeriod(terrain.DefaultCadenceRung)}
}

func cloneApplicationState(s *SnapshotApplicationState) *SnapshotApplicationState {
	if s == nil {
		return nil
	}
	out := *s
	// Gob represents an empty slice as nil. Keep one native representation so
	// a source-free native checkpoint preserves the full Snapshot value too.
	out.View.Selection = append([]uint32(nil), s.View.Selection...)
	out.Baseline.Selection = append([]uint32(nil), s.Baseline.Selection...)
	out.Original.Selection = append([]uint32(nil), s.Original.Selection...)
	out.View.Structures = append([]uint32(nil), s.View.Structures...)
	out.Baseline.Structures = append([]uint32(nil), s.Baseline.Structures...)
	for n := range out.View.Groups {
		out.View.Groups[n] = append([]uint32(nil), s.View.Groups[n]...)
		out.Baseline.Groups[n] = append([]uint32(nil), s.Baseline.Groups[n]...)
		out.Original.Groups[n] = append([]uint32(nil), s.Original.Groups[n]...)
	}
	return &out
}

func validateApplicationState(s *SnapshotApplicationState) error {
	if s == nil {
		return nil
	}
	if s.Version != applicationStateVersion {
		return fmt.Errorf("saved application version %d is unsupported", s.Version)
	}
	if err := ui.ValidateSaveApplication(s.View); err != nil {
		return err
	}
	if err := ui.ValidateSaveApplication(s.Baseline); err != nil {
		return err
	}
	if len(s.Original.Selection) > 1<<16 {
		return fmt.Errorf("original application selection exceeds 65536 actors")
	}
	if s.WimpyBaseline < 0 || s.WimpyBaseline > 2 {
		return fmt.Errorf("saved application has invalid native retreat baseline")
	}
	return nil
}

func readOriginalStateLeaf(doc *sav.DocumentData, path string, kind uint32) (sav.CityStateValueData, error) {
	if doc == nil {
		return sav.CityStateValueData{}, fmt.Errorf("original application document is absent")
	}
	return readStateLeaf(doc.State, path, kind)
}

func readStateLeaf(state sav.DocumentStateData, path string, kind uint32) (sav.CityStateValueData, error) {
	value, present, err := state.ReadLeaf(path)
	if err != nil {
		return value, err
	}
	if !present {
		return value, fmt.Errorf("original application is missing %s", path)
	}
	if value.Kind != kind {
		return value, fmt.Errorf("original application has ambiguous or invalid %s", path)
	}
	if kind == 2 && len(value.Bytes) != 0 || kind == 6 && (value.Int32 != 0 || len(value.Bytes)%4 != 0) {
		return value, fmt.Errorf("original application has invalid storage for %s", path)
	}
	return value, nil
}

// pressedSpellID is the spell a Pressed book slot index names in rows.
func pressedSpellID(rows []uint16, index int32) (uint32, error) {
	if index == -1 {
		return 0, nil
	}
	if index < 0 || index >= int32(len(rows)) {
		return 0, fmt.Errorf("original application current spell index %d outside -1 or 0..%d", index, len(rows)-1)
	}
	return uint32(rows[index]), nil
}

// fileApplication is a saved application state read from its origin's state
// store, with the book rows its Pressed index counts in and the runtime ID of
// each bound actor and of each saved structure.
type fileApplication struct {
	raw        OriginalStateData
	rows       []uint16
	ids        map[uint32]uint32
	structures map[uint32]uint32
	// unstated are the optional leaves the store lacks: the first frame keeps
	// the running map's values (SAV-1485, R2-ENGINE-4602).
	unstated []string
	// session holds the view a mission file of the engine's own states beside
	// its store; any other file's states none.
	session *currentSessionData
}

// applicationStructureIDs is the runtime ID of each structure the World keeps
// a saved record for, keyed by structure ID.
func applicationStructureIDs(w *sim.World) map[uint32]uint32 {
	out := map[uint32]uint32{}
	if w == nil {
		return out
	}
	rows, _, _ := w.SavedStructures()
	for _, row := range rows {
		out[uint32(row.ID)] = row.RuntimeID
	}
	return out
}

// view is the file's first frame over the viewer's current state: camera,
// selection, panels, options, the pressed spell and the speed's period.
func (a *fileApplication) view(view ui.SaveApplicationState) (*SnapshotApplicationState, error) {
	selection, structures, err := applicationSelection(a.raw.Selection, a.ids, a.structures)
	if err != nil {
		return nil, err
	}
	raw := a.raw
	raw.Selection = heldSelection(raw.Selection, a.ids, a.structures)
	view.Selection, view.Structures = selection, structures
	view.Groups = applicationGroups(raw.Groups, a.ids)
	view.ViewX, view.ViewY, view.Zoom = float64(raw.ViewX), float64(raw.ViewY), 1
	view.InventoryOpen, view.SpellBookOpen = raw.InventoryOpen != 0, raw.BookOpen != 0
	view.ShowHealth, view.FlyingHP, view.TimeFlow = raw.ShowHP != 0, raw.FlyingHP != 0, raw.ShowTimeFlow != 0
	view.PressedSpell, _ = pressedSpellID(a.rows, raw.Pressed)
	view.PeriodUS, view.Unpaced = terrain.SpeedIndexPeriod(int(raw.Speed)), false
	return &SnapshotApplicationState{Version: applicationStateVersion, View: view, Baseline: view, Original: raw, WimpyBaseline: normalizedWimpy(raw.Wimpy)}, nil
}

// originalFogPlane is the explored plane of a document on a map of that many
// cells (sav.Fog.Plane). It refuses only a leaf that is absent or ill-typed.
func originalFogPlane(doc *sav.DocumentData, cells int) ([]byte, error) {
	if doc == nil {
		return nil, fmt.Errorf("original application document is absent")
	}
	var first sav.CityStateValueData
	_, present, err := doc.State.ReadLeaf("/Fog/FirstState")
	if err != nil {
		return nil, err
	}
	if present {
		first, err = readOriginalStateLeaf(doc, "/Fog/FirstState", 2)
		if err != nil {
			return nil, err
		}
	}
	data, err := readOriginalStateLeaf(doc, "/Fog/Data", 6)
	if err != nil {
		return nil, err
	}
	runs := make([]int32, len(data.Bytes)/4)
	for i := range runs {
		runs[i] = int32(binary.LittleEndian.Uint32(data.Bytes[4*i:]))
	}
	return sav.DecodeFog(first.Int32, runs).Plane(cells), nil
}

func validateOriginalApplicationSource(doc *sav.DocumentData) error {
	if doc == nil {
		return nil
	}
	if _, _, err := sav.NativeRandomState(doc.State); err != nil {
		return err
	}
	if _, err := documentApplicationOrigin(doc).state(); err != nil {
		return err
	}
	_, err := originalFogPlane(doc, 0)
	return err
}

// applicationSelection names the actors a saved selection holds. LOAD keeps
// each saved runtime id (SAV-1371), so an id several actors carry names all
// of them when the selection repeats it as many times.
//
// The fallback to the low 16 bits applies only when no actor carries the
// whole id, and only to as many actors as the selection names. An id no
// actor carries names the structure whose saved record carries the whole id
// (SAV-1360, MISSION-065); byStructure maps structure IDs to runtime IDs. Of
// two structures one id names the lowest, and a repeat selects nothing more.
// An id nothing carries is left out (MISSION-169).
func applicationSelection(runtime []uint32, byEntity, byStructure map[uint32]uint32) ([]uint32, []uint32, error) {
	occurrences := map[uint32]int{}
	for _, id := range runtime {
		occurrences[id]++
	}
	selected := make([]uint32, 0, len(runtime))
	var structures []uint32
	for _, id := range runtime {
		n, pending := occurrences[id]
		if !pending {
			continue
		}
		delete(occurrences, id)
		var found []uint32
		for entity, candidate := range byEntity {
			if candidate == id {
				found = append(found, entity)
			}
		}
		short := false
		if len(found) == 0 && id != 0 && id <= 0xffff {
			short = true
			for entity, candidate := range byEntity {
				if uint32(uint16(candidate)) == id {
					found = append(found, entity)
				}
			}
		}
		if len(found) == 0 {
			var held []uint32
			for structure, candidate := range byStructure {
				if candidate == id {
					held = append(held, structure)
				}
			}
			slices.Sort(held)
			structures = append(structures, held[:min(n, len(held))]...)
			continue
		}
		if len(found) < n || short && len(found) != n {
			return nil, nil, fmt.Errorf("application selection runtime ID %d has %d live bindings for %d entries", id, len(found), n)
		}
		// More actors carry the whole id than the selection names: the
		// lowest entity IDs take the entries (DIV-2504).
		slices.Sort(found)
		found = found[:n]
		selected = append(selected, found...)
	}
	slices.Sort(selected)
	for i := 1; i < len(selected); i++ {
		if selected[i] == selected[i-1] {
			return nil, nil, fmt.Errorf("application selection repeats native actor %d", selected[i])
		}
	}
	slices.Sort(structures)
	return selected, structures, nil
}

// heldSelection is raw with every id no actor or structure carries left out:
// the original's LOAD keeps only the selection ids its object table finds
// (MISSION-169, R2-ENGINE-3087). It keeps the saved form of the ids that do
// match; a structure named again is left out, as the original's SAVE lists
// each selected object once (SAV-1360).
func heldSelection(raw []uint32, byEntity, byStructure map[uint32]uint32) []uint32 {
	out := make([]uint32, 0, len(raw))
	named := map[uint32]int{}
	for _, id := range raw {
		held := false
		for _, candidate := range byEntity {
			if candidate == id || id != 0 && id <= 0xffff && uint32(uint16(candidate)) == id {
				held = true
				break
			}
		}
		if !held {
			carriers := 0
			for _, candidate := range byStructure {
				if candidate == id {
					carriers++
				}
			}
			held = named[id] < carriers
			named[id]++
		}
		if held {
			out = append(out, id)
		}
	}
	return out
}

// applicationGroups names the actors each saved group holds, bound as the
// selection's are. An id that names no actor, or no certain one, is left out
// (SAV-1487, R2-ENGINE-3087).
func applicationGroups(raw [sav.ObjectGroups][]uint32, byEntity map[uint32]uint32) (out [ui.SelectionGroups][]uint32) {
	for n, ids := range raw {
		entries := map[uint32]int{}
		for _, id := range ids {
			entries[id]++
		}
		delete(entries, 0)
		for id, count := range entries {
			if members, _, err := applicationSelection(slices.Repeat([]uint32{id}, count), byEntity, nil); err == nil {
				out[n] = append(out[n], members...)
			}
		}
		slices.Sort(out[n])
		out[n] = slices.Compact(out[n])
	}
	return out
}

// writeObjectGroups writes each group's list from its members' runtime IDs;
// an empty group has none (SAV-1437). The IDs the loaded list held keep its
// order; the others follow in entity order.
func writeObjectGroups(doc *sav.DocumentData, app *SnapshotApplicationState, byEntity map[uint32]uint32) {
	for n, members := range app.View.Groups {
		place := map[uint32]int{}
		for i, id := range app.Original.Groups[n] {
			place[id] = i - len(app.Original.Groups[n])
		}
		var ids []uint32
		for _, entity := range members {
			if id := byEntity[entity]; id != 0 {
				ids = append(ids, id)
			}
		}
		slices.SortStableFunc(ids, func(a, b uint32) int { return place[a] - place[b] })
		sav.SetObjectGroup(&doc.State, n, ids)
	}
}

func normalizedWimpy(raw int32) int {
	if raw >= 0 && raw <= 2 {
		return int(raw)
	}
	return 0
}

func (mw *mapWorld) restoreApplicationState(s *SnapshotApplicationState, original bool) error {
	if mw == nil || mw.view == nil {
		return fmt.Errorf("application restore needs a live map viewer")
	}
	s = cloneApplicationState(s)
	// The first frame's source: an original save's decoded document, else a
	// mission file's state store (the second game's mission files).
	var src *firstFrameSource
	if mw.mission != nil {
		src = firstFrameSourceOf(mw.mission.state, original)
	}
	if s == nil {
		// Legacy native snapshots did not record the current application. Their
		// retained original Document cannot establish what the player changed.
		// Preserve their nil additive field and ordinary native continuation.
		if src == nil {
			return nil
		}
		var err error
		if s, err = src.firstFrame(mw); err != nil || s == nil {
			return err
		}
	}
	if err := validateApplicationState(s); err != nil {
		return err
	}
	if src != nil && src.document != nil {
		if mw.fog == nil {
			return fmt.Errorf("original application has no native fog plane")
		}
		plane, err := originalFogPlane(src.document.Document, len(mw.fog.explored))
		if err != nil {
			return err
		}
		copy(mw.fog.explored, plane)
		for i := range mw.fog.visible {
			mw.fog.visible[i] &= plane[i]
		}
		mw.push()
	}
	if s.LocalOnly {
		// Native option persistence must not adopt the full imported-application
		// restore path: that also changes selection, spell, panels and camera.
		mw.applyGameOption(ui.GameOptionDayNight, boolOption(s.View.TimeFlow))
		mw.applyGameOption(ui.GameOptionHealth, boolOption(s.View.ShowHealth))
		mw.applyGameOption(ui.GameOptionDamage, boolOption(s.View.FlyingHP))
		mw.view.RestoreLightClock(mw.world.Tick())
		mw.applicationState = s
		return nil
	}
	mw.projectSavedSelection(&s.View)
	if err := mw.view.RestoreSaveApplication(s.View); err != nil {
		return err
	}
	// The new selection changes the displayed book. That push clears the old
	// spell as usual, then the saved Pressed field is installed on the new book.
	mw.push()
	if err := mw.view.RestoreSaveApplication(s.View); err != nil {
		return err
	}
	// The LOAD's own light follows the saved time-flow setting (DIV-779).
	mw.view.RestoreLightClock(mw.world.Tick())
	mw.setCadenceMode(s.View.PeriodUS, s.View.PlayerPaused, s.View.Unpaced, false)
	if src != nil {
		actions, err := src.actions()
		if err != nil {
			return err
		}
		if actions != nil && actions.Session != nil && actions.Session.View != nil && actions.Session.View.Animation != nil {
			if err := mw.view.RestoreAnimation(*actions.Session.View.Animation); err != nil {
				return err
			}
		}
	}
	mw.applicationState = s
	return nil
}

func (f *FrontEnd) captureApplicationState(mw *mapWorld) (*SnapshotApplicationState, error) {
	if mw == nil || mw.view == nil {
		return nil, nil
	}
	out := cloneApplicationState(mw.applicationState)
	for _, row := range originalFileSources() {
		if row.captureHolds == nil || !row.captureHolds(mw) {
			continue
		}
		raw, err := row.captureApplication(mw)
		if err != nil {
			return nil, err
		}
		if out == nil {
			out = &SnapshotApplicationState{Version: applicationStateVersion, Baseline: mw.view.SaveApplication(), WimpyBaseline: normalizedWimpy(raw.Wimpy)}
		} else {
			raw.Wimpy, raw.Formation = out.Original.Wimpy, out.Original.Formation
		}
		// A newly captured selection comes from the viewer, including empty.
		raw.Selection, out.Baseline.Selection, out.Baseline.Structures = nil, nil, nil
		out.Original, out.LocalOnly = raw, false
		out.Baseline.ShowHealth, out.Baseline.FlyingHP, out.Baseline.TimeFlow = raw.ShowHP != 0, raw.FlyingHP != 0, raw.ShowTimeFlow != 0
		out.Baseline.InventoryOpen, out.Baseline.SpellBookOpen = raw.InventoryOpen != 0, raw.BookOpen != 0
		break
	}
	if out == nil {
		out = &SnapshotApplicationState{Version: applicationStateVersion, WimpyBaseline: f.labels.retreat,
			Original: OriginalStateData{Wimpy: int32(f.labels.retreat), Speed: int32(nearestOriginalSpeed(mw.clock.Period()))},
			Baseline: ui.SaveApplicationState{Zoom: 1, PeriodUS: mw.clock.Period()}}
	}
	out.View = mw.view.SaveApplication()
	// A LOAD refuses a selected unit that is off the map.
	out.View.Selection = slices.DeleteFunc(slices.Clone(out.View.Selection), func(id uint32) bool {
		e, ok := mw.world.Entity(sim.EntityID(id))
		return ok && e.OffMap
	})
	// MapCadence's world-side reader is the authority even before App adoption.
	out.View.PeriodUS, out.View.Unpaced = mw.clock.Period(), mw.unpaced
	if out.LocalOnly {
		out.Original.ShowHP, out.Original.FlyingHP, out.Original.ShowTimeFlow = boolToInt32(out.View.ShowHealth), boolToInt32(out.View.FlyingHP), boolToInt32(out.View.TimeFlow)
		out.LocalOnly = false
	}
	if f.labels.retreat != out.WimpyBaseline {
		out.Original.Wimpy = int32(f.labels.retreat)
		out.WimpyBaseline = normalizedWimpy(int32(f.labels.retreat))
	}
	out = cloneApplicationState(out)
	if err := validateApplicationState(out); err != nil {
		return nil, err
	}
	return out, nil
}

func (mw *mapWorld) rememberApplicationFormation(value int32) {
	if mw != nil && mw.applicationState != nil {
		mw.applicationState.Original.Formation = value
	}
}

func boolToInt32(value bool) int32 {
	if value {
		return 1
	}
	return 0
}

// viewOriginFloor is the original client's own scroll-origin lower bound on
// each axis, never itself relief-aware (SESS-VIEW-030, High): the outermost
// 8 cells of a map are never the top-left of its viewport, on either axis,
// regardless of terrain height in the visible columns. This engine's own
// displaced-mode camera clamp derives its floor from the projected playable
// terrain instead, which correctly lets the player look at raised ground
// near a jagged top edge but, on that same edge, can position the camera
// one row higher than the original's flat 8-cell rule ever does: a discovered
// corpus census decoding `/View/X` and `/View/Y` from every plain-dated
// `gameversions/saves/<date>/*.sav` file (62 files, every date directory,
// non-recursive so a nested experiment subdirectory is not walked) found
// every single one either at or above 8 on BOTH axes, or at exactly (0, 0)
// on both -- never a nonzero value under 8 on either axis alone. The exact
// zero pair belongs to the corpus's own ROM1-written town-save population,
// which carries no world camera to record; see originalViewOrigin below for
// why that pair is left unfloored rather than treated as a corpus
// counterexample. Written here,
// not in the live camera clamp: the reported defect is what this engine's
// own SAV writer puts in the file the original client then loads, not a
// live in-session scroll limit this story's evidence reaches.
const viewOriginFloor = 8

// originalViewOrigin floors a genuinely established camera and leaves an
// exact (0, 0) pair alone. The camera exists as soon as a mission's Viewer
// is constructed (terrain.Project seeds it whenever altitude data validates),
// so a Zoom or projection check cannot tell a laid-out viewport from one that
// never received its own Layout call. Every synthetic-document test fixture
// in this tree that skips Layout carries exactly ViewX=0, ViewY=0, the same
// exact pair the corpus census backing viewOriginFloor found on every town
// save that has no world camera to record -- a zero PAIR is this build's own
// "no camera captured" value, not a position the original's floor was ever
// meant to correct, and the census never found a genuine file at a nonzero
// value under 8 on one axis alone.
func originalViewOrigin(x, y float64) (int32, int32) {
	if x == 0 && y == 0 {
		return 0, 0
	}
	return originalViewFloor(x), originalViewFloor(y)
}

func originalViewFloor(cells float64) int32 {
	if cells < viewOriginFloor {
		return viewOriginFloor
	}
	return int32(math.Round(cells))
}

func (f *FrontEnd) clampOriginalView(doc *sav.DocumentData) error {
	if !f.files().boundedSaveView {
		return nil
	}
	x, err := readOriginalStateLeaf(doc, "/View/X", 2)
	if err != nil {
		return err
	}
	y, err := readOriginalStateLeaf(doc, "/View/Y", 2)
	if err != nil {
		return err
	}
	if x.Int32 == 0 && y.Int32 == 0 {
		return nil
	}
	book, err := readOriginalStateLeaf(doc, "/SpellBook/IsOpen", 2)
	if err != nil {
		return err
	}
	rows := 22
	if book.Int32 == 1 {
		rows = 19
	}
	var width, height int
	if doc.World != nil && f.live != nil && f.live.mission != nil && f.live.mission.state != nil {
		m := f.live.mission.state.Map
		width, height = m.Width, m.Height
	} else {
		// A town's head can name no map, or one the install does not hold. The
		// view then has no bound and stays as it was.
		b, err := f.Archives.Containers.ReadFile(scenarioPrefix + originalMapName(doc.Head.MapName))
		if err != nil {
			return nil
		}
		m, err := tableFiles(f.Table).openMap(b)
		if err != nil {
			return nil
		}
		width, height = m.Width, m.Height
	}
	for _, axis := range []struct {
		path         string
		value        int32
		size, extent int
	}{{"/View/X", x.Int32, width, 27}, {"/View/Y", y.Int32, height, rows}} {
		value := min(axis.value, int32(max(0, axis.size-viewOriginFloor-axis.extent)))
		if _, err := patchStateLeaf(doc.State.RootKind, doc.State.DirectoryRecords, doc.State.ValueRecords, axis.path, func(v *sav.CityStateValueData) error {
			v.Int32 = value
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}

func nearestOriginalSpeed(period int) int {
	best, distance := terrain.SpeedIndexMin, math.MaxInt
	for index := terrain.SpeedIndexMin; index <= terrain.SpeedIndexMax; index++ {
		delta := period - terrain.SpeedIndexPeriod(index)
		if delta < 0 {
			delta = -delta
		}
		if delta < distance {
			best, distance = index, delta
		}
	}
	return best
}

func projectApplicationState(doc *sav.DocumentData, s Snapshot, world *sim.World) error {
	if doc == nil || s.SavedDocument == nil || world == nil {
		return fmt.Errorf("current application lacks exact document bindings")
	}
	ids, err := applicationActorIDs(doc, s.SavedDocument.Actors, world)
	if err != nil {
		return err
	}
	app := s.ApplicationState
	currentSelection := app != nil && !app.LocalOnly
	if app == nil || app.LocalOnly {
		if err := validateApplicationState(app); err != nil {
			return err
		}
		origin := documentApplicationOrigin(doc)
		original, err := origin.stateIn(world)
		if err != nil {
			return err
		}
		original.Selection = heldSelection(original.Selection, ids, applicationStructureIDs(world))
		selection, structures, err := applicationSelection(original.Selection, ids, applicationStructureIDs(world))
		if err != nil {
			return err
		}
		pressed, err := pressedSpellID(origin.rows, original.Pressed)
		if err != nil {
			return err
		}
		base := ui.SaveApplicationState{Selection: selection, Structures: structures, Groups: applicationGroups(original.Groups, ids), ViewX: float64(original.ViewX), ViewY: float64(original.ViewY), Zoom: 1,
			InventoryOpen: original.InventoryOpen != 0, SpellBookOpen: original.BookOpen != 0,
			ShowHealth: original.ShowHP != 0, FlyingHP: original.FlyingHP != 0, TimeFlow: original.ShowTimeFlow != 0,
			PressedSpell: pressed, PeriodUS: terrain.SpeedIndexPeriod(int(original.Speed))}
		now := base
		wimpyBaseline := normalizedWimpy(original.Wimpy)
		if app != nil {
			now.ShowHealth, now.FlyingHP, now.TimeFlow = app.View.ShowHealth, app.View.FlyingHP, app.View.TimeFlow
			original.Wimpy, original.Formation = app.Original.Wimpy, app.Original.Formation
			wimpyBaseline = app.WimpyBaseline
		}
		if s.CameraSet {
			now.ViewX, now.ViewY, now.Zoom = s.CameraX, s.CameraY, s.CameraZoom
		}
		app = &SnapshotApplicationState{Version: applicationStateVersion, View: now, Baseline: base,
			Original: original, WimpyBaseline: wimpyBaseline}
	}
	raw, err := applicationCurrentRaw(app, gameBookRows(s.game))
	if err != nil {
		return err
	}
	selection := make([]uint32, len(app.View.Selection))
	for i, entity := range app.View.Selection {
		id, found := ids[entity]
		if !found {
			return worldSaveUnsupportedf("selected native actor %d has no original runtime binding", entity)
		}
		// Current actor bindings already identify the selected objects. The
		// final runtime projection assigns their unique ordinary IDs.
		selection[i] = id
	}
	// A selected structure writes the runtime ID its saved record carries,
	// after the actors; one without a saved record is left out.
	structureIDs := applicationStructureIDs(world)
	for _, structure := range app.View.Structures {
		if id, found := structureIDs[structure]; found {
			selection = append(selection, id)
		}
	}
	if !currentSelection && slices.Equal(app.View.Selection, app.Baseline.Selection) && slices.Equal(app.View.Structures, app.Baseline.Structures) {
		mapped, structures, err := applicationSelection(raw.Selection, ids, structureIDs)
		if err != nil {
			return err
		}
		if !slices.Equal(mapped, app.View.Selection) || !slices.Equal(structures, app.View.Structures) {
			return fmt.Errorf("current application selection baseline disagrees with runtime bindings")
		}
		selection = slices.Clone(raw.Selection)
	}
	shortcuts, err := quickSpellsToOriginalIndices(s.QuickSpells, campaignOf(s.game))
	if err != nil {
		return worldSaveUnsupportedf("quick spells: %v", err)
	}
	r := s.Residue
	if r.FogCols <= 0 || r.FogRows <= 0 || uint64(r.FogCols) > uint64(maxFogCells)/uint64(r.FogRows) || len(r.FogExplored) != r.FogCols*r.FogRows {
		return worldSaveUnsupportedf("current Fog exploration has invalid dimensions or count")
	}
	if b := world.Bounds(); int64(r.FogCols) != int64(b.Width) || int64(r.FogRows) != int64(b.Height) {
		return worldSaveUnsupportedf("current Fog dimensions disagree with World")
	}
	if err := validateNativeFogResidue(r); err != nil {
		return err
	}
	for i, bit := range r.FogExplored {
		if bit > 1 {
			return fmt.Errorf("current Fog exploration cell %d is not a bit", i)
		}
	}
	first := int32(r.FogExplored[0]) * 0x8000
	var runs []uint32
	start := 0
	for i := 1; i <= len(r.FogExplored); i++ {
		if i == len(r.FogExplored) || r.FogExplored[i] != r.FogExplored[start] {
			runs = append(runs, uint32(i-start))
			start = i
		}
	}
	ints := applicationLeaves(raw)
	ints["/CurrentState/InBattle"], ints["/Fog/FirstState"] = 1, first
	arrays := map[string][]uint32{"/Fog/Data": runs, "/Objects/Selection": selection,
		"/SpellBook/Shortcuts": {uint32(shortcuts[0]), uint32(shortcuts[1]), uint32(shortcuts[2]), uint32(shortcuts[3])}}
	var characterName []byte
	for _, member := range s.Party {
		if member.StartingHero {
			characterName = append([]byte(member.Name), 0)
			break
		}
	}
	// Validate all addressed leaves before adopting even one change.
	if characterName != nil {
		if _, err := readOriginalStateLeaf(doc, "/Character/Name", 0); err != nil {
			return err
		}
	}
	unstated, err := unstatedLeaves(doc.State)
	if err != nil {
		return err
	}
	for path := range ints {
		if slices.Contains(unstated, path) {
			continue
		}
		if _, err := readOriginalStateLeaf(doc, path, 2); err != nil {
			return err
		}
	}
	for path := range arrays {
		if path == "/Objects/Selection" {
			prof, err := sav.ProfileNamed(doc.Game)
			if err != nil {
				return err
			}
			if prof.WordSelection() {
				if _, err := originalSelectionState(doc.State, true); err != nil {
					return err
				}
				continue
			}
		}
		if _, err := readOriginalStateLeaf(doc, path, 6); err != nil {
			return err
		}
	}
	records := slices.Clone(doc.State.ValueRecords)
	if len(unstated) != 0 {
		// A SAVE states the current value also where the loaded file had none.
		for _, path := range unstated {
			records = append(records, sav.CityStateRecordData{Path: path})
		}
		slices.SortFunc(records, func(a, b sav.CityStateRecordData) int { return strings.Compare(a.Path, b.Path) })
	}
	set := func(path string, value sav.CityStateValueData) {
		_, _ = patchStateLeaf(doc.State.RootKind, doc.State.DirectoryRecords, records, path, func(v *sav.CityStateValueData) error {
			*v = value
			v.Bytes = slices.Clone(value.Bytes)
			return nil
		})
	}
	if characterName != nil {
		set("/Character/Name", sav.CityStateValueData{Kind: 0, Bytes: characterName})
	}
	for _, path := range slices.Sorted(maps.Keys(ints)) {
		set(path, sav.CityStateValueData{Kind: 2, Int32: ints[path]})
	}
	for _, path := range slices.Sorted(maps.Keys(arrays)) {
		data := make([]byte, 4*len(arrays[path]))
		for j, value := range arrays[path] {
			binary.LittleEndian.PutUint32(data[4*j:], value)
		}
		set(path, sav.CityStateValueData{Kind: 6, Bytes: data})
	}
	doc.State.ValueRecords = records
	writeObjectGroups(doc, app, ids)
	return nil
}

// Legacy bounded imports without complete Document authority keep their old
// bootstrap. Only an exact authored leaf can install a different native stream,
// in the mode the file recorded; the stream is then carried into the current
// mode (loadedWorldRandom).
func restoreOriginalRandomState(ms *Mission, saved, current random.Session) error {
	if ms.savedDocument != nil && ms.savedDocument.Document != nil {
		value, present, err := sav.NativeRandomState(ms.savedDocument.Document.State)
		if err != nil {
			return err
		}
		if present {
			ms.World.SetRandom(saved.Mode, value)
		}
	}
	loadedWorldRandom(ms.World, current)
	return nil
}
