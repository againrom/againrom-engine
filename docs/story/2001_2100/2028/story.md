# A mod mission chosen by the starting hero

## Result

A modder gives a replacing mission a class or a sex. The mod's map then opens only for a starting hero
of that class and sex, and any other hero plays the install's map of that mission. The tavern and inn
offer row on the Towns page shows the same two choices. A town per character is not built: the starting
hero has no registry record to name a town, which the open debt states.

## Authority

- Owner: «их надо взять» (pipeline OWNER-RULINGS, «Mod mission by starting hero and a town per character»).
- Owner ruling «Character registry», point 6: the town is the current party for now.

## Rules

1. When a replacing mission names class or sex, its map opens for a hero of that class and sex only.
2. When the starting hero is of another class or sex, the install's map of that mission opens.
3. A replacing mission for some heroes holds its map only: no pages, no dialogues, no other key but party "main".
4. The mod writer keeps class and sex of a replacing mission, and the loader reads them back.
5. A tavern or inn offer row takes class and sex from two choices on the Towns page and saves them.

## Code

| kind | its one builder | change |
|---|---|---|
| mission row loader | `pkg/mod/missions.go` ParseMissions | class and sex on a replacing row |
| mission row writer | `pkg/mod/missionwrite.go` missionSourceRows | writes them |
| mission map address | `pkg/game/modmission.go` setModMissions | serves the hero's map apart |
| mission entry | `pkg/game/missionentry.go` enterMission | picks the address by hero |
| offer row fields | `pkg/game/mapeditorhandout.go` offerConditions | class and sex choices |

## Proof

| test | rules |
|---|---|
| `TestModReplacingMissionPlaysForItsStartingHeroOnly` | 1, 2, 3, 4 |
| `TestAnOfferRowOnTheTownsPageTakesClassAndSex` | 5 |

Release tests at the release: none.

## Open debt

- A town per registry character: the starting hero has no registry record, and the second game's first town is fixed.
- Pages and dialogues for one hero only wait for a session hero read by every page reader; the loader refuses them now.
