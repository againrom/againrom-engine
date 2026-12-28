# Mod windows in town and on the world map

## Result

A player can open a mod window on the square, in a shop, tavern or school, and on the world map.
The window can show the campaign hero, equipment and spells.
Settings changed here travel with the campaign to the next mission.

## Authority

- Owner: «Делай остальные 5 для модов». Extend the window API and keep the game simple.

## Rules

1. A mod may offer the same window in a mission and at several town places. Only mission entries take assigned keys.
2. Both games use the square, shop, tavern or inn and world map. The first game also has a school.
3. A free right margin holds one button beside the footer. Multiple entries share a scrolling list.
4. Alt+M opens the group, or the Mods list if the margin is too narrow for a button, as at 640 by 480.
5. Talks suspend the window. Films, save and load block entry. Leaving the room closes the window.
6. A bound window reads the starting hero, worn items, pack, spellbook and current settings.
7. Campaign edits apply immediately. A reset drops the override. Saving and loading keep edits for the next mission.
8. A map visit uses the local player. Only the host edits shared values.
9. Practice shows the two training percentages on the square in both games.
10. Holding Alt before M on the world map leaves the briefing or journey in place.
11. A town entry that requires a different hero says which kind it requires.
12. A network wait blocks entry and hides the window. It returns with the typed text in the same room.

## Code

| kind | its one builder | change |
|---|---|---|
| registration | `scriptLimits.addPage` | admit the room names and reuse a fill across places |
| place | `modui.TownPlace` | map both room catalogues to the five places |
| button | `windowRun`, `modHUDPicture` | use the right margin with the town frame placement |
| window | `openModGroup`, `modPage`, `suspendModPage` | keep the room and draft during a network wait |
| world map input | `stepTownAt` | exclude keys pressed with Alt from the skip action |
| hero | `partyPanelSubject`, `modGear`, `townBookEntries` | read the campaign party and its gear |
| settings | `pageOptions`, `liveKind` | replace ordered campaign entries by member and key |
| map visit | `mapWorld.modSnapshot`, `mapWorld.liveOptions` | use the local party and existing order checks |

## Proof

| test | rules |
|---|---|
| `TestTownModPlacesReadCampaignHero` | 1, 2, 6, 7 |
| `TestTownModButtonAndList` | 3, 4, 5, 7, 11, 12 |
| `TestApplicationDrivesAndDrawsTheWorldMapThroughTown` | 10 |
| `TestATownSaveKeepsLiveChoicesByTheirKeys` | 7 |
| `TestLiveOrdersAgreeAcrossPeersAndJoin` | 8, 12 |
| `TestTrainingAdmissionLimitsAndPrecedence` | 9 |

Release tests at the release: `TestReleaseModPageFromFileUsesSettingsWindow`.

## Open debt

none
