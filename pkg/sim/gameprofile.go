package sim

import (
	"fmt"

	"againrom/pkg/rowtable"
	"againrom/pkg/rules"
	"againrom/pkg/scriptprofile"
)

// gameProfile is every rule the World decides by the game it runs, one field
// per difference. newGameProfile is its one chooser and the only code that
// asks the game; each branch reads its field. The zero value is the first
// game's profile, as a World with no second-game script state runs the first
// game. A column that picks a routine is a value both rows set; a flag names
// what the second game does. The spell rules a World
// applies are the spellRow its spellGame selects, not a field of each row.
type gameProfile struct {
	// spellGame: the game whose spell effect rules the World's driver takes.
	spellGame rules.SpellGame
	// fogOwners: which other owner's bodies the fog stamp admits
	// (fogOwnerRules).
	fogOwners fogOwnerRule
	// fogScansByRegistry: the fog stamp marches at the world's ScanShift, as
	// the AI sight does (R2-ENGINE-4540); else at the compiled shift, the
	// constant 7 of the first game's fog (TERR-FOG-088).
	fogScansByRegistry bool
	// groupRoute: the saved Group AI's routes and handler rules.
	groupRoute groupRouteProfile
	// creatureAim: the creature slot cast's aims and planner gates.
	creatureAim       creatureAimProfile
	suppressedRewards bool
	// tracesTriggers: the runner reports a one-shot trigger it ran, for the
	// Alt+T trace line (R2-ENGINE-4293).
	tracesTriggers bool
	// selfMark: which units the map build's Self loop marks
	// (MarkSelfDiplomacy).
	selfMark               selfMarkRule
	fillsEmptyCreatureBook bool
	// deathRollAt64: the death roll admits type id 0x40 (R2-ENGINE-940).
	deathRollAt64 bool
	// deathItemRoll: the death roll draws the item roll after the gold.
	deathItemRoll bool
	// dropGold: how a hand gold drop finds its anchor unit (dropGoldRules,
	// R2-ENGINE-4290).
	dropGold dropGoldRule
	// sessionSackPass: on a session map the world pass culls ground sacks past
	// W/2 and spawns a random sack at 1/21 below W/2 (R2-ENGINE-4446).
	sessionSackPass bool
	// sessionBless: a session map in Deathmatch or Teamplay applies the bless
	// rules (sessionBlessRules).
	sessionBless bool
	// silentDiplomacyColumn: the Diplomacy Settings window carries a fourth,
	// silent relation column, relation bit 4.
	silentDiplomacyColumn bool
	// scrollPointer: a reader holds one scroll pointer. A scroll read during
	// a started scroll cast waits in it, the started cast's release destroys
	// it, and its own cast then pays mana; a replaced waiting scroll is lost
	// (AI-1273, AI-1274, R2-ENGINE-3587).
	scrollPointer bool
	// scrollReplacesUnstarted: a scroll read before the caster's scroll cast
	// starts replaces that cast, and the first scroll is lost (R2-ENGINE-3587).
	scrollReplacesUnstarted bool

	// tickClock: session clock or native uint64 tick (tickClocks).
	tickClock tickClockRule
	// buildingCasters: the pass of the map's casting buildings.
	buildingCasters *buildingCasterRule
	// temporaryCasterHealth: the health of the actor a cast with no caster is
	// made by; 0 where no claim states it (MAGIC-862, MAGIC-873).
	temporaryCasterHealth int32
	// outposts: the map's type-10 pass builds Outposts (DeclareOutposts).
	outposts bool
	// scriptOps: the game's one script op table, the shared bodies with the
	// game's own rows in their place.
	scriptOps scriptOpTable
	// dialect is the script dialect this profile serves.
	dialect ScriptDialect
	// holdsScriptState: the World holds the second game's script state.
	holdsScriptState bool
	// objectives: where the World keeps its objective states.
	objectives objectiveStore
	// dropsEmptyScript: a World started with an empty script holds none.
	dropsEmptyScript bool
	// scriptSeed is the non-zero register written at session start
	// (R2-SESSION-265); zero value writes none.
	scriptSeed scriptRegisterSeed
	// outcomeReport: how the outcome reads the lose and win counters
	// (outcomeReports).
	outcomeReport outcomeRule
	// groupActivity: how the engagement pass refreshes Group activity
	// (groupActivityRefreshers).
	groupActivity groupActivityRule
	// activityMask: actor and executor activity come from the second game's
	// script activity mask rather than first-game activity covers.
	activityMask bool
	// cullClearsActionClock: the mission-return cull clears the action-run
	// end; the first game keeps the one the mission set (SAV-1353).
	cullClearsActionClock bool

	// formHoldsConstructedGroups: the byte form writes the constructed Group
	// registry too. The second game's form has no session clock to name an
	// older engine's, so a form without a registry is one written before its
	// mission start built one, and its Groups take their native records
	// (constructedGroups, DIV-4502).
	formHoldsConstructedGroups bool
	// nativeEffectDriver: the world-effect driver table is created by the
	// first projectile, not at construction.
	nativeEffectDriver bool
	// movers: no actor holds a Mover record; byte forms carrying one
	// are refused, and the flee search keeps ScanRange (DIV-347).
	movers moverRule
	// cellPlanes: an older engine SAV without the plane mark drops the
	// cell planes its LOAD import built.
	cellPlanes cellPlaneRule
	// nativeObjects: a World without the saved-object registry needs no
	// training producer.
	nativeObjects bool
	// nativePointCasts: no stored Teleport in flight is admitted on LOAD.
	nativePointCasts bool
	// nativeTargetOrders: target orders are kept as held: no LOAD
	// normalisation (DIV-3310) and no stop when the victim leaves.
	nativeTargetOrders bool
	buildings          buildingKinds
	// sessionLeave: the positioning row a Shop or Inn leave runs on a
	// session map; the zero row is the return's search.
	sessionLeave placeSearch

	// closedRouteFarSearch sends a stored route with a terrain-closed cell
	// in its look-ahead to one far search (DIV-2048); without it the near
	// search settles beside a closed waypoint (AI-1362).
	closedRouteFarSearch bool
	// castReach: unit-target reach rule for automatic and scroll casts
	// (castReachRules, R2-ENGINE-348, R2-ENGINE-1143).
	castReach castReachRule
	// blowRelation: reverse-hostility gate on area blows (blowRelationRules).
	blowRelation blowRelationRule
	// rayReach: the range bound on Prismatic Spray's side targets
	// (rayReachRules, R2-ENGINE-1766).
	rayReach rayReachRule
	// bookWalkNoFallback: the engage book walk has no fallback row.
	bookWalkNoFallback bool
	// worldListSweep: a group's candidate sweep walks the world list order,
	// the actor traversal a save keeps, and not the entity order
	// (AI-1490, R2-ENGINE-2176).
	worldListSweep      bool
	nearSearchFootprint bool
	// projectileAim: the point a projectile aims at a unit
	// (projectileAimPoints, AI-674).
	projectileAim projectileAimRule
	// retreatMode: the rule that turns a retreat setting into thresholds
	// (retreatModeRules).
	retreatMode retreatModeRule
	// slope: the rounding of the ground rate's slope term (slopeRules).
	slope slopeRule
	// fleeSightExtra: the Wimpy test's hostile square is this many rings wider
	// than the mover's search radius (R2-ENGINE-506); the first game adds none.
	fleeSightExtra int64
	// fleeTeleports: a unit that books Teleport and can pay it casts it
	// to flee or back off, and walks otherwise (R2-ENGINE-1418).
	fleeTeleports   bool
	postRingOrder   bool
	cellMoveRetries bool
	// fleesUnderStone: a unit under Stone Curse still takes the flee test and
	// stores its walk, which holds until the curse ends (R2-ENGINE-2872).
	fleesUnderStone bool
	// savedRangesStand: a LOAD keeps the saved spell ranges until a
	// recompute, a level raise or a cast (R2-ENGINE-5349); unset, the first
	// tick after the LOAD rewrites the player's books (MAGIC-420).
	savedRangesStand bool
	// endsBegunUnderStone: Stone Curse's hold waits for the end of a step,
	// strike or cast already begun (R2-ENGINE-399, R2-ENGINE-542). The first
	// game holds at once by the owner's decision (DIV-073), not by a claim.
	endsBegunUnderStone bool
	// everyPointerUsable: a Pointer takes the use also without an action
	// (R2-ENGINE-5135); the first game has no Pointer kind (DAT-BLD-005).
	everyPointerUsable bool
	// keepsSuppressedAcquirer: the engage refuses no suppressed acquirer
	// (AI-GUARD-007).
	keepsSuppressedAcquirer bool
	// healArm: which units take the heal arm's reach condition and listed
	// patient order (healArmTakers).
	healArm healArmRule
	// castSight: what a book cast at a unit asks of an invisible target, and
	// whether a computer mage's asks its own or its Group's sight (owner,
	// DIV-3957). The spell's range alone bounds any other cast at a unit in
	// both games (MAGIC-340, MAGIC-348, R2-ENGINE-1136, R2-ENGINE-1143).
	castSight castSightRule
	// autoCastSight: whose sight the automatic choice takes (autoCastSights).
	// Under the side's sight its cast's admission and release ask none
	// (owner, DIV-4872).
	autoCastSight autoCastSightRule
	// weaponSpell: a worn Weapon always holds its spell, and an
	// unequip keeps it (MAGIC-379).
	weaponSpell weaponSpellRule
	// autoCastDefault: a Player without a stored setting reads
	// DefaultAutoCast (DIV-3007); the first game reads Off (DIV-3006).
	autoCastDefault autoCastDefaultRule
	computerSupport supportCastPolicy
	// bareFloorIsMaximum: a unit that wears nothing, of a Player that carries
	// no percentage, takes its whole maximum mana as the floor (DIV-2600).
	bareFloorIsMaximum bool
	// computerHealOwnSide: a computer mage's automatic heal reaches its own
	// owner and allied owners alone (DIV-4756).
	computerHealOwnSide bool
	// spareMageTypes: the creature type ids an arm that spares mages spares
	// beside a human with a mana pool (sparedMage).
	spareMageTypes []int32
	// nativeRegen: regeneration runs as a pass of the step, and each actor
	// heals on its own phase (regenPass).
	nativeRegen bool
	// decayWalk: the decay pass's walk rule (decayPassRows).
	decayWalk decayWalkRule
	// decay: how the ladder reads a body's health (decayLadder).
	decay decayLadder

	// keepsCastRetain: a SAVE keeps the retain flag of a manual walk's cast
	// order (MAGIC-253 states the first game clears it).
	keepsCastRetain bool
	// residueOverBookCasts: a SAVE holds the order residue of an actor with
	// a current book cast too.
	residueOverBookCasts bool
	// cellTail: how instant 25 encodes its six tail bytes (cellTailEncoders).
	cellTail cellTailRule
	// cellEvent: the cell move event (cellMoveEvent) moves the unit whose
	// step ends centred on the cell (R2-ENGINE-1778, DIV-4700, MOVE-129).
	cellEvent cellEventRule
	// A flier takes the centre move without the entry word (R2-ENGINE-3834).
	cellMoveAir bool
	// cellMoveSkipsOrigin: a cell move whose target is (0,0) queues nothing
	// (DIV-5176).
	cellMoveSkipsOrigin bool
	// bookListsScrolls: the book shows a carried scroll at its spell's cell
	// (R2-ENGINE-766, R2-SESSION-229, DIV-4732).
	bookListsScrolls bool
	// blow: the blow's gates (resolveBlow).
	blow blowRule
	// skillAward: the skill award's steps (R2-ENGINE-480, R2-ENGINE-486).
	skillAward skillAwardProfile
	orders     orderProfile
	// diary: a kill is counted and a card is graded for any kind
	// whose Units row has a server id in 1..0x9ff, with no type, face, row
	// or humanoid window. The zero value is the first game's windows
	// (R2-ENGINE-772, R2-ENGINE-1710, R2-ENGINE-1712).
	diary diaryRule
	// diaryCountCap: the largest kill count the Diary stores; zero is the
	// first game's DiaryCountCap.
	diaryCountCap uint32
	sessionFields bool
	cellEntries   bool
	// itemSpeedState: the item part of a native Human's speed modifier is
	// World state the form and the SAV carry (DIV-2760); otherwise it is a
	// cache a LOAD derives from the worn items.
	itemSpeedState bool
}

