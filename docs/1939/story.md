# A book spell's target comes from the spell, in every book

## Result

A spell in a mod's spell book now takes the same cursor and click as in the stock book: a unit spell waits for a unit,
a point spell for a cell. Before, a mod's book that lacked one stock spell sent every spell through an older rule,
so a unit spell such as Fire Arrow took the cell cursor. Every spell of the stock books of both games targets as
before, and the game state is the same.

## Authority

- Owner: «Все пять по очереди»; this is the fifth of the five, on audit `pipeline/reviews/arch-audit-b5a71502.md`
  row 5: the catalog column decided the target only in a complete stock book, a custom table took the rule columns.
- AI-1306: the first game's per-cell book target table; DIV-6338: the second game takes the first game's values.

## Rules

1. When a book of any table or order holds a spell whose catalog row states a target, cursor and click take it.
2. When a stock book of either game is open, each spell targets as it did before this change.
3. When a spell's catalog row states no target, it takes the cell order of its rule columns and never the unit cursor.
4. When a spell is double-clicked onto its caster, the rule columns decide it, as before.

## Code

| kind | its one builder | change |
|---|---|---|
| book spell target | `pkg/game/spell.go:108` spellBookTarget, column `GameSpell.BookTarget` (`pkg/rules/spellcatalog.go:29`, read by `SpellBookTarget` :308) | reads the column for every book; the `fixed` (complete stock book) parameter is gone |
| stated default | `pkg/game/spell.go:119` spellRuleCellOrder | the rule-column predicate, written once; spellBookTarget's default |
| readers | `spellbookOf` :166, `selectedSpellbook` :220; the entry feeds `bookTargetsPoint`/`bookTargetsUnit` (`pkg/ui/spellbook.go:565`, :574), read by `castCursorAt` and `command` | unchanged |

Six catalog rows state no target: Drain Life, Darkness, Curse and Slow in the first game, Curse and Slow in the
second. None is a cell of a stock book. A first-game claim for these spells' book target, or an owner ruling, would
settle them; until then the default above holds. A spell number past the catalog (a mod's own spell) takes it too.

## Proof

| test | rules |
|---|---|
| `TestCustomBookTableTakesStockTargets` (new): both games, stock spells reversed, one short, one added | 1, 3 |
| `TestQuickSpellsCatalogIdentityUnionAndCustomTable` (unchanged): the 24 first-game cells, the second game's book | 2 |
| `TestTheBookOfferedForAUnitIsItsMaskIntersectedWithTheTableInTableOrder`, `TestTheBookCarriesTheAutocastFlagAndTheSpellsOwnLines`, `TestSelectedSpellbookFoldsEveryKnowerAndKeepsPrimaryUnavailableEntries` (custom tables; expectations now carry the catalog targets) | 1 |
| `TestOnlyANonDamageUnitRowOffersTheDoubleClickCast` (unchanged) | 4 |
| existing cast cursor and cast command tests in `pkg/ui` (unchanged) | 2 |

Release tests at the release: `TestReleaseCastCursorFollowsTheSpellKind`,
`TestReleaseSelfSpellKindsAreShieldAndFireSacrifice`, `TestReleaseModSpell*`,
`TestReleaseAModBookOf28PositionsDrawsTheInstalledCellsInFourteenColumns`,
`TestReleaseModHealHostileAndSelfCastReachTheCastAndSurviveSaveAndLoad`,
`TestReleaseFireballUsesPartyVisiblePointFromOwnerSave`.

## Open debt

- The double-click cast on the caster (`spellBookSelfCastable`) reads the rule columns, not the catalog target;
  moving it may change a stock spell whose catalog target differs from its rule columns (Fire Sacrifice,
  Control Spirit); not measured, needs an owner ruling.
- No archtest guard: the rule-column predicate has two readers (the default and the double-click cast).
