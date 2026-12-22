# The owner's answered order-machine questions follow the research in both games

## Result

A Drain Life that takes no health no longer turns its target hostile or makes it remember the caster, in both games.
In the second game a scripted Dwell command now makes each member hold its own cell and widens the group's circle to
the command's range, and a scripted Guard command with range zero raises the circle to the guard minimum. A caster hit
by its own Darkness in the second game records the map's corner as its cell to run to. The first game's Dwell stays a
command that changes nothing. No Druid patrol and no evacuation walker is built; the ledger holds what is unread.

## Authority

- Owner: one order, group and AI machine per game through one builder per kind; every row built or in the ledger.
- `AI-826` (High / Medium), `AI-827`: first game, the Drain Life arm leaves before the hook when it takes no health.
- `R2-ENGINE-1892` (High EN, Medium RU): second game, the same arm exit.
- `AI-828` (High / Medium), `AI-829` (Medium), `R2-ENGINE-1898` (Medium): remembered cell and the Darkness self-hook.
- `AI-830` (High / Medium), `AI-831` (High / Medium): first game, Par0 18 stores and calls nothing.
- `R2-ENGINE-1893` (High EN, Medium RU), `R2-ENGINE-1726`: second game, action 6 selectors 1 and 18.
- `AI-832`, `AI-833`, `AI-834`, `R2-ENGINE-1895`, `R2-ENGINE-1896` (Medium / Unknown): no Druid patrol, no walker found.
- DIV-5403 and DIV-5404 written, DIV-5405 to DIV-5412 unused. DIV-1247, DIV-1600, DIV-4905 updated.

## Rules

1. First game, High for the arm: a Drain Life roll taking no health leaves no remembered cell and no relation change.
2. Second game, High EN, Medium RU: the same; a roll that takes health still runs the hook.
3. Both games, Medium: a caster in its own Darkness remembers its own cell and runs the hook on itself.
4. Second game, Medium: a blow struck on the victim's own cell records the map's corner cell as the cell to run to.
5. First game, High for the exit, Medium for other readers: a Dwell node changes nothing and is reported as a gap.
6. Second game, High EN, Medium RU: Dwell writes programme 18, each member's own cell and a circle raised to its range.
7. Second game, High EN, Medium RU: Dwell with range zero writes 20 below the guard floor, Guard writes the floor 8.

## Code

| kind | its one builder | change |
|---|---|---|
| blow hook | `pkg/sim/world.go` flipOnBlow | unchanged; the Drain Life arm calls it only after the roll |
| Drain Life arm | `pkg/sim/spelldrain.go` applyDrainLife | moved out of the cast body; the hook follows the roll |
| second game blow record | `pkg/sim/guardstrike.go` recordBlow | a striker on the victim's cell writes cell 0 |
| script group command | `pkg/sim/savedgroupcommands.go` cmdSavedGroupOrder | Dwell is one more case of Guard's |
| Group programme words | `pkg/sim/groupwords.go` setGroupWords | one more row, the script Guard's own byte |
| game profile | `pkg/sim/grouproute.go` groupRouteProfile | dwells flag; table in `groupcommandprofile.go` |
| script support | `pkg/sim/script.go` scriptInstantRuns | the game's group command table joins the shared one |

## Proof

| test | rules |
|---|---|
| `TestDrainLifeThatTakesNoHealthRunsNoBlowHook` | 1, 2 |
| `TestDarknessPulseRunsBlowHookOnCasterInBothGames` | 3 |
| `TestTheSecondGameAwayCellScalesByTheLargerAxis` | 4 |
| `TestFirstGameDwellChangesNothing` | 5 |
| `TestDwellIsAGapOnlyInTheFirstGame` | 5, 6 |
| `TestSecondGameDwellIsTheGuardSetterAtProgramme18` | 6, 7 |
| `TestScriptGuardTakesItsRange` | 7 |

Release tests at the release: none.

## Open debt

- DIV-5403 (evacuation walkers) and DIV-5404 (Dwell's unread helpers) wait for the runs and reads each row names.
