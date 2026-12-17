# A session Inn quest kind takes shared shapes, not one-row switches

## Result

Nothing changes for the player: the same quests are offered, arrive, fail and pay as before, and the Inn page shows
the same. What changes is the code: the session Inn quest kind table and the Inn page board no longer carry a bool
that names one row's behaviour. A new quest kind that wants a time limit, a held-only registration, a withdrawal on
another player's credit or a summons tally takes that value in its row.

## Authority

- Owner: «Делай не спрашивай» on the architecture audit rows; audit `arch-audit-977ce051` row 2 (K-039): one-row
  fields on `innKind` and `innBoard` that select logic.

## Rules

1. Behaviour, SAV bytes and hashed state stay as on the base; the existing tests prove it.
2. Draw order is the table order; rows with one non-zero pool id draw once among themselves, as the summons rows did.
3. A summons row's reward is `h x h >> 3` or `h x h / 5` as its tally says.

## Code

| kind | its one builder | change |
|---|---|---|
| session Inn quest kind | `innKinds` rows read by `innOffering.offer` (`pkg/sim/innkinds.go`) | `timed`, `heldOnly`, `withdraw` become `traits` bits; `pooled` becomes a `pool` id (`innPoolSummons`); `class` and `fifth` become `tally` (`innTally`) |
| Inn page board | `innBoard` in `pkg/game/inn.go`, `sessionBoard` | `noRoomTip`, `visitPage` become `shows` bits (`boardHidesRoomTip`, `boardVisitPage`) |

Readers: `pkg/sim/innarrival.go`, `pkg/sim/innquest.go`, `pkg/game/tips.go`, `pkg/game/townhost.go`.

## Proof

| test | rules |
|---|---|
| `TestInnKindAddedAsTimedEscortRowIsOfferedTakenAndDelivered` | 1 |
| `TestSessionInnBlocksOfferAndSettleEveryKind` | 1, 2, 3 |
| `TestInnRowGivenABoardShowsItsPageCaptionsAndActions` | 1 |

Release tests at the release: none.

## Open debt

- `traitTimed` is taken by one row (message), `boardVisitPage` and `boardHidesRoomTip` by one board (session): each
  is a real shape of one instance today, now a value a second row or board takes without a new field.
- `near` stays a numeric bound on the row (data the builder reads), not a flag.
- `visitPage` for a campaign Inn is still decided by the board value `zero`; no second board exists to share it.
- The offer builder's subject walk still branches on `subject` and `list`;
  a row with a new subject walk still needs code.
