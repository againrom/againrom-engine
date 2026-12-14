# A loaded first-game save prices the ground from the map, and a counted Group stays asleep

## Result

In the first game, loading a save now prices every cell and sets its height from the map the mission came
from, as the original does: ground that play cracked or cleared before the save reads its map price again
after the load. A save the engine wrote earlier still loads, its old price records read and set aside. A
Group the mission script only counts is no longer woken at mission start; a Group the script orders, tests
by position or names through one of its units still is. The second game does not change.

## Authority

- Owner: «Всецело тратимся на» (divergence closure pass 3); cards s-dc-3096, s-dc-2896.
- `TERR-238` (High): the world constructor fills four 64 KiB planes and no fifth.
- `TERR-PASS-053` (High): the save holds the static and dynamic planes; cost and height are not saved.
- `SAV-LOAD-057` (High): a LOAD builds the terrain from the map, ingest included, then applies the saved Blocks.
- `AI-452` (High / Medium): the binder stores Group `+0x48` = 1 through resolved references; its second record
  pass, the checks (`TRIG-BIND-010`), stores only when the record's opcode is not 1.
- `DIV-3096`: closed. `DIV-2896`: narrowed to records the binder leaves unbuilt.

## Rules

1. A first-game LOAD takes every cell's cost and height from the map's constructor planes, then the saved Blocks.
2. A SAVE writes no cell cost; an older engine SAV's cost rows and Cell-record costs load and are not applied.
3. The cell planes are four planes and the cost table; the older five-plane form loads to the same World.
4. No cell refuses a new cell record for want of a known cost.
5. In the first game a group-count check (opcode 1) marks no Group `+0x48`; every instant and other check does.
6. The second game's Group marks and cell planes do not change.

## Code

| kind | its one builder | change |
|---|---|---|
| LOAD terrain plane rebuild | `pkg/game/originalcellplanes.go:17` importOriginalCellPlanes, `pkg/sim/cellplanes.go:29` CellPlanes | unchanged: install cost and height under the Blocks |
| LOAD plane residue reader | `pkg/game/worldcarriers.go:634`, `pkg/game/currentplaneresidue.go:164` | applies Static and Dynamic only |
| SAV plane residue producer | `pkg/game/currentplaneresidue.go:115`, `pkg/game/savactioncurrent.go:356` | writes no cost row, no Cell cost list |
| cell planes | `pkg/sim/savedcellplanes.go:14` SavedCellPlanes | fifth plane retired; every cost read as held |
| World byte form | `pkg/sim/savedcellplanes.go:178` append, `:190` splitSavedCellPlanes | four planes; reads the five-plane form |
| cell record | `pkg/sim/savedcellplanes.go:423` createSavedCell | no unknown-cost refusal |
| script profile | `pkg/scriptprofile/profile.go:125` UnmarkingCheck | first game 1, second game 0 |
| Group record, binder marks | `pkg/sim/carriers.go:238` scriptNamedGroups, `:167` constructedGroup | skips the unmarking check |

The script compiler (`pkg/mapload/script.go:409` compileScriptFrom) is unchanged: its checks are the second pass.

## Proof

| test | rules |
|---|---|
| `TestAnOlderCellPlaneFormLoadsWithoutItsFifthPlane` (new) | 3 |
| `TestCurrentPlaneResidueYieldsToOrdinaryCellAndBlockEdits` (extended: older leaf, installed cost) | 1, 2 |
| `TestSavedCellState1115OriginalDoorsConstructorDeletionNativeContinuation` (extended) | 1 |
| `TestSavedCellPlanes1115FixedWireDetachedAtomic`, `...NativeConsistencyIsAtomic` (four planes) | 3 |
| `TestSavedCellPlanes1115ExplicitTailNodesAndAtomicImport`, `...FirstNativeTailNode...` | 4 |
| `TestAnUnnamedGroupDecidesOnlyWithAPartyUnitNear` (extended) | 5, 6 |
| `TestProfilesHoldTheEnginesLimits`, `TestExtendedProfileHoldsTheOwnersLimits` | 5, 6 |
| `TestGroupWordsRecord` (second-game hashes unchanged) | 6 |

Release tests at the release: `TestReleaseCellPlanesSurviveSaveColdLoadAndTicks` (rewritten to rule 1),
`TestReleaseMissionStartPlanesAgainstTheRestartSlots`, `TestReleaseOriginalCellPlanes1115NativeContinuation`,
`TestReleaseMissionStartGroupAIIsTheConstructors`, and every first-game release test that compares a World before
SAVE with its cold LOAD.

Replays and the world hash, first game: every World with cell planes hashes differently (the form is 65536 bytes
shorter). A replay changes after a LOAD where a route or step crosses a cell whose cost play changed. A Group
named only by group-count checks no longer counts all members active, so its decisions and the hash can change from
mission start; the installed maps were not censused for such Groups. Second game: no change.

## Open debt

- `DIV-2896`: an unbuilt record's resolved references; waits on a claim of the binder's resolution order.
