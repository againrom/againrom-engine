# The map editor's MCP server reads and sets every page of the mod window

## Result

An MCP client of the map editor can read every page of the mod window as the page shows it: its fields, rows,
choices and buttons. It can set any field, add and remove rows, press the page's buttons, work the Graph page's
missions, picks and add-map form, and save, publish, open, unpack or close a mod. Each set is one undo step, and
a value the page refuses is refused in the page's own words with the mod unchanged. Only the system folder and
file windows stay with a person; the client names the path instead.

## Authority

- Owner, priority: «В мод окне есть другие возможности, типа добавления персонажей, почв и тд. Для всего этого
  нужны тулы в первую очередь. Вообще поверхность mcp должна быть не менее чем сам редактор и даже гибче».
- Owner: «MCP расширяем если каких то тулов нет».
- Standing rulings: every edit goes through the one command table; one builder per kind; the map editor has
  focused tests only, at 1920x1080.
- Census rows closed as typed calls: 73-76, 79-81, 87-89, 91-146 (`review/mcp-parity-census/RESULT.md`).

## Rules

1. mod_fields of a scope answers its page's fields: key, kind, value, choices, enabled, the row each stands in.
2. set_mod_field sets a field as the page does, and the game's mod reader loads the saved value.
3. A value the page refuses is refused in the page's words; the mod and the undo history are unchanged.
4. Add then Remove through set_mod_field adds a row and takes it away again.
5. One set_mod_field is one undo step; undo restores the value before it.
6. The towns, companions, campaign.N, handout and addmap scopes set as their page or Graph form does.
7. folder, folder-open, newmod, closemod, unpack, output, source and map run headless through set_mod_field.
8. While the mod has unsaved changes, closemod is refused and the mod stays open.
9. A question the window asks first comes back as asks; the same key with value confirmed carries it out.
10. folder.pick, output.pick and open need a person's system window and are refused, naming the path field.
11. set_mod_field on the dialogues scope opens the dialogue window; an unknown key is refused.

## Code

| kind | its one builder | change |
|---|---|---|
| mod field set | `modSetField` (split from `modAction`), `commandSetMapField`, host `SetWorkspaceField` | `modAction` and `set_mod_field` share it; a leave is the result instead of the question |
| page fields | host `workspaceScopeRows` pages, `WorkspaceFields` | unchanged; read through the seam |
| field as data | `fieldState` (`pkg/ui/mapeditorcommandwindow.go`) | `state` and `mod_fields` share it; page fields add group, of, help, pick, choices |
| command rows | `editorCommandRows`, `editorReaders` | `set_mod_field` window row; `mod_fields` reader row |
| mod scopes | `pkg/ui/mapeditorcommandmodfields.go` over `modScopePages`, `activeModButtons`, `ModMapActions` | scope list, buttons that are no field, the decode |
| package keys | `packageWindowOnly` | `set_map_field` still refuses them and names `set_mod_field` |

No second builder: every set reaches the page's own `set` through `SetWorkspaceField`; no page logic is copied.

## Proof

| test | rules |
|---|---|
| `TestModFieldsSetEveryPageTheModReaderLoads` | 1, 2, 3 |
| `TestModFieldsAddThenRemoveARowOnThreePages` | 4 |
| `TestModFieldsSetIsOneUndoStep` | 5 |
| `TestModFieldsSetTheGraphScopesAndTowns` | 1, 3, 6 |
| `TestModFieldsReachThePackageKeysTheWindowKept` | 7, 8, 9, 10 |
| `TestModFieldsOpenTheDialogueWindow` | 11 |

Each fails on base 728ff8fde with `Unknown tool`; the review report has the lines.

Release tests at the release: none.

## Open debt

- Whole-page data tools, missions as data and bulk tools: later stories of the census.
- The bodies page is proved on the draft rows; its save needs an install's weapon table and bundle.
