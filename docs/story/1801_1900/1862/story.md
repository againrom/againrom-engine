# The map editor's MCP server reads and writes dialogues and works the mod window

## Result

An MCP client of the map editor can list a mod's dialogues with the triggers that start them, read a whole
dialogue as data and write it back: lines, replies, speaker, hero variants, once marks and links to actions.
It can create a mod, add maps, change which campaign mission a map replaces or which mission a guest follows,
see it on the Graph page, turn the mod window's pages, set any popup field and press any button. Create with a
map open adds the map as a draft. In the dialogue window, Enter in a drop-down only closes it.

## Authority

- Owner, high priority: «в высоком приоритете».
- Owner: «MCP расширяем если каких то тулов нет».
- Owner on Create with an open map: «Как рекомендуешь» (a draft, the Missions page, the key by `RecordKey`).
- Owner: «в mcp должны быть тулы чтобы переопределять какую миссию заменяет или куда встраивается карта в мод.
  Особенно чтобы это потом на графе было видно».
- Standing rulings: every edit goes through the one command table; one builder per kind; the map editor has
  focused tests only, at 1920x1080.

## Rules

1. write_dialogue then read_dialogue answers the same nodes: texts by language and hero variant, once, mark, do.
2. A dialogue the tools write is saved into the mod, and the game's mod reader loads the mod with it.
3. dialogues lists each dialogue with its node count and the triggers and actions that start it.
4. write_dialogue on an existing name replaces it in place; every trigger that started it still starts it.
5. delete_dialogue of a started dialogue is refused, naming each trigger and its starting actions.
6. new_mod creates a mod in the mods folder; the folder's reader lists it.
7. add_map_to_mod makes a guest or replacing mission of a mod map or a map file; the saved mod reads clean.
8. press and set_popup_field work a popup as clicks and typing do; only apply writes a dialogue draft.
9. mod_page shows a page of the mod window; state names the page shown and the pages.
10. Enter in an open drop-down of the dialogue window closes it with its choice and writes nothing.
11. Cancel discards the dialogue draft; reopening the dialogue shows the stored one.
12. The mod window shows the chosen mission's key as a field with the mod reader's check.
13. Create with a map open puts the map into the new mod as a draft no row names and shows the Missions page.
14. Add open map keys its mission by the map's name and copies no map the mod already holds.
15. place_mission sets the mission a replacement replaces, a guest's after and number, or takes it to a draft.
16. place_mission is checked as the game's mod reader checks the rows; a refusal changes nothing.
17. After place_mission the Graph page shows the mission at its new place; state lists each map's kind and place.
18. A moved mission keeps its key, and a save waiting for a moved guest finds it at its new number.
19. place_mission leaves the dialogue files of the moved mission as they were; the open map's are never written there.

## Code

| kind | its one builder | change |
|---|---|---|
| dialogue write, delete | `commandWriteDialogue`, `commandDeleteDialogue`; host `WriteDialogue`, `RemoveDialogue` | window and MCP both; refusal names `Mill (#5)` from `DialogueUsers` |
| dialogue as data | `dialogueFromArgs`, `dialogueToArgs`, `onceMarks` | new reply rows through `commandWizardRow` and `rowsPlan`, the wizard's plan |
| popup controls | `windowControls`, `windowFields`; `keyEnter` drop-down branch | `press`, `set_popup_field` click through `Pointer`; Enter chooses in the dialogue window |
| mod window routes | `modAction`, `turnModPage`, `addFolderMaps` | `new_mod`, `add_map_to_mod`, `mod_page`; Add maps also takes one map file |
| package fields | `editPackageField`, `editMissionKey`, `mod.ValidRecordKey` | field `key` of the chosen row, the reader's pattern, unique in the mod |
| mission row | `makeMission` over `mod.MakeMission`, `editPackageField`, `editModControl` | Create drafts by `addOpenMap`; Add open map is `addOpenMap` then `makeMission` |
| mission place | `placeModMission` (`pkg/game/mapeditormodplace.go`), check `missionDraft` | `place_mission` and `state`'s `missions`: the page's make, field and Remove routes |
| mod graph | `CampaignGraph`, `campaignGraphOf` | unchanged; it reads the draft rows `missionDraft` admits |

Mission key: a field, not derived from the number. A save names a waiting guest by mod and key and adopts its
changed number (`adoptChangedGuests`), so a key that followed the number would lose those saves.

Dialogues of a placement: the held dialogues are the open map's, so `routeMission` syncs the row alone and leaves
the chosen row's dialogue folder be; the open map's own sync comes after the edit, with its own row chosen.

## Proof

| test | rules |
|---|---|
| `TestDialogueToolsWriteAndReadADialogueTheModLoads` | 1, 2, 3 |
| `TestWriteDialogueReplacesAStartedDialogueInPlace`, `TestDeleteDialogueIsRefusedWhileATriggerStartsIt` | 3, 4, 5 |
| `TestNewModToolCreatesAModTheReaderLists`, `TestAddMapToModToolMakesGuestAndReplaceMissions` | 6, 7 |
| `TestPressAndSetPopupFieldWorkTheDialogueWindow` | 8 |
| `TestModPageToolTurnsTheModWindowPage` | 9 |
| `TestEnterInADialogueDropdownOnlyClosesIt` | 10 |
| `TestCancelDiscardsADialogueDraft` | 11 |
| `TestMissionKeyIsAFieldWithTheReadersCheck` | 12 |
| `TestNewModWithAMapOpenAddsTheMapAsADraft` | 13, 14 |
| `TestPlaceMissionMovesAReplacementTheGraphShows` | 15, 16, 17 |
| `TestPlaceMissionMovesAGuestThatKeepsItsKey` | 15, 16, 17, 18 |
| `TestPlaceMissionKeepsTheMovedMissionsDialogues` | 19 |

Release tests at the release: none.

## Open debt

- `write_trigger` takes integer parameters only, so a trigger that starts a dialogue file is made in the window.
- A language map (`maps/{lang}/x.alm`) is offered make buttons that refuse it; `place_mission` refuses it too.
