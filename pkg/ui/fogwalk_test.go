package ui

// The structural fence of the fog gate. fogGateEntity is called where the
// snapshot is read and not in the snapshot, so a walk over v.entities can
// forget it and draw an enemy in the fog. The scan finds every non-test
// function of the package that names v.entities and requires a verdict for it
// in the table below; a function with the gated verdict must call
// fogGateEntity.
//
// The scan is lexical and leaves two gaps. A function that reaches the
// snapshot through a helper, as numeralPlacements does through entityByID, is
// not seen and is gated at the caller. A gated function that asks about the
// wrong entity, or on one of two branches only, passes: the scan sees the
// call, not its argument.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"strings"
	"testing"
)

type fogWalkVerdict int

const (
	// fogWalkGated: the function turns snapshot entries into pixels, and asks
	// fogGateEntity before it does.
	fogWalkGated fogWalkVerdict = iota
	// fogWalkNotADraw: the function produces no map pixels from the snapshot
	// — it writes it, counts it, looks one entry up, or decides an input.
	// Each entry below says which, and why that is not a leak.
	fogWalkNotADraw
)

// fogWalkTable is every function in this package that names v.entities, with
// what it does with it. IT IS THE WHOLE CONTRACT: a function missing from it
// fails the scan, and so does one whose verdict the code contradicts.
var fogWalkTable = map[string]struct {
	verdict fogWalkVerdict
	why     string
}{
	// --- draws, gated ---
	"HeadlessUnits":          {fogWalkGated, "the headless list of the units the player sees; it asks the gate for each"},
	"entityLayer":            {fogWalkGated, "the sprite and the square; the gate's original and only call site"},
	"inspectionPanel":        {fogWalkGated, "read-only hover stats use the live unit visibility gate"},
	"Inspection":             {fogWalkNotADraw, "tagged subject lookup; hover is gated by the draw list and the selected fallback by visiblePanelSelection"},
	"statusBars":             {fogWalkGated, "the health and mage mana bars — the health bar was the leak the owner reported"},
	"groupBadgePlacements":   {fogWalkGated, "the group digit over a bound own unit; it asks the gate before placing"},
	"minimapPlanMarks":       {fogWalkNotADraw, "the minimap's one mark walk; it asks the fog of the cell's four corners and not the map's gate (MISSION-085)"},
	"minimapMarkColours":     {fogWalkNotADraw, "the colour set the headless mark witness compares against; it draws nothing"},
	"shotScreenRects":        {fogWalkGated, "the shot mark"},
	"stepSound":              {fogWalkNotADraw, "the voices of the blows; playHurt applies the existing visibility and placement gates to each"},
	"selectionScreenRects":   {fogWalkGated, "the selection rim over a selected enemy that walked into the dark"},
	"questTargetScreenRects": {fogWalkGated, "the quest mark over a target that walked into the dark"},
	"pathScreenSegments":     {fogWalkGated, "the ordered route of a selected unit — where he is AND where he is going"},
	"spellEffectPasses":      {fogWalkGated, "the spell effect ring: a spell landing on a unit in the dark shows nothing, on the selection rim's own terms"},
	"topEntityAtCell": {fogWalkGated,
		"the minimap's own cell hit test (story 1034, `AI-MINIMAP-124`): it names which entity a minimap press attacks, and an enemy in the dark is not one -- the widget does not draw him either (minimapMarks, above)"},
	"castVictimAt": {fogWalkGated,
		"the unit a cast cursor may stand over: it asks fogGateEntity before it reports a hit, so a unit in the fog changes no cursor and no click arm"},
	"spellCasterHolds": {fogWalkNotADraw,
		"filters the already-selected units down to those that cast the selected spell; the selection is units the player holds and sees, and it emits no map pixel"},
	"hoverRegistrations": {fogWalkGated,
		"the shared hover rectangles ask fogGateEntity before admitting a unit to the cursor, card, highlight or click"},
	"mapFrameKey": {fogWalkNotADraw,
		"digests the tint each entity paints under for the kept map picture; it draws no pixel and the tint gates nothing"},

	// --- no map pixels ---
	"putBackAt": {fogWalkNotADraw,
		"asks whether the one selected hero is near the pointer to choose a cursor; the unit under the pointer comes from hoverMask, which reads the gated hover rectangles, so the bag never answers for a unit the fog hides"},
	"beginSoundEntry":        {fogWalkNotADraw, "queues stage-one audio subjects; playHurt applies the existing visibility and placement gates when consumed"},
	"RestoreSaveApplication": {fogWalkNotADraw, "validates saved selection identities before restoring viewer state; emits no map pixels"},
	"recallGroup":            {fogWalkNotADraw, "selects the player's own units of a control group; emits no map pixels"},
	"Groups":                 {fogWalkNotADraw, "the units of the ten control groups, as a SAVE records them; emits no map pixels"},
	"castCursorAt":           {fogWalkNotADraw, "tests whether a selected unit reaches a sack; it answers the cursor's name"},
	"castKeyCursor":          {fogWalkNotADraw, "names the cursor of a held key over a chosen cast; its unit facts come through the fog-gated hoverMask and the selection"},
	"finishMarquee":          {fogWalkNotADraw, "selects the units under the ended selection box; decide takes the player's own units; emits no map pixels"},
	"endSelection":           {fogWalkNotADraw, "recalls the numbered group of the one unit a press or box selected with Alt held; emits no map pixels"},
	"SelectedUnits":          {fogWalkNotADraw, "returns the already-selected accepted ID population for book composition; emits no map pixels"},
	"SetEntityAutocast":      {fogWalkNotADraw, "writes one autocast spell id into the held snapshot; emits no map pixels"},
	"SelectUnit":             {fogWalkNotADraw, "selects one owned selectable unit by id at a mission's opening; emits no map pixels"},
	"EntityOf":               {fogWalkNotADraw, "hands a headless witness a copy of one held entry; emits no map pixels"},
	"goldDropAt":             {fogWalkNotADraw, "names the selected unit a gold drop goes to and the unit the fog-gated hoverMask finds; emits no map pixels"},
	"quickSpell":             {fogWalkNotADraw, "checks selected ownership before arming Cast; emits no map pixels"},
	"issuePlayerRetreat":     {fogWalkNotADraw, "checks the owned selection and queues immediate Retreat; draws no map pixels"},
	"ArmItemCast":            {fogWalkNotADraw, "validates the owned selected actor; emits no map pixels"},
	"pressBookScroll":        {fogWalkNotADraw, "arms or clears a carried scroll cast from the book's selected units; it emits no map pixels, and releaseItemCast dispatches through the fog-gated hoverMask"},
	"scrollDropped":          {fogWalkNotADraw, "asks whether a chosen scroll's owner is still selected; emits no map pixels"},
	"releaseItemCast":        {fogWalkNotADraw, "dispatches a target from the fog-gated hoverMask; emits no map pixels"},
	"selectionSummary": {fogWalkNotADraw,
		"this build's `view+0x144` (story 1034): a flags word derived from the SELECTION -- units the player already holds and can already see. It emits no map pixel and reports nothing about an unselected entity, so there is no unit in the fog for it to reveal"},
	"missionHoverCursor": {fogWalkNotADraw,
		"which cursor picture the pointer wears (story 1034). Every entity fact it reads comes through hoverMask, which is gated above; this function itself only names a cursor"},
	"gestureCursorAt": {fogWalkNotADraw,
		"the cursor a map CLICK was made under, which is what turns it into an order (story 1034). Its entity facts come through hoverMask and through the selection, both gated; it emits no map pixel. That a click may TARGET a unit the fog hides is command's own question, named there and in the hotfix ledger"},
	"swapWeapons": {fogWalkNotADraw,
		"the weapon swap key names the selected units the local player owns to a sink; it emits no map pixel"},
	"toggleAutocast": {fogWalkNotADraw,
		"Ctrl+A or a right click on a spell cell sends an autocast setting for the selected units the local player owns; it emits no map pixel"},
	"selectAllOwnedUnits": {fogWalkNotADraw,
		"the E key's whole-army selection (story 1034). It takes OWNED units only, so every entity it can reach is one the local participant owns and therefore sees; it emits no map pixel and names no unit on screen. A selection is not a draw -- what the selection overlay paints is the overlay's own question, gated where it draws"},
	"groupKey": {fogWalkNotADraw,
		"the digit row's group assign and recall (story 1034). It reads the snapshot only to filter a stored id list down to ids still present, and to average the recalled members' own cells for the Alt centring. Every id in a group was put there by an owned selection, so there is no unit in the fog for it to reveal, and it emits no map pixel"},
	"SetEntities": {fogWalkNotADraw, "the writer of the snapshot; there is nothing yet to gate"},
	"EntityMarkers": {fogWalkNotADraw,
		"a COUNT for the debug readout, not a per-unit glyph; it reveals no cell and names no unit"},
	"entityByID": {fogWalkNotADraw,
		"a lookup helper; its one caller, numeralPlacements, carries the gate — a SECOND caller would not be caught here"},
	"marked": {fogWalkNotADraw,
		"the ids the two debug keys act on; an input set, and the debug keys are a developer's surface"},
	"command": {fogWalkNotADraw,
		"the press's own decision. Gating input would change what the player can TARGET rather than what he can see, and whether the original refuses that is not decoded — a story's question, named in the hotfix ledger"},
	"armAttack":  {fogWalkNotADraw, "whether the attack cursor may arm at all; input, on command's own terms"},
	"armCommand": {fogWalkNotADraw, "whether Move, Swarm or Patrol may arm, on armAttack's own terms; input, not a map pixel"},
	"armDefend":  {fogWalkNotADraw, "owned-selection input gate for Defend; emits no map pixel and names no unselected actor"},
	"inventoryEligible": {fogWalkNotADraw,
		"whether the inventory window may open for the selection — a PANEL rather than a map glyph, and blanking a panel mid-inspection is a rule this hotfix does not make; named in the hotfix ledger as a standing exposure"},
	"oneSelected": {fogWalkNotADraw,
		"whether exactly one unit is selected, the gate of the worn item's lift and of a map drop; it emits no map pixel"},
	"dollSubject":       {fogWalkNotADraw, "the selected unit's HUD picture source; it reveals no map cell"},
	"panelSubject":      {fogWalkNotADraw, "the info panel's subject, on inventoryEligible's own terms"},
	"characterPaneView": {fogWalkNotADraw, "counts the presented selection for fixed character-pane text and emits no map-position pixel"},
	"readoutSubjectOf":  {fogWalkNotADraw, "the debug readout's counts and its selected-unit line; a developer's box, off by default"},
	"SelectedUnit": {fogWalkNotADraw,
		"the entity id the panel and the spellbook both describe -- an id lookup, not a glyph; pkg/game's per-tick push is its one caller across the seam"},
	"HeadlessDollSlotPoint": {fogWalkNotADraw,
		"a scenario's doll-slot pixel oracle; it counts the selected entities only to say WHY a frame drew no doll box, and emits no map pixel"},
	"composeCommandPanel": {fogWalkNotADraw,
		"whether the command panel composes active or its head-only picture, through commandPanelActive -- armAttack's own ownership check restated. It draws a fixed UI panel, not a per-entity map glyph, and reveals no cell"},
	"pressCommandPanelCell": {fogWalkNotADraw,
		"whether a panel press may arm or issue at all, on commandPanelActive/armAttack's own terms; input, not a map pixel"},
	"castKey": {fogWalkNotADraw,
		"whether the C key may arm Cast mode for the selection, on armAttack's own ownership terms; input, not a map pixel"},
	"commandHoverPresent": {fogWalkNotADraw,
		"whether the hovered cell's label may show at all, on commandPanelActive's own terms; a tooltip over a fixed UI panel, not a map glyph, and reveals no cell"},
	"tooltipTarget": {fogWalkNotADraw, "resolves fixed HUD help under the same command-panel ownership gate; does not emit actor glyphs or reveal map cells"},
}

