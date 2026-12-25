# The Inn page row carries values only; one seat route

## Result

Nothing changes for a player: the first game's Inn, the second game's town Inns and the session Inn of each kind are
built as before. In the code the Inn page is one builder fed by the rows of the Inn profile table; the seat source is a
function value of the row, so a new Inn kind is a row and no branch of the builder.

## Authority

- Owner: «Все пять по очереди»; the rule is one builder per kind, data in, every instance built by that one builder.
- Audit `pipeline/reviews/arch-audit-114a30fe.md`, row 2 (Inn page, K-039) and its remedy row 2.

## Rules

1. When the Inn page is built, its seats and person come from the row's `pageSeats` and its list from `seatList`.
2. When the Inn page opens, the selected seat is the row's `openSeat` and its font the row's `pageFont`.
3. When a row is added, the builder, the entry and the tip read its values and compare no seat source.

## Code

| part | its one route | change |
|---|---|---|
| seat list | `pkg/game/inn.go` innPageSeats calls `seatList` | the `if` on the seat source is gone |
| page seats and person | `pkg/game/secondtown.go` page calls `pageSeats` | `campaignPageSeats`, `questPageSeats` are the two values |
| font, opening seat | `pageFont`, `openSeat` | the `cardFont` and `noFirstSeat` booleans are values |

The rows are set in `init` because their seat functions reach the profile lookup, which a package-level initializer
may not; `internal/archtest` names `init` beside the table.

## Proof

| test | rules |
|---|---|
| the `pkg/game` Inn and town page tests, unchanged | 1, 2, 3 |
| `TestInnPageHasOneBuilderPerPart` | 3 |

Release tests: `TestReleaseSecondGameInnPageIsItsKindsInnScreen`, `TestReleaseSecondInnPatrons`.

## Open debt

- `noRoomTip`, `visitPage`, `questBoard` are booleans read as values: each answers a yes or no (tip shown, visit shows
  the page, page is a quest card board) that no function value expresses better.
- `questPage()` and the quest card page's list, button and target code (`innquestpage.go`) stay conditions on
  `questBoard`: they are the quest board's own routines, not the shared seat route.
