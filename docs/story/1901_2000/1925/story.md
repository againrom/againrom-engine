# The second game keeps its whole-tick count through a save, and a zero recovery lasts 256 steps

## Result

In the second game the world now keeps its own count of whole ticks, as the original does, and a save and a load
carry it. After loading a save the original wrote, units heal on the passes that save names, and the next save
writes the count the game reached rather than the one it loaded. A unit whose recovery after a blow or a cast comes
to zero in its byte now waits 256 steps, as the original does, instead of acting again at once. The first game does
not change.

## Authority

- Owner: «Всецело тратимся на» (divergence closure pass 3); cards s-dc-4909, s-dc-4966.
- `R2-ENGINE-3832` (High / Medium): the result chain runs after the tick becomes 15 mod 16, then Session `+0` adds 1.
- `R2-ENGINE-3645` (High / Medium): the constructor stores Session `+0` and `+4` as 0; the save writes both; LOAD
  reads both back (that LOAD builds a new server is Medium).
- `R2-ENGINE-3040` (High / Medium / Unknown), `R2-ENGINE-3273` (High / Medium): the recovery arm decrements before
  its zero test, so a stored 0 lasts 256 steps; seen on the EN original.
- `DIV-4909`: narrowed to the per-player pass. `DIV-4966`: closed.

## Rules

1. A second-game World's whole-tick count is 0 at mission start and adds 1 when the tick becomes 15 mod 16.
2. A second-game SAV writes that count after the tick, and LOAD gives the World the count the SAV holds.
3. The second game's health pass and Guard B's group clock read that count.
4. A second-game recovery byte of 0 after a blow, a weapon cast, a book cast or a scroll cast lasts 256 steps.
5. A second-game SAV writes such a wait as the byte 0 at phase 7, and LOAD reads that byte back as 256 steps.
6. The first game's clock and recovery counts do not change.

## Code

| kind | its one builder | change |
|---|---|---|
| session tick | `pkg/sim/sessionclock.go:106` advanceNativeTick | holds the count; per-player pass not built |
| Session record in SAV | `pkg/sim/sessionclock.go:132` SavedClock, `pkg/game/savdocument.go:289` | writes the held count |
| Session record LOAD | `pkg/sim/sessionclock.go:126` restoreNativeClock | keeps the count the SAV gave |
| count readers | `pkg/sim/regen.go:36` regenPass, `pkg/sim/guardstrike.go:35` groupClock | read the count |
| recovery countdowns | `pkg/sim/spell.go:1463` castRecoveryTicks, `:1494`, `:2156` | byte 0 is 256 steps |
| Entity record in SAV | `pkg/game/savactoractions.go:13` and `:302`, `:617` | phase-7 byte through RecoverySteps |
| World byte form | `pkg/sim/rom2missionsavebinary.go:46` appendROM2MissionSave | names a 256 wait |

## Proof

| test | rules |
|---|---|
| `TestSecondGameWholeTickCounterIsHeldAndKept` | 1, 2, 3 |
| `TestSecondGameRecoveryByteZeroLasts256Steps` | 4, 5, 6 |
| `TestCastRecoveryCountPerGameAndSource` (extended) | 4, 6 |
| `TestSecondGameStrikeWindowEndsAtTheCounterWrap` (extended) | 3 |
| `TestSessionClockNativeMalformedAndLateRefusalsAreAtomic` (narrowed) | 2 |
| `TestAWorldWithoutTheClockTakesTheDerivedOne` (older second-game form takes the derived count) | 2 |
| `TestOriginalClockBothDoorsAndLateFailure`, `TestSaveAfterLoadWritesBookCastRecovery` | 2, 5, 6 |
| `TestCastRequestRecord`, `TestGroupWordsRecord` (second-game hashes repinned) | 1 |
| `TestAnOrderAfterAGoneTarget` (fighter relax 1, as installed rows hold) | 4 |

Release tests at the release: `TestReleaseMissionSAVConstructsAbsentSessionTimer`,
`TestReleaseSecondGameLoadedSpellBehavesAsBeforeSave`, `TestReleaseSecondMissionSaveAutoCastChangedBlocking`.

Replays and the world hash: a second-game World hash changes from tick 15 on, as the byte form carries
the count. A World started at 0 heals on the same passes as before. Guard B's clock is one higher than the
old tick over 16 on a step entering at 15 mod 16, so a stamp written or a window tested on such a step
can change a replay. A recovery of 256 changes a replay only where a count reaches it; no installed Units
row does (`R2-ENGINE-3110`), and the Spells Complication column is not censused.

## Open debt

- The per-player pass and its revival of a hero at health -40 or below: `DIV-4909` (Medium, unread player fields).
