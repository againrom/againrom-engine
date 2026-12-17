# The 24 book cells decide an actor or a ground target, one table

## Result

Casting from the spell book already takes an actor or a ground cell by the book cell, as the original does. This story
checks that the whole result is built and narrows the divergence row that still described an earlier state. Nothing a
player sees changes.

## Authority

- DIV-830: the 24-cell book-target predicate. `AI-1306` lists the 24 values, `AI-SPELLGUARD-289` the count of 14,
  `MAGIC-REACH-181` cell 1, `AI-SPELLIDENT-286` the cell-to-spell identities.
- DIV-6338: the second game takes the first game's values.

## Rules

1. When a book cell holds a listed spell, cursor and click follow its value: 14 cells name an actor, 10 a ground cell.
2. When a book of either game, stock or a mod's own, holds such a spell, rule 1 holds there too.
3. When no table value applies, the spell takes the cell order of its rule columns.

## Code

| kind | its one builder | change |
|---|---|---|
| book spell target | `pkg/game/spell.go` spellBookTarget, `GameSpell.BookTarget` | none; read by `castCursorAt`, `decide` |
| divergence row | DIV-830 in the magic spellbooks file | text states both games and custom books |

## Proof

| test | rules |
|---|---|
| `TestQuickSpellsCatalogIdentityUnionAndCustomTable` (unchanged): 24 cells, 14 actor and 10 ground, second game's book | 1, 2 |
| `TestCustomBookTableTakesStockTargets` (unchanged) | 2, 3 |

Release tests at the release: none.

## Open debt

- DIV-830 stays open: the non-hostile cursor table, the item table, the class the click test names and
  the 24-cell original run are Unknown in `AI-1306` and `AI-CURSOR-229`.
- The double-click cast on the caster reads the rule columns, not this table (DIV-4970); an owner ruling is needed.
