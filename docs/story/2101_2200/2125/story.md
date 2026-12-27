# An assistant works the whole editor by 19 commands

## Result

An assistant now opens, reads, changes and saves maps, mods and missions with the same
nineteen commands. It is told where an address can start and what stands under it. Every
change keeps the window's checks, its undo and its questions. The older command names are
gone, so an assistant learns one short list.

## Authority

- Owner: «Доделывай mcp», «generic > specific; часть тулов вообще выкинуть».
- Owner, board answer on the old names: «Перейти сразу, без старых имён».

## Rules

1. The list holds nineteen commands; any other name is an unknown tool.
2. State names the roots an address starts from and the keys that are heard.
3. A read of a root lists what stands under it; each row that has an address gives it.
4. A change at an address runs the command the window has, with its checks and undo.
5. A window question comes back with its choices; confirming answers that question only.
6. A verb that the read of an address does not name is refused with the verbs it does name.
7. An argument that the address already names is refused.
8. The editor window looks and behaves as before, in both games.
9. A text argument given empty is refused by name; one left out keeps its meaning.

## Code

| kind | its one builder | change |
|---|---|---|
| address | `pkg/ui/mapeditorcommandtargets.go` | one table of addresses and their verbs |
| tool list | `pkg/ui/mapeditormcp.go` `editorTools` | 19 rows, the other names removed |
| command body | the command bodies of `pkg/ui` | the table calls them, none is copied |
| asset kinds | `pkg/game/modassetimport.go` | the reader of the asset root asks the import |

## Proof

| test | rules |
|---|---|
| `TestEveryStateRootNamesWhatStandsUnderItInBothGames` | 2, 3, 6, 7 |
| `TestEveryReadRowCarriesItsAddressAndARefusalNamesTheVerbs` | 3, 6, 9 |
| `TestEditorMCPKeyRowsHaveNoTools` | 1 |
| `TestEveryMapAddressReadsAsAFormInBothGames` | 3, 4 |
| `TestMissionToolsRefuseAndLeaveTheModUnchanged` | 4, 5, 6 |
| `TestCopyModMapsReplacesAHeldSpeakerPictureOnlyWhenAsked` | 4, 5 |
| `TestMapEditorCommandEditsMatchTheWindowRoutes` | 4, 8 |

Release tests at the release: none.

## Open debt

- Text replacement covers the same sources as before; a later story widens it.
- Copying a region between mods has no command yet; a later story adds it.
