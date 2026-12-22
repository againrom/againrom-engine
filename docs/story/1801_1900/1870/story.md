# The map editor's MCP server reads and writes the install files page and imports a mod's files

## Result

An MCP client of the map editor reads the install files page of the mod window whole: every game file the
mod replaces, and the game files the page lists by its filter, which the read takes. It writes the page in
one call: replacements imported from files of the computer and replacements dropped, as one edit that one
undo takes back.

It imports a picture or a text into the mod's assets and moves a mod's old paths as the window does. A file
over one the mod already holds is never replaced without the window's question.

## Authority

- Owner, priority: «В мод окне есть другие возможности, типа добавления персонажей, почв и тд. Для всего этого
  нужны тулы в первую очередь. Вообще поверхность mcp должна быть не менее чем сам редактор и даже гибче»;
  «Да, все делаем» for the remaining groups.
- Standing rulings: every edit goes through the one command table; one builder per kind; focused tests only.
- Census `review/mcp-parity-census/RESULT.md`, rows 80, 95, 145 and 146, group 3d.

## Rules

1. read_files gives the held files and the listed game files as the page shows them; its filter is the page's.
2. write_files imports and drops replacements as one undo step the mod reader loads as read_files shows it.
3. A file over a held one is refused with the page's question; a refused call changes nothing, on disk or in the mod.
4. import_mod_asset makes the window's import in one undo step; a held name asks first and confirmed answers it.
5. move_old_files presses the window's Move old paths; unsaved changes are refused in the window's words.
6. The window's files page imports, drops and checks as before, its fields keyed by row.
7. Every page written whole is one row of one table, with the page's own add fields.

## Code

| kind | its one builder | change |
|---|---|---|
| page of rows, editor command | `ui.modRowPages`, `modPageReaders`, `modPageCommands` | files row; tools named by the page's name; a page's filter is its read's argument |
| row key | `ui.ModRowOf` over `ui.ModRowKind` | `Fields`: an id runs to its field, so a path keeps its dots |
| page row write | `WriteModPage` over `filesDraft` | draft extracted from `filesEdit`; `filesRows` kinds `install` and `held` |
| file import into a mod | `filesImport` (a `pageImport`) | the window imports it by `importModFiles` (asks), the write by `draftImport` |
| field check, save gate | `admitModField`, `modRowsGate` | unchanged; files has no save word, each file is checked at its import |
| confirmed answer | `confirmedFor` over `modAnswers` | `import_mod_asset` answers `import-replace` |
| typed editor command | `windowCommand` rows over `commandSetModField` | `import_mod_asset`, `move_old_files`; `modKeyNoted` serves them and `publish_mod` |
| page rows read | `modPageRows` | unchanged |

No second builder: the read is the one encoder over the page's own fields, every write is the page's own
edit, every import the page's or the window's import, and the asset keys are one pair of constants in `ui`.

## Proof

| test | rules |
|---|---|
| `TestReadWriteFilesPage` | 1, 2, 3 |
| `TestImportModAssetIsTheWindowsImport` | 4, 5 |
| `TestFilesPageImportsByTheRulesTheGameServesBy`, `TestFilesPagePlacesByLanguageAndUndoesPastASave` | 3, 6 |
| `TestModFieldsSetEveryPageTheModReaderLoads` | 6 |
| `TestModRowPagesAreOneTable` | 7 |

On base 52a9d3efe with `go test -overlay` over base copies of the seven changed source files the two new tests
do not build (`p.Name undefined`); with the read helper shimmed they fail (`installfiles has no field or button
"install.main/..."`, `Unknown tool`). The review report has the lines.

Release tests at the release: none.

## Open debt

- Bulk tools (group 5).
