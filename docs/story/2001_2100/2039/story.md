# A fallen Ghost and the spellcaster caption

## Result

In the first game, a Ghost raised with zero health falls and disappears.
It can take a blow while falling, and loading a save resumes its fall.
A creature that knows a spell shows SPELLCASTER on its fully revealed card even when it is worth no experience.

## Authority

- DIV-037. MAGIC-SING-019 (c), MAGIC-249 and UNIT-191 give the Ghost row and the corpse values.
  MAGIC-250 finds no difficulty change in the calls searched (Medium). MAGIC-570 gives signed halving.
- UNIT-224 amends MAGIC-570. Zero health starts the fall. HERO-ZERO-070 covers the ground case.
  UNIT-281 gives stage zero and the row's count of 12 on both installs (High / Medium).
  The ordered blow depends on a victim check (Medium).
- DIV-1809. UNIT-311 and UNIT-312 give the named creature's book. UNIT-231 gives the masked update.
  TEXT-135 gives the caption test (High). TEXT-136 found one direct site in the decoded instructions (Medium).
  TAVERN-035 and TAVERN-036 cover fresh inn stock and 16 inspected English cards (High / Medium).

## Rules

1. A corpse maximum of 0, 1 or -1 gives a Ghost with zero health and maximum. It takes no movement order.
2. Its first actor update halves defence once. At the end of its row's count the Ghost leaves no body.
3. An ordered blow in reach can damage the falling Ghost without restarting the count.
4. Saving and loading during the fall preserves health, defence and the time left.
5. A creature's full card reads spells 1 through 28, even without mana or experience. An empty book gives no caption.
6. Only disclosure level 7 shows the caption. Heroes stay excluded. People still need positive maximum mana.
7. The second game's card keeps its mana gate and projected value.

## Code

| kind | its one builder | change |
|---|---|---|
| raised actor | `sim.raisedGhost` through `createActor` | first corpse raise profile requests the existing deferred fall |
| life and occupancy | `LifeState.holds`, `counted` | the pending marker and fallen stage distinguish this body from an unmarked 0/0 actor |
| fall | `fallScriptHealth` through `clearFelled` | reuse the actor pass and `decayDwellBody` |
| physical blow | `resolveBlow`, `reportPhysicalBlow`, `payExperience` | admit the fall and skip division by zero |
| SAV actor | `savedActorValueRecord`, `projectDeadActors` | keep the idle state and ordinary stage and timer |
| SAV admission | `admitOriginalActorRegistry`, `originalDyingEntity`, `ImportOriginalActorPools` | accept a falling actor at maximum zero |
| caption | `gameFiles.spellcasterValue` to `ui.panelText` | pass live membership to the existing card |

## Proof

| test | rules |
|---|---|
| `TestControlSpiritRaiseHasNoHealthFloor` | 1 |
| `TestZeroHealthGhostFallsForItsRowsDyingTime` | 1, 2, 3 |
| `TestCurrentConsumedCorpseZeroIDSAVAndMissingBinding` | 2, 4 |
| `TestEveryCreatureGetsTodaysBookOnBothGames` | 5 |
| `TestFirstGameMissionCardSpellcasterValueByActorKind` | 5, 6 |
| `TestFirstGameInnCardStatesSpellcasterForAMageOnly` | 6 |
| `TestSpellcasterValue` | 5, 6, 7 |
| `TestSecondGameCardSpellcasterKeepsItsRule` | 7 |

Release tests at the release: `TestReleaseRaisedGhostSurvivesSAV`, `TestReleaseRaisedGhostTakesItsWholeUnitsRow`,
`TestReleaseInformationCardStatesLoadOnlyForTheHeroes`, `TestReleaseTooltipMonsterSpellListOnCreatureCard`.

## Open debt

- DIV-037 awaits original timing and targeting observations and the remaining constructor reads.
  The engine pays no damage experience at zero maximum. The original reward is Unknown.
- DIV-1809 awaits drawable update traces, including after loading and teaching.
