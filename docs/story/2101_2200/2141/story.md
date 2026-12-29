# Losing a spell target no longer blocks saves or new guests

## Result

A solo mission can be saved if a flying enemy disappears while a mage walks into spell range.
If the target belongs to a player who leaves a network game, the next guest can still join.
In the second game, a departing player's Inn contracts stop blocking other players' quests.
A hero who returns still brings back personal equipment and settings.

## Authority

- The owner approved joining the audit findings on what ends when a unit leaves the map.
- R2-ENGINE-5079 and R2-ENGINE-5905 put removal of the departing player's contracts before unit removal.
- R2-ENGINE-3902 separates Inn offers from accepted contracts.
- SAV-1465 and SAV-1406 preserve raw movement words on a lookup miss. The World reader requires a bound search.
- MAGIC-538 and R2-ENGINE-543 cover a cast approach. UNIT-650 and R2-ENGINE-3014 cover flying units.
- R2-ENGINE-1825 gives the second game's final decay threshold.
- MAGIC-949, AI-1599 and MAGIC-541 keep the first game's hand order while the target object remains.
- MAGIC-540 and DIV-3161 cover release and payment. DIV-3310 governs unresolved targets at a save.
- AI-362 and MOVE-641 give traversal order and the two cells a falling unit holds.
- AI-1658 and R2-ENGINE-6233 place the fall and kill award in the unit walk.
- UNIT-625 and R2-ENGINE-5580 distinguish the strike in progress from the next target.
- HERO-DEATH-026 and TRIG-REAP-017 distinguish falling from losing group membership.
- MAGIC-942, R2-ENGINE-786 and R2-ENGINE-1790 distinguish attachment expiry by profile.
- MAGIC-539, R2-ENGINE-780 and R2-ENGINE-781 describe raising a body and choosing a unit.
- R2-ENGINE-5771, R2-ENGINE-1909 and R2-ENGINE-2834 describe hero and Outpost returns.
- SESS-248 covers first-game departure. SAV-846 covers actor Diaries. SAV-1837 covers loaded body decay.

## Rules

1. Losing a flying target during a spell approach leaves the solo mission fit to save.
2. A new guest can join if the player who owned the mage's target left while the mage was walking into range.
3. In the second game a leaving player releases taken Inn contracts, even if the player has no units left.
4. Offers and other players' contracts keep their order. The first game's seat reset still clears its own entries.
5. A temporary absence keeps orders. A fall ends the actor's actions and holds the step until release.
6. A returning hero keeps personal holdings. An Outpost builds from its template.
7. Raising and player departure keep the existing choice and order of reusable units.
8. Every unit reference has a declared lifetime and a rule for reading a missing actor.
9. In the first game a body can still be hit. A missing target ends a book order or active scroll by step end.

## Code

| kind | its one builder | change |
|---|---|---|
| Unit departure | `pkg/sim/unitleave.go` unitLeaveRules | Ordered effects by event and World field |
| Actor removal | `pkg/sim/unitleaveremove.go` remove | Retire roots before one compaction, then release bindings |
| Inn contract | `pkg/sim/unitleaveways.go` leaveContracts | Profile sets when a contract ends |

## Proof

| test | rules |
|---|---|
| `TestUnitLeaveCoverage` | 8 |
| `TestUnitLeaveRoundTrip` | 1, 2, 3, 4, 6, 9 |
| `TestATargetThatDiesIsCastAtAsABody` | 9 |
| `TestMissingScrollTargetRefundsReservationAcrossStartedStates` | 9 |
| `TestABodyFelledInAStepHoldsBothCellsUntilItGoes` | 5 |
| `TestTheRemovalSetsTheBitAndChangesNothingElse` | 5 |
| `TestVersusReturnSetsEverySkillToSeventy` | 6 |
| `TestOutpostMemberItemsAreNew` | 6 |
| `TestSecondSummonTakesDepartedUnitsInPlayerOrder` | 7 |
| `TestSecondPoolSkipsPeopleOnlyInRussianBuild` | 7 |

Release tests at the release include `TestReleaseDeadActorRetainedOrderStateSAVReloads`,
`TestReleaseSecondGameInnInterceptUnitSetsOutForTheInn` and `TestReleaseRuntimeIDOutpostChecksInShippedMaps`.

## Open debt

- What a first-game spell hits after the original target object is destroyed remains open.
- Original effects and detached shots on reuse of the same identity remain unresolved.
- The first game's contract lifetime before a slot is reused remains unresolved.
