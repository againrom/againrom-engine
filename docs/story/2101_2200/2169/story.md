# A script of a mod can change the campaign between two missions

## Result

After a won mission, before the next map or town opens, a script of a mod hears of the win once and may act.
It can pay, teach and enchant as in a town.
It can also count the hires, take men away, close a hire or remove him for good.

It can read who a person of the map is, and it shares the global variables of its maps with the triggers.
The example Three guards makes the guards of mission 20 and the mace guards of the tavern the same men.
Without such a mod no save, map or screen changes.

## Authority

- Owner: a script gets one event between missions, after the hires recover and before the next map or town opens.
- Owner: closing a hire is for a time. Removing him is for good in this campaign.
- Owner: globals of map triggers are read and written by a script through its state.
- `MERC-DEATH-006`: a pool of the first game left at home grows by one a mission.
- `R2-SESSION-195`, DIV-4645: a hire of the second game who fell is lost.

## Rules

1. The event comes once a win, after the hires recovered and before the next mission or the town opens.
2. A loss, a restart, a mission left, the last mission and a win no player took tell nothing.
3. The event names the mission won and the one that opens at once, and none when a town or the map opens.
4. Every mod is told, in load order. Mission memory still holds what the won mission left, to read only.
5. The commands of a town act here, a chance too. The map and the screen are refused, and the check names the line.
6. What the event changes is in the next save and comes back at LOAD, with the mod on or off.
7. The type of a person is his row in the game's table, in small letters. A party member no row names has none.
8. A global of a mod's own map is a field of its state, one value for the triggers and the script.
9. A town page reads the stage of the campaign and the list of missions open next.
10. The hires are read and changed in this event alone. Any other place refuses the calls.
11. In the first game men are added or taken within none and the full squad, and come back one a later win.
12. In the second game a hire is one man: taking him closes him, adding him opens him.
13. A closed hire is not offered until a script opens him. The game goes on counting his men and his rest.
14. A removed hire is offered by no town, does not recover and answers no other call.
15. A level is refused by the run and by the check, since no save has a place for it.
16. Each mace guard who dies in mission 20 takes one man off hire 14, and with three dead he is not offered.

## Code

| kind | its one builder | change |
|---|---|---|
| table of events | `pkg/modrt/events.go` events | One row |
| table of calls and places | `pkg/modrt/callplaces.go` callRules | One place, four calls |
| teller of the event | `pkg/game/modbetween.go` tellBetween | New. Each way a win goes on calls it |
| acts between missions | `pkg/game/modbetween.go` betweenAct | Those of a town, and the hires |
| state of a hire | `pkg/game/hire.go` hireRow.stand | Asks the marks of the scripts before the game's cells |
| end of a mission for hires | `pkg/game/hire.go` endMission | Leaves a removed one out |
| marks of closed and removed hires | `pkg/game/modhires.go` hireMarks | New. One list on the town, saved in the mod mark |
| memory of a script | `pkg/modrt/state.go` globalField | A global is one more field |
| row of a person | `pkg/sim/diaryknowledge.go` personRow | Read by the diary and by scripts |

## Proof

| test | rules |
|---|---|
| `TestBetweenMissionsIsToldOnceAWin` | 1, 2, 3 |
| `TestMissionStartAndWinPayOnce` | 1, 4, 6, 8 |
| `TestScriptCheckNamesCallsSettingsAndMemory` | 5, 8, 10, 15 |
| `TestScriptChangesTheHiresBetweenMissions` | 4, 11, 12, 13, 14, 16 |
| `TestPaidHireSumsSurviveSaveAndLoad` | 6 |
| `TestDiaryRoundTripsThroughTheByteForm`, `TestCheatItemKeepsFactoryEffectsAndExactInstalledNames` | 7 |
| `TestTownModPlacesReadCampaignHero` | 9 |

Release tests at the release: none.

## Open debt

- In a network game a player's own heroes have no type for a script, and a global of a map reads as it began.
- A level of a hire set by a script waits for a place in the save and a price for each level.
