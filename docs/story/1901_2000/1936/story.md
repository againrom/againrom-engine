# Each Inn quest kind is one row read by one path

## Result

Nothing changes for a player: every session Inn quest in both games is offered, taken, delivered, finished and shown
as before, with the same draws, and old saves load the same. In the code each kind is one table row: what the quest
names, where it is drawn from and whose it is, the checks it passes, the Inn it names, its reward and time limit.
One offer path reads the row, and the arrival, taking and card rules follow from what the quest names. A new kind
built from these values is added as a row with no code in either package.

## Authority

- Owner: «Все пять по очереди»; this is the first of the five, on audit `pipeline/reviews/arch-audit-b5a71502.md`
  row 1: four offer forms, three delivery sources, four card targets and seven arrival and acceptance flags were each
  used by one row.

## Rules

1. When an Inn offers, one path draws or reads each row's subject, then its count, target Inn and time limit.
2. When a quest reaches its target Inn, its subject and time limit decide whether it arrives, finishes or fails.
3. When an offer is taken, its subject and time limit decide the item put in the pack, the withdrawal and the clock.
4. When the Inn page shows a card, it finds the class and place from the row's subject.
5. When a kind is added as a row that recombines these values, it is offered, taken and delivered by the same path.
6. When code outside the table names a quest kind, the archtest guard fails.

## Code

| kind | its one builder | change |
|---|---|---|
| session Inn quest kind | `pkg/sim/innkinds.go:211` innKinds, row `innKind` :168 | subject, list, admit, gates, share, pooled, needs |
| subject | `pkg/sim/innkinds.go:20` InnSubject | none, key, unit, group, owner, hero, word |
| offer | `pkg/sim/innkinds.go:319` offer, candidates :377 | replaces the hunt, unit, group, intercept, rival, summons and delivery arms |
| arrival, taking, death | `pkg/sim/innkinds.go:289` carried, escorted :294; timed | replace seven one-row flags |
| card place | `pkg/game/innquestpage.go:262` questTarget | reads the subject; `InnTarget` removed |

## Proof

| test | rules |
|---|---|
| `TestInnKindAddedAsTimedEscortRowIsOfferedTakenAndDelivered` (new): a led unit with a time limit, a pairing no shipped row has | 1, 2, 3, 4, 5 |
| `TestInnKindAddedAsRowIsOfferedDrawnAndPaid`, `TestInnKindAddedAsDeliveryRowCarriesItsOwnForms` (one line that zeroed the removed flags dropped) | 1, 2, 3, 5 |
| `TestSessionInnBlocksOfferAndSettleEveryKind` and the Inn offer, arrival, escort and message tests in `pkg/sim` (unchanged) | 1, 2, 3 |
| the Inn page and visit tests in `pkg/game` (unchanged) | 4 |
| `TestInnKindsAreReadFromTheTable`, `TestCheckInnKindsNamesAKindOutsideTheTable` (unchanged) | 6 |

Release tests at the release: `TestReleaseSecondGameInnPageIsItsKindsInnScreen`,
`TestReleaseSecondGameInnTakenQuestShowsItsTextOnTheMap`, `TestReleaseSecondInnPatrons`,
`TestReleaseInnRegistrationSAVAndNextAction`.

## Open debt

- The subject set stays code: each value reads a different part of the world (a key counts units, a group or owner
  takes its members' largest value, the card finds a cell, a centre or a structure). A kind naming a new sort of
  thing needs one value in `pkg/sim` and, if its card shows it, one case in `pkg/game`.
- The map lists, the admit, gate and need values and the death and post checks are closed sets read by one path each;
  a kind needing a new list or check adds one value. A mod kind as data waits for the mod window's quest form.