type scriptRegisterSeed struct{ register, value int32 }

var dialectProfiles = [...]scriptprofile.Profile{
	ScriptROM1: scriptprofile.For(scriptprofile.OpsFirst, false),
	ScriptROM2: scriptprofile.For(scriptprofile.OpsSecond, false),
}

// Profile returns the script profile of dialect d.
func (d ScriptDialect) Profile() scriptprofile.Profile {
	if int(d) < len(dialectProfiles) {
		return dialectProfiles[d]
	}
	return dialectProfiles[ScriptROM1]
}

// DialectOf is the dialect whose profile holds operation vocabulary ops,
// the first game's when none does.
func DialectOf(ops scriptprofile.Ops) ScriptDialect {
	for d, p := range dialectProfiles {
		if p.Ops == ops {
			return ScriptDialect(d)
		}
	}
	return ScriptROM1
}

// Known reports whether d is a dialect the engine runs.
func (d ScriptDialect) Known() bool { return int(d) < len(dialectProfiles) }

// dialectNames are the dialects by the name an edition's Script field gives.
var dialectNames = rowtable.New("script dialect", "Script",
	rowtable.Row[ScriptDialect]{Name: "rom1", Value: ScriptROM1}, rowtable.Row[ScriptDialect]{Name: "rom2", Value: ScriptROM2})

