# A save knows the town of a mod

## Result

A town save of the second game stays whole when a mission of a mod is open on the map.
The file could name the wrong place of the party before, and then only its second copy opened.
A save also keeps which town of a mod the party stands in. Without that mod it opens in the nearest town of the game.
The load window then says where the party stands.
No mod can add a town to the second game yet; this is the save side of it.

## Authority

- Owner: a save made in a town whose mod is off opens in the nearest town of the game, and LOAD says so.
- DIV-8069: what the file holds for a town of a mod and where LOAD puts the party.
- R2-SESSION-032, R2-SESSION-033: the original reads the places of a file against its catalogue.
- R2-SESSION-575, R2-SESSION-576 (Medium): it walks to the current place by its ordinal without a bound.

## Rules

1. The place list of a file holds places of the game alone, and the current place is counted in that list.
2. A current mission of a mod writes the ordinal 0, and a campaign with places never writes an empty list.
3. A town of a mod stands in the list as the nearest open town of the game: the lower number of two, else Kaarg.
4. The save names the mod and the key of the town and is SAVX. A save without such a town has no new field.
5. LOAD finds the town by mod and key, also when it has another number now.
6. Where no active mod has the town, the party stands on the square of the town in the list. The window names both.
7. LOAD gives the same town whichever part of the file is lost first. With no name of the town it is Kaarg.
8. A mission left after LOAD returns the party to the town it was entered from, or to the town that stands for it.
9. No town number from 1 to 65535 refuses a save.
10. LOAD drops a mission no active mod declares only under changed mods.
11. A companion who stood in the town of the mod stands with the party after LOAD, under any number of the town.
12. A mission of a mod opens from the records alone also when a mission of the game stands first in the list.

## Code

| kind | its one builder | change |
|---|---|---|
| campaign tail | `pkg/game/savform.go` secondCampaignTail | Takes the places of `tailPlaces` |
| town rows of a file | `pkg/game/townleaves.go` townRows | Row `ModTown`, for a mission too |
| places after LOAD | `pkg/game/secondmodtown.go` settlePlaces | Was pruneUndeclaredPlaces; settles towns at every LOAD |
| binding of a campaign to the mods' book | `pkg/game/secondinn.go` bindRows | Every new and loaded campaign calls it; bindHires is gone |
| places of companions after LOAD | `pkg/game/charlocation.go` inTown | Takes the move of the party, for both games |
| places to travel to | `pkg/game/secondcampaign.go` destinations | New: the list, then the open towns of mods |
| catalogue of towns | `pkg/game/towncatalog.go` townBook | `added` names the mod of a town; no mod fills it yet |
| rows of the load window | `pkg/game/modtownload.go` townLoss | The moved town shows under the same mods too |

## Proof

| test | rules |
|---|---|
| `TestSecondSaveInAModsTown` | 1, 2, 3, 4, 5, 6, 7, 8, 11, 12 |
| `TestCurrentSecondLaterMissionRefusesMalformedAvailabilityAtomically` | 9 |
| `TestSecondCampaignTakesTheExitsOfMods` | 10 |
| `TestReleaseSecondTownTailHoldsThePlacesOfTheGame` | 1, 6 |

Release tests at the release: `TestReleaseSecondTownTailHoldsThePlacesOfTheGame`.

## Open debt

- The author surface of a new town, its place on the map and its rooms: story 2176.
