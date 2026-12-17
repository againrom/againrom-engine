# A computer group wakes at the next activity recount, not the moment a hero comes near

## Result

In the second game a group of computer units that stands out of reach no longer starts acting the instant a
hero walks up to it or wounds one of its members. It wakes at the game's next activity recount, which comes
once every 16 ticks, when a game is loaded or joined, and right after a spell is applied. Between recounts the
group keeps the state the last recount gave it. The first game is unchanged.

## Authority

- Epic 134 questions 12 and 78 (second game): a group becomes active on the next recount.
- `R2-ENGINE-4543` (High scans / Medium): the recount has four callers (the LOAD join, the turn routine, two
  spell-apply sites); no step, strike or damage path reaches a group directly; a walk into cover or a drop in
  health changes nothing until the next recount; the turn routine runs it once in 16 session ticks.
- `R2-ENGINE-087`, `R2-ENGINE-2997`, `R2-ENGINE-2998`, `R2-ENGINE-4425`: what the recount marks (the 5 x 5
  coarse block of a human unit, health below maximum, the forced word), unchanged here.
- DIV-4909: the session tick counter the cadence follows.

## Rules

1. In the second game group activity is recounted at a step start with the tick counter 0 mod 16 and after a spell.
2. Between recounts a hero that walks into a group's range, or a member that is hurt, wakes nothing.
3. A loaded game recounts at once and then keeps the saved tick counter's 16-tick rhythm.

## Code

| kind | its one builder | change |
|---|---|---|
| second-game activity mask | `recountROM2Activity` in `pkg/sim/rom2activity.go` | the old per-call computation becomes the recount and its result is kept; `rom2ActivityMask` only reads it |
| recount triggers | the step entry, `castSpell`, `castSummon`, and the first read of a decoded world | each calls the one recount; no second path |

No save field is added: the kept mask is derived state, absent from the byte form and the digest.

## Proof

| test | rules |
|---|---|
| `TestSecondGameActivityRecountsOnceEverySixteenTicks` | 1, 2 |
| `TestSecondGameDecodedWorldRecountsActivityOnFirstUse` | 1, 3 |

## Open debt

- DIV-6594: the claim does not fix the phase against the tick counter; phase 0 is chosen (Medium). The turn
  routine's recount at counter 6 mod 16 is not copied.
- Which spell arm holds which of the two original spell-apply recounts is unread; the engine recounts at every
  applied book spell and summon.
