# The third fresh divergence pass's answers, in both games

## Result

In the second game a lasting spell's duration at a power above the normal range wraps past its word
instead of stopping at the longest duration. The first game changes nothing a
player sees: its answers agree with the game, wait for the owner, or wait for a run of the original.
Every row the nine experiments answered records its answer; the review report holds each row's claims.

## Authority

- Owner: «implement in big batches»; board card w-plan-div-close. Rows per experiment: the review report.
- Built, second game: DIV-2616 (R2-ENGINE-4046, High / Medium).
- Open, second game: DIV-5377 (R2-ENGINE-4026 reads the Group sight lists, not the heal list `L2.06596`).
- Stop for the owner: DIV-331 (MENU-221, Medium): the original heals itself, else the first wounded of
  the block list by rings; this build ranks own Player, then allies. DIV-1809 (UNIT-231, Medium): a
  creature keeps drawable value 0, against the owner's observation of spell-using creatures' captions.
- Open, answer differs, not built here: DIV-5847 (AI-1296), DIV-037 (UNIT-224), DIV-5126 (MOVE-305),
  DIV-4446 (R2-ENGINE-4044), DIV-4426 (R2-ENGINE-4089), DIV-5510 (R2-ENGINE-4088), DIV-5103
  (R2-ENGINE-4084), DIV-4765 (R2-ENGINE-4064).
- Ledger only, first game: DIV-1518 (AI-1294), DIV-1664 (AI-1295), DIV-2157 (MAGIC-657), DIV-3681
  (MAGIC-658), DIV-5139 (UNIT-225), DIV-5160 (MAGIC-659), DIV-1725 (MAGIC-660), DIV-1607 (AI-1297),
  DIV-5377 (AI-1298), DIV-1413 (SAV-1663), DIV-3359 (UNIT-230), DIV-5176 (MOVE-304), DIV-1582 (AI-1303),
  DIV-1509 (AI-1304), DIV-818 (AI-1305); older claims only: DIV-5873, DIV-3470, DIV-2307, DIV-2032,
  DIV-1727, DIV-5867, DIV-2033, DIV-5846, DIV-1877.
- Ledger only, second game (R2-ENGINE-): DIV-5139 (4025), DIV-5335 (4020), DIV-5096 (4021), DIV-5136
  (4022), DIV-4997 (4023), DIV-4840 (4024), DIV-2618 (4040, 4041), DIV-4388 (4042), DIV-4718 (4043),
  DIV-4385 (4045), DIV-2862 (4047), DIV-5403 (4060), DIV-4799 (4061), DIV-5404 (4062), DIV-4905 (4063),
  DIV-4882 (4065), DIV-4894 (4080), DIV-4895 (4081..4083), DIV-5301 (4090), DIV-4591 (4085), DIV-4336
  (4091), DIV-5713 (4086), DIV-4512 (4087), DIV-4471 (4100), DIV-4479 (4101), DIV-4175 (4102), DIV-4472
  (4103), DIV-5211 (4104), DIV-4191 (4105).
- Ledger only, second game, older claims composed: DIV-5135, DIV-5160, DIV-5276, DIV-5273, DIV-4767,
  DIV-5016, DIV-5017, DIV-4424, DIV-4337, DIV-4304, DIV-3045, DIV-5049.
- Not reached, open on the runs the experiments name: DIV-2500, DIV-1741, DIV-4059, DIV-3356, DIV-944,
  DIV-1577, DIV-558, DIV-348, DIV-5017 first game, DIV-4289, DIV-2620, DIV-3051, DIV-4592, DIV-4305.

## Rules

1. In the second game a slow-law spell duration word keeps the low 16 bits of its product.

## Code

| kind | its one builder | change |
|---|---|---|
| spell duration word | `pkg/sim/spellvalues.go:206` spellLastingTicksUnder | row data durationWraps (spellrow.go:26, :81) |

## Proof

| test | rules |
|---|---|
| `TestSecondLastingDurationWordWrapsPastItsSixteenBits` | 1 |

Release tests at the release: none; no release test names either builder.

## Open debt

- DIV-331 and DIV-1809: the owner rules.
- DIV-5377 second game: a claim on whether the heal list `L2.06596` holds a wide unit once.
- DIV-2616: a power above 255 (an unclamped item cast, `R2-ENGINE-020`) is clamped before the wrap.
- DIV-5847, DIV-037, DIV-5126 and the second-game rows above that differ: a later story or a run.
