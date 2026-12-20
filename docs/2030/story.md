# A campaign link chosen by the starting hero

## Result

A modder lets the win of one campaign mission open a different next mission for each kind of starting hero.
Mission 12 can lead straight to mission 13 for a fighter and to mission 14 for a mage, with no town between.
Each of the two is an ordinary campaign mission with its own payment and its own next mission. The mod
window's mission form edits the choice as one row a variant. A list that gives one hero two missions, or
leaves a hero without one, is refused when the mod loads.

## Authority

- Owner: «Да, ставь впереди» on a modder's request for missions 13 and 14 that exclude each other by class
  or sex after 10, 11 and 12.
- Guest rows already choose by `class` and `sex` (MODS.md "Missions by starting hero"); the list reuses
  those words and the one choice by the starting hero.

## Rules

1. When a campaign or replace row's AutoGetMission is a list, the win opens the variant that admits the hero.
2. A variant naming neither class nor sex admits every hero no other variant admits.
3. Two variants admitting one hero, or no variant for a hero without a default, are refused with file and line.
4. Unknown, installed side, cyclic and backward links are refused in every hero's chain.
5. A number and -1 keep their meaning; existing mods load and play as before.
6. A SAVE in the forking mission records the hero's successor; a LOAD in 13 or 14 plays that mission.
7. The mission form shows one row a variant (mission, class, sex) and refuses a list the loader refuses.
8. The mod writer keeps the list.
9. A guest row after a mission whose list links its win is refused at load, naming the hero, as after a number.

## Code

| kind | its one builder | change |
|---|---|---|
| mission row reader | `pkg/mod/missions.go:526` ParseMissions | list read by parseAutoLinks (`:817`) |
| hero admission predicate | `pkg/herokind/herokind.go:204` Choose | called by `mod.LinkFor` (`missions.go:291`) |
| campaign chain checks | `pkg/mod/missionflow.go:11` ValidateCampaign | run per hero (checkChain) |
| campaign chain resolver | `pkg/game/campaign.go:300` Campaign.forHero | lists into Auto for one hero |
| session hero campaign | `pkg/game/taverncatalog.go:114` heroCampaign | hero of the offer audience |
| guest row check | `pkg/game/modmission.go:433` checkGuest | opensTown asked per hero |
| mission row writer | `pkg/mod/missionwrite.go:20` linkValue | number or list |
| mission form | `pkg/game/mapeditormodfields.go:76` missionFields | third row table, `links`, as data of `mapeditormodrowtable.go:102` |

## Proof

| test | rules |
|---|---|
| `TestAutoGetMissionListLoadsByHeroAndRefuses` | 1, 2, 3, 4, 7, 8, 9 |
| `TestAutoGetMissionListOpensTheStartingHerosMission` | 1, 5, 6 |
| `TestModMissionFlowMainPartySAVContinues` | 5 |

Release tests at the release: none; the tests run on the `hero-link` fixture and read no install.

## Open debt

- The map editor's campaign graph draws a list row as one flow mark; its canvas link, unlink and move
  actions edit the number form only.
- Editor test play asks whether a win opens a town of the campaign without a hero, where a list row has no
  link.
