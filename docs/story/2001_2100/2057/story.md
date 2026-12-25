# A cast behind a closed passage waits for the way to open

## Result

A mage sent to cast at a target he cannot reach no longer forgets the order when the passage is closed.
He stands, tries again about once a second, and casts when the way opens or when the target comes within range.
Any other order ends it. Both games do this, and a save of this engine keeps the order.
A mage whose staff is taken off mid-swing strikes a blow at its end; before, the attack stopped with nothing.

## Authority

- `AI-1296`, `AI-1163` (Medium for the whole): a refused way stores pending kind 0 and keeps command state 13 or 14.
- `MAGIC-253`, `MAGIC-569` (High): the arm of that state stores kind 8 or 9 again from the order's own words.
- `R2-ENGINE-3687`, `R2-ENGINE-2590` (High / Medium): the second game does the same at the selector pass.
- `R2-ENGINE-543` (High for the control flow), `MAGIC-239` (High / Medium): the range test stands before the approach.
- `MAGIC-540`, `MAGIC-377`, `AI-354` (High / Medium): a strike ends by testing the worn weapon again.
- `R2-ENGINE-542`, `R2-ENGINE-1763` (High / Medium): the second game's strike makes the same test.
- DIV-4975 and DIV-6078 closed; DIV-5847 narrowed to two words of a SAVE.

## Rules

1. When the way of a player's cast is refused, the order stays and the caster may strike what is in his reach.
2. When the pass over the caster's Group comes, once in 16 ticks, he tries again; a running strike ends first.
3. When the way opens, the caster walks into range and casts, at a unit or at a cell, in both games.
4. When a try finds the target in range, he casts from where he stands and no way is searched, in both games.
5. When another order comes or the target is gone, the cast order ends.
6. When the game is saved between two tries, the file holds state 13 or 14, pending kind 0, the Spell and the aim.
7. When a mage's staff is off as his wind-up ends, he strikes a blow; when another is on, he casts its spell (`ANIM-789`).

## Code

| kind | its one builder | change |
|---|---|---|
| book cast record | `pkg/sim/spell.go` bookCast | one more phase, the refused order |
| cast approach | `pkg/sim/refusedcast.go` refuseCastApproach | new: refusal, retry with its range test, and end of a player's order |
| refused route answer | `pkg/sim/combat.go` answerRefusedPursuit | asks the cast first |
| Group pass over actor states | `pkg/sim/savedgroups.go` savedActorDispatch | the arm of states 13 and 14 |
| attack cycle | `pkg/sim/combat.go` advanceAttack | the fallback of a lost staff is gone |
| pending row of a cast | `pkg/sim/manualcast.go` pendingCast | one builder for its three callers |
| SAV cast words | `pkg/game/savactionwire.go` projectCurrentCastWire | writes the refused order |
| SAV cast import | `pkg/game/savactoractions.go` importSavedActorActions | reads the refused order |

## Proof

| test | rules |
|---|---|
| `TestACastBehindAClosedPassageIsCastOnceItOpens` | 1, 2, 3, 4, 5, 6 |
| `TestAStaffTakenOffInTheWindUpLeavesABlow` | 7 |

Release tests at the release: `TestReleasePlayerCastApproachSaveColdLoad`,
`TestReleaseAMageKeepsItsOrderedEnemyAndResumesAfterASelfCast`, `TestReleaseAStaffedMageCastsFromItsWeaponReach`.

## Open debt

- A save the original second game made during such an order loses it at LOAD, as every cast of such a file.
- The new test saves and loads in the first game only.
- DIV-5847: a SAVE during the approach itself writes the state of the walk.
- Owner-accepted, no debt: DIV-5847.
