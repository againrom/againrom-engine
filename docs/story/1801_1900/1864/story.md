# The map editor's MCP server reads and changes a mod's missions, graph and hand-outs as data

## Result

An MCP client of the map editor reads every mission of the open mod with its number, kind, key, map, links,
landing and party, and the campaign graph as the Graph page draws it, as nodes and edges. It writes several
fields of one mission at once as one undo step, renumbers, reorders and moves missions in the graph, relinks
them, removes them after the window's question, adds every map of a folder, edits or adds hand-outs in towns
and publishes the mod. A change the window refuses is refused in its words and changes nothing.

## Authority

- Owner, priority: «Вообще поверхность mcp должна быть не менее чем сам редактор и даже гибче, где человеку как
  раз трудно».
- Owner (story 1862): «в mcp должны быть тулы чтобы переопределять какую миссию заменяет или куда встраивается
  карта в мод. Особенно чтобы это потом на графе было видно».
- Standing rulings: every edit goes through the one command table; one builder per kind; focused tests only.
- Census rows 86, 88, 89, 92, 94, 97-100 (`review/mcp-parity-census/RESULT.md`, group 2).

## Rules

1. mod_missions lists each mission row with key, map, kind, number, after, successor, landing, party, and the graph.
2. The graph mod_missions gives is the Graph page's own: the same nodes, marks, picks and edges.
3. write_mission sets several fields of one row as one edit; one undo takes them all back.
4. The saved mod loads in the game's mod reader with the fields write_mission set.
5. A field the Missions page does not offer the row, or shows as a line, is refused; so is a change it refuses.
6. A refused write leaves the mod and the undo history as they were, the fields before it included.
7. move_mission renumbers a mission or puts an added one at another graph place; mod_missions shows it.
8. link_missions unlinks or relinks a mission's successor and sets a guest's after; the graph shows it.
9. remove_mission asks the reconnect question first; confirmed, by the tool or W's confirm, removes that mission.
10. confirmed with no question pending for that mission, or for publish, is refused.
11. add_maps_from_folder adds every map of a folder as drafts and names them.
12. write_handout and write_town_offer set several fields of a hand-out, or add one to a town, as one edit.
13. publish_mod asks to save or to replace first and writes the packed mod when confirmed.

## Code

| kind | its one builder | change |
|---|---|---|
| typed editor command | `editorCommandRows`, `editorReaders` | eight window rows (`modMissionCommands`) and the reader `mod_missions` |
| campaign graph data | `modGraph` over the host's `CampaignGraph` | `graphData` writes the page's own reader as data |
| mission row write | `writeMissionRow` over `editPackageField`, `editModControl`, `editCampaignField` | `routeMission` (place_mission) and `WriteModMission` share it; `keepChosenRow` frames both |
| campaign field | `editCampaignField` (split from `setCampaignField`, body unchanged) | `setCampaignField` and the row write share it |
| hand-out write | `editHandoutPick` (split from `setHandoutField`) | `setHandoutField` and `WriteModHandout` share it |
| window question | `askModQuestion`, the one reader `modPending`, `modAsks` | a mission tool's question names its mission; W's confirm answers it there |
| field encoding | `modMissionRow`, `missionLanding` | state's missions and mod_missions share the row; the Missions page and the row share the landing |
| maps of a folder, publish | W's Add maps (`modAction`) and Publish (`commandSetModField`) | typed rows over W's route |

No second builder: every write reaches the window's own setters; `editsOver` reads a draft's campaign from it.

## Proof

| test | rules |
|---|---|
| `TestModMissionsGivesTheRowsAndTheGraphThePageDraws` | 1, 2 |
| `TestWriteMissionTwoFieldsIsOneUndoStep` | 3, 4 |
| `TestMissionToolsRefuseAndLeaveTheModUnchanged` | 5, 6, 10 |
| `TestMoveAndLinkMissionChangeTheGraphRead` | 2, 7, 8 |
| `TestRemoveMissionAsksBeforeItActs` | 9, 10, 11 |
| `TestWriteHandoutAndTownOfferAreOneStepEach` | 6, 12 |
| `TestPublishModAsksAndPublishes` | 10, 13 |

Each fails on base 0d7fe7f43 with `Unknown tool`; the review report has the lines.

Release tests at the release: none.

## Open debt

- Whole-page data tools, map-editor gaps and bulk tools: groups 3 to 5 of the census.
- The Add map form keeps its typed route through set_mod_field scope addmap; no whole-form tool.
- remove_mission confirmed matches the mission by the string the asking call used: a question asked with a
  map path is not answered by the row key, and the reverse (it refuses; nothing is lost).
- move_mission place names the mission by key only, while number and step also take the map path of a
  one-row map.
