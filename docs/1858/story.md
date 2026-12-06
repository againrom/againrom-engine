# A group member's walk remembers where its route ends, and a released member walks again

## Result

A unit walking in a Move, Swarm or Roam group now remembers the cell its route ends on and the cell it was sent to, as
the original does, and a save keeps that record for the original's loader. A unit that was told it has no way through
while it had already taken a step stands down and is sent again on the next group order instead of standing still; that
walk is refused again, it strikes the enemy in reach then, and the following group order holds it in place. A unit held
in place strikes only once its group picks the enemy for it.

## Authority

- Owner: «Закрытие расхождений»; BACKLOG «Divergence story candidates from the k561, k562 and k564 adoptions», item 9.
- `AI-1112`: a found route stores `mover+0x90` = 0, `+0x74` = the target asked and `+0x76` = the route's tail;
  the release at the stand-down zeroes `+0x76`, so the next order 4 pass re-issues the walk; a latched member strikes
  after a group-pass pick, a cycling one on its next refusal; the Wimpy flee stores `ord+8` = 1, not `actor+0x50`.
- `AI-658`, `AI-682`, `AI-683`, `AI-685`, `AI-686`, `AI-662`, `AI-661`, `MOVE-182`, `AI-888`.
- DIV-3557 narrowed; DIV-1520 text updated; DIV-5879 opened.

## Rules

1. A first-game member's far search that finds a route claims the order's target and the route's tail, flag lowered.
2. A static refusal claims the member's own cell with the flag raised, through the same claim store.
3. A static refusal of a centred member holding a step claim off its cell zeroes the claimed cell at its stand-down.
4. A released member is sent again by the next order 4 pass, takes the pick on that refusal, and latches the pass after.
5. A latched member takes a hostile only on a Group pass.
6. A Wimpy flee stores pending kind 1 toward the flee cell and keeps the command state word.
7. SAVE writes the claim into the mover bytes of SAV `U154` and LOAD reads them; a World built here keeps it in `WCL1`.

## Code

| kind | its one builder | change |
|---|---|---|
| walk claim writer | `pkg/sim/walkclaim.go` claimRoute (was claimRefusedCell) | one store for a found route and a refusal |
| claim release | `pkg/sim/walkclaim.go` releaseWalkClaim, called by the stand-down in answerRefusedWalk | new; reads the step claim |
| step claim | `pkg/sim/route.go` claimOf | unchanged; read before the far search frees the walk |
| Group pass latch | `pkg/sim/walkclaim.go` claimLatch, from savedGroupMove | unchanged |
| member strike decision | `pkg/sim/combat.go` answerRefusedWalk and refusedWalkArm; savedAcquire | unchanged |
| SAV mover writer and reader | `pkg/sim/mover.go` ApplyMover, adoptMover; `pkg/sim/pursuitmover.go` storeMoverPursuit | unchanged |

## Proof

| test | rules |
|---|---|
| `TestAFoundRouteClaimsItsTail` | 1 |
| `TestAStaticRefusalLatchesOnTheNextGroupPass`, `TestAStaticRefusalStandsDownWithoutALatch` | 2 |
| `TestAClaimReleaseSendsTheRefusedMemberAgain` | 3, 4 |
| `TestALatchedMemberStrikesOnlyAfterAGroupPassPick` | 5 |
| `TestAWimpyFleeStoresTheWalkNotTheStateWord` | 6 |
| `TestEachClaimStateSurvivesTheByteFormAndTheMoverBytes`, `TestASaveCarriesTheWalkClaimOfAFoundRouteAndARefusal` | 7 |

Release tests at the release: `TestReleaseARefusedGroupMoveLatchesOnTheNextGroupPass`,
`TestReleaseARefusedMoveTakesTheHostileBesideTheHeroAfterItsStandDown`,
`TestReleaseAnOrderOntoAnUnreachableCreatureTakesTheHostileBesideTheHero`,
`TestReleaseMoverRecordsSurviveSAVEAndColdLOAD`, `TestReleaseMonasteryMissionSwarmReachesTheMonksNotTheOrcs`,
`TestReleaseMilestone2MoverRoutes1160`, EN and RU.

Evidence: `review/story1858-route-claim-tail/RESULT-1858.md`.

## Open debt

- DIV-3557: the near search after a release, the release in play, the group-tick refusal order, Swarm 2's candidates.
- DIV-5879: a Wimpy flee walk clears the member's latch.
