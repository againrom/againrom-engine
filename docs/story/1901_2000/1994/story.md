# The town offer editor serves each offer table from one row

## Result

The mod town offer editor builds the fields, order and page keys of an offer from one row per table. The tavern and
the inn are two rows; a new offer table is one more row, not a branch in the editor. The mod files the editor writes
are unchanged.

## Authority

- Owner: one builder per kind; the architecture audit ranks the editor's branches on the table's identity (row 8).

## Rules

1. The offer editor files name no table (`town.TavernTable`, `town.InnTable`); a table's row says what differs.
2. A row states its page prefix, id parts, order and more fields, quest values, stage and topic fields, heading.
3. A table without a row is a building's: a chapter, a mission and nothing more.
4. The tavern and inn pages, fields and written mod files are as before.

## Code

| kind | its one builder | change |
|---|---|---|
| offer table difference | `offerTableRows` in `pkg/game/mapeditorofferrow.go` | the tavern and inn rows hold what was 14 and about 25 branches |
| offer editor | `editHandout`, `editOffer` | read the row through `offerRowOf` |
| Towns page row kinds | `townsRows` | one offer kind and condition kind per row |

## Proof

| test | rules |
|---|---|
| `TestOfferEditorBranchesOnTheTableRow` | 1 |
| existing tavern and inn editor tests in `pkg/game` | 2, 3, 4 |

Release tests at the release: none.

## Open debt

- `tavernQuestFields` and `tavernQuestValue` keep their tavern names; they are the row's quest values.
- Row functions for cells and heading are code in the row; a mod's own offer table would need them as data.