// DialectNamed is the dialect an edition names; a name without a row panics.
func DialectNamed(name string) ScriptDialect { return dialectNames.Of(name) }

// name is the row name of dialect d; a dialect without a row panics.
func (d ScriptDialect) name() string {
	for _, r := range dialectNames.Rows() {
		if r.Value == d {
			return r.Name
		}
	}
	panic(fmt.Sprintf("sim: script dialect %d has no row", d))
}

// HoldsScriptState reports whether the game of dialect d keeps the second
// game's script state: its gameProfile's holdsScriptState.
func (d ScriptDialect) HoldsScriptState() bool { return newGameProfile(d).holdsScriptState }

// scriptLimits returns the script profile of g: the dialect table's row.
func (g gameProfile) scriptLimits() scriptprofile.Profile {
	return g.dialect.Profile()
}

// players is the World's relation width, its game profile's Players. Every
// Player-indexed value of the World is bounded by it.
func (w *World) players() uint32 { return w.game.scriptLimits().Players }

// diaryCap is the largest kill count the profile's Diary stores.
func (g gameProfile) diaryCap() uint32 {
	if g.diaryCountCap == 0 {
		return DiaryCountCap
	}
	return g.diaryCountCap
}

// secondGameDiaryCountCap is the second game's kill count ceiling: a count
// stops at 14, which grades 7 (R2-ENGINE-1269, R2-ENGINE-1272).
const secondGameDiaryCountCap = 14

