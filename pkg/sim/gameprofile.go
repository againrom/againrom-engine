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
	spellGame       rules.SpellGame
	manualManaTries uint8
	// fogOwners: which other owner's bodies the fog stamp admits
	// (fogOwnerRules).
	fogOwners fogOwnerRule
	// groupRoute: the saved Group AI's routes and handler rules.
	groupRoute groupRouteProfile
	// creatureAim: the creature slot cast's aims and planner gates.
	creatureAim       creatureAimProfile
	suppressedRewards bool
	// marksHandOver: a hand-over marks the unit it gives (R2-ENGINE-1745);
	// the first game's routine stores no such mark (PARTY-JOIN-025).
	marksHandOver bool
	// allied is the relation of an ally: the lock alone (ALM-410), or the lock
	// and his sight (R2-ENGINE-2073).
	allied byte
	// tracesOnceOnly: the Alt+T trigger line is posted only for a one-shot
	// trigger (R2-ENGINE-4293), not for each one (TRIG-275). The actions of
	// every trigger post their lines (R2-ENGINE-3085).
	tracesOnceOnly bool
	// returnFirstSkill is the first skill slot a returning hero's loss takes:
	// General too in the first game (HERO-DEFEAT-136), the five schools in the
	// second (R2-ENGINE-1866).
	returnFirstSkill int32
	// selfMark: what the map build's Self loop marks
	// (MarkSelfDiplomacy).
	selfMark               selfMarkRule
	fillsEmptyCreatureBook bool
	// deathRollAt64: the death roll admits type id 0x40 (R2-ENGINE-940).
	deathRollAt64 bool
	// deathItemRoll: the death roll draws the item roll after the gold.
	deathItemRoll bool
	// areaKeepsCredit: a cloud arm marked keepsCredit leaves the kill credit
	// of the actor it reaches.
	areaKeepsCredit bool
	// sessionSacks is the rule of the random ground sacks of a session map.
	sessionSacks sessionSackRule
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
	// groupOutpostAction: a built Outpost takes the first action naming its
	// Group (MISSION-099); else only a type-10 entry gives one (R2-ENGINE-4503).
	groupOutpostAction bool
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
	// scriptSeed is the register that is 1 from session start (SAV-650,
	// R2-SESSION-265); zero names none.
	scriptSeed int32
	// activity: where Group, actor and executor activity come from.
	activity groupActivityRule

	// formHoldsConstructedGroups: the byte form writes the constructed Group
	// registry too. The second game's form has no session clock to name an
	// older engine's, so a form without a registry is one written before its
	// mission start built one, and its Groups take their native records
	// (constructedGroups).
	formHoldsConstructedGroups bool
	// nativeEffectDriver: the world-effect driver table is created by the
	// first projectile, not at construction.
	nativeEffectDriver bool
	// movers: no actor holds a Mover record; byte forms carrying one
	// are refused, and the flee search keeps ScanRange.
	movers moverRule
	// cellPlanes: an older engine SAV without the plane mark drops the
	// cell planes its LOAD import built.
	cellPlanes cellPlaneRule
	// nativeObjects: a World without the saved-object registry needs no
	// training producer.
	nativeObjects bool
	// nativeTargetOrders: target orders are kept as held: no LOAD
	// normalisation (DIV-3310) and no stop when the victim leaves.
	nativeTargetOrders bool
	buildings          buildingKinds
	// sessionLeave: the game's positioning row, for a script's return and
	// swap (TRIG-RETURN-042, R2-ENGINE-2636), a Shop or Inn leave of a session
	// map and the row bound of a seat.
	sessionLeave placeSearch
	// signedMapIDs: check 9 answers the target's map id with its sign
	// (R2-ENGINE-1326, R2-ENGINE-4151).
	signedMapIDs bool

	// blowRelation: reverse-hostility gate on area blows (blowRelationRules).
	blowRelation blowRelationRule
	// bookWalkNoFallback: the engage book walk has no fallback row.
	bookWalkNoFallback bool
	// retreatMode: the rule that turns a retreat setting into thresholds
	// (retreatModeRules).
	retreatMode retreatModeRule
	// fleeSightExtra: the Wimpy test's hostile square is this many rings wider
	// than the mover's search radius (R2-ENGINE-506); the first game adds none.
	fleeSightExtra int64
	// fleeTeleports: a unit that books Teleport and can pay it casts it
	// to flee or back off, and walks otherwise (R2-ENGINE-1418).
	fleeTeleports   bool
	cellMoveRetries bool
	// fleesUnderStone: a unit under Stone Curse still takes the flee and the
	// back-off test and stores its walk, which holds until the curse ends
	// (R2-ENGINE-2872, R2-ENGINE-2969).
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
	// churchSaves: outside a network session the use of kind 66 saves the
	// user's character (SESS-248); the second game's does nothing there
	// (R2-ENGINE-5252).
	churchSaves bool
	// keepsSuppressedAcquirer: the engage refuses no suppressed acquirer
	// (AI-GUARD-007).
	keepsSuppressedAcquirer bool
	// healArm: which units take the heal arm's reach condition and listed
	// patient order (healArmTakers).
	healArm healArmRule
	// orderedSelfCast: DIV-2350, R2-ENGINE-7937.
	orderedSelfCast bool
	// castSight: what a book cast at a unit asks of an invisible target, and
	// whether a computer mage's asks its own or its Group's sight (owner,
	// DIV-3957). The spell's range alone bounds any other cast at a unit in
	// both games (MAGIC-340, MAGIC-348, R2-ENGINE-1136, R2-ENGINE-1143).
	castSight castSightRule
	// choiceReach is how the automatic cast measures its candidate
	// (choiceReaches).
	choiceReach uint8
	// autoCastDefault: a Player without a stored setting reads
	// DefaultAutoCast; the first game reads Off (DIV-3006).
	autoCastDefault autoCastDefaultRule
	// computerShield: the step of the computer support sequence that tries
	// Shield at the caster (computerSupportPolicy).
	computerShield supportShield
	// bareFloorIsMaximum: a unit that wears nothing, of a Player that carries
	// no percentage, takes its whole maximum mana as the floor.
	bareFloorIsMaximum bool
	manaReserve        manaReserveRule
	// deriveFallenOnReturn restores a fallen hero's full defence (R2-ENGINE-7618).
	deriveFallenOnReturn bool
	// computerHealOwnSide: a computer mage's automatic heal reaches its own
	// owner and allied owners alone.
	computerHealOwnSide bool
	// spareMageTypes: the creature type ids an arm that spares mages spares
	// beside a human with a mana pool (sparedMage).
	spareMageTypes []int32
	// decayWalk: the decay pass's walk rule (decayPassRows).
	decayWalk decayWalkRule
	// decay: how the ladder reads a body's health (decayLadder).
	decay decayLadder

	// keepsCastRetain: a SAVE keeps the retain flag of a manual walk's cast
	// order (MAGIC-253 states the first game clears it).
	keepsCastRetain bool
	// keepsEveryGroup: a unit is in each numbered group that lists it, not in
	// the last alone (SAV-1487, R2-ENGINE-3087).
	keepsEveryGroup bool
	// residueOverBookCasts: a SAVE holds the order residue of an actor with
	// a current book cast too.
	residueOverBookCasts bool
	idleCompletion       uint32
	// cellTail: how instant 25 encodes its six tail bytes (cellTailEncoders).
	cellTail cellTailRule
	// A flier takes the centre move without the entry word (R2-ENGINE-3834).
	cellMoveAir bool
	// cellMoveSkipsOrigin: a cell move whose target is (0,0) queues nothing.
	cellMoveSkipsOrigin bool
	// bookListsScrolls: the book shows a carried scroll at its spell's cell
	// (R2-ENGINE-766, R2-SESSION-229).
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
	// World state the form and the SAV carry; otherwise it is a
	// cache a LOAD derives from the worn items.
	itemSpeedState bool
	// mapRuntimeIDs: a map-placed unit or structure carries this base plus
	// its map id, and the allocator gives the ids below the base
	// (R2-ENGINE-950, R2-ENGINE-857); zero gives every object the lowest
	// clear id of the whole space (SAV-1368).
	mapRuntimeIDs uint32
	// keepsEmptyShopPlaces: a sold-out map Shop entry stays on its shelf at
	// count 0 (R2-ENGINE-6886, R2-ENGINE-6941).
	keepsEmptyShopPlaces bool
	// innKillsWait: a kill for an inn quest counts at the building pass, in
	// the order of arrival (R2-ENGINE-6525).
	innKillsWait bool
	// A departing player releases taken quests, leaving the offers on their timer (R2-ENGINE-5079).
	innContractEnd leaveWay
}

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

