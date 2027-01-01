# The editor makes, closes and moves towns of the second game

## Result

In game two the Towns page adds a town, sets its opening, closing and supplier, and closes Kaarg or the druids' town.
In both games an author can drag the mark of a mod's town on the World map page.
The assistant does both through the fields of the two pages.

## Authority

- Owner: a town of a mod, the second game; the editor and the assistant have it too.
- DIV-8070: what a town a mod adds or closes is in the second campaign.

## Rules

1. A new town in game two takes Kaarg's square, opens after mission 20, stands by Kaarg and gets a key from its name.
2. A town shows only the fields its game reads.
3. Town 1 cannot be closed.
4. If the game refuses a step, the draft stays unchanged and the message names the row to write.
5. Only a town the mod adds can be dragged.
6. The World map page says when such a town stands away from the painted roads.
7. The assistant uses the existing fields without a new command.

## Code

| kind | its one builder | change |
|---|---|---|
| town fields | `pkg/game/mapeditormodtowns.go` townFieldRows | Sets when a town opens and closes and who supplies its shop |
| new town | `pkg/game/mapeditormodtowns.go` addTown | Sets the square, opening mission, point and key |
| town point | `pkg/game/mapeditorworldmap.go` setTownPoint | Moves a town the mod adds |
| mark drop | `pkg/ui/mapeditorworldmap.go` worldMapDrop | Sends the town number and point to the map field |

## Proof

| test | rules |
|---|---|
| `TestTownsPageAddsAndClosesATownOfTheSecondGame` | 1, 2, 3, 4, 5, 6, 7 |
| `TestWorldMapPageFillsItsView` | 5 |

Release tests at the release: none.

## Open debt

- None.
