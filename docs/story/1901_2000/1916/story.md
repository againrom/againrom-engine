# The ten session Inn quest kinds are one table

## Result

Nothing changes for a player: every session Inn quest offers, accepts, finishes, fails and shows its card as before,
and old saves load the same. In the code each quest kind is one row of one table, so a kind, or a mod's kind, is added
as a row and every part of the Inn reads it.

## Authority

- Owner: «Все пять по очереди»; the rule is one builder per kind, data in, every instance built by that one builder.
- Audit `pipeline/reviews/arch-audit-114a30fe.md`, row 1 and the sections on stories 1912 and 1914.

## Rules

1. When a quest kind is offered, drawn, accepted, finished, failed or validated, the one table row of the kind says how.
2. When the Inn page shows a quest card, its picture, text row, arguments and target come from the kind's row.
3. When a kind is added as a row, the offer builder, the death check, the store and the reward list serve it unchanged.
4. When code outside the table names a quest kind constant, the archtest guard fails.

## Code

| kind | its one builder | change |
|---|---|---|
| session Inn quest kind | `pkg/sim/innkinds.go:170` innKinds | ten rows; offer shape, store rules, event shapes, card |
| offer | `pkg/sim/innkinds.go:249` offer, called by `innquest.go` OpenInn | one loop over the rows replaces nine inline blocks |
| store validation | `pkg/sim/innkinds.go:340` valid, via `innstore.go` validInnQuest | the target map and kind switch are gone |
| arrival, death, post check | `pkg/sim/innarrival.go` | switches on the row's shapes, not on the kind |
| acceptance | `pkg/sim/innquest.go` ChooseInn | switch on the row's accept shape |
| page card and target | `pkg/game/innquestpage.go` questCardText, questTarget | read `sim.InnCardOf` |

The shapes that remain are code, each a routine over a row's data that the row names: offer (hunt, unit, group,
intercept, escort, summons, rival, message, parcel), hit (unit, key, group, owner), post (unit, group, count), arrive
(unit, timed, parcel), accept (unit, parcel, timed), card text (eight) and card target (five).

Each differs in how candidates are collected, what it tests or what it formats, which a value cannot hold. The group
offer takes its list, scale, distance and admission from the row, so kill and raid are one shape. The summons rows
draw once, as a pool, at the first of them.

`payInnOption` has no kind switch: it pays the chosen reward entry, the same for every kind. The campaign Inn offers
its seats from town options (`inn.go` innInput) and is left as it was: it holds no quest kind to take.

## Proof

| test | rules |
|---|---|
| `TestInnKindAddedAsRowIsOfferedDrawnAndPaid` | 1, 3 |
| `TestSessionInnBlocksOfferAndSettleEveryKind`, `TestSessionInnGatesRefuseOffersAndHuntCountsEveryKill` | 1 |
| `TestMapInnQuestsSurviveMissionSaveAndPayOnce`, the `pkg/game` Inn page tests | 2 |
| `TestInnKindsAreReadFromTheTable`, `TestCheckInnKindsNamesAKindOutsideTheTable` | 4 |

Release tests at the release: `TestReleaseSecondGameInnPageIsItsKindsInnScreen`.

## Open debt

- `TestReleaseSecondGameInnPageIsItsKindsInnScreen` fails on engine main `623055e19` as on this change (the ogre
  portrait of the selected hunt card is not drawn); it waits for a hotfix of its own.
