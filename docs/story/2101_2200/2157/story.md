# A mage can stop to help and a fighter can clear a passage

## Result

A mod can let a mage pause to help the party on the way to a destination.
The mage stands still to cast and resumes the walk after recovery.
The example adds a switch and a health threshold to each mage's spell book.
The switch starts off.
One function can choose spells both at rest and on the move.

A computer fighter can strike a fallen unit that blocks the way and resume chasing the same target.
A second example lets the host decide whether fighters may finish their own allies.
A finished ally can no longer be healed.

## Authority

- Owner request to let a walking mage stop to help in both games.
- Owner request for the same fields in both spell choices and one table of events.
- DIV-3191 requires a standing cast through the same order as a player's cast.
- DIV-7886 gives a free mage a separate choice of spell at rest.
- DIV-7999 covers the optional pause between steps.
- DIV-8000 covers the owner's request for a computer band to finish a fallen ally in its way.
- MOVE-641 and R2-ENGINE-7570 describe the two cells a fall can block (High/Medium).
- Deliberate clearing in either original remains unknown.

## Rules

1. A human player's permanent mage may stop once at an intermediate cell centre. The next stop needs another step.
2. Mages who finish a step together each get a choice, up to eight calls per tick in unit order.
3. A new order, attack, pickup, collection, retreat, escort, building use or other action takes priority.
4. Only available support spells and their targets appear. An assigned spell can qualify on its own.
5. The first game's idle heal keeps its mana reserve when support is off.
6. Passing or returning an unlisted pair leaves the walk and random draws as they were.
7. The example heals below the chosen percentage and otherwise tries Haste. Each mage must opt in.
8. A save during the pause keeps the setting, spell and destination. The two players still agree after loading.
9. The ordinary casting rule keeps its own turn, attack forecasts and decisions.
10. Both choices have the same fields. In motion, walking is 1 and attacks is empty. At rest, walking is 0.
11. A new destination given during a cast replaces the old one. The mage finishes casting before moving.
12. A walking mage accepts only a pair. A third part gets a message to leave out lead.
13. If two mods supply the same spell choice, only the ordered winner answers.
14. Each event keeps its trace text. Only training, spell and weapon choices allow a setting change.
15. Only a computer melee fighter chasing a living foe can ask after a failed near search.
16. A missing, distant or stale first step gives no offer. One visible fallen unit alone must block the whole move.
17. Conflicting or unbound slots, two blockers, walls, neutral units and units that cannot be healed give no offer.
18. At most one fighter asks per body per tick, in unit order. Each accepted swing reserves the body across bands.
19. Each fall allows up to ten attempts. A miss or a hit that deals no damage counts. A new fall resets the count.
20. A new order, withdrawal, revival or loss of the target or the blocked step cancels the strike.
21. An allied strike preserves relations and prior credit. Death still counts for quests and opens the way as usual.
22. A save or a guest joining keeps the turn, strike, recovery, both targets and the number of attempts.
23. Only True allows a swing. The example spares allies until the host opts in. Passing preserves orders and draws.
24. A player save with an invalid count loads with zero attempts. The fighter cancels the strike on the next step.
25. If a save assigns two fighters to one body, only the first in turn order may strike.
26. In `on_clear_path`, `attacker` chases `target`. If `fallen` belongs to the same side or an ally, `ally` is 1.

## Code

| kind | its one builder | change |
|---|---|---|
| script event | `pkg/modrt/events.go` events | set call limits, trace formats and permission to change a setting for walking support and clearing |
| spell fields | `pkg/modrt/events.go` castFields | share both choices and mark a walking mage |
| step | `pkg/sim/unitwalk.go` runUnitPart | check completion around the movement pass |
| spell choice | `pkg/sim/castrule.go` castOptions and `pkg/sim/spell.go` autoCastOrderAt | filter the book, include assigned support and keep the idle heal when support is off |
| cast | `pkg/sim/castrule.go` castByRule | start the listed choice through startUnbidden and castOrder |
| settings | `ui.entry` in march and clearway | show the mage's controls and the host's switch |
| clearing strike | `pkg/sim/route.go` cellsOpenExcept and `pkg/sim/engage.go` attachAttack | discount one body without another search and queue the foe until the strike ends |
| save | `pkg/sim/actioncontinuation.go` Actions | carry the byte in mission actions and in the World as an entity fact |

## Proof

| test | rules |
|---|---|
| `TestWalkCastStopsOncePerStep` | 1, 2, 3, 4, 5, 6, 11 |
| `TestMarchHealsAndResumesAfterLoad` | 1, 2, 7, 8 |
| `TestCastRuleSharesAutomaticChoices` | 9 |
| `TestPassingCastRuleKeepsDrawsAndHash` | 9 |
| `TestTutorModChoosesByTheForecast` | 9 |
| `TestTrainingAdmissionLimitsAndPrecedence` | 10, 12, 13, 14, 23, 26 |
| `TestScriptFieldsMatchGuide` | 10, 26 |
| `TestClearPathDuringPursuit` | 15, 16, 17, 18, 19, 20, 21, 23, 24, 25, 26 |
| `TestClearwaySavesAndJoin` | 14, 19, 22, 23, 24, 26 |

Release tests at the release: `TestReleaseASupportSeriesSurvivesSavesAndTowns`,
`TestReleaseCastOrderSAVRestoresTheCast`.

## Open debt

none
