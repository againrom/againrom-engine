# A first-game purse a script overdraws reads negative in town and buys nothing

## Result

In the first game, when a mission script takes more gold than the purse holds, the town now shows the
balance as a negative number and refuses every purchase, training and hire, as the original does, instead
of showing about four billion and selling anything. The purse and saves keep the same 32 bits. The second
game is unchanged. Five other reported differences in combat were checked against research; where research
states the original's behaviour this build already does it, and the open questions are written down.

## Authority

- Owner (chat), six reported differences: kill experience school, a second scroll during a cast, Fire Ball
  on a cell, elemental damage from worn items, area damage on neutrals, a script charge above the purse
  («кошелёк уходит в огромное число»); seat: build the first game's signed purse readers.
- `PARTY-MONEY-016`: the shop gate compares the 32-bit purse signed; `TOWN-563`: the school's Exit is signed
  and Train refuses below 0; `TRIG-MONEY-028`, `R2-ENGINE-1746`: the script add wraps, no clamp.
- `MAGIC-473`, `MAGIC-517`, `R2-ENGINE-1826`, `R2-ENGINE-2533`: the kill school; in play Medium.
- `AI-1222`, `R2-ENGINE-2976`: the second scroll; `MAGIC-616`, `R2-ENGINE-2972`: a blast's occupant slots.
- `ITEM-310`, `R2-ENGINE-2975`: one elemental triple; `R2-ENGINE-2967`, `R2-ENGINE-2968`: blow relations.
- DIV-5228, DIV-5210, DIV-5014, DIV-055, DIV-5067 kept; DIV-6128 opened; DIV-6129 opened for the second game
  and the money cells. Evidence and the questions: `review/story1899-combat-remainder/RESULT.md`.

## Rules

1. When a first-game purse word is above 2^31, the town reads it as a negative balance.
2. When the first-game town balance is negative, the shop, school and tavern refuse every price.
3. When a negative balance is saved, the purse keeps its 32-bit word.
4. When a second-game purse word is read by the town, it reads unsigned.
5. When a first-game mage's spell kills, the kill trains the spell's school; second game: the kind's row.
6. When a second scroll is used during a scroll cast, it waits behind the cast; a third replaces it.
7. When a Fire Ball lands, each covered cell's ground unit and flier are hit.
8. When a second-game area hit strikes another owner's unit, that owner turns hostile back only through the gate.

## Code

| kind | its one builder | change |
|---|---|---|
| town reading of the purse | `pkg/game/townpurse.go` `townPurse`, a `campaignService.purse` row per game | new: signed first, unsigned second |
| purse to town balance | `carryMissionHome`, `OpenMissionShop`, `citySnapshotFromMission`, original restore | read through `purse().gold` |
| town balance to purse word | `cityBaseDocument`, `projectCurrentSession`, mission shop trade | written through `purse().word` |
| experience award of a kill | `pkg/sim/itemattribution.go` `processKillCredit` | none |
| scroll cast | `pkg/sim/usescroll.go` `beginScroll` | none |
| area blow and its victims | `pkg/sim/celleffect.go` `applyAreaCells` | none |
| direct-hit handler | `pkg/sim/world.go` `blowRelationRules` | none |
| script gold action | `pkg/sim/script.go` `ScriptInstantGiveMoney`, `creditMoney` | none |

## Proof

| test | rules |
|---|---|
| `TestAPurseBelowZeroComesHomeNegativeInTheFirstGame` | 1, 2, 3, 4 |
| `TestSaveSeamsRejectsInvalidCurrentStateWithoutPublishing` | 3 |
| `TestCarryMissionHomeOnASessionAloneCarriesPartyAndPurse` | 1 |
| `TestSecondGameSpellTailKeepsTheDamageKind` | 5 |
| `TestScrollQueueWaitsBehindRecovery`, `TestScrollQueueThirdReplacesWaitingAndSaves` | 6 |
| `TestAreaApplicationReadsTheDomainKeyedCellOccupantSlots` | 7 |
| `TestSecondGameAreaHitDefersReverseHostilityWhenNoConditionHolds` | 8 |

Release tests at the release: `TestReleaseSaveDialog1173TownPairOverwriteAndRefusal` (its malformed purse is
now outside 32 bits).

## Open debt

- DIV-6129: the second game's purse readers and the first game's mission pack and shop money cells.
- Five research questions, one per remaining reported difference, in the review report.