// newGameProfile chooses the profile of a World running the script dialect
// d: the dialect's row of its table, each row built afresh; a dialect
// without a row panics. It runs on every path that builds a World:
// mission start and the controlled script copy (initializeROM2Script), and
// the decoder (the base form and the second game's wrapper).
func newGameProfile(d ScriptDialect) gameProfile {
	rows := rowtable.New[func() gameProfile]("game profile", "",
		rowtable.Row[func() gameProfile]{Name: "rom1", Value: func() gameProfile {
			return gameProfile{
				spellGame:                  rules.SpellGameFirst,
				fogOwners:                  fogOwnOnly,
				fogScansByRegistry:         false,
				groupRoute:                 groupRouteProfile{},
				creatureAim:                firstGameCreatureAim,
				suppressedRewards:          false,
				tracesTriggers:             false,
				selfMark:                   selfMarkNone,
				fillsEmptyCreatureBook:     false,
				deathRollAt64:              false,
				deathItemRoll:              false,
				dropGold:                   dropGoldCheckedHead,
				sessionSackPass:            false,
				sessionBless:               false,
				silentDiplomacyColumn:      false,
				scrollPointer:              true,
				scrollReplacesUnstarted:    false,
				tickClock:                  sessionTickClock,
				buildingCasters:            firstGameBuildingCasters,
				temporaryCasterHealth:      30,
				outposts:                   false,
				scriptOps:                  firstGameOps,
				dialect:                    ScriptROM1,
				holdsScriptState:           false,
				objectives:                 objectivesOwn,
				dropsEmptyScript:           true,
				scriptSeed:                 scriptRegisterSeed{},
				outcomeReport:              outcomeAtOne,
				groupActivity:              groupActivityByCover,
				activityMask:               false,
				cullClearsActionClock:      false,
				formHoldsConstructedGroups: false,
				nativeEffectDriver:         false,
				movers:                     moversBuilt,
				cellPlanes:                 cellPlanesKeptWhenHeld,
				nativeObjects:              false,
				nativePointCasts:           false,
				nativeTargetOrders:         false,
				buildings:                  firstGameBuildings,
				sessionLeave:               placeSearch{},
				closedRouteFarSearch:       false,
				castReach:                  castReachFootprint,
				blowRelation:               blowRelationBoth,
				rayReach:                   rayReachAny,
				bookWalkNoFallback:         false,
				worldListSweep:             true,
				nearSearchFootprint:        false,
				projectileAim:              aimAtCentre,
				retreatMode:                retreatModeUniform,
				slope:                      slopeShiftsSigned,
				fleeSightExtra:             0,
				fleeTeleports:              false,
				postRingOrder:              true,
				cellMoveRetries:            false,
				fleesUnderStone:            false,
				savedRangesStand:           false,
				endsBegunUnderStone:        false,
				everyPointerUsable:         false,
				keepsSuppressedAcquirer:    false,
				healArm:                    healArmHumanUnits,
				castSight:                  castSightAsked,
				autoCastSight:              autoCastCasterLight,
				weaponSpell:                weaponSpellBuiltAtEquip,
				autoCastDefault:            autoCastDefaultTargets,
				computerSupport:            supportCastPolicy{minimumMana: 11, requiresHeal: true, freeHeal: true, idleOnly: true, pick: supportPicksDrawn, groundSlotOnly: true, shield: shieldNone, groupPassOnly: true},
				bareFloorIsMaximum:         true,
				computerHealOwnSide:        false,
				spareMageTypes:             nil,
				nativeRegen:                false,
				decayWalk:                  sessionDecayWalk,
				decay:                      decayLadder{finishedHP: controlSpiritCorpseHP},
				keepsCastRetain:            false,
				residueOverBookCasts:       false,
				cellTail:                   cellTailLegacy,
				cellEvent:                  cellEventRelocating,
				cellMoveAir:                false,
				cellMoveSkipsOrigin:        true,
				bookListsScrolls:           false,
				blow:                       firstGameBlow,
				skillAward:                 firstGameSkillAward,
				orders:                     orderProfile{attackRegroup: attackRegroupRule{prologueGroup: true, resetMembers: true}, collectSacks: true},
				diary:                      diaryWindowed,
				diaryCountCap:              0,
				sessionFields:              false,
				cellEntries:                false,
				itemSpeedState:             true,
			}
		}},
		rowtable.Row[func() gameProfile]{Name: "rom2", Value: func() gameProfile {
			return gameProfile{
				spellGame:                  rules.SpellGameSecond,
				fogOwners:                  fogOwnersByRelation,
				fogScansByRegistry:         true,
				groupRoute:                 secondGameGroupRoute,
				creatureAim:                secondGameCreatureAim,
				suppressedRewards:          true,
				tracesTriggers:             true,
				selfMark:                   selfMarkComputerUnits,
				fillsEmptyCreatureBook:     true,
				deathRollAt64:              true,
				deathItemRoll:              true,
				dropGold:                   dropGoldUncheckedHead,
				sessionSackPass:            true,
				sessionBless:               true,
				silentDiplomacyColumn:      true,
				scrollPointer:              true,
				scrollReplacesUnstarted:    true,
				tickClock:                  nativeTickClock,
				buildingCasters:            secondGameBuildingCasters,
				temporaryCasterHealth:      0,
				outposts:                   true,
				scriptOps:                  secondGameOps,
				dialect:                    ScriptROM2,
				holdsScriptState:           true,
				objectives:                 objectivesInBank,
				dropsEmptyScript:           false,
				scriptSeed:                 scriptRegisterSeed{register: 901, value: 1},
				outcomeReport:              outcomeAtNonzero,
				groupActivity:              groupActivityByMask,
				activityMask:               true,
				cullClearsActionClock:      true,
				formHoldsConstructedGroups: true,
				nativeEffectDriver:         true,
				movers:                     moversNative,
				cellPlanes:                 cellPlanesNative,
				nativeObjects:              true,
				nativePointCasts:           true,
				nativeTargetOrders:         true,
				buildings:                  secondGameBuildings,
				sessionLeave:               secondGameSearch,
				closedRouteFarSearch:       true,
				castReach:                  castReachCell,
				blowRelation:               blowRelationAreaGated,
				rayReach:                   rayReachKeyed,
				bookWalkNoFallback:         true,
				worldListSweep:             true,
				nearSearchFootprint:        true,
				projectileAim:              aimAtSavedPoint,
				retreatMode:                retreatModeByClass,
				slope:                      slopeShiftsMagnitude,
				fleeSightExtra:             5,
				fleeTeleports:              true,
				postRingOrder:              true,
				cellMoveRetries:            true,
				fleesUnderStone:            true,
				savedRangesStand:           true,
				endsBegunUnderStone:        true,
				everyPointerUsable:         true,
				keepsSuppressedAcquirer:    true,
				healArm:                    healArmNoUnit,
				castSight:                  castSightUnasked,
				autoCastSight:              autoCastAlliedSight,
				weaponSpell:                weaponSpellKept,
				autoCastDefault:            autoCastDefaultFull,
				computerSupport:            supportCastPolicy{minimumMana: 11, requiresHeal: true, freeHeal: true, idleOnly: true, pick: supportPicksDrawn, groundSlotOnly: true, shield: shieldAfterCandidateHeal, groupPassOnly: true},
				bareFloorIsMaximum:         false,
				computerHealOwnSide:        true,
				spareMageTypes:             secondGameSpareMageTypes,
				nativeRegen:                true,
				decayWalk:                  nativeDecayWalk,
				decay:                      decayLadder{heroFloor: true},
				keepsCastRetain:            true,
				residueOverBookCasts:       true,
				cellTail:                   cellTailTargeted,
				cellEvent:                  cellEventRelocating,
				cellMoveAir:                true,
				cellMoveSkipsOrigin:        false,
				bookListsScrolls:           true,
				blow:                       secondGameBlow,
				skillAward:                 secondGameSkillAward,
				orders: orderProfile{
					collectSacks:       true,
					attackReach:        attackReachLive,
					standGroundScore:   true,
					primaryCells:       true,
					supportOrder:       true,
					keepsWaitingScroll: true,
					attackRegroup: attackRegroupRule{
						prologueGroup:     true,
						vetoRegroup:       true,
						attachLeaveStates: []uint8{actorStateDefend, actorStateFollow, actorStateAcquire, actorStateRetreat, actorStatePickupComplete, actorStateSupport},
						moveGroupLeaves:   true,
						resetMembers:      true,
						leftOut:           attackLeftOutShortMage,
					},
				},
				diary:          diaryServerKeyed,
				diaryCountCap:  secondGameDiaryCountCap,
				sessionFields:  true,
				cellEntries:    true,
				itemSpeedState: false,
			}
		}},
	)
	p := rows.Of(d.name())()
	p.dialect = d
	return p
}

