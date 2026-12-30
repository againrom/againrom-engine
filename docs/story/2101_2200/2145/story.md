# A mod remembers a hunt

## Result

A player can track a hunt on the map and collect the reward in town.
Loading a saved fight brings back the count. The next mission starts a fresh hunt.
Each permanent hero can also keep a separate record across missions.

## Authority

- Owner: A mod declares private values for a mission, a campaign or a permanent hero.
- Owner: A command takes effect at once. A later refusal leaves earlier commands in force.

## Rules

1. A mod can declare up to 64 names apart from its settings. Each value starts at its declared default.
2. Loading a mission restores current values. Retrying restores the values at entry.
3. Victory carries campaign and hero values forward and clears the mission count.
4. An absent companion keeps his values. A fallen hero on the map keeps them while his body remains.
5. A town save keeps values that still fit after an update. A choice follows its key.
6. Machines in a network game agree after a write. A joining player receives the current values.
7. Events and town presses write at once. A refusal stops the function and preserves earlier writes.
8. Reads show the start of the function. The next handler sees a write even in the same tick.
9. A map line can follow whole mission seconds. In a campaign town the time is zero.
10. Drawing and map presses cannot write memory. A town button can pay for one completed hunt.
11. The check names bad declarations, literal writes outside the rules and commands in drawing helpers.
12. The editor keeps the declaration file with the mod through saving, copying and packing.

## Code

| kind | its one builder | change |
|---|---|---|
| declarations | `pkg/mod/settings.go` parseSettings | Read the scopes and bounds of memory |
| files | `pkg/mod/kinds.go` dataKinds | Hold the file in the project and the fixed tree |
| mission values | `pkg/sim/livesettings.go` setLive | Store differences from defaults in field order |
| campaign values | `pkg/game/modtown.go` setCampaignValue | Carry private rows by member and name |
| mission save | `pkg/game/modstate.go` captureLive | Record private values by name and actor |
| actions | `pkg/modrt/action.go` acting | Admit three writes in events and town presses |
| script input | `pkg/modrt/state.go` stateOf | Read the shared or individual values of the calling mod |
| source checks | `pkg/modrt/pagecheck.go` drawChecks | Follow fills, presses and event helpers |

## Proof

| test | rules |
|---|---|
| `TestModStateLives` | 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11 |
| `TestOrcHuntCampaign` | 2, 3, 7, 10 |
| `TestTrainingAdmissionLimitsAndPrecedence` | 10, 11 |
| `TestScriptFieldsMatchGuide` | 8, 9 |
| `TestSaveModKeepsManifestAPI` | 12 |
| `TestEveryDraftedKindRowIsReadByEachReader` | 12 |
| `TestFixedTreeEveryKindPacksAndKeepsBytesAndDigest` | 12 |

Release tests at the release: none.

## Open debt

- Story 2143 opens writes from a press on a page of a map through a mission order.
