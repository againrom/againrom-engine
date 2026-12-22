# Spell kills train the spell's school, purses go below zero, and first-game monsters and scrolls follow the original

## Result

A spell kill now trains the school of the spell that killed, in both games, and a mage's melee kill trains only
through its weapon's element. A second-game Fire Ball turns both owners hostile at once. A purse a script took
below zero reads, saves and shows as negative in both games, and the second game drops no gold from it. In the
first game a scroll used during a scroll cast is lost to that cast and its own cast costs mana, and a wiped monster
group on a multiplayer map comes back about two minutes later around its centre as new units.

## Authority

- `MAGIC-637`, `MAGIC-638`, `MAGIC-639`, `R2-ENGINE-3565` to `R2-ENGINE-3568`: the kill byte names the spell or
  the live element kind (High; Medium in play). DIV-5228 and DIV-5210 closed.
- `R2-ENGINE-3572` (High copy body; Medium composition): DIV-6128 closed. `MAGIC-640`, `R2-ENGINE-3570`: no change.
- `TOWN-615`, `TOWN-616`, `TRIG-170`, `R2-ENGINE-3573`, `R2-ENGINE-3574`: DIV-6129 narrowed to the shop cell.
- `ITEM-323`, `R2-ENGINE-3571`: DIV-5067 narrowed; the no-re-walk step (Medium) and LOAD re-apply (Unknown) unbuilt.
- `AI-1274` (High per step; Medium across ticks), `AI-1273` (address 8 Unknown, not built): DIV-5014 narrowed.
- `MISSION-112`, `MISSION-113`, `UNIT-214` (High per routine; Medium for the hosted-session gate, computer control
  and the composition): DIV-5303 narrowed, DIV-5300 and DIV-5301 name the second game. `R2-ENGINE-3552`: no change.
- `R2-ENGINE-3551` (High gate; Medium composition), `AI-784`: DIV-6118 closed. `R2-ENGINE-3550` (High compares;
  Medium composition): DIV-3006, DIV-3009 updated. `AI-1267`, `AI-1268`, `MAGIC-633`: no change.
- Evidence and fail-on-base lines: `review/story1900-combat-answers/RESULT.md`.

## Rules

1. When a mage's spell kills, the kill trains the spell's own school, in both games.
2. When a mage's blow kills, it trains the school of the weapon's live element, and nothing without one.
3. When a second-game Fire Ball hits another owner's unit, both owners turn hostile in that hit.
4. When a script takes the purse below zero, the town, the save and the pack read a negative sum that buys nothing.
5. When the second game's purse is below zero, a gold drop is refused and changes nothing.
6. When a first-game reader uses a scroll during a started scroll cast, the release destroys it and its cast pays mana.
7. When a first-game session group is empty, its Outpost builds new units on the 121st pool step around its centre.
8. When a returning first-game member finds no free cell, it waits for the next build.
9. When a computer unit has mana and no mage bit, it neither casts from its book nor heals or supports.
10. When the Maximum support level meets a unit blessed within 20 ticks, it passes that unit.

## Code

| kind | its one builder | change |
|---|---|---|
| kill attribution | `pkg/sim/itemattribution.go` `tailSpell`, `blowKind` | spell id in both games; blow element kind |
| blow relation | `pkg/sim/spell.go` `ordinaryAreaEffect` over `blowRelationRules` | a footprint area row runs `blowDirect` |
| purse reading | `pkg/game/townpurse.go` `purseGold`, `purseWord` | one signed reading; per-game row removed |
| gold drop, pack cell | `pkg/sim/dropgold.go` `applyPlayerDropGold`; `pkg/ui/inventory.go` `drawInventoryPackCount` | profile `signedGoldDrop`; signed cell |
| scroll cast record | `pkg/sim/usescroll.go` `beginScroll`, `scrollbinary.go` | profile `scrollPointer`; flag bits Held, Spent |
| Outpost return | `pkg/sim/outpost.go` `DeclareOutposts`, `outpostDue`, `recreateOutpostMember` | profile `outpostRow`, `outpostRebuilds` |
| computer cast gate | `pkg/sim/engage.go` `mageEngageCast`; `autocastsetting.go` `supportCast` | mage bit, not mana |
| support tiers | `pkg/sim/autocastsetting.go` `autoCastTiers` | Maximum tier `blessPaused` |

## Proof

| test | rules |
|---|---|
| `TestSpellAndBlowKillsTrainTheSchoolTheKillByteNames`, `TestCastRequestRecord` | 1, 2 |
| `TestSecondGameAreaHitDefersReverseHostilityWhenNoConditionHolds` | 3 |
| `TestAPurseBelowZeroComesHomeNegativeInBothGames`, `TestMissionPackGroupsThePurseOnly` | 4 |
| `TestPlayerDropGoldRefusalsChangeNothing` | 5 |
| `TestScrollQueueTwoTeleportsBothCast`, `TestScrollQueueThirdReplacesWaitingAndSaves` | 6 |
| `TestSessionOutpostsReturnAGroupOnceEveryMemberIsDown`, `TestSessionOutpostsKeepAGroupWithOneMemberAlive` | 7 |
| `TestSessionOutpostsReturnAMemberOnlyOnceItsCellIsFree` | 8 |
| `TestASecondGameMageWithTheManaStillCastsFromItsBook` | 9 |
| `TestAutoCastHealsInReachAndPausesAfterBless` | 10 |

Release tests at the release: none.

## Open debt

- The second game's second scroll (`R2-ENGINE-3569`, Medium) and the walk case of `AI-1273` wait for research.
- A returning first-game member is built from its map body, not its class record (DIV-5303).