// paysNoReward applies the profile-gated reward mark (R2-ENGINE-535).
func (w *World) paysNoReward(e Entity) bool {
	return w.game.suppressedRewards && e.SuppressRewards
}

// SpellGame is the game whose spell effect rules this World's driver takes.
func (w *World) SpellGame() rules.SpellGame { return w.game.spellGame }

// SilentDiplomacyColumn reports whether the Diplomacy Settings window carries
// the fourth, silent relation column, relation bit 4.
func (w *World) SilentDiplomacyColumn() bool { return w.game.silentDiplomacyColumn }

// RewritesBooksAfterLoad reports a game whose first tick after a LOAD
// rewrites the local player's books.
func (w *World) RewritesBooksAfterLoad() bool { return !w.game.savedRangesStand }

// NativeMovers reports a World whose actors hold no Mover record, so a SAVE
// writes no constructed mover byte for a body the World no longer holds.
func (w *World) NativeMovers() bool { return w.game.movers == moversNative }

// KeepsCastRetain reports whether a SAVE keeps the retain flag of a manual
// walk's armed cast order.
func (w *World) KeepsCastRetain() bool { return w.game.keepsCastRetain }

// ResidueOverBookCasts reports whether a SAVE holds the order residue of an
// actor with a current book cast too.
func (w *World) ResidueOverBookCasts() bool { return w.game.residueOverBookCasts }

func (w *World) UsesCellEntries() bool { return w.game.cellEntries }

func (w *World) EntityFootprintTarget(id EntityID) (CellPoint, bool) {
	i := indexOfEntity(w.entities, id)
	if i < 0 {
		return CellPoint{}, false
	}
	if c, ok := w.entities[i].heldCell(); ok {
		return CellPoint{X: c.x, Y: c.y}, true
	}
	if at, held := w.claimOf(i).first(); held {
		return CellPoint{X: at.x, Y: at.y}, true
	}
	return CellPoint{}, false
}
