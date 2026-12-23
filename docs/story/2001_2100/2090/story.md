# Units and buildings of a second-game map keep the numbers the original gives them

## Result

In the second game every unit and building of a map now has the number the original gives it, from the first moment.
A unit that appears later takes the lowest free small number, as in the original, and a monster that comes back on
a network map has its old number again. Wounded units therefore recover health in the same turns as in the original.
With several units selected, the collect key picks the one the original picks.
Saved games hold the same numbers as the running game, and older saves still load.

## Authority

- `R2-ENGINE-950` (High / Medium): a map unit takes 0x6000 plus its map id; a later one the lowest clear id of 0x6000.
- `R2-ENGINE-857` (High / Medium): a structure takes 0x6000 plus its map id.
- `R2-ENGINE-5051` (High / Medium), `R2-ENGINE-2834` (High for the copy): a returned Outpost member is keyed the same.
- `R2-ENGINE-5227` (High for the stores): the writers of the id. `R2-ENGINE-953` (High): EN and RU bodies are equal.
- `R2-SESSION-360` (High): 475 of 496 units in 16 original saves hold the map key, the hero's Player's hold 1 to 3.
- `R2-ENGINE-1205`, `R2-ENGINE-5254`: the health turn and the client's unit order read the id.
- First game: `SAV-1368` (High), `SAV-ID-015`; the claims separate the games.

## Rules

1. When a second-game mission starts, a unit or structure with a map id carries 0x6000 plus that id, whoever owns it.
2. The hero and his companions take the lowest ids, from 1. A unit made later takes the lowest free id below 0x6000.
3. SAVE writes the id the running game holds, in the records, the selection and a shot's target; LOAD keeps it.
4. A mission file of an older version, with low ids on map objects, loads with the map's ids. Its selection holds.
5. The first game gives the same ids as before.
6. A second object with the same map id carries the same number, at the start and after LOAD.
7. A member an Outpost brings back takes 0x6000 plus its map id again.

## Code

| kind | its one builder | change |
|---|---|---|
| runtime id allocator | `pkg/sim/runtimeids.go` RuntimeIDSet | its size and the map base are a row of the game profile |
| saved selection | `pkg/game/savapplication.go` applicationSelection | of two structures under one id the lowest is taken |
| structure construction | `pkg/sim/savedstructures.go` ConstructSavedStructures | takes the map id's key where the base is set |
| actor creation | `pkg/sim/createactor.go` createActor | an Outpost's returned member passes the id it takes |
| mission entry | `pkg/game/missionentry.go` startMission | party first, then the map's objects by map id |
| second-game record form | `pkg/game/savform.go` secondFormHolders | five holders and the key translation removed |
| file decode at LOAD | `pkg/game/originalsave.go` originalSourceOf | an older file's ids are renamed before the decode |

## Proof

| test | rules |
|---|---|
| `TestSecondMissionKeysMapActorsByMapIDFromEntryThroughSaveAndLoad` | 1, 2, 3, 4, 5, 6, 7 |
| `TestReleaseSecondMissionKeysMapObjectsByMapID` | 1, 2, 3 |
| `TestSecondMissionLoadOfSmallStructureIDsWritesTheMapIDPlus0x6000` | 4 |

Release tests at the release: `TestReleaseSecondMissionKeysMapObjectsByMapID`.

## Open debt

- `DIV-7169`: an older file's map unit of the hero's own Player keeps its low id, which the original does not find.
- `DIV-7170`: a second-game ground sack takes an id as in the first game; its constructor is unread.
