# The map editor's MCP server reads and writes five mod window pages whole, as rows of data

## Result

An MCP client of the map editor reads the Characters, Companions, Settings, Speakers and Globals pages of the
mod window whole: every row with its fields as the page shows them, names and labels in every language. It
writes a page in one call: rows changed by key, new rows added, rows removed, as one edit that one undo takes
back. A row the page refuses is refused in the page's words and the call changes nothing.

## Authority

- Owner, priority: «В мод окне есть другие возможности, типа добавления персонажей, почв и тд. Для всего этого
  нужны тулы в первую очередь. Вообще поверхность mcp должна быть не менее чем сам редактор и даже гибче».
- Standing rulings: every edit goes through the one command table; one builder per kind; focused tests only.
- Census `review/mcp-parity-census/RESULT.md`, group 3a, rows 113-115, 129-131, 136-144.

## Rules

1. read_<page> gives every row with its key, group and fields as the page shows them, texts in every language.
2. write_<page> changes rows by key, adds rows by the page's add field and removes rows, as one undo step.
3. The saved mod loads in the game's mod reader with what write_<page> wrote.
4. A row or field the page refuses or does not show is refused in its words, and the call changes nothing.
5. A removal never moves a row the same call writes; the result names each row's key after the write.
6. write_speakers imports a new speaker's picture in the same edit.

## Code

| kind | its one builder | change |
|---|---|---|
| typed editor command | `editorCommandRows`, `editorReaders` | five window rows `modPageCommands`, five readers `modPageReaders` |
| page rows as data | `modPageRows` over the page's `InspectionField`s (new) | read_<page> and the write's checks share it |
| row key | `ui.ModRowKey` (moved from game's `modRowKey`, which calls it) | the encoder and the pages split keys alike |
| text in every language | `langTextPair` | fills `Langs` with each language's text; the page still shows one |
| page row write | each page's edit, split as `<page>Draft` from its `<page>Edit` | `WriteModPage` runs them in one `editKind` draft step |
| speaker picture import | `importModFiles` with `importPlaces`, `putDraftFiles` split out | the field route and the page write share them |
| save gate, field encoding | `modRowsGate`; `fieldState`, `modChoiceValue` | unchanged |

No second builder: every row edit is the page's own edit, and set_mod_field keeps its single-field route.

## Proof

| test | rules |
|---|---|
| `TestReadWriteSettingsPage` | 1, 2, 3, 4 |
| `TestReadWriteGlobalsPage` | 1, 2, 3, 4 |
| `TestReadWriteSpeakersPage` | 1, 2, 3, 4, 6 |
| `TestReadWriteCharactersPage` | 1, 2, 3, 4 |
| `TestReadWriteCompanionsPage` | 1, 2, 3, 4 |
| `TestWritePageRemovesWithoutMovingTheRowsItWrites` | 5 |

Each fails on base e1185faaf with `Unknown tool`; the review report has the lines. The companions write is read
by the mod reader from the draft: the fixture install's campaign grants one companion, and its save gate refuses
any other join.

Release tests at the release: none.

## Open debt

- Items, spells, bodies, terrain (group 3b), towns, offers and screens (3c), install files (3d), bulk tools (5).
- A global's note is written in the page's language only, as the page shows it.
- write_speakers refuses a picture over a file the mod holds already; set_mod_field asks and replaces it.
