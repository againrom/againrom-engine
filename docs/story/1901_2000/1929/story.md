# Each Inn quest kind's forms and texts are data

## Result

Nothing changes for a player: every session Inn quest is offered, accepted, delivered, finished and shown on its card
as before, in both games, and old saves load the same. In the code a kind's way of arriving, of being accepted and of
printing its card line are now values of its table row, so a kind that delivers or prints a line of its own is added
as a row without new code in two packages.

## Authority

- Owner: «Все пять по очереди»; this is the first of the five. The rule is one builder per kind, data in, every
  instance built by that one builder.
- Audit `pipeline/reviews/arch-audit-7c2805af.md`, row 1: seven of nine offer forms, every arrival and acceptance form
  and six of nine card texts were used by one row only.

## Rules

1. When a delivery kind is offered, one routine builds it from the row's subject source, time-limit flag and scale.
2. When a quest reaches its target Inn, the row's arrival values say how it settles.
3. When an offer is taken, the row's acceptance values say what else happens.
4. When the Inn page prints a card line, the row's argument list says which values the line formats, in order.
5. When code outside the table switches on a quest kind, the archtest guard fails.

## Code

| kind | its one builder | change |
|---|---|---|
| session Inn quest kind | `pkg/sim/innkinds.go:179` innKinds, row type `innKind` :140 | arrive, accept and card are value fields |
| delivery offer | `pkg/sim/innkinds.go:322` deliver, called by offer :258 | escort, message and parcel offers are one routine |
| arrival | `pkg/sim/innarrival.go` checkInnArrivalsAt | reads the row's arrival values |
| acceptance | `pkg/sim/innquest.go` ChooseInn | reads the row's acceptance values |
| card line | `pkg/game/innquestpage.go` questCardText | one loop over the row's argument list |

Arrival values: unit alive, item carried, owner only, time limit. Acceptance values: unit lives, item to pack, clock.
Shapes that remain as code, with their rows and why they are not values (each reads or writes a world list, a pack or
a death, and a value cannot say where to look):

- Offer hunt (hunt), unit (kill), intercept (intercept), rival (rival): each walks its own candidate list and gates.
- Offer group (group kill, raid) is already data. Offer summons (three rows) draws once as a pool at the first row.
- Delivery subject escort (escort) is drawn before the destination; hero (message) and word (parcel) are read after
  it, so the draws keep their order.
- Hit unit, key, group, owner; post unit, group, count: each reads a different part of the world at a death or period.
- Arrival carried and acceptance pack (parcel only): they take and put an item in a hero's pack.
- Card target class, unit, unit class, group, structure: each finds a place from a different world list.

## Proof

| test | rules |
|---|---|
| `TestInnKindAddedAsDeliveryRowCarriesItsOwnForms` (new): a delivery row added in the test, with its own card arguments and no time limit, is offered, taken, finished on arrival and paid | 1, 2, 3, 4 |
| `TestInnKindAddedAsRowIsOfferedDrawnAndPaid`, the Inn offer, arrival and message tests in `pkg/sim`, the Inn page tests in `pkg/game` (unchanged) | 1, 2, 3, 4 |
| `TestInnKindsAreReadFromTheTable`, `TestCheckInnKindsNamesAKindOutsideTheTable` (unchanged) | 5 |

Release tests at the release: `TestReleaseSecondGameInnPageIsItsKindsInnScreen`, `TestReleaseSecondInnPatrons`.

## Open debt

- Four `pkg/game` record tests fail on engine main as on this change and reach no Inn path:
  `TestCampaignRecordRoutesWriteTheBaseBytes`, `TestFlightRecordsMatchTheirPinnedRuns`,
  `TestMissionMessageDeliveryRecord`, `TestMoverBytesRecordGame`.
- A mod kind with its own target or test as data needs the mod window's quest form first.
