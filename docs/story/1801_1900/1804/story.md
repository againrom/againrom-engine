# A mod's global variables work on second-game maps

## Result

A mod can declare global variables and use them on its second-game maps, as it does on first-game maps.
A trigger or a dialogue reply there compares, sets and adds to a global, and the values last for the campaign.
A new campaign starts at the declared values, and a lost or restarted mission drops its writes.
A won mission passes them on, a mission save keeps them, and a global the mod does not declare is refused.
The map editor offers the Globals page, the Dialogues page and the three wizard rows on such a map.

## Authority

- Owner: a mod's global variables for the second game, in the form of the first game (BACKLOG).
- DIV-5108 defines the first-game form; DIV-5421 the second game's.

## Rules

1. On a second-game map of a mod, a trigger and a dialogue reply read, set and add a declared global.
2. A new campaign starts at the declared values; a map outside a mod holds none.
3. A won mission passes its values to the next mission.
4. A lost, left or restarted mission discards what it wrote.
5. A second-game mission save with an extended script keeps the values, and LOAD gives them back.
6. The map check, the launch and the editor's Save refuse an undeclared global on a second-game map.
7. On a second-game map in a mod the editor offers the Globals page, the Dialogues page and the wizard rows.
8. The first game's globals are unchanged.
9. An extended second-game script keeps its instant slots, so a Pointer acts as on a plain map; its SAV loads.

## Code

| kind | its one builder | change |
|---|---|---|
| Script operation rows | `pkg/scriptprofile/ops.go` readGlobalRow, setGlobalRow, addGlobalRow | One row each, listed in both games' tables |
| Wizard rows and parameter kind | `pkg/ui/mapeditorwizard.go` opItems, `scriptprofile.AddressesGlobal` | Built from the rows; no change of code |
| Map check rule | `pkg/game/mapcheck.go` mapRules | The undeclared-global rule takes the second game |
| Editor row | `pkg/game/mapeditrow.go` editRows | The second game's row offers the Globals and Dialogues pages and the dialogue seam |
| Script compile | `pkg/mapload/script.go` compileScriptFrom | An interactive message carries its dialogue event in its own argument, for both games |
| Slot section | `pkg/sim/scriptslotbinary.go`, `pkg/sim/scriptbinary.go` unmarshalExtendedScript | An extended script keeps its instant slots; the slot section waits for the extended section that wraps it |
| Global carrier and store | `pkg/game/worldcarriers.go` seatModGlobals, carryModGlobals | Unchanged; the second game uses them |

## Proof

| test | rules |
|---|---|
| `TestGlobalsSecondGameTriggersAndReplyReadSetAndAdd` | 1 |
| `TestGlobalsSecondGameMissionSeatsTheInitials` | 2 |
| `TestGlobalsSecondGameWinCarriesToTheNextMissionAndRestartDiscards` | 3 |
| `TestGlobalsSecondGameLossAndRestartDiscard` | 4 |
| `TestGlobalsSecondGameSaveAndLoadKeepTheValues` | 5 |
| `TestGlobalsSecondGameUndeclaredIDIsRefused` | 6 |
| `TestSecondGameEditorOffersTheGlobalsOfItsMod`, `TestSecondGameDialogueReplyWritesAGlobalAction` | 7 |
| `TestSecondGameTriggerWizardOffersTheGlobalRowsInAMod`, `TestOpRowsCarryTheOldWordKeysAndRegisterSlots` | 1, 7 |
| first-game `TestGlobalsMillSaveAndLoadKeepTheValues`, `TestGlobalsCampaignLossAndRestartDiscard` | 8 |
| `TestExtendedSecondGameScriptKeepsItsPointerSlots` | 9 |

Release tests at the release: none.

## Open debt

- A fixture second-game save loads with a runtime id section the saved World lacks; the test compares play.
- No installed second-game mod map is played with a global; no release witness.
