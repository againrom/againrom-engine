# The second fresh divergence pass's forty answers, in both games

## Result

In the first game a click on dark ground under a spell armed by the cast key now moves the units and
puts the spell down, as the original's click does; a spell chosen in the open book stays. When the cast
key itself opened the book, the book stays open and the spell stays armed after the click (Medium, as
the DIV-3324 row reads).

In the second game an attack order gathers the ordered units into one new group, so they no longer walk
back to their old group's cell after the fight; a computer healer heals once per group pass, every sixteen
ticks; and a save writes a placed person's own weight as the weight of what he wears. Forty rows now carry
the answers.

## Authority

- Owner: «implement in big batches»; board card w-plan-div-close. Evidence of every row: the review report.
- Built: DIV-3324 (AI-1286, High / Medium); DIV-1517 and DIV-5828 (R2-ENGINE-3810, High / Medium).
- Built, plainest reading of a Medium answer: DIV-5018 (R2-ENGINE-3818); DIV-3358 (R2-ENGINE-3820).
- Ledger only, answer agrees or changes nothing seen: DIV-1489 (ANIM-126, ANIM-129..132, High / Medium),
  DIV-3445 (SAV-1118, TERR-FOG-275, Medium), DIV-166 (MENU-215, High / Medium), DIV-986 (AI-1287, High /
  Medium), DIV-1633 (AI-364, AI-1046, Medium), DIV-1520 (AI-658, AI-659, AI-1112, Medium), DIV-1543
  (AI-471, MAGIC-644, Medium), DIV-1555 (AI-929, Medium), DIV-3557 (MOVE-292, High / Medium).
- Ledger only, continued: DIV-1600 (MAGIC-653, Medium), DIV-1581 (AI-1290, High / Medium), DIV-1247 (no
  claim), DIV-4456 (R2-ENGINE-3814), DIV-4888 (R2-ENGINE-3812, 3813), DIV-4488 (R2-ENGINE-3815),
  DIV-4691 (R2-ENGINE-3816), DIV-4886 (R2-ENGINE-3817), DIV-3269 (R2-ENGINE-3819), DIV-4502
  (R2-ENGINE-3811), DIV-4503 (R2-ENGINE-3830), DIV-4224 (R2-ENGINE-635 and others, Medium).
- Ledger only, continued: DIV-2777 (R2-ENGINE-3837, 3838), DIV-4843 (R2-ENGINE-3835, 3836).
- Untouched, open, waiting for the runs the experiments name: DIV-1316, DIV-5366.
- Still open on a run the experiment names: DIV-1523, DIV-4639, DIV-4249 (Unknown).
- Open, answer differs, not built here: DIV-4225 (R2-ENGINE-3832, 3833, Medium), DIV-5154 (R2-ENGINE-3834).
- Owner keeps the engine rule after the claim («1-4 да»), ledger only: DIV-1519 and DIV-3310 (AI-1291),
  DIV-1544 (AI-1293), DIV-2372 (AI-1292), DIV-4544 (R2-ENGINE-3831).
- Owner rejects the claim's reading («5 вы неверно прочитали»), ledger only: DIV-4186 (R2-ENGINE-635,
  637); Iglez joins at the end of the stage-30 talk as built; the join moment stays Unknown until a run.

## Rules

1. A click under the move cursor a cast shows off sight, units selected, drops a key-armed Cast to the book.
2. A spell chosen in the open book stays chosen and armed after that click.
3. In the second game an attack order moves its units into one new Group at order 0, refused ones too.
4. In the second game a computer healer runs its heal only on the Group pass tick.
5. In the second game SAVE writes a native person's own weight as his worn set's weight.

## Code

| kind | its one builder | change |
|---|---|---|
| map click to order | `pkg/ui/command.go:877` command | a cast arm's move clears the key arm (line 1607) |
| Cast arm state | `pkg/ui/quickspells.go:184` endCastOnce | its drop split out as dropCastKeyArm (line 193) |
| attack order Group | `pkg/sim/ordermembers.go:115` groupAttackOrder | second-game rule data (gameprofile.go:511) |
| computer support cast | `pkg/sim/autocastsetting.go:211` supportCast | policy field groupPassOnly (line 228) |
| script pass step test | `pkg/sim/sessionclock.go:58` tickClocks | row field scriptPassStep (line 55) |
| SAV actor fields | `pkg/game/savactorproject.go:129` projectWornOwnWeight | both games (savdocument.go:350) |

## Proof

| test | rules |
|---|---|
| `TestCastClickOnDarkGroundMoves` | 1, 2 |
| `TestAnAttackOrderMovesEverySelectedUnitIntoOneFreshOrderZeroGroup` | 3 |
| `TestARefusedAttackMemberJoinsTheGroupAndKeepsItsState` | 3 |
| `TestComputerHealReadsTheSignedManaWord`, `TestCastRequestRecord` | 4 |
| no fast test; the second game's release SAV witnesses | 5 |

Release tests at the release: the second game's SAV hash witnesses, `TestCastRequestRecord`'s scenarios.

## Open debt

- DIV-4225 latch moment and DIV-5154 flier move: a later story.
- DIV-4186: the join moment waits for a run of the original.
