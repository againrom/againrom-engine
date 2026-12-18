# The map editor starts on the Maps window and opens maps and mods from it

## Result

Started with its MCP server, the map editor shows the Maps window in the middle, as a start without
the server does, and the server connection window opens in the top right corner. The connection
window copies a chosen row with Ctrl+C and closes on its button. The Maps window has a Mods block
after the map blocks, and one click on a mod opens it. The File... button opens either a map or a mod,
a folder, its manifest or a packed mod.

## Authority

- Owner: «при запуске если есть MCP сервер, то показывается это окно. хочется его убрать в угол по
  умолчанию, а в центре показывать окно Карты (как без сервера).»
- Owner: «добавить блок Моды, чтобы открыть их. Далее можно через Файл... открыть как карту, так и
  мод».

## Rules

1. Started with its MCP server, the editor shows the Maps window in the middle as without the server.
2. The server connection window first opens in the top right corner of the area below the toolbar.
3. The connection window lists its rows, chooses a row on a press, copies it with Ctrl+C and closes.
4. The Maps window lists the Mods block after the new-map sizes and the single- and multiplayer maps.
5. The Mods block lists the mods the mod window's start screen lists; a press opens that mod.
6. The Maps window's File... button opens a map or a mod, a mod folder, its manifest or a packed mod.

## Code

| kind | its one builder | change |
|---|---|---|
| server connection window | `pkg/ui/screens/mcpconnection.json` with `popupDesc.build` | description of the window and its rows |
| popup first place | `pkg/ui/mapeditorpopupstore.go` `centreCorner`, `cornerStand` | the top right place a window kind states |
| connection state | `pkg/ui/mapeditormode.go` `openServerReport`, `closeServer` | corner window beside the Map window |
| map picker blocks | `pkg/ui/mapeditorwindow.go` `catalogRows` and `catalogBlocks` | the Mods block as data of the one block builder |
| mods list | `pkg/game/mapeditormodstart.go` `openableMods`, seam `InspectionModList` | one list for the start screen and the Mods block, read when the window opens |
| open-mod command | `pkg/ui/mapeditormod.go` `openMod` | the folder-open command with the mod window shown |
| File... question | `pkg/ui/mapeditorpath.go` `openAnyQuestion`, `openChosenPath` | map or mod answer by the path's extension |
| texts | `pkg/words/text/{en,ru}/strings.toml` | Mods heading, File... window and prompt words |

## Proof

| test | rules |
|---|---|
| `TestMapEditorStartWithTheMCPServerKeepsTheMapWindowCentred` | 1, 2, 3 |
| `TestMapEditorMapsWindowListsModsAndFileOpensAMapOrMod` | 4, 5, 6 |
| `TestMCPConnectionPanelCopiesTheSelectedRowValue` | 3 |
| `TestMapEditorReportButtonTellsTheCheckReportFromOtherLists` | 3 |
| `TestMapEditorMapListSplitsSingleAndMultiplayerMaps` | 4 |

Release tests at the release: none.

## Open debt

- none

