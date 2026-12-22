# Stacks of one item merge by one rule, and in the second game a stack past 65,535 wraps

## Result

Every place that adds two stacks of the same item now takes the new count from one rule chosen by the game.
In the first game nothing changes. In the second game a hero who picks up or is handed units of an item he
already holds in a stack gets the count modulo 65,536, so 65,535 plus 1 leaves the stack at 0, while the load
the hero carries grows by the whole incoming count, as in the original.

## Authority

- Epic 134 question 44: one merge builder first, then the wrap.
- `R2-ENGINE-4568` (High / Medium): the English merge adds the quantity word in 16 bits with no compare; the
  pack weight grows by unit weight times the whole incoming quantity. Medium for the Russian build.
- DIV-6599: the row for the live merge; load-time folds are unread and stay on the 32-bit sum.

## Rules

1. In the first game a merged stack count is the 32-bit sum, as before, at every merge site.
2. In the second game a live merge into a held plain stack stores the sum modulo 65,536.
3. In the second game the load grows by unit weight times the whole incoming count, wrapped or not.
4. Loading, native cell repair, the equipment topology merge and saved-object merges keep the 32-bit sum.

## Code

| kind | its one builder | change |
|---|---|---|
| stack merge count | `pkg/sim/stackmerge.go` mergeStackCount | five sites take their sum from it |
| game rule table | `pkg/sim/gameprofile.go` newGameProfile | field stackCount, word rule in the second game |
| pack weight on merge | `pkg/sim/stackmerge.go` mergeLiveCount | adds the weight the wrap hides |

No archtest guard: no cheap source check states one merge builder (the five sites differ in guard and type).

## Proof

| test | rules |
|---|---|
| `TestStackMergeCountRules` | 1, 2, 4 |
| `TestStackMergePickupCountAndWeight` | 1, 2, 3 |

Release tests at the release: none.

## Open debt

- Whether the second game's load-time folds and the Russian build wrap the same way: DIV-6599 run named in its row.