// TestEveryWalkOverTheEntitySnapshotIsClassified is the fence itself.
func TestEveryWalkOverTheEntitySnapshotIsClassified(t *testing.T) {
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, ".", func(fi fs.FileInfo) bool {
		return !strings.HasSuffix(fi.Name(), "_test.go")
	}, 0)
	if err != nil {
		t.Fatalf("parsing this package's own source: %v", err)
	}
	pkg, ok := pkgs["ui"]
	if !ok {
		t.Fatal(`no package "ui" parsed out of "."`)
	}

	found := map[string]bool{} // function name -> calls fogGateEntity
	for _, file := range pkg.Files {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			walks, gates := false, false
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch e := n.(type) {
				case *ast.SelectorExpr:
					if id, ok := e.X.(*ast.Ident); ok && id.Name == "v" && e.Sel.Name == "entities" {
						walks = true
					}
				case *ast.CallExpr:
					if sel, ok := e.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "fogGateEntity" {
						gates = true
					}
				}
				return true
			})
			if walks {
				found[fn.Name.Name] = found[fn.Name.Name] || gates
			}
		}
	}

	for name, gates := range found {
		entry, known := fogWalkTable[name]
		if !known {
			t.Errorf("%s walks the entity snapshot and is not in fogWalkTable.\n"+
				"Decide what it is and say so there: does it turn entries into MAP PIXELS?\n"+
				"If it does, it must call fogGateEntity — an enemy in the fog shows NO indicator\n"+
				"(owner, 2026-08-08). If it does not, add it with fogWalkNotADraw and say why.", name)
			continue
		}
		if entry.verdict == fogWalkGated && !gates {
			t.Errorf("%s is declared gated in fogWalkTable (%q) but calls no fogGateEntity",
				name, entry.why)
		}
	}
	for name := range fogWalkTable {
		if _, ok := found[name]; !ok {
			t.Errorf("fogWalkTable names %s, which no longer walks the entity snapshot — "+
				"delete the row so the table stays the whole truth", name)
		}
	}
}