// MapRuntimeIDs is the base of the ids map-placed objects carry in the game
// of dialect d; zero where they take the allocator's.
func (d ScriptDialect) MapRuntimeIDs() uint32 { return newGameProfile(d).mapRuntimeIDs }

func (d ScriptDialect) KeepsEveryGroup() bool { return newGameProfile(d).keepsEveryGroup }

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
				manualManaTries:            3,
				fogOwners:                  fogOwnersByAlliance,
				groupRoute:                 groupRouteProfile{},
				creatureAim:                firstGameCreatureAim,
				suppressedRewards:          false,
				marksHandOver:              false,
				allied:                     relationLocked,
				tracesOnceOnly:             false,
				returnFirstSkill:           0,
				selfMark:                   selfMarkPlayers,
				fillsEmptyCreatureBook:     false,
				deathRollAt64:              false,
				deathItemRoll:              false,
				areaKeepsCredit:            false,
				sessionSacks:               firstGameSessionSacks,
				scrollReplacesUnstarted:    false,
				tickClock:                  sessionTickClock,
				buildingCasters:            firstGameBuildingCasters,
				temporaryCasterHealth:      30,
				outposts:                   false,
				groupOutpostAction:         true,
				scriptOps:                  firstGameOps,
				dialect:                    ScriptROM1,
				holdsScriptState:           false,
				objectives:                 objectivesOwn,
				dropsEmptyScript:           true,
				scriptSeed:                 92,
				activity:                   activityByCovers,
				formHoldsConstructedGroups: false,
				nativeEffectDriver:         false,
				movers:                     moversBuilt,
				cellPlanes:                 cellPlanesKeptWhenHeld,
				nativeObjects:              false,
				nativeTargetOrders:         false,
				buildings:                  firstGameBuildings,
				sessionLeave:               placeSearch{},
				signedMapIDs:               false,
				blowRelation:               blowRelationBoth,
				bookWalkNoFallback:         false,
				retreatMode:                retreatModeUniform,
				fleeSightExtra:             0,
				fleeTeleports:              false,
				cellMoveRetries:            false,
				fleesUnderStone:            false,
				savedRangesStand:           false,
				endsBegunUnderStone:        false,
				everyPointerUsable:         false,
				churchSaves:                true,
				keepsSuppressedAcquirer:    false,
				healArm:                    healArmHumanUnits,
				orderedSelfCast:            false,
				castSight:                  castSightAsked,
				choiceReach:                choiceByFootprint,
				autoCastDefault:            autoCastDefaultTargets,
				computerShield:             shieldNone,
				bareFloorIsMaximum:         true,
				manaReserve:                playerReserve,
				deriveFallenOnReturn:       false,
				computerHealOwnSide:        false,
				spareMageTypes:             nil,
				decayWalk:                  sessionDecayWalk,
				decay:                      decayLadder{endsEvery: true},
				keepsCastRetain:            false,
				keepsEveryGroup:            false,
				residueOverBookCasts:       false,
				idleCompletion:             0,
				cellTail:                   cellTailLegacy,
				cellMoveAir:                false,
				cellMoveSkipsOrigin:        true,
				bookListsScrolls:           false,
				blow:                       firstGameBlow,
				skillAward:                 firstGameSkillAward,
				orders:                     orderProfile{},
				diary:                      diaryWindowed,
				diaryCountCap:              0,
				sessionFields:              false,
				cellEntries:                false,
				itemSpeedState:             true,
				mapRuntimeIDs:              0,
				keepsEmptyShopPlaces:       false,
				innKillsWait:               false,
				innContractEnd:             seatReplaced,
			}
		}},
		rowtable.Row[func() gameProfile]{Name: "rom2", Value: func() gameProfile {
			return gameProfile{
				spellGame:                  rules.SpellGameSecond,
				manualManaTries:            2,
				fogOwners:                  fogOwnersByRelation,
				groupRoute:                 secondGameGroupRoute,
				creatureAim:                secondGameCreatureAim,
				suppressedRewards:          true,
				marksHandOver:              true,
				allied:                     relationLocked | relationVision,
				tracesOnceOnly:             true,
				returnFirstSkill:           1,
				selfMark:                   selfMarkComputerUnits,
				fillsEmptyCreatureBook:     true,
				deathRollAt64:              true,
				deathItemRoll:              true,
				areaKeepsCredit:            true,
				sessionSacks:               secondGameSessionSacks,
				scrollReplacesUnstarted:    true,
				tickClock:                  nativeTickClock,
				buildingCasters:            secondGameBuildingCasters,
				temporaryCasterHealth:      0,
				outposts:                   true,
				groupOutpostAction:         false,
				scriptOps:                  secondGameOps,
				dialect:                    ScriptROM2,
				holdsScriptState:           true,
				objectives:                 objectivesInBank,
				dropsEmptyScript:           false,
				scriptSeed:                 901,
				activity:                   activityByMask,
				formHoldsConstructedGroups: true,
				nativeEffectDriver:         true,
				movers:                     moversNative,
				cellPlanes:                 cellPlanesNative,
				nativeObjects:              true,
				nativeTargetOrders:         true,
				buildings:                  secondGameBuildings,
				sessionLeave:               secondGameSearch,
				signedMapIDs:               true,
				blowRelation:               blowRelationAreaGated,
				bookWalkNoFallback:         true,
				retreatMode:                retreatModeFlight,
				fleeSightExtra:             5,
				fleeTeleports:              true,
				cellMoveRetries:            true,
				fleesUnderStone:            true,
				savedRangesStand:           true,
				endsBegunUnderStone:        true,
				everyPointerUsable:         true,
				churchSaves:                false,
				keepsSuppressedAcquirer:    true,
				healArm:                    healArmNoUnit,
				orderedSelfCast:            true,
				castSight:                  castSightUnasked,
				choiceReach:                choiceByAnchor,
				autoCastDefault:            autoCastDefaultFull,
				computerShield:             shieldAfterCandidateHeal,
				bareFloorIsMaximum:         false,
				manaReserve:                fixedReserve,
				deriveFallenOnReturn:       true,
				computerHealOwnSide:        true,
				spareMageTypes:             secondGameSpareMageTypes,
				decayWalk:                  nativeDecayWalk,
				decay:                      decayLadder{heroFloor: true},
				keepsCastRetain:            true,
				keepsEveryGroup:            true,
				residueOverBookCasts:       true,
				idleCompletion:             1,
				cellTail:                   cellTailTargeted,
				cellMoveAir:                true,
				cellMoveSkipsOrigin:        false,
				bookListsScrolls:           true,
				blow:                       secondGameBlow,
				skillAward:                 secondGameSkillAward,
				orders: orderProfile{
					turnsAtSwing:         true,
					attackCutsLoadedTurn: true,
					parksAtRest:          true,
					standGroundScore:     true,
					primaryCells:         true,
					supportOrder:         true,
					collect:              collectAtPass,
					keepsWaitingScroll:   true,
					silentNoSack:         true,
					attackRegroup: attackRegroupRule{
						vetoRegroup:       true,
						attachLeaveStates: []uint8{actorStateDefend, actorStateFollow, actorStateAcquire, actorStateRetreat, actorStatePickupComplete, actorStateSupport},
						moveGroupLeaves:   true,
						leftOut:           attackLeftOutShortMage,
					},
				},
				diary:                diaryServerKeyed,
				diaryCountCap:        secondGameDiaryCountCap,
				sessionFields:        true,
				cellEntries:          true,
				itemSpeedState:       false,
				mapRuntimeIDs:        0x6000,
				keepsEmptyShopPlaces: true,
				innKillsWait:         true,
				innContractEnd:       playerLeaves,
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

// RewritesBooksAfterLoad reports a game whose first tick after a LOAD
// rewrites the local player's books.
func (w *World) RewritesBooksAfterLoad() bool { return !w.game.savedRangesStand }

// NativeMovers reports a World whose actors hold no Mover record, so a SAVE
// writes no constructed mover byte for a body the World no longer holds.
func (w *World) NativeMovers() bool { return w.game.movers == moversNative }

// KeepsCastRetain reports whether a SAVE keeps the retain flag of a manual
// walk's armed cast order.
func (w *World) KeepsCastRetain() bool { return w.game.keepsCastRetain }

// KeepsEveryGroup reports whether a unit stays in every group that lists it.
func (w *World) KeepsEveryGroup() bool { return w.game.keepsEveryGroup }

// ResidueOverBookCasts reports whether a SAVE holds the order residue of an
// actor with a current book cast too.
func (w *World) ResidueOverBookCasts() bool { return w.game.residueOverBookCasts }

func (w *World) IdleCompletion() uint32 { return w.game.idleCompletion }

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
