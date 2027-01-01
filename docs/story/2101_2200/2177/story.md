# A mod closes a town of the second game

## Result

A mod can now close a town of the second game with the win of a mission, or from the start.
The town is then gone from the world map.
A party that still stands in it can shop, talk and leave, but it cannot come back.
The map is never left empty, so the party can always go on.
A mod that would leave the campaign without one of its main missions is refused, and the message says what to write.

## Authority

- Owner: from a town that a mod closes the party can always leave; it cannot come back.
- Owner's standing default: a town closes by the win of a mission or from the start, not by a talk.
- Rules 1 and 2 replace the refusal of both keys, rule 11 of the story that added new towns.
- DIV-8070: what a town a mod adds or closes is in the second campaign.
- R2-ENGINE-422: a win opens its first place at once where no town is open, else the map.

## Rules

1. `closes-after` closes Kaarg, the town of the druids or a town of a mod with the win of that mission.
2. `off = true` closes such a town from the start; a later mod may close a town another mod adds.
3. Town 1 cannot be closed, and a town cannot close before the win that opens it.
4. A party inside keeps its square, rooms and gates; once it has left, the town is not on the map.
5. A mission given up returns the party to the closed town it was entered from.
6. Where no other place is left, the closed towns stay on the map.
7. Closing is not in the save. With the mod off the town is on the map again.
8. The check plays the campaign for each starting hero and refuses one that loses a main mission.
9. The check runs only where a row closes a town or moves a main mission.
10. Where a mission of a mod moves the stage by itself, the check warns instead.
11. The check warns of a talk, goods or a hire nobody sees because the town is closed by then.
12. The first game refuses the key at its line.

## Code

| kind | its one builder | change |
|---|---|---|
| places to travel to | `pkg/game/secondcampaign.go` destinations | Leaves out closed towns, never empty |
| catalogue of towns | `pkg/game/townlayer.go` layerTownBook | Takes the two keys; a closed town stays in the book |
| town record of a mod | `pkg/mod/towns.go` townKeys | Key `closes-after` |
| walk of the campaign | `pkg/game/secondcensus.go` secondEngineReachFrom | Serves the census and the check |
| check of the campaign | `pkg/game/secondclosedtown.go` checkCampaignEnds | New; refuses or warns by the walk |
| wins passed at a mission | `pkg/game/secondmodtown.go` passTowns | Marks the wins that close, too |

## Proof

| test | rules |
|---|---|
| `TestClosedTown` | 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11 |
| `TestReleaseSecondBurntKaarg` | 1, 4, 7, 8 |
| `TestTownLayerRefusals` | 12 |

Release tests at the release: `TestReleaseSecondBurntKaarg`.

## Open debt

- The Towns page and the assistant do not close a town of the second game: the next story of this work.
