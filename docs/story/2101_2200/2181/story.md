# A campaign map can be played by turns with two seats

## Result

Nothing on the screen changes yet. Underneath, a mission of the campaign can now run on two machines at once.
The World still knows one player. Who may give a unit orders is kept beside it, in a table of two seats.
Both machines stay equal through the mission, its script, its win and its loss.
A game for one, and a map of several players, play and save as before.

## Authority

- Owner: «In the World the player stays ONE; who may give a unit orders is a thing apart.»
- Owner: «In each mission the host may also give any unit to the second player, for that mission.»

## Rules

1. When two seats play one campaign map, both Worlds are equal after every turn, and the World stays a campaign's.
2. When a seat orders a unit of the other seat, nothing changes. This holds for every order that names a unit.
3. An order that names no unit is the host's alone.
4. A unit with no seat of its own follows its summoner, then its character, then the host.
5. When the host gives a unit away, both machines hold it for the new seat from the same turn on.
6. When the guest leaves, his units stay on the map and take the host's orders, and the host plays on.
7. When a member's worn things change, or go with his final death, both machines write the same numbers for him.
8. When a player saves a map run by turns, the live World stays as it was. A game for one saves as before.
9. Notices, dialogues and the victory page of a campaign for two work as in a game for one. Cheats are off in it.

## Code

| kind | its one builder | change |
|---|---|---|
| a seat's right to an order | `pkg/game/seats.go` seatAdmits, commandedBy | one test, asked where a turn is taken |
| who holds whom | `pkg/game/seats.go` seatTable | characters by key, units by mission; outside the World, mixed into the turn digest |
| a turn | `pkg/game/lockstep.go` takeReadyTurn | the host's changes of the table first, then the admitted orders |
| kind of map | `pkg/game/seats.go` byTurns, playersMap, seated | the branches on a turn schedule ask one of three named questions |
| worn things after a step | `pkg/game/weaponswap.go` sessionWorn | every member is settled on a map run by turns |
| a player's SAVE | `pkg/game/savecapture.go` captureSave | the pruned Groups come back on a map run by turns |

## Proof

| test | rules |
|---|---|
| `TestReleaseTwoSeatsPlayOneCampaignMission` | 1, 2, 3, 4, 5, 6, 7, 9 |
| `TestSaveCaptureModesOnTheWorld` | 8 |

Release tests at the release: `TestReleaseTwoSeatsPlayOneCampaignMission`.

## Open debt

- No screen, room or connection opens a campaign for two yet: the next slices.
- In a game for one a member who dies for good keeps the numbers of his lost things unless his pack is open.
