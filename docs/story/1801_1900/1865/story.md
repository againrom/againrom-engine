# The map editor's MCP server does every map action the window does

## Result

An MCP client of the map editor can now do the map actions that only the window did: draw a trap area, lay and
take away bridges, paste a copy into another open map, add a global, turn the texts inside the map switch, extend
or fold the map's script, search the map's objects and start a test play with a chosen party. A trigger written
through MCP can start a dialogue file and name a global by its name. Each edit is one undo step, and a call the
window would refuse is refused in the window's words with the map unchanged.

## Authority

- Owner, priority: «Вообще поверхность mcp должна быть не менее чем сам редактор
  и даже гибче, где человеку как раз трудно».
- Standing rulings: every edit goes through the one command table; one builder per kind; the map editor has
  focused tests only, at 1920x1080.
- Census rows closed as typed calls: 6, 7, 15, 20, 38, 48, 55, 57, 69 (`review/mcp-parity-census/RESULT.md`, group 4).

## Rules

1. add_record with an area adds the traps the trap area drag adds over those cells, as one trap set.
2. paint with plane bridge lays bridges as the Bridge brush's left button does and takes them away as its right.
3. paste_into_map pastes a copy of the map shown into another open map as one edit of that map and shows it.
4. add_global adds the global the wizard's New global adds and names it; a map outside a mod is refused.
5. set_texts_inside sets the switch with no undo step; an original map is refused unless extend extends it.
6. fold_script extends or folds the script as the script form question does; a move the form refuses is refused.
7. write_trigger takes a dialogue file's name and a global's name as text; a name the wizard refuses is refused.
8. search answers the search field's hits for a text, each with the record or group it selects.
9. test_play plays as Test play, its notice and the party window's Start do; the map and its history stay.
10. Each edit above is one undo step, and a refused call leaves the map as it was.

## Code

| kind | its one builder | change |
|---|---|---|
| command rows | `editorCommandRows`, `editorReaders` | rows add_global, set_texts_inside, fold_script, paste_into_map, test_play; reader search |
| record add | `commandAddRecord`; trap record `trapAreaRecord` | drag and add_record area share it; power asked through `castOfferWith` |
| global add | `commandAddGlobal`; `heldGlobals`, `addedGlobal` | the wizard's New global and add_global share the adder and the find |
| script form | `commandScriptForm`; switch `commandSetTextsInside` over host `SetTextsInside` | the File menu calls the switch row; archtest lists `SetTextsInside` |
| paint stroke | `commandPaint`, `decodePaint` | plane bridge is `BrushPlaneBridge`, value 1 or 0, as the drag builds it |
| paste | `clipOf` (split from `decodeCopyRecords`), `commandPaste`, `ShowOpenMap` | copy_records and paste_into_map share the copy |
| trigger parameters | `commandWizardRow`, `wizItemTakes`, `wizardTextParam`; `wizardNode` | text at a dialogue or global parameter; the two `a.dialog` rows by source |
| test play, search | `testPlay`, `askTestParty`, `testPartyKeep`, `testPartyGo`; `searchHitsOf` | the window's route with the call's choices; the field's hits of a text |

No second builder: each tool calls the function the window's route calls; `fieldState` stays the one field encoder.

## Proof

| test | rules |
|---|---|
| `TestAddRecordToolAddsTheTrapAreaTheDragAdds` | 1, 10 |
| `TestPaintToolLaysABridgeAsTheBridgeDragDoes` | 2, 10 |
| `TestPasteIntoMapToolPastesIntoAnotherOpenMap` | 3, 10 |
| `TestAddGlobalToolAddsTheGlobalTheWizardAdds` | 4, 10 |
| `TestSetTextsInsideToolTurnsTheSwitchAsTheFileMenuDoes` | 5, 10 |
| `TestFoldScriptToolMovesTheTriggersAsTheQuestionDoes` | 6, 10 |
| `TestWriteTriggerToolTakesADialogueNameAndAGlobalName` | 7, 10 |
| `TestSearchToolReadsTheSearchFieldsHits` | 8 |
| `TestTestPlayToolPlaysThePartyTheWindowWouldStart` | 9 |

Each fails on base 6d339c865; the review report has the lines.

Release tests at the release: none.

## Open debt

- Mod window pages as whole-page data and the bulk tools: later stories of the census (groups 3 and 5).
