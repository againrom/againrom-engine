# A mod adds a town to the second game

## Result

A mod can now bring a new town to the second game.
The win of a mission puts it on the world map, and the party travels there and back as often as it likes.
The town has its square, its music, an inn with the talks and hires of mods and a shop.
A save made there opens there again. An older 1.x build refuses such a save.
A mod cannot close a town yet.

## Authority

- Owner: a save made in a town whose mod is off opens in the nearest town of the game, and LOAD says so.
- Owner: from a town of a mod the party can always leave.
- DIV-8070: what a town of a mod is in the second campaign. DIV-8069: what the file holds for it.
- R2-ENGINE-422: a win opens its first place at once where no town is open, else the map.

## Rules

1. A town with a new number needs a key, a name, a point, a description and the mission that opens it.
2. Each refusal names the mod, the file and the line. No other mod can change the key of the town.
3. The win of the opening mission puts the town on the world map beside the places of the game.
4. With a town open the map opens after a win. Mission 20 then waits on the map after mission 10.
5. The party leaves the town for the map and can come back.
6. The inn shows the rows of mods alone. A row of the game without a town stays in the towns of the game.
7. The shop draws by the record of the town the row names: town 2 without a word, none for 0.
8. A talk marked once stays heard after SAVE and LOAD.
9. A mission left returns the party to the town it was entered from.
10. Without the mod a save made in the town opens in the nearest open town of the game.
11. Closing a town of the second game is refused with words that say it does not work yet.
12. The check warns of a talk at stages before the town opens.
13. Without such a town the game plays, draws and saves as before.

## Code

| kind | its one builder | change |
|---|---|---|
| catalogue of towns | `pkg/game/townlayer.go` layerTownBook | Takes new towns in the second game, fills `added` |
| town record of a mod | `pkg/mod/towns.go` townKeys | Key `stock`; `closes-after` refused |
| places to travel to | `pkg/game/secondcampaign.go` destinations | Map, entry after a win, check and script witness read it |
| rows of the inn | `pkg/game/innoffers.go` standsHere | The row rule; `innAt` of the book makes the state |
| shop record of a town | `pkg/game/secondtownshop.go` shopRecord | New: arrival, entry and rest ask it |
| towns open at a mission | `pkg/game/secondmodtown.go` openAdded | New: the check and the inn visits ask it |
| warnings of the mods | `pkg/game/secondmodtown.go` addedTownWarnings | New: an empty town, two places on one point |

## Proof

| test | rules |
|---|---|
| `TestSecondGameTakesATownOfAMod` | 1, 2, 4, 5, 6, 7, 9, 11, 12 |
| `TestReleaseSecondLanternTown` | 3, 5, 7, 8, 10 |
| `TestDestinationTownLayers` | 1, 2, 11 |
| `TestReleaseSecondTownSaveIsWholeWithoutItsCopy` | 13 |

Release tests at the release: `TestReleaseSecondLanternTown`.

## Open debt

- Closing a town, and the check of a campaign that closes one: the next story of this work.
- The Towns page and the assistant do not add a town of the second game: the story after it.
