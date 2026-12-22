# A mod map placed on the campaign graph in one form

## Result

On the campaign graph page of a first-game mod in edit mode, an Add map button opens one form. The modder picks a
map from the mod's maps folder, says how it appears (from a town, or after a mission) and whether the whole party
plays it. OK writes the mission row and, from a town, the offer row in one step, the graph shows the new mission,
and one Undo takes both rows out. The game plays what the form wrote. The typed Insert mission field is gone.

## Authority

- Owner: «Нажал добавить», pick the map from the mod folder, then «из города» or «после миссии»;
  «Весь отряд в сборе?» yes is the whole party, no is one hero or character as in the «Узник» missions.
- Owner: the place or a tavern visitor from a list now; a quest giver's face and dialogue come later;
  the first game only; the install graph without a mod stays as it is.
- DIV-5612: a mission a town building hands out needs no link into it, and its win returns to that town.
- The editor and the mod format are Againrom's own; no ROM1 claim applies to the form.

## Rules

1. Add map is offered on the graph page of a mod in Edit missions, first game only, and nowhere else.
2. The form lists maps (a used map is marked), towns, shop, school, tavern visitors and missions; nothing is typed.
3. From a town writes a mission row and one offer row (tavern visitor, shop or school) in the chosen town.
4. After a mission writes a mission row that the chosen mission links to, and it links on to what followed.
5. Whole party Yes writes the main party; No writes a one-member party of the hero or of a picked character.
6. A free mission number is chosen: no multiple of ten, no installed or mod mission, no installed map.
7. OK is one Undo step for both rows; Cancel, a refusal or a click on the graph writes nothing.
8. An added mission with no link is reached when a shop, school or tavern row hands it out (DIV-5612).
9. Taken from a town, its win returns to the same town and the chapter does not advance (DIV-5612).
10. The game offers the mission in that building, or follows at once after a mission, with the party named.
11. A map of a language folder is written with its language token and read in the game's language.
12. A mission another mission's link reaches plays by that link, with or without a town row naming it (DIV-5612).
13. After a mission lists only missions a link or the install reaches; a mission only a town hands out is left out.

## Code

| kind | its one builder | change |
|---|---|---|
| mod window page of the graph | `pkg/game/mapinspectionworkspace.go` scope table | one scope row, Add map |
| editor form | `pkg/game/mapeditoraddmap.go` | the one Add map form, fields and commit |
| mission row | `pkg/mod/mapmake.go` `MakeCampaign` | the campaign row of a map beside MakeMission |
| offer row | `pkg/game/mapeditorhandout.go` `putHandout` | the form writes through it, no second writer |
| campaign check | `pkg/mod/missionflow.go`, `pkg/mod/towns.go` | `HandedOut` reaches an added mission; `LinkReached` is the one link reachability, shared with the form's After list |
| first-game campaign | `pkg/game/campaign.go` `withModMissions` | a handed-out mission no link reaches is a town side mission |
| graph page | `pkg/ui/mapeditorgraph.go` | Add map button and form scope; Insert mission removed |

## Proof

| test | rules |
|---|---|
| `TestCampaignGraphAddMapFormOpensCommitsAndCloses` | 1, 7 |
| `TestCampaignGraphAddMapListsMapsAndRefusesBadPicks` | 2, 7 |
| `TestCampaignGraphAddMapWritesBothRowsInOneStep` | 3, 4, 5, 6, 7 |
| `TestCampaignGraphAddMapFromATownIsOfferedAndPlayed` | 3, 5, 8, 9, 10 |
| `TestCampaignGraphAddMapLinkedMissionPlaysAsWithoutATownRow`, `TestCampaignGraphAddMapTownThenLinkPlaysAsLinked` | 12 |
| `TestCampaignGraphAddMapAfterListsOnlyAcceptedAnchors` | 13 |
| `TestCampaignGraphAddMapAfterAMissionFollowsAtOnce` | 4, 5, 10 |
| `TestMissionFlowAddedMissionIsReachedByAHandOut` | 8 |
| `TestMakeCampaignPlacesAMapAsACampaignMission`, `TestCampaignGraphEachFieldSavesAndReopens` | 11 |

Release tests at the release: none.

## Open debt

- A quest giver's face and dialogue number wait for dialogue authoring; the second game's graph reads nothing yet.
