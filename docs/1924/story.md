# First-game spells pay when the caster faces its target

## Result

In the first game a mage or creature that has to turn before a spell now spends its mana on the tick it comes to
face the target, not when the order is given. A caster that has lost the mana by then casts nothing and pays
nothing. A spell picture that the original lets a flying projectile leave on a unit, Poison Cloud's among them,
now stands over that unit and counts down. The second game changes nothing a player sees.

## Authority

- Owner: board epic w-plan-div-close, cards s-dc-3336, s-dc-2733, s-dc-076;
  «Всецело тратимся на» (pass 3).
- Owner ruling: arithmetic that consumes the random stream matches the original; one seed.
- Built, narrowed: DIV-3336 (MAGIC-340 High / Medium, MOVE-107 High / Medium, AI-446 High / Medium,
  MAGIC-TELEPORT-370 High / Medium). Medium outcome; plainest reading: the payment and the refusal share the
  Teleport's admission tick. Left: the order's own mana test of a one-shot cast; the retry count.
- Built, narrowed: DIV-076 (MAGIC-MARK-060 High / Medium, MAGIC-CLOUD-065 Poison Cloud clause, MAGIC-089,
  MAGIC-090 High). The Poison Cloud writer draws no random value. Left: R0615 among same-kind elements.
- Narrowed: DIV-2733 (MAGIC-279 High / Medium / Unknown, MAGIC-285 High / Medium). The draw order in the tick,
  the bolt's display height and the client consumers of the stream are missing; the row names them.
- Random draw order: unchanged. The mana fall moves later in every turning first-game cast, so replays of such
  casts and the world hash change.

## Rules

1. In the first game a book cast whose caster turns pays on the tick its facing reaches the heading.
2. A first-game caster short of the cost on that tick pays nothing; a one-shot cast ends without a release.
3. A cast that needs no turn pays at the order; a second-game cast still pays when its wind-up starts.
4. A first-game projectile call of a held-mark picture appends one element at 0xffff, with no by-kind check.
5. Poison Cloud's held element draws one record above the unit at phase countdown mod 6 and crosses the snapshot.

## Code

| kind | its one builder | change |
|---|---|---|
| cast payment time | `pkg/sim/gameprofile.go:135` castPayTime, `spelldelivery.go:232` castPayTimeRule | `payAtAdmission` row |
| mana payment | `pkg/sim/spelldelivery.go:207` admitBookPayment, `:251` paymentAwaitsFacing | the row's wait |
| cast admission, facing gate | `pkg/sim/spell.go:2055` stepBookCasts, `:1711` castHeldNextTick | pays on hold end |
| mana refusal | `pkg/sim/spell.go:1671` refuseCastMana | the release's refusal, shared |
| projectile target mark | `pkg/rules/spelleffect.go:94` pictureCapabilities, `pkg/game/effectmark.go:150` | `TargetMarkHeld` |
| mark records | `pkg/render/terrain/effectmark.go:158` poisonCloudMarks | none |
| mark snapshot | `pkg/game/actionvisual.go:217` validateTargetMarks, restoreTargetMarks | held elements |
| figure draw, stream | `pkg/game/spellpath.go:47` boltSeed, `spellbolt.go:69` showerCohorts | none (DIV-2733) |

## Proof

| test | rules |
|---|---|
| `TestASecondGameCastPaysWhenItsCasterFacesTheTarget` (extended: the first game) | 1, 3 |
| `TestAFirstGameTurningCastIsRefusedForManaWhenItFaces` (new) | 2 |
| `TestEachPictureGetsTodaysMarkDriveUnboundAndSoundPhase` (extended) | 4 |
| `TestProjectileMarksFollowPositiveResolvedActorCalls`, `...ExcludeCallsWithoutActorCallback` (extended) | 4 |
| `TestProjectileTargetMarksRefreshKindsAndClearStaleBindings` (extended) | 4, 5 |

Release tests at the release: `TestReleaseMission80AstralBookTeachesTeleportAndReachesTheGrave`,
`TestReleaseActionCadenceUsesShippedHumanoidWeaponAndSpellInputs`, `TestReleasePlayerCastApproachSaveColdLoad`
(installed first-game casts that may turn first); none names the held mark.

## Open debt

- DIV-3336: a claim on the client's mana test before a cast order, and on the retry count after a refusal.
- DIV-076: a claim on which same-kind element R0615 returns.
- DIV-2733: the draw order in the tick, a simulation-side display height, an owner ruling on client consumers.
