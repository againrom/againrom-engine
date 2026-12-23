# The Spells page edits the spell's tables

## Result

The Spells page of the mod window opens the tables of a spell: power, damage, range, duration and magnitude.
A table lists every row. A row stands for a sum of skill and Mind, or for a power, and holds the entry
of the mod, the entry of the game and what a cast takes with each. An author changes one entry or types the whole table,
and an emptied entry takes the game's number back. Every row the author leaves alone plays as before.
A damage table of a mod deals its whole number on every route, buildings included. Both games follow it.

## Authority

- Story 2019 names the power and damage tables without page fields as its open debt.
- DIV-2364: a mod replaces the spell formulas by integer tables, per spell and for all spells, in both games.
- Owner: «Нет, мод может больше» (DIV-3002), and damage and health of any size are counted whole.
- The stock numbers are those the cast reads: MAGIC-POWER-004, MAGIC-DMG-005, MAGIC-EFFECT-015, TEXT-096,
  R2-ENGINE-020, R2-ENGINE-022, R2-ENGINE-2230. No new divergence row.

## Rules

1. The page offers a table only to a spell that reads it, by the check a launch makes.
2. A row shows its index, its entry and the stock entry; a factor also shows the number a cast takes with both.
3. The row the page shows as chosen is the row an entry typed changes, also after another table was open.
4. An emptied entry takes back the row as it plays without the table; a table of those alone leaves the file.
5. A row the author did not touch is `own`: the spell's own rule, to the point, in both games.
6. A cast at an entry of a damage table deals the whole pair at once, in flight, on an area and on a building.
7. A save in flight holds at most 255 for the base and the spread and is SAVX above it; a load deals the whole pair.
8. An entry written as a setting stays one while another entry is edited.
9. The number of entries and their bounds are those of the file reader; the page states them.

## Code

| kind | its one builder | change |
|---|---|---|
| spell row writer | `spellsPageDraft` | a table field goes to `setSpellTable` |
| page fields | `spellsFields` | table buttons, the open table's view |
| table in a page | `hostTable` | a chosen row, kept in view; a row's key runs in the page's scope |
| spell under a mod's rows | `modSpellCast` in `pkg/mapload` | out of `ModSpellDamage`; `ModSpellTables` uses it |
| damage route | `damageUnder` in `pkg/sim` | one whole pair for every row; `blessWhole` asks for a table's entry |
| effect magnitude | `pointMagnitude` in `pkg/sim` | out of `pointEffect`; the page reads the same law |
| table entry | `rules.SpellFormulaAt` | `own` answers as no table; bounds from `rules.FormulaBounds` |

## Proof

| test | rules |
|---|---|
| `TestSpellsPageEditsATableByItsRows` | 1, 2, 3, 4, 8, 9 |
| `TestOwnEntriesKeepTheSpellsNumbers` | 5 |
| `TestModDamageFireBallDividesWholeComponents`, `TestModDamageBuildingKeepsWholeRollLessFive` | 6 |
| `TestModDamageQueuedPointKeepsWholeLiveAndAfterLoad` | 6, 7 |

Release tests at the release: none.

## Open debt

- A table for all spells has no page field; it stays in the file, and the page says when one is in force.
