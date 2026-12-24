# Second-game Outposts run their map action, and the Self mark is built

## Result

In the second game an Outpost whose map entry names an action runs that script action once when the map builds
it and once each time its group comes back, not once per returning member. On a map that opens the type-10 gate,
the units of a computer owner that is not allied or locked toward the Player named Self carry the reward mark at
the start, as summoned and raised units do, so their deaths pay nothing. The first game changes nothing a player
sees: its three rows still miss a carrier or a reading, which each row now names.

## Authority

- Owner: board card w-plan-div-close, «Всецело тратимся на» (divergence pass 3, big batches).
- Built: DIV-5103 (R2-ENGINE-4084, High / Medium; R2-ENGINE-1670 for the slot), DIV-4446 (R2-ENGINE-4044, High /
  Medium; R2-ENGINE-535; owner +0x2c read as the participant word, Medium).
- Narrowed, ROM1: DIV-5847 (AI-1296, Medium), DIV-037 (UNIT-224, High / Medium), DIV-5126 (MOVE-305, Medium).
- Narrowed, ROM2: DIV-4426 (R2-ENGINE-4089, Medium / Unknown), DIV-5510 (R2-ENGINE-4088, High / Medium; the owner's
  ignoring stays), DIV-4765 (R2-ENGINE-4064, High / Medium). Each row's Revisit condition says what is missing.

## Rules

1. In the second game an Outpost entry with flag 1 runs its action slot once at the build and once per return.
2. An entry without flag 1, or whose position is past the action array, runs no action.
3. The Outpost's action slot survives the World's byte form.
4. With the gate open, a computer owner's units whose byte toward Self has bits 0..2 clear take the reward mark.
5. A human owner's units, a shut gate or a map with no Player named Self take no mark.

## Code

| kind | its one builder | change |
|---|---|---|
| Outpost action | `pkg/sim/outpost.go:185` runOutpostAction, `structureuse.go:248` runSlotAction | slot data; Pointer runner shared |
| action slot of a position | `pkg/mapload/structureuse.go:54` actionSlot | taken out of the Pointer slots; Outposts use it |
| owner field (+0x2c) | `pkg/sim/playerparticipants.go:97` slotControl | read by the Self loop `selfmark.go:13`, run after the seat `pkg/game/missionentry.go:379` |
| cast and its carriers | `pkg/sim/creaturecast.go:320` dropCastApproach | none (DIV-5847 narrowed) |
| count reader | `pkg/sim/decaypass.go:119` decayDwellBody | none (DIV-037 narrowed) |
| Move reissue | `pkg/sim/walkrefresh.go:107` blockedVerdict | none (DIV-5126 narrowed) |
| recovery after LOAD | `pkg/game/savactoractions.go:302` importSavedActorActions | none (DIV-4426 narrowed) |
| executor move | `pkg/sim/cellentry.go:215` retryCellMoves | none (DIV-4765 narrowed) |

The Session row table (`pkg/sim/relations.go:140` relationIndex) is unchanged (DIV-5510 narrowed).

## Proof

| test | rules |
|---|---|
| `TestOutpostRunsItsActionAtBuildAndAfterEachReturn` (new) | 1, 3 |
| `TestOutpostsDecodeTheTypeTenEntries` (extended) | 2 |
| `TestOutpostTypeTenPassBuildsOneOutpostPerComputerGroup` (extended) | 4, 5 |
| `TestSecondMissionOutpostSavesNothingAndLoadsEmpty` (extended: hostile knights, session entry) | 4, 5 |

Release tests at the release: none names either builder; a second-game release test that starts a map with flag-1
type-10 entries or a Player named Self reaches them.

## Open debt

- DIV-037, DIV-5126: a carrier or reading each row names, or the runs the claims name.
- DIV-4426, DIV-5510, DIV-4765: the carriers each row names; DIV-4765 waits for its row's consolidation.
- DIV-5103: the operations shipped maps attach to flag-1 entries are unread; DIV-4446: the hosted-map run.
- Owner-accepted, no debt: DIV-5847.
