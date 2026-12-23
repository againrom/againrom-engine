# Orders and casts in progress go on as in the original

## Result

A mage whose spell does nothing, for example because its target is gone, now rests after it as after any
other spell. A spell ordered while the mage still turns is given up when the mana runs short, after three tries.
Groups that a broken line of the mission script names wake as they do in the original.
A game saved by the original in the middle of a chase goes on with the chase as the original does.

## Authority

- Owner: a mechanic is common to both games until claims of both sides separate it.
- `MAGIC-540`, `MAGIC-406`: a release reads no result, and every path of it enters the recovery.
- `MAGIC-340`, `MAGIC-541`: a cast short of mana is asked again until the third pass.
- `TRIG-277`, `AI-452`: a record left out leaves the activity marks of its other names.
- `AI-1512`: a strike starts its pass count at 0 and adds one at every pass.
- `SAV-1590`: the first pursuit pass after a LOAD counts the static route list.
- `AI-1624`: Roam takes the first member's cell and leaves a running order alone.
- `AI-ACQUIRE-002`, `AI-327`, `AI-PURSUE-040`: the acquisition writers store order 6, the engage writer order 5.

## Rules

1. When a paid book cast is released, the caster recovers, whether the cast did something or not.
2. When a player's caster faces the aim short of mana, the order ends after three refused passes.
3. When a script record is left out, the Groups its other names reach are active; a group count marks none.
4. When a strike runs, its order counts the passes since it began, and SAVE writes the count.
5. When a loaded pursuer has no static route left, he walks to the end of his search and counts no near list.
6. When the script orders Roam, a member's running walk or strike goes on until the Group's next pass.
7. When the target dies, a paid wind-up goes on. In the first game a target removed from the World ends it (DIV-3310).
8. When an automatic cast ends short of mana, the Group's order stays as it is.

## Code

| kind | its one builder | change |
|---|---|---|
| book cast record | `stepBookCasts` in `pkg/sim/spell.go` | recovery after every paid release; short cast asks again |
| lost target | `clearInvalidTargetReferences` in `pkg/sim/target.go` | keeps a paid wind-up and the recovery |
| attack cycle | `advanceAttack` in `pkg/sim/combat.go` | the order's pass count |
| mission-start Groups | `constructedGroups` in `pkg/sim/carriers.go` | marks of left-out records |
| script compiler | `compileScriptFrom` in `pkg/mapload/script.go` | names of left-out records |
| loaded route | `savedWalk` in `pkg/sim/savedmotionroute.go` | a pursuit counts the static list |
| script Roam | `cmdGroupRoam` in `pkg/sim/grouproam.go` | keeps the running order |

## Proof

| test | rules |
|---|---|
| `TestAnOrderRunsOnAsTheOriginalsRecordSays` | 1, 2, 4, 5, 6, 7, 8 |
| `TestATurningCastShortOfManaEndsAtTheThirdPass` | 2 |
| `TestALeftOutRecordWakesTheGroupsItNames` | 3 |
| `TestMissingCastTargetPreservesTheIndependentValidProducer` | 7 |

Release tests at the release: none of its own; the mission pins move with rules 1, 3 and 4.

## Open debt

- DIV-2894 waits for the run `AI-1473` names.
- DIV-1434 and DIV-6430 wait for the words a dead actor keeps.
- DIV-1639, DIV-2557 and DIV-2028 each need a saved state of their own.
- DIV-3097: no shipped start holds a cell that two writers meet.
- DIV-5585: no claim says what the player sees of the mark.
