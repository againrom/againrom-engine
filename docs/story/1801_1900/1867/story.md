# The map editor's MCP server reads and writes the Terrain, Items, Spells and Bodies pages whole

## Result

An MCP client of the map editor reads the Terrain, Items, Spells and Bodies pages of the mod window whole: every
ground and every spell at once, not only the one the page shows chosen, with texts in every language. It writes
a page in one call: rows changed, added and removed as one edit that one undo takes back. A picture is named by a
file of the computer and comes into the mod in the same step; a picture over a file the mod holds is refused
with the page's question. A row the page refuses is refused in the page's words and the call changes nothing.

## Authority

- Owner, priority: «В мод окне есть другие возможности, типа добавления персонажей, почв и тд. Для всего этого
  нужны тулы в первую очередь. Вообще поверхность mcp должна быть не менее чем сам редактор и даже гибче».
- Standing rulings: every edit goes through the one command table; one builder per kind; focused tests only.
- Census `review/mcp-parity-census/RESULT.md`, group 3b; the architecture audit at 842872d7e, seat note.

## Rules

1. read_<page> gives every row with its key, group and fields as the page shows it chosen, texts in every language.
2. write_<page> changes, adds and removes rows as one undo step, and the saved mod loads in the game's mod reader.
3. A row, field or value the page refuses is refused in the page's words, and the call changes nothing.
4. A picture field imports a file of the computer in the same step; over a held file it is refused with the question.
5. An edit that moves other rows of a kind the call names is refused, and the call changes nothing.
6. Every page written whole is one row of one table, with the page's own add fields.

## Code

| kind | its one builder | change |
|---|---|---|
| page of rows | `ui.modRowPages` and the scope's `pageRows` in `workspaceScopeRows` | `modRowsPage` and five `*PageRows` merged; four pages added |
| page rows read | `modPageRows` over the page's fields; `pageRows.every` | `terrainPage`, `spellsPage` give every row |
| page row write | `WriteModPage` over `terrainDraft`, `itemsDraft`, `spellsPageDraft`, `bodiesDraft` | named ids; `follow` |
| picture import | `pageImport` through `importModFiles`, `importPlaces`; `draftImport`, `putDraftFiles` | sprite, icon, body, speaker |
| MCP field value check | `admitModField` with `fieldChoice` | set_mod_field, write_<page>, `chooseFieldValue` share it |
| choices cut | `cutChoices` | read_mod_fields, records and pages; three copies gone |
| row key | `ui.ModRowKey` | `charactersDraft` and the towns edit no longer split keys themselves |
| save gate | `modRowsGate` over `pageRows.save` | the package gate loops over the pages |

No second builder: every row edit is the page's own edit, every picture goes through the page's import, and
set_mod_field keeps its single-field route. The map_fields and mod_fields encoders and the confirmed checks are
unchanged (owner decision pending).

## Proof

| test | rules |
|---|---|
| `TestReadWriteTerrainPage` | 1, 2, 3, 4 |
| `TestReadWriteItemsPage` | 1, 2, 3, 4 |
| `TestReadWriteSpellsPage` | 1, 2, 3, 4 |
| `TestReadWriteBodiesPage` | 1, 2, 3, 4 |
| `TestWritePageRefusesAnEditThatMovesRowsItNames` | 5 |
| `TestModRowPagesAreOneTable` | 6 |

On base 842872d7e with `go test -overlay` the first five fail with `Unknown tool` and the last does not build
(`undefined: ui.ModRowPageOf`); the review report has the lines. The 1866 page tests pass.

Release tests at the release: none.

## Open debt

- Towns, offers and screens (3c), install files (3d), bulk tools (5).
- A new ground's picture is cut into a free tile group and never asks; its proof is the page's size refusal.
- The spells page has no add field, so write_spells adds no row.
- write_<page> refuses a picture over a held file; set_mod_field asks and replaces it.
