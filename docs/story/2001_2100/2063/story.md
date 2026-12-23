# The second game's tick runs in the order of the original

## Result

In the second game the computer's groups now decide before your orders of the same moment are read, as in the original.
A computer group finishes its whole turn, with its own flight or back-off, before the next group decides.
Then your orders act, then spells and clouds, then the units.

In both games a spell that waited for the end of a blow or a step lands its whole wind-up after it begins.
Before, it landed one tick early.
A network game stays equal on both machines, and a saved game goes on from any moment of the cycle.

## Authority

- `R2-ENGINE-4980` (High / Medium, EN; RU read in part): group turn, commands, actors.
- `R2-ENGINE-5136` (High / Medium, EN and RU): casting bodies, then areas, then ordinary actors. Medium: that a
  caster's area enters the walked list at the insert, and that a casting body ever inserts one.
- `R2-ENGINE-1262` (High / Medium): a cast begun at step s lands at s + c.
- First game, the same count: `MAGIC-CASTTICK-030`, `MAGIC-TELEPORT-370` (High / Medium) count the tick that starts the
  cast as 0; `AI-489` (High / Medium) lets the tick that takes a cast order idle before it.
- First game, the order: `AI-371`, `SESS-283`, `AI-654`, `AI-WITHDRAW-026`. The two games agree: script,
  groups with their withdrawal, commands, effects, actors. The first game's build keeps its older order (`DIV-7052`).
- Unknown: the RU twins of the group turn, the drain and the step (`R2-ENGINE-4980`); built from EN.

## Rules

1. An order given on a group tick acts after the computer's groups have chosen; they meet it 16 steps later.
2. A computer unit's flight or back-off happens in its own group's turn, before the next group's arm; a patrol too.
3. A cast lands its whole wind-up after the step that begins it, in both games, also one that waited in the queue.
4. A caster that a script or a building makes on the group tick lands its spell on the next step, never on the same.
5. Two machines given the same orders hold the same state after every step.
6. A SAVE is possible after every step, and a LOAD goes on as if there had been none.
7. The first game keeps its own list: groups, patrols, effects, casts, then the commands.
8. When a member of a group is absent, a patrol listed behind it does not act, as no other unit behind it does.

## Code

| kind | its one builder | change |
|---|---|---|
| step | `pkg/sim/step.go` stepWorld | walks the game's list of passes |
| step order | `pkg/sim/steporder.go` sessionStepOrder, nativeStepOrder | one list per game, as data |
| clock row | `pkg/sim/sessionclock.go` tickClocks | holds the list in place of three hooks |
| group turn | `pkg/sim/savedgroups.go` savedGroupPassTraced | an authored patrol acts and withdraws in it |
| pending script casts | `pkg/sim/scriptcast.go` landScriptCasts, queueCasts | lands only those the step found |

## Proof

| test | rules |
|---|---|
| `TestTheStepRunsTheGroupTurnThenTheCommandsThenTheActors` | 1, 2, 3, 4, 6, 7, 8 |
| `TestTwoMachinesAndALoadAgreeAtEveryStep` | 4, 5, 6 |

Release tests at the release: none.

## Open debt

- `DIV-7052`: the first game takes its commands behind the effects and the casts.
- `DIV-7053`: each arm runs over all actors, not each actor whole, in both games.
