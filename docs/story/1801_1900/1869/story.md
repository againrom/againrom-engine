# The map editor's MCP server reads and writes the Towns and Screens pages whole

## Result

An MCP client of the map editor reads the Towns and Screens pages of the mod window whole: every town with
its tavern offers under it, every screen with its paragraphs, lines and table rows under it, each talk and
text in every language from that language's files. It writes a page in one call: rows changed, added and
removed, rows under rows included, as one edit that one undo takes back.

A text written in one language leaves the other as it was. A row the page refuses is refused in the page's
words and the call changes nothing.

## Authority

- Owner, priority: «В мод окне есть другие возможности, типа добавления персонажей, почв и тд. Для всего этого
  нужны тулы в первую очередь. Вообще поверхность mcp должна быть не менее чем сам редактор и даже гибче»;
  «Да, все делаем» for the remaining groups.
- Standing rulings: every edit goes through the one command table; one builder per kind; focused tests only.
- Census `review/mcp-parity-census/RESULT.md`, rows 120-123 and 132-135, group 3c.

## Rules

1. read_towns and read_screens give every row as the page shows it, under its parent, in every language.
2. write_<page> changes, adds and removes rows, nested ones included, as one undo step the mod reader loads.
3. A row, field or value the page refuses is refused in the page's words, and the call changes nothing.
4. A text written in one language changes only that language.
5. Every page written whole is one row of one table, with the page's own add fields.

## Code

| kind | its one builder | change |
|---|---|---|
| page of rows, editor command | `ui.modRowPages`, the scope's `pageRows`, `modPageCommands` | towns and screens rows; `townsRows`, `screensRows` kinds; two tool pairs in the one table |
| row key | `ui.ModRowOf` over `ui.ModRowKind` | the encoder's and `follow`'s splits; `ui.ModRowKey` wraps it |
| page rows read | `modPageRows` | rows stand under their parent row (`In`, `Of`) |
| page row write | `WriteModPage` over `townsPageDraft`, `screensDraft` | drafts extracted unchanged from `townsEdit`, `screensEdit`; a row's add field (`ModRowAdd.In`); `follow` moves rows under rows and a row given a new key |
| town offers | `townOffers` | the page and its row ids share it |
| field check, save gate | `admitModField`, `modRowsGate` | unchanged; a row's add field is checked; towns has no save word |
| per-language text | `langTextPair` | the towns talk gives each language its own text |

No second builder: every row edit is the page's own edit, the read is the one encoder, and one split serves
the read, the write and the drafts' `ui.ModRowKey`.

## Proof

| test | rules |
|---|---|
| `TestReadWriteTownsPage` | 1, 2, 3, 4 |
| `TestReadWriteScreensPage` | 1, 2, 3, 4 |
| `TestModRowPagesAreOneTable` | 5 |

On base 8af0b52ec with `go test -overlay` over base copies of the five changed source files the three tests
do not build (`undefined: ui.ModRowOf`, `page.rows.shape undefined`, `a.Name undefined`); the review report has
the lines. The 1866 and 1867 page tests pass.

Release tests at the release: none.

## Open debt

- Shop and school offers stay on the hand-out route (write_handout); the Towns page shows no row of them.
- A call that writes a body row and changes its screen's kind is refused (the kind change moves the rows).
- The install files page and asset import (3d), bulk tools (5).
