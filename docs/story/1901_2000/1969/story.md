# First-game turning casts check facing against the aim heading

## Result

In the first game, a caster turning for a book spell now waits until its current facing actually matches the heading
to its target unit or cell before paying mana or presenting a Teleport. If the target unit moves during the turn, or a
stopped target order cuts the turn short, the caster turns through the turn builder to the live heading without paying
early or casting off heading.

On the tick the facing matches, the spell is admitted, its cost is subtracted or refused for lack of mana, and a
Teleport starts its countdown from that admission. When the caster faces the heading while a loaded step is active,
the cast holds and is not refused until admission. The second game is unchanged: a turning cast keeps its initial
heading without redirecting mid-turn.

## Authority

- Owner: «параллельно список расхождений» and epic w-plan-div-close.
- DIV-3336 (narrowed): first-game turning book cast facing gate, admission payment, mana refusal and Teleport timing.
- MOVE-107 (High / Medium): point gate R0086 and unit gate R0041 require current facing equal to heading; self-casts
  skip the gate; a new desired heading continues from the current byte with no short-arc snap.
- MAGIC-340 (High bodies / Medium outcome): failing facing gate turns without paying; admission R0268 subtracts cost or
  refuses on insufficient mana on a later pass.
- AI-446 (High / Medium): point gate and point turn share one whole-cell heading law from the anchor cell.
- MAGIC-TELEPORT-370 (High / Medium): Teleport loads its charge countdown at admission and relocates charge ticks later.

## Rules

1. A first-game non-self book cast facing gate checks current facing against the live heading to its target or cell.
2. While off heading or under loaded motion, the cast holds via `turnTo`/`requestFacing` and does not pay or refuse.
3. On the tick facing reaches the heading, the cast is admitted and its mana cost is subtracted once.
4. When mana is below cost on that tick, a one-shot cast ends unpaid without releasing or presenting Teleport.
5. A turning Teleport presents and pays on that admission tick and relocates charge ticks later; paid casts count down.
6. Second-game (`payAtWindUp`) turning casts are unchanged and do not redirect mid-turn toward a moving target.

## Code

| kind | its one builder | change |
|---|---|---|
| cast heading and gate | `pkg/sim/heading.go` `castAimHeading`, `castFacesAim`, `faceCastAim`, `turnToCastAim` | shared heading law delegating to `turnTo` |
| turn state | `pkg/sim/facing.go` `requestFacing` | replace stale drawn turn when `arc == 0` changes target |
| cast admission hold | `pkg/sim/spell.go` `castHeldNextTick`, `stepBookCasts`, `presentAdmittedCasts`, `presentBookCast` | gate live facing on `payAtAdmission`, hold motion, refuse only at admission |
| cast mana admission | `pkg/sim/spelldelivery.go` `admitBookPayment`, `paymentAwaitsFacing` | read flight operands for hiding, fan and turn wait |

## Proof

| test | rules |
|---|---|
| `TestASecondGameCastPaysWhenItsCasterFacesTheTarget` (extended: moving target in both games and mid-turn match) | 1, 2, 3, 6 |
| `TestAFirstGameTurningCastIsRefusedForManaWhenItFaces` (extended: tick check, moving target and loaded motion) | 1, 2, 4 |
| `TestATurningTeleportIsAdmittedWhenItsCasterFacesTheDestination` (extended: cut turn, paid and refused) | 1, 2, 3, 4, 5 |
| `TestATurningTeleportDrawsItsRunAcrossTheMove` | 3, 5 |

Release tests at the release: `TestReleaseMission80AstralBookTeachesTeleportAndReachesTheGrave`,
`TestReleaseActionCadenceUsesShippedHumanoidWeaponAndSpellInputs`, `TestReleasePlayerCastApproachSaveColdLoad`.

## Open debt

- DIV-3336: a one-shot cast short of mana is still refused at the order before turning (client mana test is Unknown in
  `MAGIC-340`), and an admission mana refusal ends a one-shot cast or returns a retained order to pending rather than
  retrying for `ord+0x15 > 2` (`MAGIC-340`, `MAGIC-541`, Medium).
